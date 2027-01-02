package services

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

type undoEventPlan struct {
	posting *models.ReconciliationPostedEvent
	protect string
}

func (s *ReconciliationService) getBatchBySeq(c core.Context, uid int64, seq int) (*models.ReconciliationBatch, error) {
	batch := &models.ReconciliationBatch{}
	has, err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND seq=?", uid, seq).Get(batch)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, errs.ErrReconciliationBatchNotFound
	}
	return batch, nil
}

func postingsShareTransaction(left []int64, right []int64) bool {
	for _, a := range left {
		for _, b := range right {
			if a == b {
				return true
			}
		}
	}
	return false
}

func (s *ReconciliationService) undoProtectReason(c core.Context, uid int64, posting *models.ReconciliationPostedEvent, allPostings []*models.ReconciliationPostedEvent, baselineSet map[string]bool) (string, error) {
	transactionIds := parseTransactionIds(posting.TransactionIds)
	for _, other := range allPostings {
		if other == nil || other.PostedId == posting.PostedId || !isActivePosting(other) {
			continue
		}
		if postingsShareTransaction(transactionIds, parseTransactionIds(other.TransactionIds)) {
			return "被其他批次的入账引用", nil
		}
	}
	for _, other := range allPostings {
		if other == nil || !isActivePosting(other) || other.RefundOfEventId != posting.EventId {
			continue
		}
		if other.BatchId != posting.BatchId {
			return "存在受保护的退款引用", nil
		}
	}
	if posting.Group == "merge" {
		return "", nil
	}
	if posting.TransactionTime > 0 {
		period := time.Unix(posting.TransactionTime, 0).In(cstLocation).Format("2006-01")
		if baselineSet[fmt.Sprintf("%d|%s", posting.AccountId, period)] {
			return "期初基准已确认", nil
		}
	}
	db := s.UserDataDB(uid)
	transactions := make([]*models.Transaction, 0, len(transactionIds))
	hasTransfer := false
	for _, transactionId := range transactionIds {
		transaction := &models.Transaction{}
		has, err := db.NewSession(c).Where("uid=? AND deleted=? AND transaction_id=?", uid, false, transactionId).Get(transaction)
		if err != nil {
			return "", err
		}
		if !has {
			return "关联交易已不存在", nil
		}
		if transaction.UpdatedUnixTime > posting.CreatedUnixTime {
			return "交易已被手改", nil
		}
		if transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_IN || transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_OUT {
			hasTransfer = true
			period := time.Unix(transaction.TransactionTime/1000, 0).In(cstLocation).Format("2006-01")
			if baselineSet[fmt.Sprintf("%d|%s", transaction.AccountId, period)] {
				return "期初基准已确认", nil
			}
		}
		transactions = append(transactions, transaction)
	}
	if hasTransfer && !isValidTransferPosting(transactions) {
		return "转账结构无法确认", nil
	}
	return "", nil
}

func isValidTransferPosting(transactions []*models.Transaction) bool {
	if len(transactions) != 2 {
		return false
	}
	var outgoing, incoming *models.Transaction
	for _, transaction := range transactions {
		if transaction == nil {
			return false
		}
		switch transaction.Type {
		case models.TRANSACTION_DB_TYPE_TRANSFER_OUT:
			outgoing = transaction
		case models.TRANSACTION_DB_TYPE_TRANSFER_IN:
			incoming = transaction
		default:
			return false
		}
	}
	if outgoing == nil || incoming == nil {
		return false
	}
	return outgoing.RelatedId == incoming.TransactionId &&
		incoming.RelatedId == outgoing.TransactionId &&
		outgoing.Amount == incoming.Amount &&
		outgoing.RelatedAccountId == incoming.AccountId &&
		incoming.RelatedAccountId == outgoing.AccountId
}

