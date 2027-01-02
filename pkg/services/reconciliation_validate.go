package services

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

func transactionBookDay(transaction *models.Transaction) string {
	if transaction == nil {
		return ""
	}
	offset := int(transaction.TimezoneUtcOffset)
	if offset == 0 {
		offset = reconciliationTimezoneOffset
	}
	return time.Unix(transaction.TransactionTime/1000, 0).In(time.FixedZone("local", offset*60)).Format("2006-01-02")
}

func activePostingsForValidation(sess datastore.DatabaseSession, uid int64) ([]*models.ReconciliationPostedEvent, map[int64]bool, error) {
	var postings []*models.ReconciliationPostedEvent
	if err := sess.Where("uid=?", uid).Find(&postings); err != nil {
		return nil, nil, err
	}
	owned := make(map[int64]bool)
	active := make([]*models.ReconciliationPostedEvent, 0, len(postings))
	for _, posting := range postings {
		if posting == nil || !isActivePosting(posting) {
			continue
		}
		active = append(active, posting)
		for _, txId := range parseTransactionIds(posting.TransactionIds) {
			owned[txId] = true
		}
	}
	return active, owned, nil
}

func postingIsTransfer(posting *models.ReconciliationPostedEvent) bool {
	if posting == nil || strings.TrimSpace(posting.EventData) == "" {
		return false
	}
	event := &models.ReconciliationPreviewEvent{}
	if json.Unmarshal([]byte(posting.EventData), event) != nil {
		return false
	}
	return strings.TrimSpace(event.TransferAccountId) != ""
}

func (s *ReconciliationService) checkCrossSourceDuplicate(sess datastore.DatabaseSession, uid int64, postings []*models.ReconciliationPostedEvent, accountId int64, amount int64, day string, eventSource string) error {
	eventIsPlatform := eventSource == rc.SourceKindWechat || eventSource == rc.SourceKindAlipay
	eventIsBank := eventSource == rc.SourceKindSavings || eventSource == rc.SourceKindCard
	for _, posting := range postings {
		if posting == nil || !isActivePosting(posting) {
			continue
		}
		// Investment principal transfers are internal movements. Their legs
		// are not bank funding evidence for unrelated platform orders and must
		// not suppress a platform refund with the same amount and day.
		if postingIsTransfer(posting) {
			continue
		}
		postingIsPlatform := posting.SourceKind == rc.SourceKindWechat || posting.SourceKind == rc.SourceKindAlipay
		postingIsBank := posting.SourceKind == rc.SourceKindSavings || posting.SourceKind == rc.SourceKindCard
		if !((eventIsPlatform && postingIsBank) || (eventIsBank && postingIsPlatform)) {
			continue
		}
		for _, claim := range postingClaims(posting) {
			if claim != nil && claim.accountId == accountId && claim.amount == amount && claim.date == day {
				return errs.ErrReconciliationConflict
			}
		}
	}
	return nil
}

func loadNativeCandidatesForDay(sess datastore.DatabaseSession, uid int64, accountId int64, day string, owned map[int64]bool) ([]*rc.NativeCandidate, error) {
	parsed, err := time.ParseInLocation("2006-01-02", day, cstLocation)
	if err != nil {
		return nil, err
	}
	minUnix := parsed.Add(-24 * time.Hour).Unix()
	maxUnix := parsed.Add(48 * time.Hour).Unix()
	var transactions []*models.Transaction
	if err := sess.Where("uid=? AND deleted=? AND account_id=? AND transaction_time>=? AND transaction_time<=?",
		uid, false, accountId, minUnix*1000, maxUnix*1000).Find(&transactions); err != nil {
		return nil, err
	}
	candidates := make([]*rc.NativeCandidate, 0)
	for _, transaction := range transactions {
		if transaction == nil {
			continue
		}
		if transaction.Type != models.TRANSACTION_DB_TYPE_INCOME && transaction.Type != models.TRANSACTION_DB_TYPE_EXPENSE {
			continue
		}
		if transactionBookDay(transaction) != day {
			continue
		}
		amount, ok := signedTransactionAmount(transaction)
		if !ok {
			continue
		}
		candidates = append(candidates, &rc.NativeCandidate{
			TransactionId:    transaction.TransactionId,
			AccountId:        transaction.AccountId,
			BookDay:          day,
			Amount:           amount,
			Description:      transaction.Comment,
			OwnedByReconcile: owned[transaction.TransactionId],
		})
	}
	return candidates, nil
}

