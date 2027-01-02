package models

// 多源对账（multi-source reconciliation）数据库模型与接口 DTO。
// 金额单位均为分。批次、文件、事件、命令对外 ID 均为不透明字符串。

// ReconciliationBatch represents a reconciliation import batch.
type ReconciliationBatch struct {
	BatchId                    string `xorm:"PK VARCHAR(64)"`
	Uid                        int64  `xorm:"INDEX(IDX_rc_batch_uid) NOT NULL"`
	Seq                        int32  `xorm:"NOT NULL"`
	Period                     string `xorm:"VARCHAR(7) NOT NULL"`
	Status                     string `xorm:"VARCHAR(32) NOT NULL"`
	AccountIds                 string `xorm:"TEXT"`
	Rev                        int32  `xorm:"NOT NULL"`
	LedgerEpoch                string `xorm:"VARCHAR(64)"`
	RequireAccountConfirmation bool   `xorm:"NOT NULL DEFAULT 0"`
	CreatedUnixTime            int64
	UpdatedUnixTime            int64
}

// ReconciliationFile represents an uploaded file delivery in a batch.
type ReconciliationFile struct {
	FileRowId          string `xorm:"PK VARCHAR(64)"`
	Uid                int64  `xorm:"UNIQUE(UQE_rc_file_uid_batch_file) INDEX(IDX_rc_file_uid_sha) NOT NULL"`
	BatchId            string `xorm:"UNIQUE(UQE_rc_file_uid_batch_file) VARCHAR(64) NOT NULL"`
	ClientFileId       string `xorm:"UNIQUE(UQE_rc_file_uid_batch_file) VARCHAR(128) NOT NULL"`
	Name               string `xorm:"VARCHAR(255) NOT NULL"`
	Kind               string `xorm:"VARCHAR(32) NOT NULL"`
	AccountId          int64  `xorm:"NOT NULL"`
	AccountConfirmed   bool   `xorm:"NOT NULL DEFAULT 0"`
	Committed          bool   `xorm:"NOT NULL"`
	Size               int64  `xorm:"NOT NULL"`
	Sha256             string `xorm:"VARCHAR(64) NOT NULL"`
	StoragePath        string `xorm:"VARCHAR(512) NOT NULL"`
	Status             string `xorm:"VARCHAR(16) NOT NULL"`
	Error              string `xorm:"VARCHAR(512)"`
	Duplicate          bool   `xorm:"NOT NULL"`
	Note               string `xorm:"VARCHAR(512)"`
	RangeStart         string `xorm:"VARCHAR(10)"`
	RangeEnd           string `xorm:"VARCHAR(10)"`
	DeclaredRangeStart string `xorm:"VARCHAR(10)"`
	DeclaredRangeEnd   string `xorm:"VARCHAR(10)"`
	Template           string `xorm:"VARCHAR(128)"`
	Pages              int32  `xorm:"NOT NULL"`
	RowCount           int32  `xorm:"NOT NULL"`
	Total              string `xorm:"VARCHAR(64)"`
	CreatedUnixTime    int64
	UpdatedUnixTime    int64
}

// ReconciliationPreview stores the immutable per-revision summary metadata of a batch.
// The normalized event rows themselves live in ReconciliationEvent.
type ReconciliationPreview struct {
	PreviewRowId    string `xorm:"PK VARCHAR(64)"`
	Uid             int64  `xorm:"UNIQUE(UQE_rc_preview_uid_batch_rev) NOT NULL"`
	BatchId         string `xorm:"UNIQUE(UQE_rc_preview_uid_batch_rev) VARCHAR(64) NOT NULL"`
	Rev             int32  `xorm:"UNIQUE(UQE_rc_preview_uid_batch_rev) NOT NULL"`
	Data            string `xorm:"TEXT NOT NULL"`
	CreatedUnixTime int64
}

// ReconciliationEvent stores one normalized parsed event in the single unified event
// table shared by every source kind and account. Preview reading and committing both
// load rows from this table.
type ReconciliationEvent struct {
	EventId               string `xorm:"PK VARCHAR(64)" json:"eventId"`
	Uid                   int64  `xorm:"INDEX(IDX_rc_event_uid_batch_rev) NOT NULL" json:"uid"`
	BatchId               string `xorm:"INDEX(IDX_rc_event_uid_batch_rev) VARCHAR(64) NOT NULL" json:"batchId"`
	Rev                   int32  `xorm:"INDEX(IDX_rc_event_uid_batch_rev) NOT NULL" json:"rev"`
	EventIndex            int    `xorm:"INDEX(IDX_rc_event_uid_batch_rev) NOT NULL" json:"index"`
	Group                 string `xorm:"VARCHAR(16) NOT NULL" json:"group"`
	Time                  int64  `xorm:"NOT NULL" json:"time"`
	SourceKind            string `xorm:"VARCHAR(32) NOT NULL" json:"sourceKind"`
	TransactionType       string `xorm:"VARCHAR(128)" json:"transactionType,omitempty"`
	Currency              string `xorm:"VARCHAR(8)" json:"currency,omitempty"`
	Status                string `xorm:"VARCHAR(64)" json:"status,omitempty"`
	Name                  string `xorm:"VARCHAR(255) NOT NULL" json:"name"`
	Description           string `xorm:"VARCHAR(512)" json:"description"`
	Amount                int64  `xorm:"NOT NULL" json:"amount"`
	AccountId             int64  `xorm:"NOT NULL" json:"accountId"`
	CategoryId            int64  `xorm:"NOT NULL" json:"categoryId"`
	Confidence            int    `xorm:"NOT NULL" json:"confidence"`
	Reason                string `xorm:"VARCHAR(512)" json:"reason,omitempty"`
	Category              string `xorm:"VARCHAR(128)" json:"category,omitempty"`
	Selectable            bool   `xorm:"NOT NULL" json:"selectable"`
	EditableCategory      bool   `xorm:"NOT NULL" json:"editableCategory"`
	NewRowCount           int    `xorm:"NOT NULL" json:"newRowCount"`
	Components            string `xorm:"TEXT" json:"components"`
	DependsOn             string `xorm:"VARCHAR(128)" json:"dependsOn,omitempty"`
	DependencyReady       bool   `xorm:"NOT NULL" json:"dependencyReady"`
	Note                  string `xorm:"VARCHAR(512)" json:"note,omitempty"`
	SourceKey             string `xorm:"VARCHAR(128)" json:"sourceKey,omitempty"`
	IsRefund              bool   `xorm:"NOT NULL" json:"isRefund"`
	ExternalId            string `xorm:"VARCHAR(128)" json:"externalId,omitempty"`
	RelatedExternalId     string `xorm:"VARCHAR(128)" json:"relatedExternalId,omitempty"`
	MatchedTransactionIds string `xorm:"TEXT" json:"matchedTransactionIds"`
	TransferAccountId     string `xorm:"VARCHAR(128)" json:"transferAccountId,omitempty"`
	TransferDirection     string `xorm:"VARCHAR(8)" json:"transferDirection,omitempty"`
	ClaimEvidence         string `xorm:"TEXT" json:"claimEvidence"`
	CreatedUnixTime       int64
	UpdatedUnixTime       int64
}