func (s *ReconciliationService) buildUndoPreview(c core.Context, uid int64, batchSeq int) (*models.ReconciliationUndoPreview, map[string]*undoEventPlan, error) {
	batch, err := s.getBatchBySeq(c, uid, batchSeq)
	if err != nil {
		return nil, nil, err
	}
	db := s.UserDataDB(uid)
	var postings []*models.ReconciliationPostedEvent
	if err = db.NewSession(c).Where("uid=? AND batch_id=?", uid, batch.BatchId).OrderBy("created_unix_time asc, posted_id asc").Find(&postings); err != nil {
		return nil, nil, err
	}
	var allPostings []*models.ReconciliationPostedEvent
	if err = db.NewSession(c).Where("uid=?", uid).Find(&allPostings); err != nil {
		return nil, nil, err
	}
	var baselines []*models.ReconciliationBaseline
	if err = db.NewSession(c).Where("uid=?", uid).Find(&baselines); err != nil {
		return nil, nil, err
	}
	baselineSet := make(map[string]bool, len(baselines))
	for _, baseline := range baselines {
		if baseline != nil {
			baselineSet[fmt.Sprintf("%d|%s", baseline.AccountId, baseline.Period)] = true
		}
	}
	preview := &models.ReconciliationUndoPreview{
		BatchSeq:       batchSeq,
		Events:         make([]*models.ReconciliationUndoPreviewEvent, 0),
		Removable:      make([]string, 0),
		ProtectedCount: 0,
	}
	plans := make(map[string]*undoEventPlan)
	index := 0
	for _, posting := range postings {
		if posting == nil || !isActivePosting(posting) {
			continue
		}
		protect, err := s.undoProtectReason(c, uid, posting, allPostings, baselineSet)
		if err != nil {
			return nil, nil, err
		}
		event := &models.ReconciliationUndoPreviewEvent{Index: index, EventId: posting.EventId, Name: posting.Name, Protect: protect}
		preview.Events = append(preview.Events, event)
		if protect == "" {
			preview.Removable = append(preview.Removable, posting.EventId)
		} else {
			preview.ProtectedCount++
		}
		plans[posting.EventId] = &undoEventPlan{posting: posting, protect: protect}
		index++
	}
	return preview, plans, nil
}

func (s *ReconciliationService) saveSettingInSession(sess datastore.DatabaseSession, uid int64, key string, value string, now int64) error {
	setting := &models.ReconciliationSetting{}
	has, err := sess.Where("uid=? AND setting_key=?", uid, key).Get(setting)
	if err != nil {
		return err
	}
	if has {
		_, err = sess.Cols("setting_value", "updated_unix_time").Where("uid=? AND setting_row_id=?", uid, setting.SettingRowId).Update(&models.ReconciliationSetting{SettingValue: value, UpdatedUnixTime: now})
		return err
	}
	_, err = sess.Insert(&models.ReconciliationSetting{
		SettingRowId:    s.generateId("setting"),
		Uid:             uid,
		SettingKey:      key,
		SettingValue:    value,
		CreatedUnixTime: now,
		UpdatedUnixTime: now,
	})
	return err
}

func sortedEventIds(eventIds []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(eventIds))
	for _, eventId := range eventIds {
		eventId = strings.TrimSpace(eventId)
		if eventId == "" || seen[eventId] {
			continue
		}
		seen[eventId] = true
		result = append(result, eventId)
	}
	sort.Strings(result)
	return result
}