func (s *ReconciliationService) validateNewEvent(c core.Context, uid int64, sess datastore.DatabaseSession, event *models.ReconciliationPreviewEvent) error {
	components := event.Components
	if len(components) == 0 {
		components = []*models.ReconciliationPreviewComponent{{
			AccountId:    event.AccountId,
			SourceAmount: event.Amount,
		}}
	}
	postings, owned, err := activePostingsForValidation(sess, uid)
	if err != nil {
		return err
	}
	day := timeToCSTDate(event.Time)
	isTransfer := strings.TrimSpace(event.TransferAccountId) != ""
	if strings.TrimSpace(event.TransferAccountId) != "" {
		transferAccountId, parseErr := parseAccountId(event.TransferAccountId)
		if parseErr != nil {
			return errs.ErrReconciliationConflict
		}
		primaryAccountId, parseErr := parseAccountId(event.AccountId)
		if parseErr != nil {
			return errs.ErrReconciliationConflict
		}
		sourceAccountId, destinationAccountId := primaryAccountId, transferAccountId
		if event.TransferDirection == "in" {
			sourceAccountId, destinationAccountId = transferAccountId, primaryAccountId
		}
		pairs, pairErr := findTransferPairsInSession(sess, uid, sourceAccountId, destinationAccountId, absMinor(event.Amount), day)
		if pairErr != nil {
			return pairErr
		}
		for _, pair := range pairs {
			if len(pair) < 2 || !owned[pair[0]] || !owned[pair[1]] {
				// A pre-existing manual transfer is a real duplicate. Pairs
				// already owned by reconciliation postings are legitimate
				// repeated same-day investment transfers and remain
				// distinguishable by their source keys.
				return errs.ErrReconciliationConflict
			}
		}
	}
	for _, component := range components {
		if component == nil || component.SourceAmount == 0 {
			continue
		}
		accountId, parseErr := parseAccountId(component.AccountId)
		if parseErr != nil {
			return errs.ErrReconciliationConflict
		}
		account := &models.Account{}
		has, accountErr := sess.Where("uid=? AND deleted=? AND account_id=?", uid, false, accountId).Get(account)
		if accountErr != nil {
			return accountErr
		}
		if !has || account.Hidden || account.Type != models.ACCOUNT_TYPE_SINGLE_ACCOUNT {
			return errs.ErrReconciliationConflict
		}
		if fundingAccountKind(account) == "other" {
			return errs.ErrReconciliationConflict
		}
		if isTransfer {
			// Transfer duplicate protection is handled by the pair check above.
			// Comparing transfer legs with unrelated same-day platform income
			// or expense would create false conflicts for repeated amounts.
			continue
		}
		if err = s.checkCrossSourceDuplicate(sess, uid, postings, accountId, component.SourceAmount, day, event.Source); err != nil {
			return err
		}
		candidates, candidateErr := loadNativeCandidatesForDay(sess, uid, accountId, day, owned)
		if candidateErr != nil {
			return candidateErr
		}
		row := &rc.ParsedRow{
			BookDay:     day,
			AmountMinor: component.SourceAmount,
			Name:        event.Name,
			Description: event.Description,
		}
		decision := rc.DecideGroup(rc.FileRow{Row: row, AccountId: accountId}, nil, candidates)
		if decision.Group != rc.GroupNew {
			return errs.ErrReconciliationConflict
		}
	}
	return nil
}

func (s *ReconciliationService) validateMergeEvent(c core.Context, uid int64, sess datastore.DatabaseSession, event *models.ReconciliationPreviewEvent) error {
	if len(event.MatchedTransactionIds) == 0 {
		return errs.ErrReconciliationConflict
	}
	postings, owned, err := activePostingsForValidation(sess, uid)
	if err != nil {
		return err
	}
	ownedByOther := make(map[int64]bool)
	for _, posting := range postings {
		if posting == nil || posting.EventId == event.EventId {
			continue
		}
		for _, txId := range parseTransactionIds(posting.TransactionIds) {
			ownedByOther[txId] = true
		}
	}
	eventDay := timeToCSTDate(event.Time)
	primaryAccountId := parseAccountIdNoError(event.AccountId)
	if strings.TrimSpace(event.TransferAccountId) != "" {
		return s.validateTransferMergeEvent(c, uid, sess, event, ownedByOther, eventDay, primaryAccountId)
	}
	if primaryAccountId > 0 {
		primaryAccount := &models.Account{}
		hasPrimary, primaryErr := sess.Where("uid=? AND deleted=? AND account_id=?", uid, false, primaryAccountId).Get(primaryAccount)
		if primaryErr != nil {
			return primaryErr
		}
		if !hasPrimary || primaryAccount.Hidden || fundingAccountKind(primaryAccount) == "other" {
			return errs.ErrReconciliationConflict
		}
	}
	for _, idText := range event.MatchedTransactionIds {
		id, parseErr := strconv.ParseInt(idText, 10, 64)
		if parseErr != nil || id <= 0 {
			return errs.ErrReconciliationConflict
		}
		if ownedByOther[id] {
			return errs.ErrReconciliationConflict
		}
		transaction := &models.Transaction{}
		has, txErr := sess.Where("uid=? AND deleted=? AND transaction_id=?", uid, false, id).Get(transaction)
		if txErr != nil {
			return txErr
		}
		if !has {
			return errs.ErrReconciliationConflict
		}
		amount, ok := signedTransactionAmount(transaction)
		if !ok || amount != event.Amount {
			return errs.ErrReconciliationConflict
		}
		if primaryAccountId > 0 && transaction.AccountId != primaryAccountId {
			return errs.ErrReconciliationConflict
		}
		if transactionBookDay(transaction) != eventDay {
			return errs.ErrReconciliationConflict
		}
	}
	if len(event.MatchedTransactionIds) != 1 {
		return errs.ErrReconciliationConflict
	}
	matchedId, parseErr := strconv.ParseInt(event.MatchedTransactionIds[0], 10, 64)
	if parseErr != nil || matchedId <= 0 || primaryAccountId <= 0 {
		return errs.ErrReconciliationConflict
	}
	candidates, candidateErr := loadNativeCandidatesForDay(sess, uid, primaryAccountId, eventDay, owned)
	if candidateErr != nil {
		return candidateErr
	}
	row := &rc.ParsedRow{
		BookDay:     eventDay,
		AmountMinor: event.Amount,
		Name:        event.Name,
		Description: event.Description,
	}
	decision := rc.DecideGroup(rc.FileRow{Row: row, AccountId: primaryAccountId}, nil, candidates)
	if decision.Group != rc.GroupMerge || len(decision.MatchedTransactionIds) != 1 || decision.MatchedTransactionIds[0] != strconv.FormatInt(matchedId, 10) {
		return errs.ErrReconciliationConflict
	}
	return nil
}