// ReconciliationCommandRecord represents an idempotent commit command stored in database.
type ReconciliationCommandRecord struct {
	CommandId       string `xorm:"PK VARCHAR(64)"`
	Uid             int64  `xorm:"UNIQUE(UQE_rc_command_uid_request) NOT NULL"`
	RequestId       string `xorm:"UNIQUE(UQE_rc_command_uid_request) VARCHAR(128) NOT NULL"`
	BatchId         string `xorm:"VARCHAR(64) NOT NULL"`
	PayloadHash     string `xorm:"VARCHAR(64) NOT NULL"`
	State           string `xorm:"VARCHAR(32) NOT NULL"`
	Counts          string `xorm:"TEXT NOT NULL"`
	Items           string `xorm:"TEXT NOT NULL"`
	CreatedUnixTime int64
	UpdatedUnixTime int64
}

// ReconciliationPostedEvent represents a committed reconciliation event and its native transactions.
type ReconciliationPostedEvent struct {
	PostedId          string `xorm:"PK VARCHAR(64)"`
	Uid               int64  `xorm:"UNIQUE(UQE_rc_posted_uid_event) UNIQUE(UQE_rc_posted_uid_source) NOT NULL"`
	EventId           string `xorm:"UNIQUE(UQE_rc_posted_uid_event) VARCHAR(128) NOT NULL"`
	SourceKey         string `xorm:"UNIQUE(UQE_rc_posted_uid_source) VARCHAR(128) NOT NULL"`
	BatchId           string `xorm:"VARCHAR(64) NOT NULL"`
	Group             string `xorm:"VARCHAR(16) NOT NULL"`
	SourceKind        string `xorm:"VARCHAR(32) NOT NULL"`
	ExternalId        string `xorm:"VARCHAR(128)"`
	RelatedExternalId string `xorm:"VARCHAR(128)"`
	RefundOfEventId   string `xorm:"VARCHAR(128)"`
	Name              string `xorm:"VARCHAR(255) NOT NULL"`
	Description       string `xorm:"VARCHAR(512)"`
	Amount            int64  `xorm:"NOT NULL"`
	AccountId         int64  `xorm:"NOT NULL"`
	CategoryId        int64  `xorm:"NOT NULL"`
	TransactionTime   int64  `xorm:"NOT NULL"`
	TransactionIds    string `xorm:"TEXT NOT NULL"`
	Status            string `xorm:"VARCHAR(16)"`
	EventData         string `xorm:"TEXT"`
	UndoneUnixTime    int64
	CreatedUnixTime   int64
	UpdatedUnixTime   int64
}

// ReconciliationAnchor represents a closing balance voucher of an account/period.
type ReconciliationAnchor struct {
	AnchorId        string `xorm:"PK VARCHAR(64)"`
	Uid             int64  `xorm:"UNIQUE(UQE_rc_anchor_uid_account_period) NOT NULL"`
	AccountId       int64  `xorm:"UNIQUE(UQE_rc_anchor_uid_account_period) NOT NULL"`
	Period          string `xorm:"UNIQUE(UQE_rc_anchor_uid_account_period) VARCHAR(7) NOT NULL"`
	Amount          int64  `xorm:"NOT NULL"`
	CreatedUnixTime int64
	UpdatedUnixTime int64
}

// ReconciliationBaseline represents a confirmed opening baseline of an account.
type ReconciliationBaseline struct {
	BaselineId      string `xorm:"PK VARCHAR(64)"`
	Uid             int64  `xorm:"UNIQUE(UQE_rc_baseline_uid_account_period) NOT NULL"`
	AccountId       int64  `xorm:"UNIQUE(UQE_rc_baseline_uid_account_period) NOT NULL"`
	Period          string `xorm:"UNIQUE(UQE_rc_baseline_uid_account_period) VARCHAR(7) NOT NULL"`
	Amount          int64  `xorm:"NOT NULL"`
	Reason          string `xorm:"VARCHAR(512)"`
	CreatedUnixTime int64
	UpdatedUnixTime int64
}

// ReconciliationBaselineHistory keeps one immutable record of every confirmed
// opening correction so re-confirming the same period does not erase history.
type ReconciliationBaselineHistory struct {
	HistoryId       string `xorm:"PK VARCHAR(64)"`
	Uid             int64  `xorm:"INDEX(IDX_rc_baseline_history_uid_account) NOT NULL"`
	AccountId       int64  `xorm:"INDEX(IDX_rc_baseline_history_uid_account) NOT NULL"`
	Period          string `xorm:"VARCHAR(7) NOT NULL"`
	Amount          int64  `xorm:"NOT NULL"`
	PreviousAmount  int64  `xorm:"NOT NULL"`
	AnchorAmount    int64  `xorm:"NOT NULL"`
	HasAnchor       bool   `xorm:"NOT NULL"`
	Reason          string `xorm:"VARCHAR(512)"`
	CreatedUnixTime int64
}