func (s *ReconciliationService) deletePostedTransactionInSession(c core.Context, uid int64, sess datastore.DatabaseSession, transactionId int64, postingCreatedUnixTime int64) error {
	transaction := &models.Transaction{}
	has, err := sess.Where("uid=? AND deleted=? AND transaction_id=?", uid, false, transactionId).Get(transaction)
	if err != nil {
		return err
	}
	if !has {
		return errs.ErrReconciliationConflict
	}
	if transaction.UpdatedUnixTime > postingCreatedUnixTime {
		return errs.ErrReconciliationConflict
	}
	if transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_OUT || transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_IN {
		return errs.ErrReconciliationConflict
	}
	sourceAccount, destinationAccount, err := Transactions.getAccountModels(sess, transaction)
	if err != nil {
		return err
	}
	if sourceAccount.Hidden || (destinationAccount != nil && destinationAccount.Hidden) {
		return errs.ErrReconciliationConflict
	}
	if sourceAccount.Type == models.ACCOUNT_TYPE_MULTI_SUB_ACCOUNTS || (destinationAccount != nil && destinationAccount.Type == models.ACCOUNT_TYPE_MULTI_SUB_ACCOUNTS) {
		return errs.ErrReconciliationConflict
	}
	now := s.now()
	updatedRows, err := sess.ID(transaction.TransactionId).Cols("deleted", "deleted_unix_time").Where("uid=? AND deleted=?", uid, false).Update(&models.Transaction{Deleted: true, DeletedUnixTime: now})
	if err != nil {
		return err
	}
	if updatedRows < 1 {
		return errs.ErrReconciliationConflict
	}
	_, err = sess.Cols("deleted", "deleted_unix_time").Where("uid=? AND deleted=? AND transaction_id=?", uid, false, transaction.TransactionId).Update(&models.TransactionTagIndex{Deleted: true, DeletedUnixTime: now})
	if err != nil {
		return err
	}
	_, err = sess.Cols("deleted", "deleted_unix_time").Where("uid=? AND deleted=? AND transaction_id=?", uid, false, transaction.TransactionId).Update(&models.TransactionPictureInfo{Deleted: true, DeletedUnixTime: now})
	if err != nil {
		return err
	}
	var sourceDelta, destinationDelta int64
	switch transaction.Type {
	case models.TRANSACTION_DB_TYPE_INCOME:
		sourceDelta = -transaction.Amount
	case models.TRANSACTION_DB_TYPE_EXPENSE:
		sourceDelta = transaction.Amount
	case models.TRANSACTION_DB_TYPE_MODIFY_BALANCE:
		sourceDelta = -transaction.RelatedAccountAmount
	default:
		return errs.ErrReconciliationConflict
	}
	if sourceDelta != 0 {
		sourceAccount.UpdatedUnixTime = now
		updated, err := Transactions.updateAccountBalance(sess, sourceAccount, sourceDelta)
		if err != nil {
			return err
		}
		if updated < 1 {
			return errs.ErrReconciliationConflict
		}
	}
	if destinationDelta != 0 && destinationAccount != nil {
		destinationAccount.UpdatedUnixTime = now
		updated, err := Transactions.updateAccountBalance(sess, destinationAccount, destinationDelta)
		if err != nil {
			return err
		}
		if updated < 1 {
			return errs.ErrReconciliationConflict
		}
	}
	return nil
}

