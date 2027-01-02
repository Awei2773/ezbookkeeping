package api

import (
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/log"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/services"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
)

// ReconciliationApi provides the P1-P10 multi-source reconciliation workspace API.
type ReconciliationApi struct {
	ApiUsingConfig
	service *services.ReconciliationService
}

// Initialize a reconciliation api singleton instance.
var (
	Reconciliations = &ReconciliationApi{
		ApiUsingConfig: ApiUsingConfig{
			container: settings.Container,
		},
		service: services.Reconciliations,
	}
)

func reconciliationError(err error) *errs.Error {
	if err == nil {
		return nil
	}
	var typed *errs.Error
	if errors.As(err, &typed) {
		return typed
	}
	return errs.Or(err, errs.ErrOperationFailed)
}

type reconciliationPreviewQuery struct {
	BatchId    string `form:"batchId" binding:"required"`
	PreviewRev string `form:"previewRev"`
}

// CreateBatchHandler creates an empty reconciliation batch.
func (a *ReconciliationApi) CreateBatchHandler(c *core.WebContext) (any, *errs.Error) {
	result, err := a.service.CreateBatch(c, c.GetCurrentUid())
	if err != nil {
		return nil, reconciliationError(err)
	}
	return result, nil
}

// UploadFileHandler receives a multipart file upload for a batch.
func (a *ReconciliationApi) UploadFileHandler(c *core.WebContext) (any, *errs.Error) {
	uid := c.GetCurrentUid()
	form, err := c.MultipartForm()
	if err != nil {
		log.Warnf(c, "[reconciliations.UploadFileHandler] failed to parse multipart form for user \"uid:%d\", because %s", uid, err.Error())
		return nil, errs.ErrParameterInvalid
	}
	values := func(key string) string {
		items := form.Value[key]
		if len(items) == 0 {
			return ""
		}
		return strings.TrimSpace(items[0])
	}
	batchId := values("batchId")
	fileId := values("fileId")
	kind := values("kind")
	name := values("name")
	files := form.File["file"]
	if len(files) < 1 {
		return nil, errs.ErrNoFilesUpload
	}
	upload := files[0]
	if upload.Size < 1 {
		return nil, errs.ErrUploadedFileEmpty
	}
	if upload.Size > int64(a.CurrentConfig().MaxReconciliationFileSize) {
		return nil, errs.ErrExceedMaxUploadFileSize
	}
	if name == "" {
		name = upload.Filename
	}
	fileHandle, err := upload.Open()
	if err != nil {
		log.Errorf(c, "[reconciliations.UploadFileHandler] failed to open upload for user \"uid:%d\", because %s", uid, err.Error())
		return nil, errs.ErrOperationFailed
	}
	defer fileHandle.Close()
	data, err := io.ReadAll(io.LimitReader(fileHandle, int64(a.CurrentConfig().MaxReconciliationFileSize)+1))
	if err != nil {
		log.Errorf(c, "[reconciliations.UploadFileHandler] failed to read upload for user \"uid:%d\", because %s", uid, err.Error())
		return nil, errs.ErrOperationFailed
	}
	if len(data) > int(a.CurrentConfig().MaxReconciliationFileSize) {
		return nil, errs.ErrExceedMaxUploadFileSize
	}
	result, err := a.service.UploadFile(c, uid, batchId, fileId, kind, name, data)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return result, nil
}

// AnalyzeBatchHandler parses uploaded files and publishes a preview revision.
func (a *ReconciliationApi) AnalyzeBatchHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationAnalyzeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	result, err := a.service.AnalyzeBatch(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return result, nil
}

// ConfirmAccountsHandler validates per-file account choices and returns the
// entry preview built with the confirmed accounts and ranges.
func (a *ReconciliationApi) ConfirmAccountsHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationConfirmAccountsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	result, err := a.service.ConfirmAccounts(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return result, nil
}

// PreviewHandler returns a persisted preview revision.
func (a *ReconciliationApi) PreviewHandler(c *core.WebContext) (any, *errs.Error) {
	var query reconciliationPreviewQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	var previewRev *int32
	if strings.TrimSpace(query.PreviewRev) != "" {
		value, err := strconv.ParseInt(strings.TrimSpace(query.PreviewRev), 10, 32)
		if err != nil {
			return nil, errs.ErrParameterInvalid
		}
		parsed := int32(value)
		previewRev = &parsed
	}
	result, err := a.service.GetPreview(c, c.GetCurrentUid(), query.BatchId, previewRev)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return result, nil
}