// ReconciliationComponentClaim records a persisted one-to-one evidence link
// between a platform funding component and a bank/card statement row, or the
// reverse direction. It prevents one component from silently suppressing rows
// in multiple batches or multiple platform orders from reusing one bank posting.
type ReconciliationComponentClaim struct {
	ClaimId           string `xorm:"PK VARCHAR(64)"`
	Uid               int64  `xorm:"UNIQUE(UQE_rc_claim_uid_key) NOT NULL"`
	ClaimKey          string `xorm:"UNIQUE(UQE_rc_claim_uid_key) VARCHAR(128) NOT NULL"`
	ClaimKind         string `xorm:"VARCHAR(16) NOT NULL"`
	ClaimEventId      string `xorm:"VARCHAR(128) NOT NULL"`
	EvidenceEventId   string `xorm:"VARCHAR(128)"`
	EvidenceSourceKey string `xorm:"VARCHAR(128)"`
	AccountId         int64  `xorm:"NOT NULL"`
	Amount            int64  `xorm:"NOT NULL"`
	BookDay           string `xorm:"VARCHAR(10) NOT NULL"`
	EvidenceBatchId   string `xorm:"VARCHAR(64)"`
	CreatedUnixTime   int64
	UpdatedUnixTime   int64
}

// ReconciliationSetting represents a small key/value setting of the reconciliation workspace.
type ReconciliationSetting struct {
	SettingRowId    string `xorm:"PK VARCHAR(64)"`
	Uid             int64  `xorm:"UNIQUE(UQE_rc_setting_uid_key) NOT NULL"`
	SettingKey      string `xorm:"UNIQUE(UQE_rc_setting_uid_key) VARCHAR(128) NOT NULL"`
	SettingValue    string `xorm:"TEXT"`
	CreatedUnixTime int64
	UpdatedUnixTime int64
}

// ReconciliationReviewItem represents a pending question/conflict event requiring a decision.
type ReconciliationReviewItem struct {
	ItemRowId       string `xorm:"PK VARCHAR(64)"`
	Uid             int64  `xorm:"UNIQUE(UQE_rc_review_uid_event) NOT NULL"`
	EventId         string `xorm:"UNIQUE(UQE_rc_review_uid_event) VARCHAR(128) NOT NULL"`
	BatchId         string `xorm:"VARCHAR(64) NOT NULL"`
	Rev             int32  `xorm:"NOT NULL"`
	EventIndex      int    `xorm:"NOT NULL"`
	Kind            string `xorm:"VARCHAR(16) NOT NULL"`
	Name            string `xorm:"VARCHAR(255) NOT NULL"`
	Description     string `xorm:"VARCHAR(512)"`
	Reason          string `xorm:"VARCHAR(512)"`
	SourceKind      string `xorm:"VARCHAR(32) NOT NULL"`
	AccountId       int64  `xorm:"NOT NULL"`
	Amount          int64  `xorm:"NOT NULL"`
	BookDay         string `xorm:"VARCHAR(10) NOT NULL"`
	HandAmount      int64  `xorm:"NOT NULL"`
	BillAmount      int64  `xorm:"NOT NULL"`
	Diff            int64  `xorm:"NOT NULL"`
	TransactionId   int64  `xorm:"NOT NULL"`
	Pending         bool   `xorm:"NOT NULL"`
	Held            bool   `xorm:"NOT NULL DEFAULT 0"`
	Decision        string `xorm:"VARCHAR(16)"`
	CreatedUnixTime int64
	UpdatedUnixTime int64
}

// ReconciliationRule represents a user merchant classification rule.
type ReconciliationRule struct {
	RuleRowId       string `xorm:"PK VARCHAR(64)"`
	Uid             int64  `xorm:"UNIQUE(UQE_rc_rule_uid_merchant) NOT NULL"`
	Merchant        string `xorm:"UNIQUE(UQE_rc_rule_uid_merchant) VARCHAR(255) NOT NULL"`
	Category        string `xorm:"VARCHAR(128) NOT NULL"`
	Enabled         bool   `xorm:"NOT NULL"`
	CreatedUnixTime int64
	UpdatedUnixTime int64
}

// ---------- Requests ----------

// ReconciliationUploadResult is returned after uploading a file.
type ReconciliationUploadResult struct {
	BatchId string `json:"batchId"`
	FileId  string `json:"fileId"`
}

// ReconciliationBatchCreateResult is returned after creating a batch.
type ReconciliationBatchCreateResult struct {
	BatchId string `json:"batchId"`
}

// ReconciliationAnalyzeRequest represents analyze request parameters.
type ReconciliationAnalyzeRequest struct {
	BatchId                    string   `json:"batchId" binding:"required"`
	FileIds                    []string `json:"fileIds"`
	AccountIds                 []string `json:"accountIds"`
	RequireAccountConfirmation bool     `json:"requireAccountConfirmation"`
}

// ReconciliationAnalyzeResult is returned after analyzing files.
type ReconciliationAnalyzeResult struct {
	BatchId  string `json:"batchId"`
	JobId    string `json:"jobId"`
	BatchRev int32  `json:"batchRev"`
}

// ReconciliationConfirmAccountFile represents one parsed file's confirmed
// source account and optional overridden flow range.
type ReconciliationConfirmAccountFile struct {
	FileId    string `json:"fileId" binding:"required"`
	AccountId string `json:"accountId" binding:"required"`
	Start     string `json:"start"`
	End       string `json:"end"`
}

// ReconciliationConfirmAccountsRequest confirms source accounts for all parsed
// files before an entry preview can be committed.
type ReconciliationConfirmAccountsRequest struct {
	BatchId    string                              `json:"batchId" binding:"required"`
	PreviewRev int32                               `json:"previewRev" binding:"required"`
	Files      []*ReconciliationConfirmAccountFile `json:"files" binding:"required"`
}

// ReconciliationProgressRequest represents progress query parameters.
type ReconciliationProgressRequest struct {
	RequestId string `form:"requestId"`
	CommandId string `form:"commandId"`
}

// ReconciliationWorkspacePeriodQuery represents the optional period used by the
// period-scoped workspace read endpoints (meta/overview/rows/coverage/review/
// accounts/statements). An empty period falls back to the server's current month.
type ReconciliationWorkspacePeriodQuery struct {
	Period string `form:"period"`
}

