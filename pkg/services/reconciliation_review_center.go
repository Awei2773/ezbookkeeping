package services

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

const reviewRequestSettingPrefix = "review-request:"

var refundFallbackNames = map[string]bool{
	"微信红包退款":    true,
	"微信转账退款":    true,
	"微信支付退款":    true,
	"支付宝退款":     true,
	"招商银行储蓄卡退款": true,
	"招商银行信用卡退款": true,
	"转账退款":      true,
	"退款":        true,
}

type reviewDetailContext struct {
	accounts      []*models.Account
	accountById   map[int64]*models.Account
	batch         *models.ReconciliationBatch
	files         []*models.ReconciliationFile
	events        []*models.ReconciliationEvent
	postings      []*models.ReconciliationPostedEvent
	postedByEvent map[string]*models.ReconciliationPostedEvent
}

type reviewCandidateAccumulator struct {
	event           *models.ReconciliationEvent
	posting         *models.ReconciliationPostedEvent
	componentAmount int64
}

func reviewReasonKey(reason string) string {
	switch {
	case strings.Contains(reason, "无法确定投资账户"):
		return "investment-account"
	case strings.Contains(reason, "退款存在多个候选原交易"):
		return "refund-multiple"
	case strings.Contains(reason, "组合支付缺少出资分项金额"):
		return "component-missing"
	case strings.Contains(reason, "退款未找到原交易"):
		return "refund-missing"
	case strings.Contains(reason, "平台订单分量候选"), strings.Contains(reason, "平台出资分量"), strings.Contains(reason, "出资分量"):
		return "component-multiple"
	default:
		return "other"
	}
}

func reviewSourceLabel(kind string) string {
	_, label := postingSourceLabels(&models.ReconciliationPostedEvent{SourceKind: kind})
	return label
}

func isRefundFallbackName(name string) bool {
	return refundFallbackNames[strings.TrimSpace(name)]
}

func reviewItemKind(item *models.ReconciliationReviewItem, isReopened bool) string {
	if item == nil {
		return "question"
	}
	if item.Kind == "deferred" {
		return "deferred"
	}
	if isReopened {
		return "reopened"
	}
	return "question"
}

func reviewTodoFromItem(item *models.ReconciliationReviewItem, accountName string, batchSeq int, isReopened bool) *models.ReconciliationWorkspaceReviewTodo {
	reasonKey := reviewReasonKey(item.Reason)
	kind := reviewItemKind(item, isReopened)
	return &models.ReconciliationWorkspaceReviewTodo{
		Index:           item.EventIndex,
		EventId:         item.EventId,
		Name:            item.Name,
		Description:     item.Description,
		Reason:          item.Reason,
		ReasonKey:       reasonKey,
		Kind:            kind,
		Source:          item.SourceKind,
		SourceLabel:     reviewSourceLabel(item.SourceKind),
		AccountId:       formatOptionalId(item.AccountId),
		AccountName:     accountName,
		Amount:          item.Amount,
		BookDay:         item.BookDay,
		BatchId:         item.BatchId,
		BatchSeq:        batchSeq,
		PreviewRev:      item.Rev,
		EventIndex:      item.EventIndex,
		IsRefund:        strings.HasPrefix(reasonKey, "refund-"),
		Held:            item.Held,
		DependsOn:       -1,
		WaitingOriginal: false,
		Failed:          false,
		CanResume:       item.Kind == "deferred" || isReopened,
	}
}

func (c *reviewDetailContext) accountName(id int64) string {
	if c == nil {
		return ""
	}
	if account, exists := c.accountById[id]; exists && account != nil {
		return account.Name
	}
	return ""
}

func (s *ReconciliationService) loadReviewDetailContext(c core.Context, uid int64, batchId string, rev int32) (*reviewDetailContext, error) {
	accounts, err := s.getAllAccounts(c, uid)
	if err != nil {
		return nil, err
	}
	batch, err := s.getBatch(c, uid, batchId)
	if err != nil {
		return nil, err
	}
	files, err := s.getFilesByBatch(c, uid, batchId)
	if err != nil {
		return nil, err
	}
	db := s.UserDataDB(uid)
	events := make([]*models.ReconciliationEvent, 0)
	if err = db.NewSession(c).Where("uid=? AND batch_id=? AND rev=?", uid, batchId, rev).OrderBy("event_index asc, event_id asc").Find(&events); err != nil {
		return nil, err
	}
	postings := make([]*models.ReconciliationPostedEvent, 0)
	if err = db.NewSession(c).Where("uid=?", uid).OrderBy("created_unix_time asc").Find(&postings); err != nil {
		return nil, err
	}
	ctx := &reviewDetailContext{
		accounts:      accounts,
		accountById:   make(map[int64]*models.Account, len(accounts)),
		batch:         batch,
		files:         files,
		events:        events,
		postings:      postings,
		postedByEvent: make(map[string]*models.ReconciliationPostedEvent),
	}
	for _, account := range accounts {
		if account != nil {
			ctx.accountById[account.AccountId] = account
		}
	}
	for _, posting := range postings {
		if posting != nil && isActivePosting(posting) {
			ctx.postedByEvent[posting.EventId] = posting
		}
	}
	return ctx, nil
}

