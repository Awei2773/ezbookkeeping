package services

import (
	"strings"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

func compactInvestmentText(value string) string {
	replacer := strings.NewReplacer(" ", "", "\u3000", "", "\t", "", "\r", "", "\n", "")
	return replacer.Replace(value)
}

// investmentTransferDirection classifies principal purchases/redemptions that
// must be recorded as transfers between a cash account and an investment
// account, not as ordinary income/expense.
func investmentTransferDirection(row *rc.ParsedRow) string {
	if row == nil || row.IsRefund {
		return ""
	}
	text := strings.TrimSpace(row.Type + " " + row.FullText())
	if text == "" {
		return ""
	}
	if strings.Contains(text, "手续费") {
		return ""
	}
	compact := compactInvestmentText(text)
	isCashManagementProduct := strings.Contains(compact, "朝朝宝") || strings.Contains(compact, "朝朝盈")
	isPurchase := strings.Contains(text, "申购") || strings.Contains(text, "认购") ||
		strings.Contains(text, "基金买入") || strings.Contains(text, "理财买入")
	isRedemption := strings.Contains(text, "赎回") || strings.Contains(text, "快赎")
	if isCashManagementProduct {
		isPurchase = isPurchase || strings.Contains(compact, "转入")
		isRedemption = isRedemption || strings.Contains(compact, "转出")
	}
	if isPurchase && isRedemption {
		return "invalid"
	}
	if isPurchase {
		if row.AmountMinor >= 0 {
			return "invalid"
		}
		return "out"
	}
	if isRedemption {
		if row.AmountMinor <= 0 {
			return "invalid"
		}
		return "in"
	}
	return ""
}

func resolveInvestmentAccount(row *rc.ParsedRow, accounts []*models.Account, selected map[int64]bool) int64 {
	candidates := make([]*models.Account, 0)
	for _, account := range accounts {
		if account == nil || account.Deleted || account.Hidden || account.Type != models.ACCOUNT_TYPE_SINGLE_ACCOUNT {
			continue
		}
		if account.Category != models.ACCOUNT_CATEGORY_INVESTMENT {
			continue
		}
		if len(selected) > 0 && !selected[account.AccountId] {
			continue
		}
		candidates = append(candidates, account)
	}
	if len(candidates) == 1 {
		return candidates[0].AccountId
	}
	text := ""
	if row != nil {
		text = strings.TrimSpace(row.Type + " " + row.FullText())
	}
	compactText := compactInvestmentText(text)
	matched := make([]*models.Account, 0)
	for _, account := range candidates {
		accountName := strings.TrimSpace(account.Name)
		if accountName == "" {
			continue
		}
		compactName := compactInvestmentText(accountName)
		if strings.Contains(text, accountName) ||
			(compactName != "" && strings.Contains(compactText, compactName)) {
			matched = append(matched, account)
		}
	}
	if len(matched) == 1 {
		return matched[0].AccountId
	}
	return 0
}

// findMatchingNativeTransfer finds already-recorded native transfers for the
// same source/destination/amount/day. Returned ids contain both legs.
func (s *ReconciliationService) findMatchingNativeTransfer(c core.Context, uid int64, sourceAccountId int64, destinationAccountId int64, amount int64, day string) ([]int64, bool, bool, error) {
	pairs, err := findTransferPairsInSession(s.UserDataDB(uid).NewSession(c), uid, sourceAccountId, destinationAccountId, amount, day)
	if err != nil {
		return nil, false, false, err
	}
	if len(pairs) == 0 {
		return nil, false, false, nil
	}
	if len(pairs) > 1 {
		return nil, false, true, nil
	}
	var postings []*models.ReconciliationPostedEvent
	if err := s.UserDataDB(uid).NewSession(c).Where("uid=?", uid).Find(&postings); err != nil {
		return nil, false, false, err
	}
	owned := false
	for _, posting := range postings {
		if posting == nil || !isActivePosting(posting) {
			continue
		}
		for _, txId := range parseTransactionIds(posting.TransactionIds) {
			if txId == pairs[0][0] || txId == pairs[0][1] {
				owned = true
			}
		}
	}
	return pairs[0], owned, false, nil
}

func findTransferPairsInSession(sess datastore.DatabaseSession, uid int64, sourceAccountId int64, destinationAccountId int64, amount int64, day string) ([][]int64, error) {
	var transfers []*models.Transaction
	if err := sess.Where(
		"uid=? AND deleted=? AND type=? AND account_id=? AND related_account_id=? AND amount=?",
		uid, false, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, sourceAccountId, destinationAccountId, amount,
	).OrderBy("transaction_id asc").Find(&transfers); err != nil {
		return nil, err
	}
	pairs := make([][]int64, 0)
	for _, transfer := range transfers {
		if transfer == nil || transactionBookDay(transfer) != day {
			continue
		}
		incoming := &models.Transaction{}
		hasIncoming, err := sess.Where(
			"uid=? AND deleted=? AND transaction_id=?", uid, false, transfer.RelatedId,
		).Get(incoming)
		if err != nil {
			return nil, err
		}
		if !hasIncoming || incoming.Type != models.TRANSACTION_DB_TYPE_TRANSFER_IN ||
			incoming.AccountId != destinationAccountId || incoming.Amount != amount {
			continue
		}
		pairs = append(pairs, []int64{transfer.TransactionId, incoming.TransactionId})
	}
	return pairs, nil
}