// ReconciliationStatsQuery represents the statistics query. Either `period`
// (a single month) or `start_period` with `end_period` (an inclusive month range)
// may be supplied.
type ReconciliationStatsQuery struct {
	Period      string `form:"period"`
	StartPeriod string `form:"start_period"`
	EndPeriod   string `form:"end_period"`
}

// ReconciliationFileRange represents an operator-confirmed flow range of a file.
type ReconciliationFileRange struct {
	FileId string `json:"fileId"`
	Start  string `json:"start"`
	End    string `json:"end"`
}

// ReconciliationCommitRequest represents commit request parameters.
type ReconciliationCommitRequest struct {
	RequestId  string                     `json:"requestId" binding:"required"`
	BatchId    string                     `json:"batchId" binding:"required"`
	PreviewRev int32                      `json:"previewRev" binding:"required"`
	EventIds   []string                   `json:"eventIds" binding:"required"`
	FileRanges []*ReconciliationFileRange `json:"fileRanges"`
	// Operation and RetryOfCommandId are internal idempotency dimensions set by
	// RetryBatch; they are never accepted from clients.
	Operation        string `json:"-"`
	RetryOfCommandId string `json:"-"`
}

// ReconciliationRetryRequest represents retry request parameters.
type ReconciliationRetryRequest struct {
	RequestId string   `json:"requestId" binding:"required"`
	CommandId string   `json:"commandId" binding:"required"`
	EventIds  []string `json:"eventIds" binding:"required"`
}

// ReconciliationResolveEventRequest represents review resolution parameters.
type ReconciliationResolveEventRequest struct {
	EventId    string `json:"eventId"`
	EventIndex *int   `json:"eventIndex"`
	Action     string `json:"action" binding:"required"`
}

// ReconciliationReviewComponentRequest represents one operator-confirmed
// funding component for an unresolved event.
type ReconciliationReviewComponentRequest struct {
	AccountId    string `json:"accountId" binding:"required"`
	SourceAmount int64  `json:"sourceAmount"`
}

// ReconciliationReviewDecideRequest represents an explicit decision on a
// question event in the pending review center.
type ReconciliationReviewDecideRequest struct {
	RequestId   string                                  `json:"requestId" binding:"required"`
	EventId     string                                  `json:"eventId" binding:"required"`
	Action      string                                  `json:"action" binding:"required"`
	CandidateId string                                  `json:"candidateId"`
	AccountId   string                                  `json:"accountId"`
	Components  []*ReconciliationReviewComponentRequest `json:"components"`
}

// ReconciliationReviewDetailQuery represents the event detail query.
type ReconciliationReviewDetailQuery struct {
	EventId string `form:"eventId"`
}

// ReconciliationCategoryRequest represents category edit parameters.
type ReconciliationCategoryRequest struct {
	TransactionIds []string `json:"transactionIds" binding:"required"`
	Category       string   `json:"category" binding:"required"`
	SaveRule       bool     `json:"saveRule"`
	RuleMerchant   string   `json:"ruleMerchant"`
}

// ReconciliationAnchorRequest represents closing voucher parameters.
type ReconciliationAnchorRequest struct {
	AccountId string `json:"accountId" binding:"required"`
	Period    string `json:"period" binding:"required"`
	Amount    string `json:"amount" binding:"required"`
}

// ReconciliationOpeningPreviewRequest represents opening preview parameters.
type ReconciliationOpeningPreviewRequest struct {
	AccountId string `json:"accountId" binding:"required"`
	Period    string `json:"period" binding:"required"`
}

// ReconciliationOpeningConfirmRequest represents opening confirmation parameters.
type ReconciliationOpeningConfirmRequest struct {
	RequestId      string `json:"requestId" binding:"required"`
	AccountId      string `json:"accountId" binding:"required"`
	Period         string `json:"period" binding:"required"`
	PreviewVersion string `json:"previewVersion" binding:"required"`
	Baseline       int64  `json:"baseline"`
	Reason         string `json:"reason"`
}

// ReconciliationUndoPreviewRequest represents undo preview parameters.
type ReconciliationUndoPreviewRequest struct {
	BatchSeq int `json:"batchSeq" binding:"required"`
}

// ReconciliationUndoRequest represents undo parameters.
type ReconciliationUndoRequest struct {
	RequestId string   `json:"requestId" binding:"required"`
	BatchSeq  int      `json:"batchSeq" binding:"required"`
	EventIds  []string `json:"eventIds" binding:"required"`
}

// ReconciliationReopenRequest represents reopen parameters.
type ReconciliationReopenRequest struct {
	RequestId string `json:"requestId" binding:"required"`
	BatchSeq  int    `json:"batchSeq" binding:"required"`
}

// ReconciliationInvestValuationsRequest represents valuation snapshot parameters.
type ReconciliationInvestValuationsRequest struct {
	Values []*string `json:"values" binding:"required"`
}

// ReconciliationInvestPlanRequest represents plan change/add parameters.
type ReconciliationInvestPlanRequest struct {
	Mode      string `json:"mode" binding:"required"`
	Product   string `json:"product"`
	Amount    string `json:"amount" binding:"required"`
	Frequency string `json:"frequency" binding:"required"`
}

// ReconciliationInvestPlanNoteRequest represents plan note parameters.
type ReconciliationInvestPlanNoteRequest struct {
	Note string `json:"note"`
}

// ReconciliationInvestAllocationsRequest represents allocation parameters.
type ReconciliationInvestAllocationsRequest struct {
	Alloc  []float64 `json:"alloc"`
	Index  *int      `json:"index"`
	Target *float64  `json:"target"`
}

// ReconciliationSettingsRuleRemoveRequest represents rule removal parameters.
type ReconciliationSettingsRuleRemoveRequest struct {
	Merchant string `json:"merchant" binding:"required"`
}

// ReconciliationSettingsSuggestionRequest represents suggestion toggle parameters.
type ReconciliationSettingsSuggestionRequest struct {
	Off bool `json:"off"`
}

// ---------- Preview / Command DTOs ----------