// deletePostedTransferPairInSession removes both legs of a reconciliation-created
// transfer and reverses both account balances in the same transaction.
func (s *ReconciliationService) deletePostedTransferPairInSession(c core.Context, uid int64, sess datastore.DatabaseSession, transactionIds []int64, postingCreatedUnixTime int64, now int64) error {
	if len(transactionIds) != 2 {
		return errs.ErrReconciliationConflict
	}
	transactions := make([]*models.Transaction, 0, 2)
	for _, transactionId := range transactionIds {
		transaction := &models.Transaction{}
		has, err := sess.Where("uid=? AND deleted=? AND transaction_id=?", uid, false, transactionId).Get(transaction)
		if err != nil {
			return err
		}
		if !has || transaction.UpdatedUnixTime > postingCreatedUnixTime {
			return errs.ErrReconciliationConflict
		}
		transactions = append(transactions, transaction)
	}
	if !isValidTransferPosting(transactions) {
		return errs.ErrReconciliationConflict
	}
	var outgoing *models.Transaction
	for _, transaction := range transactions {
		if transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_OUT {
			outgoing = transaction
		}
	}
	if outgoing == nil {
		return errs.ErrReconciliationConflict
	}
	sourceAccount, destinationAccount, err := Transactions.getAccountModels(sess, outgoing)
	if err != nil {
		return err
	}
	if sourceAccount.Hidden || destinationAccount == nil || destinationAccount.Hidden ||
		sourceAccount.Type == models.ACCOUNT_TYPE_MULTI_SUB_ACCOUNTS ||
		destinationAccount.Type == models.ACCOUNT_TYPE_MULTI_SUB_ACCOUNTS {
		return errs.ErrReconciliationConflict
	}
	for _, transaction := range transactions {
		updatedRows, updateErr := sess.ID(transaction.TransactionId).Cols("deleted", "deleted_unix_time").
			Where("uid=? AND deleted=?", uid, false).
			Update(&models.Transaction{Deleted: true, DeletedUnixTime: now})
		if updateErr != nil {
			return updateErr
		}
		if updatedRows < 1 {
			return errs.ErrReconciliationConflict
		}
		if _, tagErr := sess.Cols("deleted", "deleted_unix_time").
			Where("uid=? AND deleted=? AND transaction_id=?", uid, false, transaction.TransactionId).
			Update(&models.TransactionTagIndex{Deleted: true, DeletedUnixTime: now}); tagErr != nil {
			return tagErr
		}
		if _, pictureErr := sess.Cols("deleted", "deleted_unix_time").
			Where("uid=? AND deleted=? AND transaction_id=?", uid, false, transaction.TransactionId).
			Update(&models.TransactionPictureInfo{Deleted: true, DeletedUnixTime: now}); pictureErr != nil {
			return pictureErr
		}
	}
	sourceAccount.UpdatedUnixTime = now
	updated, err := Transactions.updateAccountBalance(sess, sourceAccount, outgoing.Amount)
	if err != nil {
		return err
	}
	if updated < 1 {
		return errs.ErrReconciliationConflict
	}
	destinationAccount.UpdatedUnixTime = now
	updated, err = Transactions.updateAccountBalance(sess, destinationAccount, -outgoing.Amount)
	if err != nil {
		return err
	}
	if updated < 1 {
		return errs.ErrReconciliationConflict
	}
	return nil
}