func reviewEventRecord(ctx *reviewDetailContext, eventId string) *models.ReconciliationEvent {
	if ctx == nil {
		return nil
	}
	for _, record := range ctx.events {
		if record != nil && record.EventId == eventId {
			return record
		}
	}
	return nil
}

func reviewFileNames(files []*models.ReconciliationFile, source string) []string {
	result := make([]string, 0)
	for _, file := range files {
		if file == nil || strings.TrimSpace(file.Name) == "" {
			continue
		}
		if source == "" || file.Kind == source {
			result = append(result, file.Name)
		}
	}
	if len(result) == 0 {
		for _, file := range files {
			if file != nil && strings.TrimSpace(file.Name) != "" {
				result = append(result, file.Name)
			}
		}
	}
	return result
}

func reviewParsedRow(event *models.ReconciliationPreviewEvent) *rc.ParsedRow {
	if event == nil {
		return nil
	}
	return &rc.ParsedRow{
		Source:      event.Source,
		ExternalId:  event.ExternalId,
		Type:        event.TransactionType,
		AmountMinor: event.Amount,
		Currency:    event.Currency,
		BookDay:     timeToCSTDate(event.Time),
		TimeUnix:    event.Time,
		Name:        event.Name,
		Description: event.Description,
		Status:      event.Status,
		IsRefund:    event.IsRefund,
	}
}

func reviewResolutionKind(event *models.ReconciliationPreviewEvent, reason string) string {
	if event == nil {
		return "generic"
	}
	if event.IsRefund {
		return "refund"
	}
	if direction := investmentTransferDirection(reviewParsedRow(event)); direction == "in" || direction == "out" {
		return "investment"
	}
	if event.Source == rc.SourceKindWechat || event.Source == rc.SourceKindAlipay {
		if strings.Contains(reason, "出资") || strings.Contains(reason, "组合支付") || strings.Contains(reason, "支付方式") {
			return "component"
		}
	}
	if event.Source == rc.SourceKindSavings || event.Source == rc.SourceKindCard {
		if strings.Contains(reason, "平台订单分量") || strings.Contains(reason, "平台出资分量") || strings.Contains(reason, "银行流水") {
			return "platformEvidence"
		}
	}
	return "generic"
}

func reviewCandidateFromRecord(record *models.ReconciliationEvent, posted bool, transactionId string, ctx *reviewDetailContext) *models.ReconciliationWorkspaceReviewCandidate {
	if record == nil {
		return nil
	}
	return &models.ReconciliationWorkspaceReviewCandidate{
		Id:            record.EventId,
		EventId:       record.EventId,
		TransactionId: transactionId,
		Name:          record.Name,
		Description:   record.Description,
		BookDay:       timeToCSTDate(record.Time),
		Amount:        record.Amount,
		Source:        record.SourceKind,
		SourceLabel:   reviewSourceLabel(record.SourceKind),
		AccountId:     formatOptionalId(record.AccountId),
		AccountName:   ctx.accountName(record.AccountId),
		Posted:        posted,
		Status:        record.Status,
	}
}

func reviewCandidateFromPosting(posting *models.ReconciliationPostedEvent, ctx *reviewDetailContext) *models.ReconciliationWorkspaceReviewCandidate {
	if posting == nil {
		return nil
	}
	transactionIds := parseTransactionIds(posting.TransactionIds)
	transactionId := ""
	if len(transactionIds) > 0 {
		transactionId = formatOptionalId(transactionIds[0])
	}
	return &models.ReconciliationWorkspaceReviewCandidate{
		Id:            posting.EventId,
		EventId:       posting.EventId,
		TransactionId: transactionId,
		Name:          posting.Name,
		Description:   posting.Description,
		BookDay:       timeToCSTDate(posting.TransactionTime),
		Amount:        posting.Amount,
		Source:        posting.SourceKind,
		SourceLabel:   reviewSourceLabel(posting.SourceKind),
		AccountId:     formatOptionalId(posting.AccountId),
		AccountName:   ctx.accountName(posting.AccountId),
		Posted:        true,
	}
}

func reviewRefundCandidateMatches(refund *models.ReconciliationPreviewEvent, candidateSource string, candidateAmount int64, candidateTime int64, candidateName string, candidateDescription string, needsOriginalName bool) bool {
	if refund == nil || candidateAmount >= 0 || candidateTime > refund.Time {
		return false
	}
	if needsOriginalName {
		return candidateSource == refund.Source &&
			strings.TrimSpace(candidateName) != "" &&
			absMinor(candidateAmount) == absMinor(refund.Amount) &&
			refund.Time-candidateTime <= 45*24*60*60
	}
	if absMinor(candidateAmount) < absMinor(refund.Amount) {
		return false
	}
	return rc.MerchantsSimilar(strings.TrimSpace(candidateName+" "+candidateDescription), eventDisplayText(refund))
}