// ReconciliationPreviewResponse is the preview payload returned to the frontend.
type ReconciliationPreviewResponse struct {
	BatchId     string                        `json:"batchId"`
	PreviewRev  int32                         `json:"previewRev"`
	SourceCount int                           `json:"sourceCount"`
	Counts      *ReconciliationPreviewCounts  `json:"counts"`
	Files       []*ReconciliationPreviewFile  `json:"files"`
	Events      []*ReconciliationPreviewEvent `json:"events"`
	Coverage    *ReconciliationCoverageMatrix `json:"coverage"`
	NextCursor  string                        `json:"nextCursor,omitempty"`
	Summary     *ReconciliationPreviewSummary `json:"summary,omitempty"`
}

// ReconciliationPreviewCounts represents mutually exclusive event group counts.
type ReconciliationPreviewCounts struct {
	Total    int `json:"total"`
	New      int `json:"new"`
	Merge    int `json:"merge"`
	Question int `json:"question"`
	Ignore   int `json:"ignore"`
}

// ReconciliationPreviewComponent represents one funding component of an event.
type ReconciliationPreviewComponent struct {
	AccountId    string `json:"accountId"`
	CategoryId   string `json:"categoryId,omitempty"`
	SourceAmount int64  `json:"sourceAmount"`
	Description  string `json:"description,omitempty"`
}

// ReconciliationPreviewEvent represents a preview event.
type ReconciliationPreviewEvent struct {
	EventId               string                            `json:"eventId"`
	Group                 string                            `json:"group"`
	Time                  int64                             `json:"time"`
	Source                string                            `json:"source"`
	TransactionType       string                            `json:"transactionType,omitempty"`
	Currency              string                            `json:"currency,omitempty"`
	Status                string                            `json:"status,omitempty"`
	Description           string                            `json:"description"`
	Amount                int64                             `json:"amount"`
	AccountId             string                            `json:"accountId"`
	CategoryId            string                            `json:"categoryId,omitempty"`
	Confidence            int                               `json:"confidence,omitempty"`
	Reason                string                            `json:"reason,omitempty"`
	Name                  string                            `json:"name,omitempty"`
	Category              string                            `json:"category,omitempty"`
	Selectable            bool                              `json:"selectable"`
	EditableCategory      bool                              `json:"editableCategory"`
	NewRowCount           int                               `json:"newRowCount,omitempty"`
	Components            []*ReconciliationPreviewComponent `json:"components,omitempty"`
	DependsOn             string                            `json:"dependsOn,omitempty"`
	DependencyReady       bool                              `json:"dependencyReady"`
	Note                  string                            `json:"note,omitempty"`
	Index                 int                               `json:"index"`
	SourceKey             string                            `json:"sourceKey,omitempty"`
	IsRefund              bool                              `json:"isRefund,omitempty"`
	ExternalId            string                            `json:"externalId,omitempty"`
	RelatedExternalId     string                            `json:"relatedExternalId,omitempty"`
	MatchedTransactionIds []string                          `json:"matchedTransactionIds,omitempty"`
	TransferAccountId     string                            `json:"transferAccountId,omitempty"`
	TransferDirection     string                            `json:"transferDirection,omitempty"`
	ClaimEvidence         []*ReconciliationClaimEvidence    `json:"claimEvidence,omitempty"`
}

// ReconciliationClaimEvidence links an evidence row to the event that owns the
// funding component. It is stored with the event so claims can be written in
// the same transaction as the posting.
type ReconciliationClaimEvidence struct {
	ClaimKind         string `json:"claimKind"`
	ClaimEventId      string `json:"claimEventId"`
	EvidenceEventId   string `json:"evidenceEventId"`
	EvidenceSourceKey string `json:"evidenceSourceKey"`
	AccountId         int64  `json:"accountId"`
	Amount            int64  `json:"amount"`
	BookDay           string `json:"bookDay"`
}

// ReconciliationAccountCandidate is one compatible native account offered for
// a parsed source file.
type ReconciliationAccountCandidate struct {
	AccountId string `json:"accountId"`
	Name      string `json:"name,omitempty"`
	Kind      string `json:"kind,omitempty"`
}

// ReconciliationPreviewFile represents a parsed file in the preview.
type ReconciliationPreviewFile struct {
	FileId            string                            `json:"fileId"`
	Name              string                            `json:"name,omitempty"`
	Kind              string                            `json:"kind"`
	DeclaredRange     string                            `json:"declaredRange,omitempty"`
	Range             string                            `json:"range,omitempty"`
	RangeStart        string                            `json:"rangeStart,omitempty"`
	RangeEnd          string                            `json:"rangeEnd,omitempty"`
	Template          string                            `json:"template,omitempty"`
	Pages             int32                             `json:"pages,omitempty"`
	Count             int32                             `json:"count,omitempty"`
	Total             string                            `json:"total,omitempty"`
	Status            string                            `json:"status"`
	Error             string                            `json:"error,omitempty"`
	Duplicate         bool                              `json:"duplicate,omitempty"`
	Note              string                            `json:"note,omitempty"`
	AccountId         string                            `json:"accountId,omitempty"`
	AccountConfirmed  bool                              `json:"accountConfirmed,omitempty"`
	AccountCandidates []*ReconciliationAccountCandidate `json:"accountCandidates,omitempty"`
}

// ReconciliationCoverageCell represents account coverage in a period.
type ReconciliationCoverageCell struct {
	AccountId   string `json:"accountId"`
	AccountName string `json:"accountName,omitempty"`
	Status      string `json:"status"`
	Note        string `json:"note,omitempty"`
}

// ReconciliationCoverageMatrix represents account x month coverage.
type ReconciliationCoverageMatrix struct {
	Period               string                        `json:"period"`
	Cells                []*ReconciliationCoverageCell `json:"cells"`
	CrossMonthCandidates []string                      `json:"crossMonthCandidates"`
}

// ReconciliationPreviewSummary represents the default selection summary.
type ReconciliationPreviewSummary struct {
	NewRows        int                                   `json:"newRows"`
	AccountImpacts []*ReconciliationPreviewAccountImpact `json:"accountImpacts"`
	Bad            bool                                  `json:"bad"`
}

// ReconciliationPreviewAccountImpact represents account net impact of the preview.
type ReconciliationPreviewAccountImpact struct {
	AccountId   string `json:"accountId"`
	AccountName string `json:"accountName"`
	Net         int64  `json:"net"`
}