func (s *ReconciliationService) validateTransferMergeEvent(c core.Context, uid int64, sess datastore.DatabaseSession, event *models.ReconciliationPreviewEvent, ownedByOther map[int64]bool, eventDay string, primaryAccountId int64) error {
	if len(event.MatchedTransactionIds) != 2 {
		return errs.ErrReconciliationConflict
	}
	transferAccountId, parseErr := parseAccountId(event.TransferAccountId)
	if parseErr != nil || primaryAccountId <= 0 {
		return errs.ErrReconciliationConflict
	}
	sourceAccountId, destinationAccountId := primaryAccountId, transferAccountId
	if event.TransferDirection == "in" {
		sourceAccountId, destinationAccountId = transferAccountId, primaryAccountId
	}
	amount := absMinor(event.Amount)
	if amount == 0 {
		return errs.ErrReconciliationConflict
	}
	for _, accountId := range []int64{sourceAccountId, destinationAccountId} {
		account := &models.Account{}
		hasAccount, accountErr := sess.Where("uid=? AND deleted=? AND account_id=?", uid, false, accountId).Get(account)
		if accountErr != nil {
			return accountErr
		}
		if !hasAccount || account.Hidden || fundingAccountKind(account) == "other" {
			return errs.ErrReconciliationConflict
		}
	}
	var outgoing, incoming *models.Transaction
	matchedIds := make([]int64, 0, len(event.MatchedTransactionIds))
	for _, idText := range event.MatchedTransactionIds {
		id, parseErr := strconv.ParseInt(idText, 10, 64)
		if parseErr != nil || id <= 0 || ownedByOther[id] {
			return errs.ErrReconciliationConflict
		}
		transaction := &models.Transaction{}
		has, txErr := sess.Where("uid=? AND deleted=? AND transaction_id=?", uid, false, id).Get(transaction)
		if txErr != nil {
			return txErr
		}
		if !has {
			return errs.ErrReconciliationConflict
		}
		matchedIds = append(matchedIds, id)
		switch transaction.Type {
		case models.TRANSACTION_DB_TYPE_TRANSFER_OUT:
			outgoing = transaction
		case models.TRANSACTION_DB_TYPE_TRANSFER_IN:
			incoming = transaction
		default:
			return errs.ErrReconciliationConflict
		}
	}
	if outgoing == nil || incoming == nil || outgoing.RelatedId != incoming.TransactionId || incoming.RelatedId != outgoing.TransactionId {
		return errs.ErrReconciliationConflict
	}
	if outgoing.AccountId != sourceAccountId || outgoing.RelatedAccountId != destinationAccountId ||
		outgoing.Amount != amount || incoming.Amount != amount || incoming.AccountId != destinationAccountId {
		return errs.ErrReconciliationConflict
	}
	if transactionBookDay(outgoing) != eventDay || transactionBookDay(incoming) != eventDay {
		return errs.ErrReconciliationConflict
	}
	pairs, pairErr := findTransferPairsInSession(sess, uid, sourceAccountId, destinationAccountId, amount, eventDay)
	if pairErr != nil {
		return pairErr
	}
	if len(pairs) != 1 || len(pairs[0]) != 2 || len(matchedIds) != 2 {
		return errs.ErrReconciliationConflict
	}
	if !((pairs[0][0] == matchedIds[0] && pairs[0][1] == matchedIds[1]) || (pairs[0][0] == matchedIds[1] && pairs[0][1] == matchedIds[0])) {
		return errs.ErrReconciliationConflict
	}
	return nil
}

func (s *ReconciliationService) revalidateEventBeforePosting(c core.Context, uid int64, sess datastore.DatabaseSession, event *models.ReconciliationPreviewEvent) error {
	if event == nil {
		return errs.ErrReconciliationConflict
	}
	switch event.Group {
	case rc.GroupMerge:
		return s.validateMergeEvent(c, uid, sess, event)
	case rc.GroupNew:
		return s.validateNewEvent(c, uid, sess, event)
	default:
		return errs.ErrReconciliationConflict
	}
}