func reviewRefundMatchTags(refund *models.ReconciliationPreviewEvent, candidate *models.ReconciliationWorkspaceReviewCandidate, needsOriginalName bool) []string {
	tags := make([]string, 0, 4)
	if candidate == nil || refund == nil {
		return tags
	}
	if absMinor(candidate.Amount) == absMinor(refund.Amount) {
		tags = append(tags, "金额相等")
	}
	if candidateAccountId := parseAccountIdNoError(candidate.AccountId); candidateAccountId > 0 {
		if eventAccountSet(refund)[candidateAccountId] {
			tags = append(tags, "同账户")
		}
	}
	if needsOriginalName {
		tags = append(tags, "同来源")
	} else {
		tags = append(tags, "同商户")
	}
	tags = append(tags, "早于退款")
	return tags
}

func (s *ReconciliationService) collectReviewRefundCandidates(refund *models.ReconciliationPreviewEvent, item *models.ReconciliationReviewItem, ctx *reviewDetailContext) ([]*models.ReconciliationWorkspaceReviewCandidate, error) {
	if refund == nil || ctx == nil {
		return []*models.ReconciliationWorkspaceReviewCandidate{}, nil
	}
	needsOriginalName := isRefundFallbackName(refund.Name)
	accumulators := make(map[string]*reviewCandidateAccumulator)
	addRecord := func(record *models.ReconciliationEvent, componentAmount int64) {
		if record == nil || record.EventId == "" {
			return
		}
		accumulator := accumulators[record.EventId]
		if accumulator == nil {
			accumulator = &reviewCandidateAccumulator{}
			accumulators[record.EventId] = accumulator
		}
		accumulator.event = record
		if componentAmount != 0 {
			accumulator.componentAmount = componentAmount
		}
		if posting, exists := ctx.postedByEvent[record.EventId]; exists {
			accumulator.posting = posting
		}
	}
	addPosting := func(posting *models.ReconciliationPostedEvent, componentAmount int64) {
		if posting == nil || posting.EventId == "" {
			return
		}
		accumulator := accumulators[posting.EventId]
		if accumulator == nil {
			accumulator = &reviewCandidateAccumulator{}
			accumulators[posting.EventId] = accumulator
		}
		accumulator.posting = posting
		if accumulator.event == nil {
			accumulator.event = reviewEventRecord(ctx, posting.EventId)
		}
		if componentAmount != 0 {
			accumulator.componentAmount = componentAmount
		}
	}
	for _, record := range ctx.events {
		if record == nil || record.EventId == refund.EventId {
			continue
		}
		if record.Amount >= 0 || !record.Selectable {
			continue
		}
		if record.Group != rc.GroupNew && record.Group != rc.GroupMerge {
			continue
		}
		if !refundSourceCompatible(refund.Source, record.SourceKind) {
			continue
		}
		if record.Time > refund.Time {
			continue
		}
		if !reviewRefundCandidateMatches(refund, record.SourceKind, record.Amount, record.Time, record.Name, record.Description, needsOriginalName) {
			continue
		}
		candidateEvent, err := previewEventFromRecord(record)
		if err != nil || !eventSharesAccount(candidateEvent, refund) {
			continue
		}
		addRecord(record, 0)
	}
	for _, posting := range ctx.postings {
		if posting == nil || !isActivePosting(posting) || posting.Amount >= 0 || posting.RefundOfEventId != "" || posting.EventId == refund.EventId {
			continue
		}
		if !refundSourceCompatible(refund.Source, posting.SourceKind) || posting.TransactionTime > refund.Time {
			continue
		}
		if !reviewRefundCandidateMatches(refund, posting.SourceKind, posting.Amount, posting.TransactionTime, posting.Name, posting.Description, needsOriginalName) {
			continue
		}
		if !eventAccountSet(refund)[posting.AccountId] {
			continue
		}
		addPosting(posting, 0)
	}
	result := make([]*models.ReconciliationWorkspaceReviewCandidate, 0, len(accumulators))
	for _, accumulator := range accumulators {
		var candidate *models.ReconciliationWorkspaceReviewCandidate
		transactionId := ""
		if accumulator.posting != nil {
			ids := parseTransactionIds(accumulator.posting.TransactionIds)
			if len(ids) > 0 {
				transactionId = formatOptionalId(ids[0])
			}
			candidate = reviewCandidateFromPosting(accumulator.posting, ctx)
		}
		if candidate == nil && accumulator.event != nil {
			candidate = reviewCandidateFromRecord(accumulator.event, false, transactionId, ctx)
		}
		if candidate == nil {
			continue
		}
		candidate.Kind = "refundOriginal"
		candidate.Posted = accumulator.posting != nil
		candidate.TransactionId = transactionId
		if accumulator.event != nil {
			candidate.Status = accumulator.event.Status
		}
		candidate.MatchTags = reviewRefundMatchTags(refund, candidate, needsOriginalName)
		result = append(result, candidate)
	}
	sort.SliceStable(result, func(i, j int) bool {
		leftDiff := absMinor(absMinor(result[i].Amount) - absMinor(refund.Amount))
		rightDiff := absMinor(absMinor(result[j].Amount) - absMinor(refund.Amount))
		if leftDiff != rightDiff {
			return leftDiff < rightDiff
		}
		if result[i].BookDay != result[j].BookDay {
			return result[i].BookDay > result[j].BookDay
		}
		return result[i].Name < result[j].Name
	})
	return result, nil
}