// ReconciliationCommandCounts represents command item state counts.
type ReconciliationCommandCounts struct {
	Total     int `json:"total"`
	Queued    int `json:"queued"`
	Running   int `json:"running"`
	Waiting   int `json:"waiting"`
	Failed    int `json:"failed"`
	Stale     int `json:"stale"`
	Stopped   int `json:"stopped"`
	Succeeded int `json:"succeeded"`
}

// ReconciliationCommandItem represents the result of one event in a command.
type ReconciliationCommandItem struct {
	EventId        string   `json:"eventId"`
	State          string   `json:"state"`
	Reused         bool     `json:"reused"`
	TransactionIds []string `json:"transactionIds"`
	Reason         string   `json:"reason,omitempty"`
}

// ReconciliationCommand represents commit progress and results.
type ReconciliationCommand struct {
	CommandId string                       `json:"commandId"`
	RequestId string                       `json:"requestId"`
	BatchId   string                       `json:"batchId"`
	State     string                       `json:"state"`
	Counts    *ReconciliationCommandCounts `json:"counts"`
	Items     []*ReconciliationCommandItem `json:"items"`
}

// ---------- Workspace read models ----------

// ReconciliationWorkspaceMetaAccount represents an account in the workspace meta.
type ReconciliationWorkspaceMetaAccount struct {
	Index       int    `json:"index"`
	Id          string `json:"id"`
	Name        string `json:"name"`
	Short       string `json:"short"`
	Kind        string `json:"kind"`
	IsLiability bool   `json:"isLiability"`
}

// ReconciliationWorkspaceMeta represents /meta.json result.
type ReconciliationWorkspaceMeta struct {
	Month    int                                   `json:"month"`
	Year     int                                   `json:"year"`
	Period   string                                `json:"period"`
	Accounts []*ReconciliationWorkspaceMetaAccount `json:"accounts"`
	Products []string                              `json:"products"`
}

// ReconciliationWorkspaceRow represents one native transaction row in the workspace.
type ReconciliationWorkspaceRow struct {
	Id               string `json:"id"`
	Date             int    `json:"date"`
	Title            string `json:"title"`
	AccountIndex     int    `json:"accountIndex"`
	AccountName      string `json:"accountName"`
	Amount           int64  `json:"amount"`
	Category         string `json:"category"`
	Source           string `json:"source"`
	Description      string `json:"description"`
	Kind             string `json:"kind"`
	Channel          string `json:"channel"`
	Verify           string `json:"verify"`
	SourceBatch      string `json:"sourceBatch"`
	BatchSeq         *int   `json:"batchSeq"`
	CategoryEdited   bool   `json:"categoryEdited"`
	EditableCategory bool   `json:"editableCategory"`
	EventId          int64  `json:"eventId"`
	RunningBalance   *int64 `json:"runningBalance,omitempty"`
}

// ReconciliationWorkspaceAccountStatus describes account reconciliation status.
type ReconciliationWorkspaceAccountView struct {
	ReconciliationWorkspaceMetaAccount
	Net       int64  `json:"net"`
	Current   *int64 `json:"current"`
	End       *int64 `json:"end"`
	Anchor    *int64 `json:"anchor"`
	Base      *int64 `json:"base"`
	StatusKey string `json:"statusKey"`
	GapCount  int    `json:"gapCount"`
}

// ReconciliationWorkspaceCoverageView represents coverage rows of one account.
type ReconciliationWorkspaceCoverageView struct {
	AccountIndex int      `json:"accountIndex"`
	Name         string   `json:"name"`
	Gaps         [][2]int `json:"gaps"`
	FileNames    []string `json:"fileNames"`
}

// ReconciliationWorkspaceStatementView represents statement data of one account.
type ReconciliationWorkspaceStatementView struct {
	AccountIndex int                                         `json:"accountIndex"`
	Gaps         [][2]int                                    `json:"gaps"`
	Cut          int                                         `json:"cut"`
	Anchor       *int64                                      `json:"anchor"`
	Base         *int64                                      `json:"base"`
	End          *int64                                      `json:"end"`
	Current      *int64                                      `json:"current"`
	Net          int64                                       `json:"net"`
	Plus         int64                                       `json:"plus"`
	Minus        int64                                       `json:"minus"`
	Calc         *int64                                      `json:"calc"`
	Delta        *int64                                      `json:"delta"`
	Suggestion   *int64                                      `json:"suggestion"`
	ActionKey    string                                      `json:"actionKey"`
	IsLiability  bool                                        `json:"isLiability"`
	Rows         []*ReconciliationWorkspaceRow               `json:"rows"`
	AfterRows    []*ReconciliationWorkspaceStatementAfterRow `json:"afterRows"`
	History      []*ReconciliationWorkspaceOpeningHistory    `json:"history"`
}

// ReconciliationWorkspaceStatementAfterRow represents a known later transaction.
type ReconciliationWorkspaceStatementAfterRow struct {
	Date   int    `json:"date"`
	Title  string `json:"title"`
	Amount int64  `json:"amount"`
}

// ReconciliationWorkspaceOpeningHistory represents an opening baseline history item.
type ReconciliationWorkspaceOpeningHistory struct {
	AccountIndex int    `json:"accountIndex"`
	Value        int64  `json:"value"`
	Old          *int64 `json:"old"`
	Reason       string `json:"reason"`
	Anchor       *int64 `json:"anchor"`
}

// ReconciliationWorkspaceReviewConflict represents an amount conflict waiting for decision.
type ReconciliationWorkspaceReviewConflict struct {
	Pending    bool   `json:"pending"`
	Decision   string `json:"decision"`
	EventId    string `json:"eventId"`
	HandAmount int64  `json:"handAmount"`
	BillAmount int64  `json:"billAmount"`
	Diff       int64  `json:"diff"`
}