// CommitHandler posts selected events and returns the idempotent command.
func (a *ReconciliationApi) CommitHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationCommitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	result, err := a.service.CommitBatch(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return result, nil
}

// ProgressHandler returns a stored command by requestId or commandId.
func (a *ReconciliationApi) ProgressHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationProgressRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	result, err := a.service.GetProgress(c, c.GetCurrentUid(), req.RequestId, req.CommandId)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return result, nil
}

// RetryHandler retries selected events of an old command with a new requestId.
func (a *ReconciliationApi) RetryHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationRetryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	result, err := a.service.RetryBatch(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return result, nil
}

// MetaHandler returns workspace metadata.
func (a *ReconciliationApi) MetaHandler(c *core.WebContext) (any, *errs.Error) {
	var query models.ReconciliationWorkspacePeriodQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	result, err := a.service.GetWorkspaceMeta(c, c.GetCurrentUid(), query.Period)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return result, nil
}

// OverviewHandler returns workspace overview data.
func (a *ReconciliationApi) OverviewHandler(c *core.WebContext) (any, *errs.Error) {
	var query models.ReconciliationWorkspacePeriodQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	result, err := a.service.GetWorkspaceOverview(c, c.GetCurrentUid(), query.Period)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return result, nil
}

// RowsHandler returns workspace transaction rows.
func (a *ReconciliationApi) RowsHandler(c *core.WebContext) (any, *errs.Error) {
	var query models.ReconciliationWorkspacePeriodQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	rows, err := a.service.GetWorkspaceRows(c, c.GetCurrentUid(), query.Period)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return core.O{"rows": rows}, nil
}

// TransactionEvidenceHandler returns read-only multi-source evidence linked to
// one native transaction.
func (a *ReconciliationApi) TransactionEvidenceHandler(c *core.WebContext) (any, *errs.Error) {
	var query models.ReconciliationTransactionEvidenceQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	result, err := a.service.GetTransactionEvidence(c, c.GetCurrentUid(), query.TransactionId)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return result, nil
}

// CoverageHandler returns account coverage.
func (a *ReconciliationApi) CoverageHandler(c *core.WebContext) (any, *errs.Error) {
	var query models.ReconciliationWorkspacePeriodQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	coverage, err := a.service.GetWorkspaceCoverage(c, c.GetCurrentUid(), query.Period)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return core.O{"coverage": coverage}, nil
}

// ReviewHandler returns the review center model.
func (a *ReconciliationApi) ReviewHandler(c *core.WebContext) (any, *errs.Error) {
	var query models.ReconciliationWorkspacePeriodQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	review, err := a.service.GetWorkspaceReview(c, c.GetCurrentUid(), query.Period)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return core.O{"review": review}, nil
}

// ReviewDetailHandler returns one pending review event with candidate choices.
func (a *ReconciliationApi) ReviewDetailHandler(c *core.WebContext) (any, *errs.Error) {
	var query models.ReconciliationReviewDetailQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	detail, err := a.service.GetWorkspaceReviewDetail(c, c.GetCurrentUid(), query.EventId)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return core.O{"detail": detail}, nil
}

// AccountsHandler returns account workspace views.
func (a *ReconciliationApi) AccountsHandler(c *core.WebContext) (any, *errs.Error) {
	var query models.ReconciliationWorkspacePeriodQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	accounts, err := a.service.GetWorkspaceAccounts(c, c.GetCurrentUid(), query.Period)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return core.O{"accounts": accounts}, nil
}

// StatementsHandler returns statement workspace views.
func (a *ReconciliationApi) StatementsHandler(c *core.WebContext) (any, *errs.Error) {
	var query models.ReconciliationWorkspacePeriodQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	statements, err := a.service.GetWorkspaceStatements(c, c.GetCurrentUid(), query.Period)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return core.O{"statement": statements}, nil
}

// StatsHandler returns workspace statistics.
func (a *ReconciliationApi) StatsHandler(c *core.WebContext) (any, *errs.Error) {
	var query models.ReconciliationStatsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	startPeriod := query.StartPeriod
	endPeriod := query.EndPeriod
	if query.Period != "" && startPeriod == "" && endPeriod == "" {
		startPeriod = query.Period
		endPeriod = query.Period
	}
	stats, err := a.service.GetWorkspaceStats(c, c.GetCurrentUid(), startPeriod, endPeriod)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return core.O{"stats": stats}, nil
}