func (s *ReconciliationService) collectReviewPlatformCandidates(event *models.ReconciliationPreviewEvent, ctx *reviewDetailContext) ([]*models.ReconciliationWorkspaceReviewCandidate, error) {
	if event == nil || ctx == nil {
		return []*models.ReconciliationWorkspaceReviewCandidate{}, nil
	}
	targetClaims := claimsFromEvent(event)
	if len(targetClaims) == 0 {
		return []*models.ReconciliationWorkspaceReviewCandidate{}, nil
	}
	accumulators := make(map[string]*reviewCandidateAccumulator)
	addCandidate := func(record *models.ReconciliationEvent, posting *models.ReconciliationPostedEvent, componentAmount int64) {
		eventId := ""
		if record != nil {
			eventId = record.EventId
		} else if posting != nil {
			eventId = posting.EventId
		}
		if eventId == "" {
			return
		}
		accumulator := accumulators[eventId]
		if accumulator == nil {
			accumulator = &reviewCandidateAccumulator{}
			accumulators[eventId] = accumulator
		}
		if record != nil {
			accumulator.event = record
		}
		if posting != nil {
			accumulator.posting = posting
		}
		if componentAmount != 0 {
			accumulator.componentAmount = componentAmount
		}
	}
	for _, record := range ctx.events {
		if record == nil || record.EventId == event.EventId {
			continue
		}
		if record.SourceKind != rc.SourceKindWechat && record.SourceKind != rc.SourceKindAlipay {
			continue
		}
		if !record.Selectable || (record.Group != rc.GroupNew && record.Group != rc.GroupMerge) {
			continue
		}
		candidateEvent, err := previewEventFromRecord(record)
		if err != nil {
			continue
		}
		matchedAmount := int64(0)
		for _, target := range targetClaims {
			for _, claim := range claimsFromEvent(candidateEvent) {
				if claim != nil && target != nil && claim.accountId == target.accountId && claim.amount == target.amount && claim.date == target.date {
					matchedAmount = claim.amount
					break
				}
			}
			if matchedAmount != 0 {
				break
			}
		}
		if matchedAmount == 0 {
			continue
		}
		addCandidate(record, ctx.postedByEvent[record.EventId], matchedAmount)
	}
	for _, posting := range ctx.postings {
		if posting == nil || !isActivePosting(posting) || posting.EventId == event.EventId {
			continue
		}
		if posting.SourceKind != rc.SourceKindWechat && posting.SourceKind != rc.SourceKindAlipay {
			continue
		}
		matchedAmount := int64(0)
		for _, target := range targetClaims {
			for _, claim := range postingClaims(posting) {
				if claim != nil && target != nil && claim.accountId == target.accountId && claim.amount == target.amount && claim.date == target.date {
					matchedAmount = claim.amount
					break
				}
			}
			if matchedAmount != 0 {
				break
			}
		}
		if matchedAmount == 0 {
			continue
		}
		addCandidate(reviewEventRecord(ctx, posting.EventId), posting, matchedAmount)
	}
	result := make([]*models.ReconciliationWorkspaceReviewCandidate, 0, len(accumulators))
	for _, accumulator := range accumulators {
		var candidate *models.ReconciliationWorkspaceReviewCandidate
		if accumulator.event != nil {
			transactionId := ""
			posted := accumulator.posting != nil
			if accumulator.posting != nil {
				ids := parseTransactionIds(accumulator.posting.TransactionIds)
				if len(ids) > 0 {
					transactionId = formatOptionalId(ids[0])
				}
			}
			candidate = reviewCandidateFromRecord(accumulator.event, posted, transactionId, ctx)
		} else if accumulator.posting != nil {
			candidate = reviewCandidateFromPosting(accumulator.posting, ctx)
		}
		if candidate == nil {
			continue
		}
		candidate.Kind = "platformOrder"
		candidate.ComponentAmount = accumulator.componentAmount
		candidate.MatchTags = []string{"同账户", "同金额", "同日期"}
		result = append(result, candidate)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].BookDay != result[j].BookDay {
			return result[i].BookDay > result[j].BookDay
		}
		return result[i].Name < result[j].Name
	})
	return result, nil
}