// ReconciliationWorkspaceReviewTodo represents a pending event.
type ReconciliationWorkspaceReviewTodo struct {
	Index           int    `json:"index"`
	EventId         string `json:"eventId"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	Reason          string `json:"reason"`
	ReasonKey       string `json:"reasonKey"`
	Kind            string `json:"kind"`
	Source          string `json:"source"`
	SourceLabel     string `json:"sourceLabel"`
	AccountId       string `json:"accountId"`
	AccountName     string `json:"accountName"`
	Amount          int64  `json:"amount"`
	BookDay         string `json:"bookDay"`
	BatchId         string `json:"batchId"`
	BatchSeq        int    `json:"batchSeq"`
	PreviewRev      int32  `json:"previewRev"`
	EventIndex      int    `json:"eventIndex"`
	IsRefund        bool   `json:"isRefund"`
	Held            bool   `json:"held"`
	DependsOn       int    `json:"dependsOn"`
	WaitingOriginal bool   `json:"waitingOriginal"`
	Failed          bool   `json:"failed"`
	CanResume       bool   `json:"canResume"`
}

// ReconciliationWorkspaceReviewCandidate represents one original event/order
// that can be selected to resolve a pending question.
type ReconciliationWorkspaceReviewCandidate struct {
	Id              string   `json:"id"`
	EventId         string   `json:"eventId"`
	TransactionId   string   `json:"transactionId,omitempty"`
	Kind            string   `json:"kind"`
	Name            string   `json:"name"`
	Description     string   `json:"description,omitempty"`
	BookDay         string   `json:"bookDay"`
	Amount          int64    `json:"amount"`
	ComponentAmount int64    `json:"componentAmount,omitempty"`
	Source          string   `json:"source"`
	SourceLabel     string   `json:"sourceLabel"`
	AccountId       string   `json:"accountId"`
	AccountName     string   `json:"accountName"`
	Posted          bool     `json:"posted"`
	Status          string   `json:"status,omitempty"`
	MatchTags       []string `json:"matchTags,omitempty"`
}

// ReconciliationWorkspaceReviewAccountOption represents an account choice
// offered in the review detail panel.
type ReconciliationWorkspaceReviewAccountOption struct {
	AccountId string `json:"accountId"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Suggested bool   `json:"suggested"`
}

// ReconciliationWorkspaceReviewDetail represents the pending review detail payload.
type ReconciliationWorkspaceReviewDetail struct {
	Event           *ReconciliationWorkspaceReviewTodo            `json:"event"`
	ResolutionKind  string                                        `json:"resolutionKind"`
	Actions         []string                                      `json:"actions"`
	BatchSeq        int                                           `json:"batchSeq"`
	PreviewRev      int32                                         `json:"previewRev"`
	FileNames       []string                                      `json:"fileNames"`
	TransactionType string                                        `json:"transactionType,omitempty"`
	ExternalId      string                                        `json:"externalId,omitempty"`
	Currency        string                                        `json:"currency,omitempty"`
	Status          string                                        `json:"status,omitempty"`
	Category        string                                        `json:"category,omitempty"`
	Candidates      []*ReconciliationWorkspaceReviewCandidate     `json:"candidates"`
	AccountOptions  []*ReconciliationWorkspaceReviewAccountOption `json:"accountOptions"`
	Components      []*ReconciliationPreviewComponent             `json:"components"`
}

// ReconciliationWorkspaceReviewUncategorized represents a transaction without category.
type ReconciliationWorkspaceReviewUncategorized struct {
	Id          string `json:"id"`
	Date        int    `json:"date"`
	DateText    string `json:"dateText"`
	Title       string `json:"title"`
	AccountName string `json:"accountName"`
	Amount      int64  `json:"amount"`
	Category    string `json:"category"`
	Source      string `json:"source"`
}

// ReconciliationWorkspaceTransactionEvidence represents one multi-source
// evidence record linked to a native transaction.
type ReconciliationWorkspaceTransactionEvidence struct {
	TransactionId         string   `json:"transactionId"`
	EventId               string   `json:"eventId"`
	Group                 string   `json:"group"`
	SourceKind            string   `json:"sourceKind"`
	Channel               string   `json:"channel"`
	Verify                string   `json:"verify"`
	AccountId             string   `json:"accountId"`
	AccountName           string   `json:"accountName"`
	BatchId               string   `json:"batchId"`
	BatchSeq              int32    `json:"batchSeq"`
	FileNames             []string `json:"fileNames"`
	ExternalId            string   `json:"externalId"`
	RelatedExternalId     string   `json:"relatedExternalId"`
	Name                  string   `json:"name"`
	Amount                int64    `json:"amount"`
	RelatedTransactionIds []string `json:"relatedTransactionIds"`
}

// ReconciliationWorkspaceTransactionEvidenceResult represents
// /transactions/evidence.json result.
type ReconciliationWorkspaceTransactionEvidenceResult struct {
	Evidence []*ReconciliationWorkspaceTransactionEvidence `json:"evidence"`
}

// ReconciliationTransactionEvidenceQuery represents the transaction evidence query.
type ReconciliationTransactionEvidenceQuery struct {
	TransactionId string `form:"transaction_id" binding:"required"`
}

// ReconciliationWorkspaceReviewView represents /review.json result.
type ReconciliationWorkspaceReviewView struct {
	Conflict      *ReconciliationWorkspaceReviewConflict        `json:"conflict"`
	Todo          []*ReconciliationWorkspaceReviewTodo          `json:"todo"`
	Uncategorized []*ReconciliationWorkspaceReviewUncategorized `json:"uncategorized"`
}

// ReconciliationWorkspaceBatchEvent represents an event in a batch view.
type ReconciliationWorkspaceBatchEvent struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	Protect string `json:"protect,omitempty"`
}

// ReconciliationWorkspaceBatchCounts represents batch event counts.
type ReconciliationWorkspaceBatchCounts struct {
	Done    int `json:"done"`
	Fail    int `json:"fail"`
	Wait    int `json:"wait"`
	Removed int `json:"removed"`
}

// ReconciliationWorkspaceBatchView represents a batch history row.
type ReconciliationWorkspaceBatchView struct {
	Seq           int                                  `json:"seq"`
	Ids           []int                                `json:"ids"`
	FileNames     []string                             `json:"fileNames"`
	NewRows       int                                  `json:"newRows"`
	MergeCount    int                                  `json:"mergeCount"`
	Counts        *ReconciliationWorkspaceBatchCounts  `json:"counts"`
	DoneEvents    []*ReconciliationWorkspaceBatchEvent `json:"doneEvents"`
	FailEvents    []*ReconciliationWorkspaceBatchEvent `json:"failEvents"`
	WaitEvents    []*ReconciliationWorkspaceBatchEvent `json:"waitEvents"`
	RemovedEvents []*ReconciliationWorkspaceBatchEvent `json:"removedEvents"`
}