// BatchesHandler returns batch history views.
func (a *ReconciliationApi) BatchesHandler(c *core.WebContext) (any, *errs.Error) {
	batches, err := a.service.GetWorkspaceBatches(c, c.GetCurrentUid())
	if err != nil {
		return nil, errs.Or(err, errs.ErrOperationFailed)
	}
	return core.O{"batches": batches}, nil
}

// InvestHandler returns investment workspace data.
func (a *ReconciliationApi) InvestHandler(c *core.WebContext) (any, *errs.Error) {
	invest, err := a.service.GetWorkspaceInvest(c, c.GetCurrentUid())
	if err != nil {
		return nil, errs.Or(err, errs.ErrOperationFailed)
	}
	return core.O{"invest": invest}, nil
}

// SettingsHandler returns workspace account bindings and rules.
func (a *ReconciliationApi) SettingsHandler(c *core.WebContext) (any, *errs.Error) {
	settingsView, err := a.service.GetWorkspaceSettings(c, c.GetCurrentUid())
	if err != nil {
		return nil, errs.Or(err, errs.ErrOperationFailed)
	}
	return core.O{"settings": settingsView}, nil
}

// ResolveEventHandler handles fix/keep/resume/retry decisions.
func (a *ReconciliationApi) ResolveEventHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationResolveEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	ok, err := a.service.ResolveEvent(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// DecideReviewEventHandler applies an explicit adjudication to a pending question event.
func (a *ReconciliationApi) DecideReviewEventHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationReviewDecideRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	ok, err := a.service.DecideReviewEvent(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// RetryReviewHandler retries failed review items.
func (a *ReconciliationApi) RetryReviewHandler(c *core.WebContext) (any, *errs.Error) {
	ok, err := a.service.RetryReview(c, c.GetCurrentUid())
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// EditCategoryHandler updates transaction categories and optional merchant rules.
func (a *ReconciliationApi) EditCategoryHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	ok, err := a.service.EditCategory(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// SetAnchorHandler saves a closing voucher.
func (a *ReconciliationApi) SetAnchorHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationAnchorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	ok, err := a.service.SetAnchor(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// OpeningPreviewHandler previews a derived opening baseline.
func (a *ReconciliationApi) OpeningPreviewHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationOpeningPreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	result, err := a.service.PreviewOpening(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return result, nil
}

// OpeningConfirmHandler confirms an opening baseline.
func (a *ReconciliationApi) OpeningConfirmHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationOpeningConfirmRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	ok, err := a.service.ConfirmOpening(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// UndoPreviewHandler previews undo impact of a batch.
func (a *ReconciliationApi) UndoPreviewHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationUndoPreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	result, err := a.service.PreviewUndo(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return result, nil
}

// UndoHandler executes batch undo (currently disabled).
func (a *ReconciliationApi) UndoHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationUndoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	ok, err := a.service.UndoBatch(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// ReopenHandler reopens undone events (currently disabled).
func (a *ReconciliationApi) ReopenHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationReopenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	ok, err := a.service.ReopenBatch(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// SaveValuationsHandler stores an investment valuation snapshot.
func (a *ReconciliationApi) SaveValuationsHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationInvestValuationsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	ok, err := a.service.SaveValuations(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// SavePlanHandler changes or adds an investment plan.
func (a *ReconciliationApi) SavePlanHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationInvestPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	ok, err := a.service.SavePlan(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// SavePlanNoteHandler stores the investment plan note.
func (a *ReconciliationApi) SavePlanNoteHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationInvestPlanNoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	ok, err := a.service.SetPlanNote(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// SetAllocationsHandler stores investment extra allocations.
func (a *ReconciliationApi) SetAllocationsHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationInvestAllocationsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	ok, err := a.service.SetAllocations(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// BindBrokerHandler confirms third-party custody binding.
func (a *ReconciliationApi) BindBrokerHandler(c *core.WebContext) (any, *errs.Error) {
	ok, err := a.service.BindBroker(c, c.GetCurrentUid())
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// RemoveRuleHandler disables a merchant rule.
func (a *ReconciliationApi) RemoveRuleHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationSettingsRuleRemoveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	ok, err := a.service.RemoveRule(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}

// SetSuggestionHandler toggles model suggestions.
func (a *ReconciliationApi) SetSuggestionHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ReconciliationSettingsSuggestionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errs.NewIncompleteOrIncorrectSubmissionError(err)
	}
	ok, err := a.service.SetSuggestion(c, c.GetCurrentUid(), &req)
	if err != nil {
		return nil, reconciliationError(err)
	}
	return ok, nil
}