func reviewInvestmentAccountOptions(accounts []*models.Account, event *models.ReconciliationPreviewEvent) []*models.ReconciliationWorkspaceReviewAccountOption {
	selected := make(map[int64]bool, len(accounts))
	for _, account := range accounts {
		if account != nil {
			selected[account.AccountId] = true
		}
	}
	suggestedId := resolveInvestmentAccount(reviewParsedRow(event), accounts, selected)
	result := make([]*models.ReconciliationWorkspaceReviewAccountOption, 0)
	for _, account := range accounts {
		if account == nil || account.Deleted || account.Hidden || account.Type != models.ACCOUNT_TYPE_SINGLE_ACCOUNT {
			continue
		}
		if account.Category != models.ACCOUNT_CATEGORY_INVESTMENT {
			continue
		}
		result = append(result, &models.ReconciliationWorkspaceReviewAccountOption{
			AccountId: formatOptionalId(account.AccountId),
			Name:      account.Name,
			Kind:      "investment",
			Suggested: account.AccountId == suggestedId,
		})
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Suggested != result[j].Suggested {
			return result[i].Suggested
		}
		return result[i].Name < result[j].Name
	})
	return result
}

func reviewFundingAccountOptions(accounts []*models.Account) []*models.ReconciliationWorkspaceReviewAccountOption {
	result := make([]*models.ReconciliationWorkspaceReviewAccountOption, 0)
	for _, account := range accounts {
		if account == nil || account.Deleted || account.Hidden || account.Type != models.ACCOUNT_TYPE_SINGLE_ACCOUNT {
			continue
		}
		kind := fundingAccountKind(account)
		if kind == "other" {
			continue
		}
		result = append(result, &models.ReconciliationWorkspaceReviewAccountOption{
			AccountId: formatOptionalId(account.AccountId),
			Name:      account.Name,
			Kind:      kind,
		})
	}
	sort.SliceStable(result, func(i, j int) bool {
		leftPriority := reviewFundingKindPriority(result[i].Kind)
		rightPriority := reviewFundingKindPriority(result[j].Kind)
		if leftPriority != rightPriority {
			return leftPriority < rightPriority
		}
		return result[i].Name < result[j].Name
	})
	return result
}

func reviewFundingKindPriority(kind string) int {
	switch kind {
	case "bank":
		return 0
	case "wallet":
		return 1
	case "credit":
		return 2
	case "investment":
		return 3
	default:
		return 4
	}
}

func reviewTodoForEvent(item *models.ReconciliationReviewItem, ctx *reviewDetailContext, isReopened bool) *models.ReconciliationWorkspaceReviewTodo {
	accountName := ctx.accountName(item.AccountId)
	todo := reviewTodoFromItem(item, accountName, int(ctx.batch.Seq), isReopened)
	return todo
}

func (s *ReconciliationService) GetWorkspaceReviewDetail(c core.Context, uid int64, eventId string) (*models.ReconciliationWorkspaceReviewDetail, error) {
	eventId = strings.TrimSpace(eventId)
	if eventId == "" {
		return nil, errs.ErrParameterInvalid
	}
	item := &models.ReconciliationReviewItem{}
	has, err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND event_id=? AND pending=?", uid, eventId, true).Get(item)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, errs.ErrReconciliationEventNotFound
	}
	if item.Kind == "conflict" {
		return nil, errs.ErrReconciliationConflict
	}
	ctx, err := s.loadReviewDetailContext(c, uid, item.BatchId, item.Rev)
	if err != nil {
		return nil, err
	}
	record := reviewEventRecord(ctx, eventId)
	if record == nil {
		return nil, errs.ErrReconciliationEventNotFound
	}
	event, err := previewEventFromRecord(record)
	if err != nil {
		return nil, err
	}
	if event == nil {
		return nil, errs.ErrReconciliationConflict
	}
	posting := ctx.postedByEvent[eventId]
	isReopened := false
	if posting != nil && postingStatus(posting) == "reopened" {
		isReopened = true
	} else {
		rawPosting := &models.ReconciliationPostedEvent{}
		if hasPosting, postingErr := s.UserDataDB(uid).NewSession(c).Where("uid=? AND event_id=?", uid, eventId).Get(rawPosting); postingErr == nil && hasPosting && postingStatus(rawPosting) == "reopened" {
			isReopened = true
		}
	}
	todo := reviewTodoForEvent(item, ctx, isReopened)
	todo.IsRefund = event.IsRefund
	resolutionKind := reviewResolutionKind(event, item.Reason)
	detail := &models.ReconciliationWorkspaceReviewDetail{
		Event:           todo,
		ResolutionKind:  resolutionKind,
		Actions:         make([]string, 0),
		BatchSeq:        int(ctx.batch.Seq),
		PreviewRev:      item.Rev,
		FileNames:       reviewFileNames(ctx.files, event.Source),
		TransactionType: event.TransactionType,
		ExternalId:      event.ExternalId,
		Currency:        event.Currency,
		Status:          event.Status,
		Category:        event.Category,
		Candidates:      make([]*models.ReconciliationWorkspaceReviewCandidate, 0),
		AccountOptions:  make([]*models.ReconciliationWorkspaceReviewAccountOption, 0),
		Components:      event.Components,
	}
	switch resolutionKind {
	case "refund":
		candidates, candidateErr := s.collectReviewRefundCandidates(event, item, ctx)
		if candidateErr != nil {
			return nil, candidateErr
		}
		detail.Candidates = candidates
		detail.Actions = append(detail.Actions, "hold")
		if len(candidates) > 0 {
			detail.Actions = append(detail.Actions, "merge")
		}
		detail.Actions = append(detail.Actions, "independent")
	case "platformEvidence":
		candidates, candidateErr := s.collectReviewPlatformCandidates(event, ctx)
		if candidateErr != nil {
			return nil, candidateErr
		}
		detail.Candidates = candidates
		detail.Actions = append(detail.Actions, "hold")
		if len(candidates) > 0 {
			detail.Actions = append(detail.Actions, "merge")
		}
	case "investment":
		detail.AccountOptions = reviewInvestmentAccountOptions(ctx.accounts, event)
		detail.Actions = append(detail.Actions, "hold")
		if len(detail.AccountOptions) > 0 {
			detail.Actions = append(detail.Actions, "transfer")
		}
	case "component":
		detail.AccountOptions = reviewFundingAccountOptions(ctx.accounts)
		detail.Actions = append(detail.Actions, "hold", "independent")
	default:
		detail.Actions = append(detail.Actions, "hold", "independent")
	}
	if item.Held {
		detail.Actions = append([]string{"unhold"}, detail.Actions...)
	}
	return detail, nil
}