// UndoBatch undoes selected posted events atomically and keeps a reversible audit record.
func (s *ReconciliationService) UndoBatch(c core.Context, uid int64, req *models.ReconciliationUndoRequest) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	req.RequestId = strings.TrimSpace(req.RequestId)
	if req.RequestId == "" {
		return false, errs.ErrIncompleteOrIncorrectSubmission
	}
	if len(req.EventIds) == 0 {
		return false, errs.ErrReconciliationEmptySelection
	}
	if _, err := s.getBatchBySeq(c, uid, req.BatchSeq); err != nil {
		return false, err
	}
	eventIds := sortedEventIds(req.EventIds)
	requestHash := reconcileSha256([]byte(fmt.Sprintf("%d|%s", req.BatchSeq, strings.Join(eventIds, ","))))
	if used, usedErr := s.requestIdUsedByOtherOperation(c, uid, req.RequestId, "undo-request:"); usedErr != nil {
		return false, usedErr
	} else if used {
		return false, errs.ErrReconciliationRequestConflict
	}
	if raw, exists, settingErr := s.getSetting(c, uid, "undo-request:"+req.RequestId); settingErr == nil && exists {
		if raw != requestHash {
			return false, errs.ErrReconciliationRequestConflict
		}
		return true, nil
	}
	_, plans, err := s.buildUndoPreview(c, uid, req.BatchSeq)
	if err != nil {
		return false, err
	}
	selected := make([]*models.ReconciliationPostedEvent, 0, len(eventIds))
	selectedById := make(map[string]*models.ReconciliationPostedEvent)
	for _, eventId := range eventIds {
		plan, exists := plans[eventId]
		if !exists {
			return false, errs.ErrReconciliationConflict
		}
		if plan.protect != "" {
			return false, errs.ErrReconciliationConflict
		}
		selected = append(selected, plan.posting)
		selectedById[plan.posting.EventId] = plan.posting
	}
	// An original event cannot be undone while an active refund references it,
	// unless that refund is part of the same undo selection.
	for _, posting := range selected {
		for _, other := range plans {
			if other == nil || other.posting == nil || !isActivePosting(other.posting) || other.posting.RefundOfEventId != posting.EventId {
				continue
			}
			if _, included := selectedById[other.posting.EventId]; !included {
				return false, errs.ErrReconciliationConflict
			}
		}
	}
	// Refunds must be undone before their original events.
	sort.SliceStable(selected, func(i, j int) bool {
		leftDepth := 0
		rightDepth := 0
		if selected[i].RefundOfEventId != "" {
			leftDepth = 1
		}
		if selected[j].RefundOfEventId != "" {
			rightDepth = 1
		}
		return leftDepth > rightDepth
	})
	now := s.now()
	err = s.UserDataDB(uid).DoTransaction(c, func(sess datastore.DatabaseSession) error {
		if lockErr := lockReconciliationLedgerRowInSession(sess, uid, now); lockErr != nil {
			return lockErr
		}
		for _, planned := range selected {
			posting := &models.ReconciliationPostedEvent{}
			has, err := sess.Where("uid=? AND posted_id=?", uid, planned.PostedId).Get(posting)
			if err != nil {
				return err
			}
			if !has || !isActivePosting(posting) {
				return errs.ErrReconciliationConflict
			}
			if posting.Group != "merge" {
				period := time.Unix(posting.TransactionTime, 0).In(cstLocation).Format("2006-01")
				baselineCount, err := sess.Where("uid=? AND account_id=? AND period=?", uid, posting.AccountId, period).Count(&models.ReconciliationBaseline{})
				if err != nil {
					return err
				}
				if baselineCount > 0 {
					return errs.ErrReconciliationConflict
				}
				transactionIds := parseTransactionIds(posting.TransactionIds)
				hasTransfer := false
				for _, transactionId := range transactionIds {
					transaction := &models.Transaction{}
					transactionExists, transactionErr := sess.Where("uid=? AND deleted=? AND transaction_id=?", uid, false, transactionId).Get(transaction)
					if transactionErr != nil {
						return transactionErr
					}
					if transactionExists && (transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_IN || transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_OUT) {
						hasTransfer = true
					}
				}
				if hasTransfer {
					if err = s.deletePostedTransferPairInSession(c, uid, sess, transactionIds, posting.CreatedUnixTime, now); err != nil {
						return err
					}
				} else {
					for _, transactionId := range transactionIds {
						if err = s.deletePostedTransactionInSession(c, uid, sess, transactionId, posting.CreatedUnixTime); err != nil {
							return err
						}
					}
				}
			}
			posting.Status = "undone"
			posting.UndoneUnixTime = now
			posting.UpdatedUnixTime = now
			if _, err = sess.Cols("status", "undone_unix_time", "updated_unix_time").Where("uid=? AND posted_id=?", uid, posting.PostedId).Update(posting); err != nil {
				return err
			}
		}
		return s.saveSettingInSession(sess, uid, "undo-request:"+req.RequestId, requestHash, now)
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

// ReopenBatch moves undone events back to pending review without automatically reviving them.
func (s *ReconciliationService) ReopenBatch(c core.Context, uid int64, req *models.ReconciliationReopenRequest) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	req.RequestId = strings.TrimSpace(req.RequestId)
	if req.RequestId == "" {
		return false, errs.ErrIncompleteOrIncorrectSubmission
	}
	batch, err := s.getBatchBySeq(c, uid, req.BatchSeq)
	if err != nil {
		return false, err
	}
	requestHash := reconcileSha256([]byte(fmt.Sprintf("%d", req.BatchSeq)))
	if used, usedErr := s.requestIdUsedByOtherOperation(c, uid, req.RequestId, "reopen-request:"); usedErr != nil {
		return false, usedErr
	} else if used {
		return false, errs.ErrReconciliationRequestConflict
	}
	if raw, exists, settingErr := s.getSetting(c, uid, "reopen-request:"+req.RequestId); settingErr == nil && exists {
		if raw != requestHash {
			return false, errs.ErrReconciliationRequestConflict
		}
		return true, nil
	}
	now := s.now()
	err = s.UserDataDB(uid).DoTransaction(c, func(sess datastore.DatabaseSession) error {
		if lockErr := lockReconciliationLedgerRowInSession(sess, uid, now); lockErr != nil {
			return lockErr
		}
		currentEpoch, epochErr := ledgerEpochFromSession(sess, uid)
		if epochErr != nil {
			return epochErr
		}
		var postings []*models.ReconciliationPostedEvent
		if err := sess.Where("uid=? AND batch_id=? AND status=?", uid, batch.BatchId, "undone").OrderBy("created_unix_time asc, posted_id asc").Find(&postings); err != nil {
			return err
		}
		for index, posting := range postings {
			posting.Status = "reopened"
			posting.UpdatedUnixTime = now
			if _, err := sess.Cols("status", "updated_unix_time").Where("uid=? AND posted_id=?", uid, posting.PostedId).Update(posting); err != nil {
				return err
			}
			// Explicit reopen after a ledger clear authorizes only this event for
			// the current epoch; old deferred events remain blocked.
			if authErr := s.saveSettingInSession(sess, uid, "reopen-epoch:"+posting.EventId, currentEpoch, now); authErr != nil {
				return authErr
			}
			item := &models.ReconciliationReviewItem{}
			has, err := sess.Where("uid=? AND event_id=?", uid, posting.EventId).Get(item)
			if err != nil {
				return err
			}
			bookDay := ""
			if posting.TransactionTime > 0 {
				bookDay = time.Unix(posting.TransactionTime, 0).In(cstLocation).Format("2006-01-02")
			}
			if has {
				item.Pending = true
				item.Decision = ""
				item.Kind = "todo"
				item.Reason = "已重新打开，待再次确认入账"
				item.Rev = batch.Rev
				item.EventIndex = index
				item.UpdatedUnixTime = now
				if _, err = sess.Cols("pending", "decision", "kind", "reason", "rev", "event_index", "updated_unix_time").Where("uid=? AND item_row_id=?", uid, item.ItemRowId).Update(item); err != nil {
					return err
				}
				continue
			}
			item = &models.ReconciliationReviewItem{
				ItemRowId:       s.generateId("review"),
				Uid:             uid,
				EventId:         posting.EventId,
				BatchId:         posting.BatchId,
				Rev:             batch.Rev,
				EventIndex:      index,
				Kind:            "todo",
				Name:            posting.Name,
				Description:     posting.Description,
				Reason:          "已重新打开，待再次确认入账",
				SourceKind:      posting.SourceKind,
				AccountId:       posting.AccountId,
				Amount:          posting.Amount,
				BookDay:         bookDay,
				HandAmount:      0,
				BillAmount:      posting.Amount,
				TransactionId:   0,
				Pending:         true,
				Decision:        "",
				CreatedUnixTime: now,
				UpdatedUnixTime: now,
			}
			if _, err = sess.Insert(item); err != nil {
				return err
			}
		}
		return s.saveSettingInSession(sess, uid, "reopen-request:"+req.RequestId, requestHash, now)
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

// previewEventFromPosting rebuilds the original event definition for an explicit reopen/resume.
func previewEventFromPosting(posting *models.ReconciliationPostedEvent) *models.ReconciliationPreviewEvent {
	event := &models.ReconciliationPreviewEvent{}
	if posting.EventData != "" {
		_ = json.Unmarshal([]byte(posting.EventData), event)
	}
	event.EventId = posting.EventId
	event.SourceKey = posting.SourceKey
	event.Group = posting.Group
	event.Time = posting.TransactionTime
	event.Source = posting.SourceKind
	event.Name = posting.Name
	event.Description = posting.Description
	event.Amount = posting.Amount
	event.AccountId = strconv.FormatInt(posting.AccountId, 10)
	event.CategoryId = formatOptionalId(posting.CategoryId)
	if event.Group == rc.GroupNew && len(event.Components) == 0 {
		event.Components = []*models.ReconciliationPreviewComponent{{
			AccountId:    event.AccountId,
			CategoryId:   event.CategoryId,
			SourceAmount: posting.Amount,
			Description:  event.Name,
		}}
	}
	if event.Group == rc.GroupMerge && len(event.MatchedTransactionIds) == 0 {
		event.MatchedTransactionIds = int64SliceToStrings(parseTransactionIds(posting.TransactionIds))
	}
	return event
}