// ReconciliationWorkspaceAssetsView represents asset summary.
type ReconciliationWorkspaceAssetsView struct {
	CashAccounts []int  `json:"cashAccounts"`
	CashTotal    int64  `json:"cashTotal"`
	Debt         *int64 `json:"debt"`
	Investment   *int64 `json:"investment"`
	Net          *int64 `json:"net"`
	Complete     bool   `json:"complete"`
}

// ReconciliationWorkspaceInvestExecution represents investment execution.
type ReconciliationWorkspaceInvestExecution struct {
	Actual          int64     `json:"actual"`
	Assigned0       int64     `json:"assigned0"`
	Paid            int64     `json:"paid"`
	Failure1        int64     `json:"failure1"`
	Failure2        int64     `json:"failure2"`
	DoneCount       int       `json:"doneCount"`
	AutoSuccessRate float64   `json:"autoSuccessRate"`
	CompletionRate  float64   `json:"completionRate"`
	Alloc           []float64 `json:"alloc"`
}

// ReconciliationWorkspacePlan represents a plan entry.
type ReconciliationWorkspacePlan struct {
	Amount        int64  `json:"amount"`
	Frequency     string `json:"frequency"`
	EffectiveDate string `json:"effectiveDate"`
}

// ReconciliationWorkspaceOtherPlan represents another plan entry.
type ReconciliationWorkspaceOtherPlan struct {
	Product   string `json:"product"`
	Frequency string `json:"frequency"`
	Amount    int64  `json:"amount"`
}

// ReconciliationWorkspaceInvestView represents /invest.json result.
type ReconciliationWorkspaceInvestView struct {
	Products      []string                                `json:"products"`
	Values        []*int64                                `json:"values"`
	Versions      [][]*int64                              `json:"versions"`
	GainAvailable bool                                    `json:"gainAvailable"`
	Gain          *int64                                  `json:"gain"`
	Plans         []*ReconciliationWorkspacePlan          `json:"plans"`
	Others        []*ReconciliationWorkspaceOtherPlan     `json:"others"`
	PlanNote      string                                  `json:"planNote"`
	Execution     *ReconciliationWorkspaceInvestExecution `json:"execution"`
}

// ReconciliationWorkspaceBinding represents a source account binding.
type ReconciliationWorkspaceBinding struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// ReconciliationWorkspaceThirdParty represents third-party custody binding.
type ReconciliationWorkspaceThirdParty struct {
	Label  string  `json:"label"`
	Bound  bool    `json:"bound"`
	Value  *string `json:"value"`
	Broker string  `json:"broker"`
}

// ReconciliationWorkspaceRule represents a merchant rule.
type ReconciliationWorkspaceRule struct {
	Merchant string `json:"merchant"`
	Category string `json:"category"`
}

// ReconciliationWorkspaceSettingsView represents /settings.json result.
type ReconciliationWorkspaceSettingsView struct {
	Bindings           []*ReconciliationWorkspaceBinding  `json:"bindings"`
	ThirdParty         *ReconciliationWorkspaceThirdParty `json:"thirdParty"`
	Rules              []*ReconciliationWorkspaceRule     `json:"rules"`
	ModelSuggestionOff bool                               `json:"modelSuggestionOff"`
}

// ReconciliationWorkspaceStatsView represents /stats.json result.
type ReconciliationWorkspaceStatsView struct {
	DailyTotal    int64                                  `json:"dailyTotal"`
	Categories    []*ReconciliationWorkspaceCategoryStat `json:"categories"`
	InvestmentNet int64                                  `json:"investmentNet"`
	Assets        *ReconciliationWorkspaceAssetsView     `json:"assets"`
}

// ReconciliationWorkspaceCategoryStat represents category spending stat.
type ReconciliationWorkspaceCategoryStat struct {
	Category string `json:"category"`
	Amount   int64  `json:"amount"`
}

// ReconciliationWorkspaceOverviewResult represents /overview.json result.
type ReconciliationWorkspaceOverviewResult struct {
	Home    *ReconciliationWorkspaceHomeView `json:"home"`
	Pending bool                             `json:"pending"`
}

// ReconciliationWorkspaceHomeView represents home summary.
type ReconciliationWorkspaceHomeView struct {
	Assets    *ReconciliationWorkspaceAssetsView `json:"assets"`
	TodoCount int                                `json:"todoCount"`
}

// ReconciliationOpeningPreview represents /statements/opening-preview.json result.
type ReconciliationOpeningPreview struct {
	AccountId      string   `json:"accountId"`
	Period         string   `json:"period"`
	PreviewVersion string   `json:"previewVersion"`
	Base           *int64   `json:"base"`
	Suggestion     int64    `json:"suggestion"`
	Calc           *int64   `json:"calc"`
	Cut            int      `json:"cut"`
	Gaps           [][2]int `json:"gaps"`
	Anchor         *int64   `json:"anchor"`
	End            *int64   `json:"end"`
	Current        *int64   `json:"current"`
	AffectedRows   int      `json:"affectedRows"`
	// NativeBaselineFingerprint binds a preview version to the native balance
	// row and account state it was derived from. It is internal and not sent.
	NativeBaselineFingerprint string `json:"-"`
}

// ReconciliationUndoPreview represents /batches/undo-preview.json result.
type ReconciliationUndoPreview struct {
	BatchSeq       int                               `json:"batchSeq"`
	Events         []*ReconciliationUndoPreviewEvent `json:"events"`
	Removable      []string                          `json:"removable"`
	ProtectedCount int                               `json:"protectedCount"`
}

// ReconciliationUndoPreviewEvent represents an undoable event.
type ReconciliationUndoPreviewEvent struct {
	Index   int    `json:"index"`
	EventId string `json:"eventId"`
	Name    string `json:"name"`
	Protect string `json:"protect,omitempty"`
}