func reviewDecideRequestHash(req *models.ReconciliationReviewDecideRequest) string {
	parts := []string{
		strings.TrimSpace(req.EventId),
		strings.TrimSpace(req.Action),
		strings.TrimSpace(req.CandidateId),
		strings.TrimSpace(req.AccountId),
	}
	if len(req.Components) > 0 {
		data, _ := json.Marshal(req.Components)
		parts = append(parts, string(data))
	}
	return reconcileSha256([]byte(strings.Join(parts, "|")))
}

func reviewDefaultComponents(event *models.ReconciliationPreviewEvent) []*models.ReconciliationPreviewComponent {
	if event == nil || event.Amount == 0 {
		return nil
	}
	return []*models.ReconciliationPreviewComponent{{
		AccountId:    event.AccountId,
		CategoryId:   event.CategoryId,
		SourceAmount: event.Amount,
		Description:  event.Name,
	}}
}

func (s *ReconciliationService) reviewResolvedComponents(c core.Context, uid int64, ctx *reviewDetailContext, event *models.ReconciliationPreviewEvent, inputs []*models.ReconciliationReviewComponentRequest) ([]*models.ReconciliationPreviewComponent, error) {
	if len(inputs) == 0 {
		if len(event.Components) > 0 {
			return event.Components, nil
		}
		return reviewDefaultComponents(event), nil
	}
	result := make([]*models.ReconciliationPreviewComponent, 0, len(inputs))
	total := int64(0)
	for _, input := range inputs {
		if input == nil {
			return nil, errs.ErrParameterInvalid
		}
		accountId, err := parseAccountId(input.AccountId)
		if err != nil || accountId <= 0 {
			return nil, errs.ErrParameterInvalid
		}
		account := ctx.accountById[accountId]
		if account == nil || account.Deleted || account.Hidden || account.Type != models.ACCOUNT_TYPE_SINGLE_ACCOUNT || fundingAccountKind(account) == "other" {
			return nil, errs.ErrReconciliationConflict
		}
		amount := input.SourceAmount
		if amount == 0 || (event.Amount > 0 && amount < 0) || (event.Amount < 0 && amount > 0) {
			return nil, errs.ErrReconciliationAmountInvalid
		}
		total += amount
		result = append(result, &models.ReconciliationPreviewComponent{
			AccountId:    formatOptionalId(accountId),
			CategoryId:   event.CategoryId,
			SourceAmount: amount,
			Description:  event.Name,
		})
	}
	if total != event.Amount {
		return nil, errs.ErrReconciliationAmountInvalid
	}
	return result, nil
}

func (s *ReconciliationService) ensureReviewCandidatePosted(c core.Context, uid int64, candidate *models.ReconciliationWorkspaceReviewCandidate) error {
	if candidate == nil {
		return errs.ErrReconciliationConflict
	}
	posting := &models.ReconciliationPostedEvent{}
	has, err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND event_id=?", uid, candidate.EventId).Get(posting)
	if err != nil {
		return err
	}
	if has && isActivePosting(posting) {
		return nil
	}
	record := &models.ReconciliationEvent{}
	has, err = s.UserDataDB(uid).NewSession(c).Where("uid=? AND event_id=?", uid, candidate.EventId).Get(record)
	if err != nil {
		return err
	}
	if !has {
		return errs.ErrReconciliationConflict
	}
	event, err := previewEventFromRecord(record)
	if err != nil || event == nil {
		return errs.ErrReconciliationConflict
	}
	if !event.Selectable || (event.Group != rc.GroupNew && event.Group != rc.GroupMerge) {
		return errs.ErrReconciliationConflict
	}
	_, _, err = s.processEvent(c, uid, record.BatchId, event)
	return err
}

func reviewFindCandidate(candidates []*models.ReconciliationWorkspaceReviewCandidate, id string) *models.ReconciliationWorkspaceReviewCandidate {
	for _, candidate := range candidates {
		if candidate != nil && candidate.Id == id {
			return candidate
		}
	}
	return nil
}

// DecideReviewEvent applies an explicit decision to a pending question event.
// Question events are never implicitly posted; the operator must choose a
// candidate, an investment account, funding components, or hold the item.
func (s *ReconciliationService) DecideReviewEvent(c core.Context, uid int64, req *models.ReconciliationReviewDecideRequest) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	if req == nil {
		return false, errs.ErrParameterInvalid
	}
	req.RequestId = strings.TrimSpace(req.RequestId)
	req.EventId = strings.TrimSpace(req.EventId)
	req.Action = strings.TrimSpace(req.Action)
	req.CandidateId = strings.TrimSpace(req.CandidateId)
	req.AccountId = strings.TrimSpace(req.AccountId)
	if req.RequestId == "" || req.EventId == "" || req.Action == "" {
		return false, errs.ErrParameterInvalid
	}
	switch req.Action {
	case "merge", "independent", "transfer", "hold", "unhold":
	default:
		return false, errs.ErrParameterInvalid
	}
	if used, err := s.requestIdUsedByOtherOperation(c, uid, req.RequestId, reviewRequestSettingPrefix); err != nil {
		return false, err
	} else if used {
		return false, errs.ErrReconciliationRequestConflict
	}
	requestHash := reviewDecideRequestHash(req)
	if raw, exists, err := s.getSetting(c, uid, reviewRequestSettingPrefix+req.RequestId); err != nil {
		return false, err
	} else if exists {
		if raw != requestHash {
			return false, errs.ErrReconciliationRequestConflict
		}
		return true, nil
	}
	db := s.UserDataDB(uid)
	item := &models.ReconciliationReviewItem{}
	has, err := db.NewSession(c).Where("uid=? AND event_id=? AND pending=?", uid, req.EventId, true).Get(item)
	if err != nil {
		return false, err
	}
	if !has || item == nil {
		return false, errs.ErrReconciliationEventNotFound
	}
	if item.Kind == "conflict" || item.Kind == "deferred" {
		return false, errs.ErrReconciliationConflict
	}
	now := s.now()
	if req.Action == "hold" || req.Action == "unhold" {
		item.Held = req.Action == "hold"
		if item.Held {
			item.Decision = "hold"
		} else {
			item.Decision = ""
		}
		item.UpdatedUnixTime = now
		err = db.DoTransaction(c, func(sess datastore.DatabaseSession) error {
			if _, updateErr := sess.Cols("held", "decision", "updated_unix_time").Where("uid=? AND item_row_id=?", uid, item.ItemRowId).Update(item); updateErr != nil {
				return updateErr
			}
			return s.saveSettingInSession(sess, uid, reviewRequestSettingPrefix+req.RequestId, requestHash, now)
		})
		return err == nil, err
	}
	record := &models.ReconciliationEvent{}
	has, err = db.NewSession(c).Where("uid=? AND event_id=?", uid, req.EventId).Get(record)
	if err != nil {
		return false, err
	}
	if !has || record == nil {
		return false, errs.ErrReconciliationEventNotFound
	}
	event, err := previewEventFromRecord(record)
	if err != nil || event == nil {
		return false, errs.ErrReconciliationConflict
	}
	rawPosting := &models.ReconciliationPostedEvent{}
	if hasPosting, postingErr := db.NewSession(c).Where("uid=? AND event_id=?", uid, req.EventId).Get(rawPosting); postingErr == nil && hasPosting && postingStatus(rawPosting) == "reopened" {
		return false, errs.ErrReconciliationConflict
	}
	ctx, err := s.loadReviewDetailContext(c, uid, item.BatchId, item.Rev)
	if err != nil {
		return false, err
	}
	resolutionKind := reviewResolutionKind(event, item.Reason)
	switch resolutionKind {
	case "refund":
		switch req.Action {
		case "merge":
			candidates, candidateErr := s.collectReviewRefundCandidates(event, item, ctx)
			if candidateErr != nil {
				return false, candidateErr
			}
			candidate := reviewFindCandidate(candidates, req.CandidateId)
			if candidate == nil {
				return false, errs.ErrReconciliationConflict
			}
			if err = s.ensureReviewCandidatePosted(c, uid, candidate); err != nil {
				return false, err
			}
			event.Group = rc.GroupNew
			event.Selectable = true
			event.IsRefund = true
			event.DependsOn = candidate.EventId
			event.DependencyReady = true
			if len(event.Components) == 0 {
				event.Components = reviewDefaultComponents(event)
			}
			if err = s.validateRefundPosting(c, uid, event, ""); err != nil {
				return false, err
			}
			if _, _, err = s.processEvent(c, uid, item.BatchId, event); err != nil {
				return false, err
			}
		case "independent":
			event.Group = rc.GroupNew
			event.Selectable = true
			event.DependsOn = ""
			event.DependencyReady = false
			if len(event.Components) == 0 {
				event.Components = reviewDefaultComponents(event)
			}
			if _, _, err = s.processEvent(c, uid, item.BatchId, event); err != nil {
				return false, err
			}
		default:
			return false, errs.ErrParameterInvalid
		}
	case "investment":
		if req.Action != "transfer" {
			return false, errs.ErrParameterInvalid
		}
		accountId, parseErr := parseAccountId(req.AccountId)
		if parseErr != nil || accountId <= 0 {
			return false, errs.ErrParameterInvalid
		}
		account := ctx.accountById[accountId]
		if account == nil || account.Deleted || account.Hidden || account.Type != models.ACCOUNT_TYPE_SINGLE_ACCOUNT || account.Category != models.ACCOUNT_CATEGORY_INVESTMENT {
			return false, errs.ErrReconciliationConflict
		}
		direction := investmentTransferDirection(reviewParsedRow(event))
		if direction != "in" && direction != "out" {
			return false, errs.ErrReconciliationConflict
		}
		if accountId == parseAccountIdNoError(event.AccountId) {
			return false, errs.ErrReconciliationConflict
		}
		event.Group = rc.GroupNew
		event.Selectable = true
		event.TransferAccountId = formatOptionalId(accountId)
		event.TransferDirection = direction
		event.DependsOn = ""
		if len(event.Components) == 0 {
			event.Components = reviewDefaultComponents(event)
		}
		if _, _, err = s.processEvent(c, uid, item.BatchId, event); err != nil {
			return false, err
		}
	case "component":
		if req.Action != "independent" {
			return false, errs.ErrParameterInvalid
		}
		components, componentErr := s.reviewResolvedComponents(c, uid, ctx, event, req.Components)
		if componentErr != nil {
			return false, componentErr
		}
		event.Group = rc.GroupNew
		event.Selectable = true
		event.DependsOn = ""
		event.Components = components
		if _, _, err = s.processEvent(c, uid, item.BatchId, event); err != nil {
			return false, err
		}
	case "platformEvidence":
		if req.Action != "merge" {
			return false, errs.ErrParameterInvalid
		}
		candidates, candidateErr := s.collectReviewPlatformCandidates(event, ctx)
		if candidateErr != nil {
			return false, candidateErr
		}
		candidate := reviewFindCandidate(candidates, req.CandidateId)
		if candidate == nil {
			return false, errs.ErrReconciliationConflict
		}
		err = db.DoTransaction(c, func(sess datastore.DatabaseSession) error {
			record.Group = rc.GroupIgnore
			record.Selectable = false
			record.Reason = "已确认作为所选平台订单的出资证据"
			record.Note = record.Reason
			record.UpdatedUnixTime = now
			if _, updateErr := sess.Cols("group", "selectable", "reason", "note", "updated_unix_time").Where("uid=? AND event_id=?", uid, record.EventId).Update(record); updateErr != nil {
				return updateErr
			}
			for _, claim := range claimsFromEvent(event) {
				if claim == nil {
					continue
				}
				sourceKey := event.SourceKey
				if strings.TrimSpace(sourceKey) == "" {
					sourceKey = "event:" + event.EventId
				}
				recordClaim := newComponentClaimRecord(uid, "platform", candidate.EventId, event.EventId, sourceKey, item.BatchId, claim.accountId, claim.amount, claim.date, now)
				if insertErr := insertComponentClaimInSession(sess, uid, recordClaim); insertErr != nil {
					return insertErr
				}
			}
			item.Pending = false
			item.Held = false
			item.Decision = "evidence"
			item.UpdatedUnixTime = now
			if _, updateErr := sess.Cols("pending", "held", "decision", "updated_unix_time").Where("uid=? AND item_row_id=?", uid, item.ItemRowId).Update(item); updateErr != nil {
				return updateErr
			}
			return s.saveSettingInSession(sess, uid, reviewRequestSettingPrefix+req.RequestId, requestHash, now)
		})
		return err == nil, err
	default:
		if req.Action != "independent" {
			return false, errs.ErrParameterInvalid
		}
		components, componentErr := s.reviewResolvedComponents(c, uid, ctx, event, req.Components)
		if componentErr != nil {
			return false, componentErr
		}
		event.Group = rc.GroupNew
		event.Selectable = true
		event.DependsOn = ""
		event.Components = components
		if _, _, err = s.processEvent(c, uid, item.BatchId, event); err != nil {
			return false, err
		}
	}
	item.Pending = false
	item.Held = false
	item.Decision = req.Action
	item.UpdatedUnixTime = now
	err = db.DoTransaction(c, func(sess datastore.DatabaseSession) error {
		if _, updateErr := sess.Cols("pending", "held", "decision", "updated_unix_time").Where("uid=? AND item_row_id=?", uid, item.ItemRowId).Update(item); updateErr != nil {
			return updateErr
		}
		return s.saveSettingInSession(sess, uid, reviewRequestSettingPrefix+req.RequestId, requestHash, now)
	})
	return err == nil, err
}
