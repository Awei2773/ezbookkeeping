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
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

var cstLocation = time.FixedZone("CST", 8*3600)

type workspaceData struct {
	period          string
	year            int
	month           int
	lastDay         int
	accounts        []*models.Account
	accountIndex    map[int64]int
	categories      map[int64]*models.TransactionCategory
	transactions    []*models.Transaction
	postings        []*models.ReconciliationPostedEvent
	postingByTx     map[int64]*models.ReconciliationPostedEvent
	batches         []*models.ReconciliationBatch
	batchSeq        map[string]int32
	files           []*models.ReconciliationFile
	anchors         map[string]*models.ReconciliationAnchor
	baselines       map[string]*models.ReconciliationBaseline
	baselineList    map[int64][]*models.ReconciliationBaseline
	baselineHistory map[int64][]*models.ReconciliationBaselineHistory
	reviewItems     []*models.ReconciliationReviewItem
	rows            []*models.ReconciliationWorkspaceRow
	rowsByAccount   map[int64][]*models.ReconciliationWorkspaceRow
	categoryNames   map[int64]string
	coverage        map[int64]rc.CoverageResult
	coverageFiles   map[int64][]string
	reopened        map[string]bool
}

var reconciliationNow = time.Now

func currentPeriod() string {
	return reconciliationNow().In(cstLocation).Format("2006-01")
}

func accountKindName(account *models.Account) string {
	switch account.Category {
	case models.ACCOUNT_CATEGORY_CREDIT_CARD:
		return "credit"
	case models.ACCOUNT_CATEGORY_INVESTMENT:
		return "investment"
	case models.ACCOUNT_CATEGORY_VIRTUAL:
		return "wallet"
	case models.ACCOUNT_CATEGORY_CASH, models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT, models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT, models.ACCOUNT_CATEGORY_CERTIFICATE_OF_DEPOSIT:
		return "bank"
	default:
		return "other"
	}
}

// fundingAccountKind is the account kind used to resolve actual funding
// components. Cash is deliberately not a bank account.
func fundingAccountKind(account *models.Account) string {
	switch account.Category {
	case models.ACCOUNT_CATEGORY_CREDIT_CARD:
		return "credit"
	case models.ACCOUNT_CATEGORY_INVESTMENT:
		return "investment"
	case models.ACCOUNT_CATEGORY_VIRTUAL:
		return "wallet"
	case models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT, models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT, models.ACCOUNT_CATEGORY_CERTIFICATE_OF_DEPOSIT:
		return "bank"
	default:
		return "other"
	}
}

func sourceKindAcceptsAccount(kind string, account *models.Account) bool {
	if account == nil || account.Deleted || account.Type != models.ACCOUNT_TYPE_SINGLE_ACCOUNT {
		return false
	}
	switch kind {
	case rc.SourceKindSavings:
		return account.Category == models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT ||
			account.Category == models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT ||
			account.Category == models.ACCOUNT_CATEGORY_CERTIFICATE_OF_DEPOSIT
	case rc.SourceKindCard:
		return account.Category == models.ACCOUNT_CATEGORY_CREDIT_CARD
	case rc.SourceKindWechat:
		return account.Category == models.ACCOUNT_CATEGORY_VIRTUAL
	case rc.SourceKindAlipay:
		return account.Category == models.ACCOUNT_CATEGORY_VIRTUAL
	default:
		return false
	}
}

func accountShortName(name string) string {
	runes := []rune(strings.TrimSpace(name))
	if len(runes) == 0 {
		return "?"
	}
	return string(runes[0])
}

func (s *ReconciliationService) loadWorkspace(c core.Context, uid int64, period string) (*workspaceData, error) {
	if period == "" {
		period = currentPeriod()
	}
	if !rc.IsValidPeriod(period) {
		return nil, errs.ErrReconciliationPeriodInvalid
	}
	return s.loadWorkspaceRange(c, uid, period, period)
}

func (s *ReconciliationService) loadWorkspaceRange(c core.Context, uid int64, startPeriod string, endPeriod string) (*workspaceData, error) {
	if err := s.ensureReadable(); err != nil {
		return nil, err
	}
	if startPeriod == "" {
		startPeriod = endPeriod
	}
	if endPeriod == "" {
		endPeriod = startPeriod
	}
	if !rc.IsValidPeriod(startPeriod) || !rc.IsValidPeriod(endPeriod) || startPeriod > endPeriod {
		return nil, errs.ErrReconciliationPeriodInvalid
	}
	// Anchors, baselines, coverage and balance reconciliation reference the end period.
	period := endPeriod
	year, month := 0, 0
	if _, err := fmt.Sscanf(period, "%d-%d", &year, &month); err != nil {
		return nil, errs.ErrReconciliationPeriodInvalid
	}
	accounts, err := s.getAllAccounts(c, uid)
	if err != nil {
		return nil, err
	}
	categories, err := s.getAllCategories(c, uid)
	if err != nil {
		return nil, err
	}
	db := s.UserDataDB(uid)
	var transactions []*models.Transaction
	if err = db.NewSession(c).Where("uid=? AND deleted=?", uid, false).OrderBy("transaction_time asc, transaction_id asc").Find(&transactions); err != nil {
		return nil, fmt.Errorf("load transactions: %w", err)
	}
	var postings []*models.ReconciliationPostedEvent
	if err = db.NewSession(c).Where("uid=?", uid).OrderBy("created_unix_time asc").Find(&postings); err != nil {
		return nil, fmt.Errorf("load postings: %w", err)
	}
	var batches []*models.ReconciliationBatch
	if err = db.NewSession(c).Where("uid=?", uid).OrderBy("seq asc").Find(&batches); err != nil {
		return nil, fmt.Errorf("load batches: %w", err)
	}
	var files []*models.ReconciliationFile
	if err = db.NewSession(c).Where("uid=?", uid).OrderBy("created_unix_time asc, file_row_id asc").Find(&files); err != nil {
		return nil, fmt.Errorf("load files: %w", err)
	}
	var anchors []*models.ReconciliationAnchor
	if err = db.NewSession(c).Where("uid=?", uid).Find(&anchors); err != nil {
		return nil, fmt.Errorf("load anchors: %w", err)
	}
	var baselines []*models.ReconciliationBaseline
	if err = db.NewSession(c).Where("uid=?", uid).Find(&baselines); err != nil {
		return nil, fmt.Errorf("load baselines: %w", err)
	}
	var baselineHistory []*models.ReconciliationBaselineHistory
	if err = db.NewSession(c).Where("uid=?", uid).OrderBy("created_unix_time asc, history_id asc").Find(&baselineHistory); err != nil {
		return nil, fmt.Errorf("load baseline history: %w", err)
	}
	var reviewItems []*models.ReconciliationReviewItem
	if err = db.NewSession(c).Where("uid=?", uid).OrderBy("event_index asc, created_unix_time asc").Find(&reviewItems); err != nil {
		return nil, fmt.Errorf("load review items: %w", err)
	}

	data := &workspaceData{
		period:          period,
		year:            year,
		month:           month,
		lastDay:         rc.DaysInMonth(period),
		accounts:        accounts,
		accountIndex:    make(map[int64]int),
		categories:      make(map[int64]*models.TransactionCategory),
		transactions:    transactions,
		postings:        postings,
		postingByTx:     make(map[int64]*models.ReconciliationPostedEvent),
		batches:         batches,
		batchSeq:        make(map[string]int32),
		files:           files,
		anchors:         make(map[string]*models.ReconciliationAnchor),
		baselines:       make(map[string]*models.ReconciliationBaseline),
		baselineList:    make(map[int64][]*models.ReconciliationBaseline),
		baselineHistory: make(map[int64][]*models.ReconciliationBaselineHistory),
		reviewItems:     reviewItems,
		rowsByAccount:   make(map[int64][]*models.ReconciliationWorkspaceRow),
		categoryNames:   make(map[int64]string),
		coverage:        make(map[int64]rc.CoverageResult),
		coverageFiles:   make(map[int64][]string),
		reopened:        make(map[string]bool),
	}
	for index, account := range accounts {
		data.accountIndex[account.AccountId] = index
	}
	for _, category := range categories {
		data.categories[category.CategoryId] = category
		if category.Name != "" {
			data.categoryNames[category.CategoryId] = category.Name
		}
	}
	for _, batch := range batches {
		data.batchSeq[batch.BatchId] = batch.Seq
	}
	for _, anchor := range anchors {
		data.anchors[baselinePeriodKey(anchor.AccountId, anchor.Period)] = anchor
	}
	for _, baseline := range baselines {
		data.baselines[baselinePeriodKey(baseline.AccountId, baseline.Period)] = baseline
		data.baselineList[baseline.AccountId] = append(data.baselineList[baseline.AccountId], baseline)
	}
	for _, historyRecord := range baselineHistory {
		if historyRecord != nil {
			data.baselineHistory[historyRecord.AccountId] = append(data.baselineHistory[historyRecord.AccountId], historyRecord)
		}
	}
	for _, posting := range postings {
		if postingStatus(posting) == "reopened" {
			data.reopened[posting.EventId] = true
		}
		if !isActivePosting(posting) {
			continue
		}
		for _, txId := range parseTransactionIds(posting.TransactionIds) {
			data.postingByTx[txId] = posting
		}
	}

	for _, transaction := range transactions {
		amount, ok := signedTransactionAmount(transaction)
		if !ok {
			continue
		}
		index, exists := data.accountIndex[transaction.AccountId]
		if !exists {
			continue
		}
		account := accounts[index]
		offset := int(transaction.TimezoneUtcOffset)
		if offset == 0 {
			offset = reconciliationTimezoneOffset
		}
		localTime := time.Unix(transaction.TransactionTime/1000, 0).In(time.FixedZone("local", offset*60))
		localPeriod := localTime.Format("2006-01")
		if localPeriod < startPeriod || localPeriod > endPeriod {
			continue
		}
		posting := data.postingByTx[transaction.TransactionId]
		categoryName := data.categoryNames[transaction.CategoryId]
		if categoryName == "" {
			categoryName = "待分类"
		}
		kind := "支出"
		if posting != nil && strings.Contains(transaction.Comment, "退款") {
			kind = "退款"
		} else if transaction.Type == models.TRANSACTION_DB_TYPE_INCOME {
			kind = "收入"
		} else if transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_OUT || transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_IN {
			kind = "转账"
		}
		channel := "manual"
		source := "手工记录"
		verify := "manual"
		sourceBatch := "手记"
		var batchSeq *int
		if posting != nil {
			channel = sourceKindChannel(posting.SourceKind)
			source = account.Name
			if posting.Group == "merge" {
				source += " · 补证"
			}
			verify = "voucher"
			if seq, exists := data.batchSeq[posting.BatchId]; exists {
				value := int(seq)
				batchSeq = &value
				sourceBatch = fmt.Sprintf("批次 #%d", seq)
			}
		}
		row := &models.ReconciliationWorkspaceRow{
			Id:               strconv.FormatInt(transaction.TransactionId, 10),
			Date:             localTime.Day(),
			Title:            transaction.Comment,
			AccountIndex:     index,
			AccountName:      account.Name,
			Amount:           amount,
			Category:         categoryName,
			Source:           source,
			Description:      transaction.Comment,
			Kind:             kind,
			Channel:          channel,
			Verify:           verify,
			SourceBatch:      sourceBatch,
			BatchSeq:         batchSeq,
			CategoryEdited:   false,
			EditableCategory: transaction.Type != models.TRANSACTION_DB_TYPE_TRANSFER_OUT && transaction.Type != models.TRANSACTION_DB_TYPE_TRANSFER_IN,
			EventId:          0,
		}
		data.rows = append(data.rows, row)
		data.rowsByAccount[transaction.AccountId] = append(data.rowsByAccount[transaction.AccountId], row)
	}
	sort.SliceStable(data.rows, func(i, j int) bool {
		if data.rows[i].Date == data.rows[j].Date {
			return data.rows[i].Id < data.rows[j].Id
		}
		return data.rows[i].Date < data.rows[j].Date
	})
	for accountId := range data.rowsByAccount {
		rows := data.rowsByAccount[accountId]
		sort.SliceStable(rows, func(i, j int) bool {
			if rows[i].Date == rows[j].Date {
				return rows[i].Id < rows[j].Id
			}
			return rows[i].Date < rows[j].Date
		})
	}

	periodStart := period + "-01"
	periodEnd := fmt.Sprintf("%s-%02d", period, data.lastDay)
	ranges := make([]rc.CoverageRange, 0)
	for _, file := range files {
		if file.AccountId <= 0 || file.Status != "ok" || !file.Committed || file.RangeStart == "" || file.RangeEnd == "" {
			continue
		}
		ranges = append(ranges, rc.CoverageRange{AccountId: file.AccountId, Start: file.RangeStart, End: file.RangeEnd, RowCount: int(file.RowCount)})
		name := file.Name
		existing := data.coverageFiles[file.AccountId]
		duplicateName := false
		for _, item := range existing {
			if item == name {
				duplicateName = true
				break
			}
		}
		if !duplicateName {
			data.coverageFiles[file.AccountId] = append(existing, name)
		}
	}
	for _, account := range accounts {
		data.coverage[account.AccountId] = rc.ComputeCoverage(period, account.AccountId, ranges)
	}
	_ = periodStart
	_ = periodEnd
	return data, nil
}

func signedTransactionAmount(transaction *models.Transaction) (int64, bool) {
	if transaction == nil {
		return 0, false
	}
	switch transaction.Type {
	case models.TRANSACTION_DB_TYPE_INCOME:
		return transaction.Amount, true
	case models.TRANSACTION_DB_TYPE_EXPENSE:
		return -transaction.Amount, true
	case models.TRANSACTION_DB_TYPE_TRANSFER_OUT:
		return -transaction.Amount, true
	case models.TRANSACTION_DB_TYPE_TRANSFER_IN:
		return transaction.Amount, true
	default:
		return 0, false
	}
}

func sourceKindChannel(kind string) string {
	switch kind {
	case rc.SourceKindSavings, rc.SourceKindCard:
		return "bank"
	case rc.SourceKindWechat:
		return "wechat"
	case rc.SourceKindAlipay:
		return "alipay"
	default:
		return "manual"
	}
}

func sourceKindLabel(kind string) string {
	switch kind {
	case rc.SourceKindSavings:
		return "储蓄卡流水"
	case rc.SourceKindCard:
		return "信用卡账单"
	case rc.SourceKindWechat:
		return "微信支付账单"
	case rc.SourceKindAlipay:
		return "支付宝账单"
	default:
		return "对账导入"
	}
}

func postingSourceLabels(posting *models.ReconciliationPostedEvent) (channel string, source string) {
	return sourceKindChannel(posting.SourceKind), sourceKindLabel(posting.SourceKind)
}

func (d *workspaceData) metaAccount(account *models.Account) *models.ReconciliationWorkspaceMetaAccount {
	return &models.ReconciliationWorkspaceMetaAccount{
		Index:       d.accountIndex[account.AccountId],
		Id:          strconv.FormatInt(account.AccountId, 10),
		Name:        account.Name,
		Short:       accountShortName(account.Name),
		Kind:        accountKindName(account),
		IsLiability: account.Category.IsLiability(),
	}
}

func (d *workspaceData) accountTransactions(accountId int64) []*models.Transaction {
	result := make([]*models.Transaction, 0)
	for _, transaction := range d.transactions {
		if transaction != nil && transaction.AccountId == accountId {
			result = append(result, transaction)
		}
	}
	return result
}

func (d *workspaceData) currentMonthTransactions(accountId int64) []*models.Transaction {
	result := make([]*models.Transaction, 0)
	for _, transaction := range d.accountTransactions(accountId) {
		offset := int(transaction.TimezoneUtcOffset)
		if offset == 0 {
			offset = reconciliationTimezoneOffset
		}
		day := time.Unix(transaction.TransactionTime/1000, 0).In(time.FixedZone("local", offset*60)).Format("2006-01")
		if day == d.period {
			result = append(result, transaction)
		}
	}
	return result
}

func (d *workspaceData) currentMonthNet(accountId int64) int64 {
	var net int64
	for _, transaction := range d.currentMonthTransactions(accountId) {
		amount, ok := signedTransactionAmount(transaction)
		if ok {
			net += amount
		}
	}
	return net
}

func (d *workspaceData) afterPeriodNet(accountId int64) int64 {
	periodEnd := fmt.Sprintf("%s-%02d", d.period, d.lastDay)
	var net int64
	for _, transaction := range d.accountTransactions(accountId) {
		offset := int(transaction.TimezoneUtcOffset)
		if offset == 0 {
			offset = reconciliationTimezoneOffset
		}
		day := time.Unix(transaction.TransactionTime/1000, 0).In(time.FixedZone("local", offset*60)).Format("2006-01-02")
		if day > periodEnd {
			if amount, ok := signedTransactionAmount(transaction); ok {
				net += amount
			}
		}
	}
	return net
}

// netBeforePeriod sums all ordinary transactions of an account whose local
// booking date is before the first day of the period. Balance modifications are
// not ordinary transactions, so they never appear in this net.
func (d *workspaceData) netBeforePeriod(accountId int64, period string) int64 {
	periodStart := period + "-01"
	var net int64
	for _, transaction := range d.accountTransactions(accountId) {
		offset := int(transaction.TimezoneUtcOffset)
		if offset == 0 {
			offset = reconciliationTimezoneOffset
		}
		day := time.Unix(transaction.TransactionTime/1000, 0).In(time.FixedZone("local", offset*60)).Format("2006-01-02")
		if day >= periodStart {
			continue
		}
		if amount, ok := signedTransactionAmount(transaction); ok {
			net += amount
		}
	}
	return net
}

func nextReconciliationPeriod(period string) string {
	parsed, err := time.Parse("2006-01", period)
	if err != nil {
		return ""
	}
	return parsed.AddDate(0, 1, 0).Format("2006-01")
}

func accountActivationPeriod(account *models.Account, transactions []*models.Transaction) string {
	period := ""
	if account != nil && account.CreatedUnixTime > 0 {
		period = time.Unix(account.CreatedUnixTime, 0).In(cstLocation).Format("2006-01")
	}
	if account == nil {
		return period
	}
	for _, transaction := range transactions {
		if transaction == nil || transaction.AccountId != account.AccountId {
			continue
		}
		offset := int(transaction.TimezoneUtcOffset)
		if offset == 0 {
			offset = reconciliationTimezoneOffset
		}
		transactionPeriod := time.Unix(transaction.TransactionTime/1000, 0).In(time.FixedZone("local", offset*60)).Format("2006-01")
		if period == "" || transactionPeriod < period {
			period = transactionPeriod
		}
	}
	if period == "" {
		period = currentPeriod()
	}
	return period
}

func historyCoverageComplete(accountId int64, activationPeriod string, endPeriod string, ranges []rc.CoverageRange) bool {
	if activationPeriod == "" {
		return false
	}
	if activationPeriod > endPeriod {
		return true
	}
	for period := activationPeriod; period != "" && period <= endPeriod; period = nextReconciliationPeriod(period) {
		coverage := rc.ComputeCoverage(period, accountId, ranges)
		if coverage.Status == "missing" || len(coverage.Gaps) > 0 {
			return false
		}
	}
	return true
}

func (d *workspaceData) coverageRangesForAllFiles() []rc.CoverageRange {
	ranges := make([]rc.CoverageRange, 0)
	for _, file := range d.files {
		if file == nil || file.AccountId <= 0 || file.Status != "ok" || !file.Committed || file.RangeStart == "" || file.RangeEnd == "" {
			continue
		}
		ranges = append(ranges, rc.CoverageRange{AccountId: file.AccountId, Start: file.RangeStart, End: file.RangeEnd, RowCount: int(file.RowCount)})
	}
	return ranges
}

func (d *workspaceData) accountHistoryCoverageComplete(account *models.Account) bool {
	if account == nil {
		return false
	}
	activation := accountActivationPeriod(account, d.transactions)
	return historyCoverageComplete(account.AccountId, activation, d.period, d.coverageRangesForAllFiles())
}

func accountHistoryCoverageCompleteInSession(sess datastore.DatabaseSession, uid int64, account *models.Account, period string) (bool, error) {
	if account == nil {
		return false, nil
	}
	var transactions []*models.Transaction
	if err := sess.Where("uid=? AND deleted=? AND account_id=?", uid, false, account.AccountId).Find(&transactions); err != nil {
		return false, err
	}
	var files []*models.ReconciliationFile
	if err := sess.Where("uid=?", uid).Find(&files); err != nil {
		return false, err
	}
	ranges := make([]rc.CoverageRange, 0)
	for _, file := range files {
		if file == nil || file.AccountId <= 0 || file.Status != "ok" || !file.Committed || file.RangeStart == "" || file.RangeEnd == "" {
			continue
		}
		ranges = append(ranges, rc.CoverageRange{AccountId: file.AccountId, Start: file.RangeStart, End: file.RangeEnd, RowCount: int(file.RowCount)})
	}
	activation := accountActivationPeriod(account, transactions)
	return historyCoverageComplete(account.AccountId, activation, period, ranges), nil
}

func (d *workspaceData) accountRows(accountId int64) []*models.ReconciliationWorkspaceRow {
	return d.rowsByAccount[accountId]
}

func (d *workspaceData) accountAnchor(accountId int64) *int64 {
	return d.anchorForPeriod(accountId, d.period)
}

func (d *workspaceData) anchorForPeriod(accountId int64, period string) *int64 {
	if anchor, exists := d.anchors[baselinePeriodKey(accountId, period)]; exists {
		value := anchor.Amount
		return &value
	}
	return nil
}

func (d *workspaceData) accountBase(accountId int64) *int64 {
	if baseline, exists := d.baselines[baselinePeriodKey(accountId, d.period)]; exists {
		value := baseline.Amount
		return &value
	}
	var latest *models.ReconciliationBaseline
	for _, baseline := range d.baselineList[accountId] {
		if baseline == nil || baseline.Period > d.period {
			continue
		}
		if latest == nil || baseline.Period > latest.Period {
			latest = baseline
		}
	}
	if latest != nil {
		value := latest.Amount
		return &value
	}
	return nil
}

func (d *workspaceData) accountHasPendingReview(accountId int64) bool {
	for _, item := range d.reviewItems {
		if item != nil && item.Pending && item.AccountId == accountId {
			return true
		}
	}
	return false
}

func (d *workspaceData) accountEnd(account *models.Account) *int64 {
	current := account.Balance
	end := current - d.afterPeriodNet(account.AccountId)
	return &end
}

func (d *workspaceData) accountStatusKey(account *models.Account) string {
	coverage := d.coverage[account.AccountId]
	if account.Category == models.ACCOUNT_CATEGORY_INVESTMENT {
		return "principal"
	}
	if len(coverage.Gaps) > 0 || coverage.Status == "missing" {
		return "partial-coverage"
	}
	if d.accountHasPendingReview(account.AccountId) {
		return "blocked"
	}
	anchor := d.accountAnchor(account.AccountId)
	if anchor == nil {
		return "need-voucher"
	}
	base := d.accountBase(account.AccountId)
	if base == nil {
		return "need-baseline"
	}
	end := d.accountEnd(account)
	if end != nil && *end == *anchor {
		return "matches-voucher"
	}
	return "differs"
}

func (s *ReconciliationService) GetWorkspaceMeta(c core.Context, uid int64, period string) (*models.ReconciliationWorkspaceMeta, error) {
	data, err := s.loadWorkspace(c, uid, period)
	if err != nil {
		return nil, err
	}
	meta := &models.ReconciliationWorkspaceMeta{
		Month:    data.month,
		Year:     data.year,
		Period:   data.period,
		Accounts: make([]*models.ReconciliationWorkspaceMetaAccount, 0, len(data.accounts)),
		Products: make([]string, 0),
	}
	for _, account := range data.accounts {
		meta.Accounts = append(meta.Accounts, data.metaAccount(account))
		if account.Category == models.ACCOUNT_CATEGORY_INVESTMENT {
			meta.Products = append(meta.Products, account.Name)
		}
	}
	return meta, nil
}

func (s *ReconciliationService) GetWorkspaceRows(c core.Context, uid int64, period string) ([]*models.ReconciliationWorkspaceRow, error) {
	data, err := s.loadWorkspace(c, uid, period)
	if err != nil {
		return nil, err
	}
	if data.rows == nil {
		return []*models.ReconciliationWorkspaceRow{}, nil
	}
	return data.rows, nil
}

// GetTransactionEvidence returns the read-only multi-source evidence linked to
// one native transaction. Manual or unlinked transactions return an empty list.
func (s *ReconciliationService) GetTransactionEvidence(c core.Context, uid int64, transactionId string) (*models.ReconciliationWorkspaceTransactionEvidenceResult, error) {
	if err := s.ensureReadable(); err != nil {
		return nil, err
	}
	txId, err := strconv.ParseInt(strings.TrimSpace(transactionId), 10, 64)
	if err != nil || txId <= 0 {
		return nil, errs.ErrTransactionIdInvalid
	}
	db := s.UserDataDB(uid)
	transaction := &models.Transaction{}
	has, err := db.NewSession(c).Where("uid=? AND deleted=? AND transaction_id=?", uid, false, txId).Get(transaction)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, errs.ErrTransactionNotFound
	}

	accounts, err := s.getAllAccounts(c, uid)
	if err != nil {
		return nil, err
	}
	accountName := ""
	for _, account := range accounts {
		if account != nil && account.AccountId == transaction.AccountId {
			accountName = account.Name
			break
		}
	}

	var postings []*models.ReconciliationPostedEvent
	if err = db.NewSession(c).Where("uid=?", uid).OrderBy("created_unix_time asc, posted_id asc").Find(&postings); err != nil {
		return nil, err
	}
	var batches []*models.ReconciliationBatch
	if err = db.NewSession(c).Where("uid=?", uid).Find(&batches); err != nil {
		return nil, err
	}
	batchSeq := make(map[string]int32, len(batches))
	for _, batch := range batches {
		if batch != nil {
			batchSeq[batch.BatchId] = batch.Seq
		}
	}
	var files []*models.ReconciliationFile
	if err = db.NewSession(c).Where("uid=?", uid).OrderBy("created_unix_time asc, file_row_id asc").Find(&files); err != nil {
		return nil, err
	}
	fileNames := make(map[string][]string)
	for _, file := range files {
		if file == nil {
			continue
		}
		names := fileNames[file.BatchId]
		duplicate := false
		for _, name := range names {
			if name == file.Name {
				duplicate = true
				break
			}
		}
		if !duplicate {
			fileNames[file.BatchId] = append(names, file.Name)
		}
	}

	result := &models.ReconciliationWorkspaceTransactionEvidenceResult{
		Evidence: make([]*models.ReconciliationWorkspaceTransactionEvidence, 0),
	}
	for _, posting := range postings {
		if posting == nil || !isActivePosting(posting) {
			continue
		}
		ids := parseTransactionIds(posting.TransactionIds)
		matched := false
		related := make([]string, 0, len(ids))
		for _, id := range ids {
			related = append(related, strconv.FormatInt(id, 10))
			if id == txId {
				matched = true
			}
		}
		if !matched {
			continue
		}
		names := fileNames[posting.BatchId]
		if names == nil {
			names = make([]string, 0)
		}
		result.Evidence = append(result.Evidence, &models.ReconciliationWorkspaceTransactionEvidence{
			TransactionId:         strconv.FormatInt(txId, 10),
			EventId:               posting.EventId,
			Group:                 posting.Group,
			SourceKind:            posting.SourceKind,
			Channel:               sourceKindChannel(posting.SourceKind),
			Verify:                "voucher",
			AccountId:             strconv.FormatInt(transaction.AccountId, 10),
			AccountName:           accountName,
			BatchId:               posting.BatchId,
			BatchSeq:              batchSeq[posting.BatchId],
			FileNames:             names,
			ExternalId:            posting.ExternalId,
			RelatedExternalId:     posting.RelatedExternalId,
			Name:                  posting.Name,
			Amount:                posting.Amount,
			RelatedTransactionIds: related,
		})
	}
	return result, nil
}

func (s *ReconciliationService) buildAssetsView(data *workspaceData) *models.ReconciliationWorkspaceAssetsView {
	assets := &models.ReconciliationWorkspaceAssetsView{
		CashAccounts: make([]int, 0),
		CashTotal:    0,
		Complete:     true,
	}
	var cashTotal int64
	var investment *int64
	var investmentTotal int64
	hasInvestment := false
	var debt int64
	hasDebt := false
	for index, account := range data.accounts {
		switch account.Category {
		case models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT, models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT, models.ACCOUNT_CATEGORY_CASH, models.ACCOUNT_CATEGORY_VIRTUAL, models.ACCOUNT_CATEGORY_RECEIVABLES, models.ACCOUNT_CATEGORY_CERTIFICATE_OF_DEPOSIT:
			assets.CashAccounts = append(assets.CashAccounts, index)
			cashTotal += account.Balance
		case models.ACCOUNT_CATEGORY_CREDIT_CARD, models.ACCOUNT_CATEGORY_DEBT:
			hasDebt = true
			debt += -account.Balance
		case models.ACCOUNT_CATEGORY_INVESTMENT:
			hasInvestment = true
			investmentTotal += account.Balance
		}
		if data.accountStatusKey(account) != "matches-voucher" {
			assets.Complete = false
		}
	}
	assets.CashTotal = cashTotal
	if hasDebt {
		assets.Debt = &debt
	}
	if hasInvestment {
		assets.Investment = &investmentTotal
		investment = &investmentTotal
	}
	if len(assets.CashAccounts) > 0 || hasDebt || hasInvestment {
		net := cashTotal
		if investment != nil {
			net += *investment
		}
		if hasDebt {
			net -= debt
		}
		assets.Net = &net
	}
	return assets
}

func (s *ReconciliationService) GetWorkspaceAccounts(c core.Context, uid int64, period string) ([]*models.ReconciliationWorkspaceAccountView, error) {
	data, err := s.loadWorkspace(c, uid, period)
	if err != nil {
		return nil, err
	}
	result := make([]*models.ReconciliationWorkspaceAccountView, 0, len(data.accounts))
	for _, account := range data.accounts {
		view := &models.ReconciliationWorkspaceAccountView{
			ReconciliationWorkspaceMetaAccount: *data.metaAccount(account),
			Net:                                data.currentMonthNet(account.AccountId),
			Current:                            pointerInt64(account.Balance),
			End:                                data.accountEnd(account),
			Anchor:                             data.accountAnchor(account.AccountId),
			Base:                               data.accountBase(account.AccountId),
			StatusKey:                          data.accountStatusKey(account),
			GapCount:                           len(data.coverage[account.AccountId].Gaps),
		}
		result = append(result, view)
	}
	return result, nil
}

func pointerInt64(value int64) *int64 {
	return &value
}

func baselinePeriodKey(accountId int64, period string) string {
	return strconv.FormatInt(accountId, 10) + "|" + period
}

func (s *ReconciliationService) GetWorkspaceCoverage(c core.Context, uid int64, period string) ([]*models.ReconciliationWorkspaceCoverageView, error) {
	data, err := s.loadWorkspace(c, uid, period)
	if err != nil {
		return nil, err
	}
	result := make([]*models.ReconciliationWorkspaceCoverageView, 0)
	for _, account := range data.accounts {
		if account.Category == models.ACCOUNT_CATEGORY_INVESTMENT {
			continue
		}
		coverage := data.coverage[account.AccountId]
		gaps := coverage.Gaps
		if gaps == nil {
			gaps = [][2]int{}
		}
		fileNames := data.coverageFiles[account.AccountId]
		if fileNames == nil {
			fileNames = []string{}
		}
		result = append(result, &models.ReconciliationWorkspaceCoverageView{
			AccountIndex: data.accountIndex[account.AccountId],
			Name:         account.Name,
			Gaps:         gaps,
			FileNames:    fileNames,
		})
	}
	return result, nil
}

func (s *ReconciliationService) buildStatement(data *workspaceData, account *models.Account) *models.ReconciliationWorkspaceStatementView {
	coverage := data.coverage[account.AccountId]
	gaps := coverage.Gaps
	if gaps == nil {
		gaps = [][2]int{}
	}
	cut := 1
	if len(gaps) > 0 {
		cut = gaps[len(gaps)-1][1] + 1
	}
	anchor := data.accountAnchor(account.AccountId)
	base := data.accountBase(account.AccountId)
	end := data.accountEnd(account)
	net := data.currentMonthNet(account.AccountId)
	rows := data.accountRows(account.AccountId)
	statementRows := make([]*models.ReconciliationWorkspaceRow, 0, len(rows))
	for _, row := range rows {
		copied := *row
		statementRows = append(statementRows, &copied)
	}
	var running *int64
	if base != nil {
		value := *base + data.netBeforePeriod(account.AccountId, data.period)
		running = &value
	}
	var plus, minus int64
	for _, row := range statementRows {
		if row.Date >= cut {
			if row.Amount > 0 {
				plus += row.Amount
			} else {
				minus += -row.Amount
			}
		}
		if running != nil {
			*running += row.Amount
			runningCopy := *running
			row.RunningBalance = &runningCopy
		}
	}
	blocked := data.accountHasPendingReview(account.AccountId)
	var calc *int64
	if anchor != nil && cut <= data.lastDay {
		value := *anchor - plus + minus
		calc = &value
	}
	var delta *int64
	if anchor != nil && end != nil {
		value := *anchor - *end
		delta = &value
	}
	var suggestion *int64
	if anchor != nil && len(gaps) == 0 && !blocked && data.accountHistoryCoverageComplete(account) {
		value := *anchor - net - data.netBeforePeriod(account.AccountId, data.period)
		suggestion = &value
	}
	actionKey := "match"
	switch {
	case len(gaps) > 0 || coverage.Status == "missing":
		actionKey = "gap"
	case blocked:
		actionKey = "blocked"
	case anchor == nil:
		actionKey = "need-voucher"
	case base == nil:
		actionKey = "suggest"
	case delta != nil && *delta != 0:
		actionKey = "delta"
	}
	history := make([]*models.ReconciliationWorkspaceOpeningHistory, 0)
	historyRecords := data.baselineHistory[account.AccountId]
	if len(historyRecords) > 0 {
		type historyEntry struct {
			period string
			entry  *models.ReconciliationWorkspaceOpeningHistory
		}
		entries := make([]historyEntry, 0, len(historyRecords))
		coveredPeriods := make(map[string]bool)
		for _, historyRecord := range historyRecords {
			if historyRecord == nil {
				continue
			}
			coveredPeriods[historyRecord.Period] = true
			old := historyRecord.PreviousAmount
			var historyAnchor *int64
			if historyRecord.HasAnchor {
				value := historyRecord.AnchorAmount
				historyAnchor = &value
			} else {
				historyAnchor = data.anchorForPeriod(account.AccountId, historyRecord.Period)
			}
			entries = append(entries, historyEntry{period: historyRecord.Period, entry: &models.ReconciliationWorkspaceOpeningHistory{
				AccountIndex: data.accountIndex[account.AccountId],
				Value:        historyRecord.Amount,
				Old:          &old,
				Reason:       historyRecord.Reason,
				Anchor:       historyAnchor,
			}})
		}
		// Preserve pre-history-table baselines for periods without a new record.
		for _, baseline := range data.baselineList[account.AccountId] {
			if baseline == nil || coveredPeriods[baseline.Period] {
				continue
			}
			entries = append(entries, historyEntry{period: baseline.Period, entry: &models.ReconciliationWorkspaceOpeningHistory{
				AccountIndex: data.accountIndex[account.AccountId],
				Value:        baseline.Amount,
				Old:          nil,
				Reason:       baseline.Reason,
				Anchor:       data.anchorForPeriod(account.AccountId, baseline.Period),
			}})
		}
		sort.SliceStable(entries, func(i, j int) bool {
			return entries[i].period < entries[j].period
		})
		for _, item := range entries {
			history = append(history, item.entry)
		}
	} else {
		accountBaselines := append([]*models.ReconciliationBaseline(nil), data.baselineList[account.AccountId]...)
		sort.SliceStable(accountBaselines, func(i, j int) bool {
			return accountBaselines[i].Period < accountBaselines[j].Period
		})
		var previousBaseline *int64
		for _, baseline := range accountBaselines {
			if baseline == nil {
				continue
			}
			history = append(history, &models.ReconciliationWorkspaceOpeningHistory{
				AccountIndex: data.accountIndex[account.AccountId],
				Value:        baseline.Amount,
				Old:          previousBaseline,
				Reason:       baseline.Reason,
				Anchor:       data.anchorForPeriod(account.AccountId, baseline.Period),
			})
			value := baseline.Amount
			previousBaseline = &value
		}
	}
	afterRows := make([]*models.ReconciliationWorkspaceStatementAfterRow, 0)
	periodEnd := fmt.Sprintf("%s-%02d", data.period, data.lastDay)
	for _, transaction := range data.accountTransactions(account.AccountId) {
		offset := int(transaction.TimezoneUtcOffset)
		if offset == 0 {
			offset = reconciliationTimezoneOffset
		}
		localTime := time.Unix(transaction.TransactionTime/1000, 0).In(time.FixedZone("local", offset*60))
		if localTime.Format("2006-01-02") > periodEnd {
			if amount, ok := signedTransactionAmount(transaction); ok {
				afterRows = append(afterRows, &models.ReconciliationWorkspaceStatementAfterRow{Date: localTime.Day(), Title: transaction.Comment, Amount: amount})
			}
		}
	}
	return &models.ReconciliationWorkspaceStatementView{
		AccountIndex: data.accountIndex[account.AccountId],
		Gaps:         gaps,
		Cut:          cut,
		Anchor:       anchor,
		Base:         base,
		End:          end,
		Current:      pointerInt64(account.Balance),
		Net:          net,
		Plus:         plus,
		Minus:        minus,
		Calc:         calc,
		Delta:        delta,
		Suggestion:   suggestion,
		ActionKey:    actionKey,
		IsLiability:  account.Category.IsLiability(),
		Rows:         statementRows,
		AfterRows:    afterRows,
		History:      history,
	}
}

func (s *ReconciliationService) GetWorkspaceStatements(c core.Context, uid int64, period string) ([]*models.ReconciliationWorkspaceStatementView, error) {
	data, err := s.loadWorkspace(c, uid, period)
	if err != nil {
		return nil, err
	}
	result := make([]*models.ReconciliationWorkspaceStatementView, 0, len(data.accounts))
	for _, account := range data.accounts {
		result = append(result, s.buildStatement(data, account))
	}
	return result, nil
}

func (d *workspaceData) uncategorizedRows() []*models.ReconciliationWorkspaceReviewUncategorized {
	result := make([]*models.ReconciliationWorkspaceReviewUncategorized, 0)
	for index := len(d.transactions) - 1; index >= 0; index-- {
		transaction := d.transactions[index]
		if transaction == nil {
			continue
		}
		if transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_OUT || transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_IN {
			continue
		}
		categoryName := d.categoryNames[transaction.CategoryId]
		if categoryName != "" && categoryName != "待分类" {
			continue
		}
		accountIndex, exists := d.accountIndex[transaction.AccountId]
		if !exists {
			continue
		}
		amount, ok := signedTransactionAmount(transaction)
		if !ok {
			continue
		}
		offset := int(transaction.TimezoneUtcOffset)
		if offset == 0 {
			offset = reconciliationTimezoneOffset
		}
		localTime := time.Unix(transaction.TransactionTime/1000, 0).In(time.FixedZone("local", offset*60))
		source := "手工记录"
		if posting := d.postingByTx[transaction.TransactionId]; posting != nil {
			source = d.accounts[accountIndex].Name
			if posting.Group == "merge" {
				source += " · 补证"
			}
		}
		result = append(result, &models.ReconciliationWorkspaceReviewUncategorized{
			Id:          strconv.FormatInt(transaction.TransactionId, 10),
			Date:        localTime.Day(),
			DateText:    localTime.Format("2006-01-02"),
			Title:       transaction.Comment,
			AccountName: d.accounts[accountIndex].Name,
			Amount:      amount,
			Category:    "待分类",
			Source:      source,
		})
	}
	return result
}

func (s *ReconciliationService) buildReviewView(data *workspaceData) *models.ReconciliationWorkspaceReviewView {
	view := &models.ReconciliationWorkspaceReviewView{
		Conflict: &models.ReconciliationWorkspaceReviewConflict{
			Pending: false,
		},
		Todo:          make([]*models.ReconciliationWorkspaceReviewTodo, 0),
		Uncategorized: make([]*models.ReconciliationWorkspaceReviewUncategorized, 0),
	}
	for index := len(data.reviewItems) - 1; index >= 0; index-- {
		item := data.reviewItems[index]
		if item == nil || !item.Pending {
			continue
		}
		if item.Kind == "conflict" {
			view.Conflict = &models.ReconciliationWorkspaceReviewConflict{
				Pending:    true,
				Decision:   item.Decision,
				EventId:    item.EventId,
				HandAmount: item.HandAmount,
				BillAmount: item.BillAmount,
				Diff:       item.Diff,
			}
			break
		}
	}
	accountNames := make(map[int64]string, len(data.accounts))
	for _, account := range data.accounts {
		if account != nil {
			accountNames[account.AccountId] = account.Name
		}
	}
	for _, item := range data.reviewItems {
		if item == nil || !item.Pending || item.Kind == "conflict" {
			continue
		}
		view.Todo = append(view.Todo, reviewTodoFromItem(item, accountNames[item.AccountId], int(data.batchSeq[item.BatchId]), data.reopened[item.EventId]))
	}
	view.Uncategorized = data.uncategorizedRows()
	return view
}

func (s *ReconciliationService) GetWorkspaceReview(c core.Context, uid int64, period string) (*models.ReconciliationWorkspaceReviewView, error) {
	data, err := s.loadWorkspace(c, uid, period)
	if err != nil {
		return nil, err
	}
	return s.buildReviewView(data), nil
}

func (s *ReconciliationService) GetWorkspaceStats(c core.Context, uid int64, startPeriod string, endPeriod string) (*models.ReconciliationWorkspaceStatsView, error) {
	var data *workspaceData
	var err error
	if startPeriod == "" && endPeriod == "" {
		data, err = s.loadWorkspace(c, uid, "")
	} else {
		data, err = s.loadWorkspaceRange(c, uid, startPeriod, endPeriod)
	}
	if err != nil {
		return nil, err
	}
	return s.buildStatsView(data), nil
}

func (s *ReconciliationService) buildStatsView(data *workspaceData) *models.ReconciliationWorkspaceStatsView {
	stats := &models.ReconciliationWorkspaceStatsView{
		Categories: make([]*models.ReconciliationWorkspaceCategoryStat, 0),
		Assets:     s.buildAssetsView(data),
	}
	categoryTotals := make(map[string]int64)
	var investmentNet int64
	var nonTransferTotal int64
	for _, row := range data.rows {
		if row.Kind == "转账" {
			continue
		}
		nonTransferTotal += row.Amount
		categoryTotals[row.Category] -= row.Amount
	}
	for _, account := range data.accounts {
		if account.Category != models.ACCOUNT_CATEGORY_INVESTMENT {
			continue
		}
		for _, row := range data.rowsByAccount[account.AccountId] {
			investmentNet += row.Amount
		}
	}
	stats.DailyTotal = -nonTransferTotal
	stats.InvestmentNet = investmentNet
	for category, amount := range categoryTotals {
		stats.Categories = append(stats.Categories, &models.ReconciliationWorkspaceCategoryStat{Category: category, Amount: amount})
	}
	sort.Slice(stats.Categories, func(i, j int) bool {
		if stats.Categories[i].Amount == stats.Categories[j].Amount {
			return stats.Categories[i].Category < stats.Categories[j].Category
		}
		return stats.Categories[i].Amount > stats.Categories[j].Amount
	})
	return stats
}

func (s *ReconciliationService) GetWorkspaceOverview(c core.Context, uid int64, period string) (*models.ReconciliationWorkspaceOverviewResult, error) {
	data, err := s.loadWorkspace(c, uid, period)
	if err != nil {
		return nil, err
	}
	pending := false
	todoCount := 0
	for _, item := range data.reviewItems {
		if item != nil && item.Pending {
			pending = true
			todoCount++
		}
	}
	todoCount += len(data.uncategorizedRows())
	return &models.ReconciliationWorkspaceOverviewResult{
		Home: &models.ReconciliationWorkspaceHomeView{
			Assets:    s.buildAssetsView(data),
			TodoCount: todoCount,
		},
		Pending: pending,
	}, nil
}

func (s *ReconciliationService) GetWorkspaceBatches(c core.Context, uid int64) ([]*models.ReconciliationWorkspaceBatchView, error) {
	data, err := s.loadWorkspace(c, uid, "")
	if err != nil {
		return nil, err
	}
	db := s.UserDataDB(uid)
	result := make([]*models.ReconciliationWorkspaceBatchView, 0, len(data.batches))
	for index := len(data.batches) - 1; index >= 0; index-- {
		batch := data.batches[index]
		files := make([]string, 0)
		for _, file := range data.files {
			if file.BatchId == batch.BatchId {
				files = append(files, file.Name)
			}
		}
		view := &models.ReconciliationWorkspaceBatchView{
			Seq:           int(batch.Seq),
			Ids:           make([]int, 0),
			FileNames:     files,
			Counts:        &models.ReconciliationWorkspaceBatchCounts{},
			DoneEvents:    make([]*models.ReconciliationWorkspaceBatchEvent, 0),
			FailEvents:    make([]*models.ReconciliationWorkspaceBatchEvent, 0),
			WaitEvents:    make([]*models.ReconciliationWorkspaceBatchEvent, 0),
			RemovedEvents: make([]*models.ReconciliationWorkspaceBatchEvent, 0),
		}
		command := &models.ReconciliationCommandRecord{}
		has, commandErr := db.NewSession(c).Where("uid=? AND batch_id=?", uid, batch.BatchId).OrderBy("created_unix_time desc").Limit(1).Get(command)
		if commandErr != nil {
			return nil, commandErr
		}
		names := make(map[string]string)
		previewRecord := &models.ReconciliationPreview{}
		hasPreview, previewErr := db.NewSession(c).Where("uid=? AND batch_id=?", uid, batch.BatchId).OrderBy("rev desc").Limit(1).Get(previewRecord)
		if previewErr != nil {
			return nil, previewErr
		}
		if hasPreview {
			var eventRecords []*models.ReconciliationEvent
			if findErr := db.NewSession(c).Where("uid=? AND batch_id=? AND rev=?", uid, batch.BatchId, previewRecord.Rev).Find(&eventRecords); findErr != nil {
				return nil, findErr
			}
			for _, eventRecord := range eventRecords {
				if eventRecord != nil {
					names[eventRecord.EventId] = eventRecord.Name
				}
			}
			preview := &models.ReconciliationPreviewResponse{}
			if json.Unmarshal([]byte(previewRecord.Data), preview) == nil {
				for _, event := range preview.Events {
					if event != nil && names[event.EventId] == "" {
						names[event.EventId] = event.Name
					}
				}
			}
		}
		var postings []*models.ReconciliationPostedEvent
		if postingsErr := db.NewSession(c).Where("uid=? AND batch_id=?", uid, batch.BatchId).Find(&postings); postingsErr != nil {
			return nil, postingsErr
		}
		postingByEvent := make(map[string]*models.ReconciliationPostedEvent)
		for _, posting := range postings {
			if posting != nil {
				postingByEvent[posting.EventId] = posting
			}
		}
		if has && command.Items != "" {
			items := make([]*models.ReconciliationCommandItem, 0)
			if json.Unmarshal([]byte(command.Items), &items) == nil {
				for itemIndex, item := range items {
					if item == nil {
						continue
					}
					name := names[item.EventId]
					if name == "" {
						name = item.EventId
					}
					event := &models.ReconciliationWorkspaceBatchEvent{Index: itemIndex, Name: name}
					switch item.State {
					case "succeeded":
						posting := postingByEvent[item.EventId]
						if posting != nil && postingStatus(posting) == "undone" {
							view.RemovedEvents = append(view.RemovedEvents, event)
						} else if posting != nil && postingStatus(posting) == "reopened" {
							view.WaitEvents = append(view.WaitEvents, event)
						} else {
							view.DoneEvents = append(view.DoneEvents, event)
							view.Ids = append(view.Ids, itemIndex)
						}
					case "failed":
						view.FailEvents = append(view.FailEvents, event)
					case "waiting", "queued", "running":
						view.WaitEvents = append(view.WaitEvents, event)
					default:
						view.RemovedEvents = append(view.RemovedEvents, event)
					}
				}
			}
		}
		view.Counts.Done = len(view.DoneEvents)
		view.Counts.Fail = len(view.FailEvents)
		view.Counts.Wait = len(view.WaitEvents)
		view.Counts.Removed = len(view.RemovedEvents)
		for _, posting := range postings {
			if !isActivePosting(posting) {
				continue
			}
			if posting.Group == "new" {
				view.NewRows++
			} else if posting.Group == "merge" {
				view.MergeCount++
			}
		}
		result = append(result, view)
	}
	return result, nil
}

func (s *ReconciliationService) GetWorkspaceInvest(c core.Context, uid int64) (*models.ReconciliationWorkspaceInvestView, error) {
	data, err := s.loadWorkspace(c, uid, "")
	if err != nil {
		return nil, err
	}
	view := &models.ReconciliationWorkspaceInvestView{
		Products: make([]string, 0),
		Values:   make([]*int64, 0),
		Versions: make([][]*int64, 0),
		Plans:    make([]*models.ReconciliationWorkspacePlan, 0),
		Others:   make([]*models.ReconciliationWorkspaceOtherPlan, 0),
		Execution: &models.ReconciliationWorkspaceInvestExecution{
			Alloc: make([]float64, 0),
		},
	}
	for _, account := range data.accounts {
		if account.Category == models.ACCOUNT_CATEGORY_INVESTMENT {
			view.Products = append(view.Products, account.Name)
		}
	}
	if raw, exists, err := s.getSetting(c, uid, "invest:values"); err == nil && exists {
		_ = json.Unmarshal([]byte(raw), &view.Values)
	}
	if raw, exists, err := s.getSetting(c, uid, "invest:versions"); err == nil && exists {
		_ = json.Unmarshal([]byte(raw), &view.Versions)
	}
	if raw, exists, err := s.getSetting(c, uid, "invest:plans"); err == nil && exists {
		_ = json.Unmarshal([]byte(raw), &view.Plans)
	}
	if raw, exists, err := s.getSetting(c, uid, "invest:others"); err == nil && exists {
		_ = json.Unmarshal([]byte(raw), &view.Others)
	}
	if raw, exists, err := s.getSetting(c, uid, "invest:planNote"); err == nil && exists {
		view.PlanNote = raw
	}
	if raw, exists, err := s.getSetting(c, uid, "invest:alloc"); err == nil && exists {
		_ = json.Unmarshal([]byte(raw), &view.Execution.Alloc)
	}
	return view, nil
}

func (s *ReconciliationService) GetWorkspaceSettings(c core.Context, uid int64) (*models.ReconciliationWorkspaceSettingsView, error) {
	data, err := s.loadWorkspace(c, uid, "")
	if err != nil {
		return nil, err
	}
	view := &models.ReconciliationWorkspaceSettingsView{
		Bindings: make([]*models.ReconciliationWorkspaceBinding, 0),
		ThirdParty: &models.ReconciliationWorkspaceThirdParty{
			Label:  "第三方存管 · 唯一券商",
			Broker: "中信建投",
		},
		Rules: make([]*models.ReconciliationWorkspaceRule, 0),
	}
	labels := []struct{ kind, label string }{
		{rc.SourceKindSavings, sourceKindLabel(rc.SourceKindSavings)},
		{rc.SourceKindCard, sourceKindLabel(rc.SourceKindCard)},
		{rc.SourceKindWechat, sourceKindLabel(rc.SourceKindWechat)},
		{rc.SourceKindAlipay, sourceKindLabel(rc.SourceKindAlipay)},
	}
	for _, item := range labels {
		if raw, exists, settingErr := s.getSetting(c, uid, "binding:"+item.kind); settingErr == nil && exists {
			if id, parseErr := strconv.ParseInt(raw, 10, 64); parseErr == nil {
				for _, account := range data.accounts {
					if account.AccountId == id {
						view.Bindings = append(view.Bindings, &models.ReconciliationWorkspaceBinding{Label: item.label, Value: account.Name})
						break
					}
				}
			}
		}
	}
	var rules []*models.ReconciliationRule
	if ruleErr := s.UserDataDB(uid).NewSession(c).Where("uid=? AND enabled=?", uid, true).OrderBy("created_unix_time asc").Find(&rules); ruleErr != nil {
		return nil, ruleErr
	}
	for _, rule := range rules {
		view.Rules = append(view.Rules, &models.ReconciliationWorkspaceRule{Merchant: rule.Merchant, Category: rule.Category})
	}
	if raw, exists, settingErr := s.getSetting(c, uid, "thirdPartyBound"); settingErr == nil && exists && raw == "1" {
		view.ThirdParty.Bound = true
		value := "中信建投 · 已确认"
		view.ThirdParty.Value = &value
	}
	if raw, exists, settingErr := s.getSetting(c, uid, "modelSuggestionOff"); settingErr == nil && exists && raw == "1" {
		view.ModelSuggestionOff = true
	}
	return view, nil
}

func findAccountById(accounts []*models.Account, accountId int64) *models.Account {
	for _, account := range accounts {
		if account != nil && account.AccountId == accountId {
			return account
		}
	}
	return nil
}

// SetAnchor saves the closing voucher of an account for a period.
func (s *ReconciliationService) SetAnchor(c core.Context, uid int64, req *models.ReconciliationAnchorRequest) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	if !rc.IsValidPeriod(req.Period) {
		return false, errs.ErrReconciliationPeriodInvalid
	}
	accountId, err := parseAccountId(req.AccountId)
	if err != nil {
		return false, errs.ErrReconciliationAccountNotFound
	}
	accounts, err := s.getAllAccounts(c, uid)
	if err != nil {
		return false, err
	}
	if findAccountById(accounts, accountId) == nil {
		return false, errs.ErrReconciliationAccountNotFound
	}
	amount, err := rc.ParseAmountMinor(req.Amount)
	if err != nil {
		return false, errs.ErrReconciliationAmountInvalid
	}
	db := s.UserDataDB(uid)
	existing := &models.ReconciliationAnchor{}
	has, err := db.NewSession(c).Where("uid=? AND account_id=? AND period=?", uid, accountId, req.Period).Get(existing)
	if err != nil {
		return false, err
	}
	now := s.now()
	if has {
		existing.Amount = amount
		existing.UpdatedUnixTime = now
		_, err = db.NewSession(c).Cols("amount", "updated_unix_time").Where("uid=? AND anchor_id=?", uid, existing.AnchorId).Update(existing)
		return err == nil, err
	}
	anchor := &models.ReconciliationAnchor{
		AnchorId:        s.generateId("anchor"),
		Uid:             uid,
		AccountId:       accountId,
		Period:          req.Period,
		Amount:          amount,
		CreatedUnixTime: now,
		UpdatedUnixTime: now,
	}
	_, err = db.NewSession(c).Insert(anchor)
	return err == nil, err
}

func (s *ReconciliationService) openingPreview(c core.Context, uid int64, accountId int64, period string) (*models.ReconciliationOpeningPreview, error) {
	if !rc.IsValidPeriod(period) {
		return nil, errs.ErrReconciliationPeriodInvalid
	}
	data, err := s.loadWorkspace(c, uid, period)
	if err != nil {
		return nil, err
	}
	account := findAccountById(data.accounts, accountId)
	if account == nil {
		return nil, errs.ErrReconciliationAccountNotFound
	}
	ranges := s.coverageRangesForAccount(c, uid, accountId)
	coverage := rc.ComputeCoverage(period, accountId, ranges)
	if len(coverage.Gaps) > 0 || coverage.Status == "missing" {
		return nil, errs.ErrReconciliationBlocked
	}
	activationPeriod := accountActivationPeriod(account, data.transactions)
	if !historyCoverageComplete(accountId, activationPeriod, period, ranges) {
		return nil, errs.ErrReconciliationBlocked
	}
	if data.accountHasPendingReview(accountId) {
		return nil, errs.ErrReconciliationBlocked
	}
	anchor := data.accountAnchor(accountId)
	if anchor == nil {
		return nil, errs.ErrReconciliationBlocked
	}
	net := data.currentMonthNet(accountId)
	suggestion := *anchor - net - data.netBeforePeriod(accountId, period)
	base := data.accountBase(accountId)
	end := data.accountEnd(account)
	current := account.Balance
	affectedRows := len(data.accountRows(accountId))
	preview := &models.ReconciliationOpeningPreview{
		AccountId:    strconv.FormatInt(accountId, 10),
		Period:       period,
		Base:         base,
		Suggestion:   suggestion,
		Calc:         &suggestion,
		Cut:          1,
		Gaps:         coverage.Gaps,
		Anchor:       anchor,
		End:          end,
		Current:      &current,
		AffectedRows: affectedRows,
	}
	baselineRows, baselineErr := queryNativeBaselineRows(s.UserDataDB(uid).NewSession(c), uid, accountId)
	if baselineErr != nil {
		return nil, baselineErr
	}
	preview.NativeBaselineFingerprint = nativeBaselineFingerprint(account, baselineRows)
	if preview.Gaps == nil {
		preview.Gaps = [][2]int{}
	}
	preview.PreviewVersion = openingPreviewVersion(preview)
	return preview, nil
}

// openingPreviewVersionInSession recomputes the version-bearing opening state
// from the current transaction session. ConfirmOpening uses it so concurrent
// date/category/amount edits that leave the account balance unchanged still
// invalidate a stale proposal.
func (s *ReconciliationService) openingPreviewVersionInSession(sess datastore.DatabaseSession, uid int64, account *models.Account, period string) (string, error) {
	if account == nil {
		return "", errs.ErrReconciliationAccountNotFound
	}
	var transactions []*models.Transaction
	if err := sess.Where("uid=? AND deleted=? AND account_id=?", uid, false, account.AccountId).Find(&transactions); err != nil {
		return "", err
	}
	periodStart := period + "-01"
	nextPeriod := nextReconciliationPeriod(period)
	var currentMonthNet, priorNet, afterPeriodNet int64
	affectedRows := 0
	for _, transaction := range transactions {
		if transaction == nil {
			continue
		}
		offset := int(transaction.TimezoneUtcOffset)
		if offset == 0 {
			offset = reconciliationTimezoneOffset
		}
		day := time.Unix(transaction.TransactionTime/1000, 0).In(time.FixedZone("local", offset*60)).Format("2006-01-02")
		amount, ok := signedTransactionAmount(transaction)
		if !ok {
			continue
		}
		if day < periodStart {
			priorNet += amount
			continue
		}
		if nextPeriod != "" && day >= nextPeriod+"-01" {
			afterPeriodNet += amount
			continue
		}
		currentMonthNet += amount
		affectedRows++
	}
	anchor := &models.ReconciliationAnchor{}
	hasAnchor, err := sess.Where("uid=? AND account_id=? AND period=?", uid, account.AccountId, period).Get(anchor)
	if err != nil {
		return "", err
	}
	var anchorValue *int64
	suggestion := int64(0)
	if hasAnchor {
		value := anchor.Amount
		anchorValue = &value
		suggestion = value - currentMonthNet - priorNet
	}
	baseline := &models.ReconciliationBaseline{}
	hasBaseline, err := sess.Where("uid=? AND account_id=? AND period<=?", uid, account.AccountId, period).OrderBy("period desc").Limit(1).Get(baseline)
	if err != nil {
		return "", err
	}
	var base *int64
	if hasBaseline {
		value := baseline.Amount
		base = &value
	}
	current := account.Balance
	end := current - afterPeriodNet
	baselineRows, err := queryNativeBaselineRows(sess, uid, account.AccountId)
	if err != nil {
		return "", err
	}
	preview := &models.ReconciliationOpeningPreview{
		AccountId:                 strconv.FormatInt(account.AccountId, 10),
		Period:                    period,
		Base:                      base,
		Suggestion:                suggestion,
		Anchor:                    anchorValue,
		End:                       &end,
		Current:                   &current,
		AffectedRows:              affectedRows,
		NativeBaselineFingerprint: nativeBaselineFingerprint(account, baselineRows),
	}
	return openingPreviewVersion(preview), nil
}

func (s *ReconciliationService) coverageRangesForAccount(c core.Context, uid int64, accountId int64) []rc.CoverageRange {
	files, err := s.getAllFiles(c, uid)
	if err != nil {
		return nil
	}
	ranges := make([]rc.CoverageRange, 0)
	for _, file := range files {
		if file.AccountId != accountId || file.Status != "ok" || !file.Committed || file.RangeStart == "" || file.RangeEnd == "" {
			continue
		}
		ranges = append(ranges, rc.CoverageRange{AccountId: file.AccountId, Start: file.RangeStart, End: file.RangeEnd, RowCount: int(file.RowCount)})
	}
	return ranges
}

func openingPreviewVersion(preview *models.ReconciliationOpeningPreview) string {
	payload := fmt.Sprintf("%s|%s|%d|%d|%d|%d|%d|%d|%s", preview.AccountId, preview.Period, derefInt64(preview.Base), preview.Suggestion, derefInt64(preview.Anchor), derefInt64(preview.End), derefInt64(preview.Current), preview.AffectedRows, preview.NativeBaselineFingerprint)
	sum := reconcileSha256([]byte(payload))
	return "v" + sum[:16]
}

func queryNativeBaselineRows(sess datastore.DatabaseSession, uid int64, accountId int64) ([]*models.Transaction, error) {
	var rows []*models.Transaction
	err := sess.Where("uid=? AND deleted=? AND account_id=? AND type=?",
		uid, false, accountId, models.TRANSACTION_DB_TYPE_MODIFY_BALANCE).
		OrderBy("transaction_id asc").Find(&rows)
	return rows, err
}

func nativeBaselineFingerprint(account *models.Account, rows []*models.Transaction) string {
	if account == nil {
		return ""
	}
	parts := []string{
		strconv.FormatInt(account.AccountId, 10),
		strconv.FormatInt(account.Balance, 10),
		strconv.FormatInt(account.UpdatedUnixTime, 10),
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		parts = append(parts,
			strconv.FormatInt(row.TransactionId, 10),
			strconv.FormatInt(row.Amount, 10),
			strconv.FormatInt(row.RelatedAccountAmount, 10),
			strconv.FormatInt(row.UpdatedUnixTime, 10))
	}
	return reconcileSha256([]byte(strings.Join(parts, "|")))
}

func derefInt64(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

// PreviewOpening returns the derived opening baseline preview for an account/period.
func (s *ReconciliationService) PreviewOpening(c core.Context, uid int64, req *models.ReconciliationOpeningPreviewRequest) (*models.ReconciliationOpeningPreview, error) {
	if err := s.ensureReadable(); err != nil {
		return nil, err
	}
	accountId, err := parseAccountId(req.AccountId)
	if err != nil {
		return nil, errs.ErrReconciliationAccountNotFound
	}
	return s.openingPreview(c, uid, accountId, req.Period)
}

// ConfirmOpening confirms an opening baseline after validating the preview version.
func (s *ReconciliationService) ConfirmOpening(c core.Context, uid int64, req *models.ReconciliationOpeningConfirmRequest) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	req.RequestId = strings.TrimSpace(req.RequestId)
	if req.RequestId == "" {
		return false, errs.ErrIncompleteOrIncorrectSubmission
	}
	accountId, err := parseAccountId(req.AccountId)
	if err != nil {
		return false, errs.ErrReconciliationAccountNotFound
	}
	// Native transaction writers take the same per-account lock; hold it
	// through the final confirmation transaction.
	unlockAccount := lockReconciliationAccounts(uid, accountId)
	defer unlockAccount()
	requestHash := reconcileSha256([]byte(fmt.Sprintf("%d|%s|%s|%d", accountId, req.Period, req.PreviewVersion, req.Baseline)))
	if used, usedErr := s.requestIdUsedByOtherOperation(c, uid, req.RequestId, "opening-request:"); usedErr != nil {
		return false, usedErr
	} else if used {
		return false, errs.ErrReconciliationRequestConflict
	}
	if raw, exists, settingErr := s.getSetting(c, uid, "opening-request:"+req.RequestId); settingErr == nil && exists {
		if raw != requestHash {
			return false, errs.ErrReconciliationRequestConflict
		}
		return true, nil
	}
	preview, err := s.openingPreview(c, uid, accountId, req.Period)
	if err != nil {
		return false, err
	}
	if preview.PreviewVersion != req.PreviewVersion {
		return false, errs.ErrReconciliationPreviewStale
	}
	db := s.UserDataDB(uid)
	now := s.now()
	err = db.DoTransaction(c, func(sess datastore.DatabaseSession) error {
		// Serialize opening correction per account even across service instances.
		// Native transaction writers take the same database row lock.
		if lockErr := lockReconciliationAccountRowsInSession(sess, uid, []int64{accountId}, now, supportsReconciliationRowLocking()); lockErr != nil {
			return lockErr
		}
		account := &models.Account{}
		hasAccount, accountErr := sess.Where("uid=? AND deleted=? AND account_id=?", uid, false, accountId).Get(account)
		if accountErr != nil {
			return accountErr
		}
		if !hasAccount || account.Hidden || account.Type != models.ACCOUNT_TYPE_SINGLE_ACCOUNT {
			return errs.ErrReconciliationConflict
		}
		var balanceRows []*models.Transaction
		if balanceErr := sess.Where("uid=? AND deleted=? AND account_id=? AND type=?",
			uid, false, accountId, models.TRANSACTION_DB_TYPE_MODIFY_BALANCE).Find(&balanceRows); balanceErr != nil {
			return balanceErr
		}
		if len(balanceRows) > 1 {
			return errs.ErrReconciliationConflict
		}
		if nativeBaselineFingerprint(account, balanceRows) != preview.NativeBaselineFingerprint {
			return errs.ErrReconciliationPreviewStale
		}
		recomputedVersion, versionErr := s.openingPreviewVersionInSession(sess, uid, account, req.Period)
		if versionErr != nil {
			return versionErr
		}
		if recomputedVersion != req.PreviewVersion {
			return errs.ErrReconciliationPreviewStale
		}
		coverageComplete, coverageErr := accountHistoryCoverageCompleteInSession(sess, uid, account, req.Period)
		if coverageErr != nil {
			return coverageErr
		}
		if !coverageComplete {
			return errs.ErrReconciliationBlocked
		}
		var baselineRow *models.Transaction
		oldContribution := int64(0)
		if len(balanceRows) == 1 {
			baselineRow = balanceRows[0]
			oldContribution = baselineRow.RelatedAccountAmount
			if oldContribution == 0 && baselineRow.Amount != 0 {
				oldContribution = baselineRow.Amount
			}
			earlierCount, countErr := sess.Where("uid=? AND deleted=? AND account_id=? AND type<>? AND transaction_time<?",
				uid, false, accountId, models.TRANSACTION_DB_TYPE_MODIFY_BALANCE, baselineRow.TransactionTime).Count(&models.Transaction{})
			if countErr != nil {
				return countErr
			}
			if earlierCount > 0 {
				return errs.ErrReconciliationConflict
			}
			baselineRow.Amount = req.Baseline
			baselineRow.RelatedAccountAmount = req.Baseline
			baselineRow.RelatedAccountId = accountId
			baselineRow.UpdatedUnixTime = now
			updatedRows, updateErr := sess.Cols("amount", "related_account_amount", "related_account_id", "updated_unix_time").
				Where("uid=? AND transaction_id=? AND deleted=?", uid, baselineRow.TransactionId, false).Update(baselineRow)
			if updateErr != nil {
				return updateErr
			}
			if updatedRows != 1 {
				return errs.ErrReconciliationConflict
			}
		} else {
			earliest := &models.Transaction{}
			hasEarliest, earliestErr := sess.Where("uid=? AND deleted=? AND account_id=? AND type<>?",
				uid, false, accountId, models.TRANSACTION_DB_TYPE_MODIFY_BALANCE).OrderBy("transaction_time asc").Limit(1).Get(earliest)
			if earliestErr != nil {
				return earliestErr
			}
			transactionTime := account.CreatedUnixTime * 1000
			offset := int16(reconciliationTimezoneOffset)
			if hasEarliest {
				transactionTime = earliest.TransactionTime - 1
				if earliest.TimezoneUtcOffset != 0 {
					offset = earliest.TimezoneUtcOffset
				}
			}
			if transactionTime <= 0 {
				transactionTime = now * 1000
			}
			for {
				collisions, countErr := sess.Where("uid=? AND transaction_time=?", uid, transactionTime).Count(&models.Transaction{})
				if countErr != nil {
					return countErr
				}
				if collisions == 0 {
					break
				}
				transactionTime--
				if transactionTime <= 0 {
					return errs.ErrReconciliationConflict
				}
			}
			transactionId := s.GenerateUuid(uuid.UUID_TYPE_TRANSACTION)
			if transactionId <= 0 {
				return errs.ErrSystemIsBusy
			}
			newBaselineRow := &models.Transaction{
				TransactionId:        transactionId,
				Uid:                  uid,
				Deleted:              false,
				Type:                 models.TRANSACTION_DB_TYPE_MODIFY_BALANCE,
				CategoryId:           0,
				AccountId:            accountId,
				TransactionTime:      transactionTime,
				TimezoneUtcOffset:    offset,
				Amount:               req.Baseline,
				RelatedAccountId:     accountId,
				RelatedAccountAmount: req.Baseline,
				Comment:              "期初余额",
				CreatedUnixTime:      now,
				UpdatedUnixTime:      now,
			}
			if _, insertErr := sess.Insert(newBaselineRow); insertErr != nil {
				return insertErr
			}
		}
		delta := req.Baseline - oldContribution
		if delta != 0 {
			account.UpdatedUnixTime = now
			updated, updateBalanceErr := Transactions.updateAccountBalance(sess, account, delta)
			if updateBalanceErr != nil {
				return updateBalanceErr
			}
			if updated < 1 {
				return errs.ErrReconciliationConflict
			}
		}
		existing := &models.ReconciliationBaseline{}
		has, baselineErr := sess.Where("uid=? AND account_id=? AND period=?", uid, accountId, req.Period).Get(existing)
		if baselineErr != nil {
			return baselineErr
		}
		if has {
			existing.Amount = req.Baseline
			existing.Reason = truncateRunes(req.Reason, 512)
			existing.UpdatedUnixTime = now
			if _, updateErr := sess.Cols("amount", "reason", "updated_unix_time").Where("uid=? AND baseline_id=?", uid, existing.BaselineId).Update(existing); updateErr != nil {
				return updateErr
			}
		} else {
			baseline := &models.ReconciliationBaseline{
				BaselineId:      s.generateId("baseline"),
				Uid:             uid,
				AccountId:       accountId,
				Period:          req.Period,
				Amount:          req.Baseline,
				Reason:          truncateRunes(req.Reason, 512),
				CreatedUnixTime: now,
				UpdatedUnixTime: now,
			}
			if _, insertErr := sess.Insert(baseline); insertErr != nil {
				return insertErr
			}
		}
		historyRecord := &models.ReconciliationBaselineHistory{
			HistoryId:       s.generateId("baseline-history"),
			Uid:             uid,
			AccountId:       accountId,
			Period:          req.Period,
			Amount:          req.Baseline,
			PreviousAmount:  oldContribution,
			AnchorAmount:    derefInt64(preview.Anchor),
			HasAnchor:       preview.Anchor != nil,
			Reason:          truncateRunes(req.Reason, 512),
			CreatedUnixTime: now,
		}
		if _, historyErr := sess.Insert(historyRecord); historyErr != nil {
			return historyErr
		}
		return s.saveSettingInSession(sess, uid, "opening-request:"+req.RequestId, requestHash, now)
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

// ResolveEvent applies a review decision (fix/keep/resume/retry) to a pending event.
func (s *ReconciliationService) ResolveEvent(c core.Context, uid int64, req *models.ReconciliationResolveEventRequest) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	action := strings.TrimSpace(req.Action)
	if action != "fix" && action != "keep" && action != "resume" && action != "retry" {
		return false, errs.ErrParameterInvalid
	}
	db := s.UserDataDB(uid)
	item := &models.ReconciliationReviewItem{}
	has, err := db.NewSession(c).Where("uid=? AND event_id=?", uid, req.EventId).Get(item)
	if err != nil {
		return false, err
	}
	if !has && req.EventIndex != nil {
		has, err = db.NewSession(c).Where("uid=? AND event_index=? AND pending=?", uid, *req.EventIndex, true).Get(item)
		if err != nil {
			return false, err
		}
	}
	if !has {
		return false, errs.ErrReconciliationEventNotFound
	}
	if (action == "fix" || action == "keep") && item.Kind != "conflict" {
		// A question event must be resolved explicitly through the review
		// decision endpoint. Legacy fix/keep must never silently clear a
		// pending question without posting or recording a real decision.
		return false, errs.ErrReconciliationConflict
	}
	if action == "resume" || action == "retry" {
		if item.Kind == "deferred" {
			if !item.Pending {
				return false, errs.ErrReconciliationConflict
			}
			if resumeErr := s.resumeDeferredEvent(c, uid, item); resumeErr != nil {
				return false, resumeErr
			}
			item.Pending = false
			item.Decision = action
			item.UpdatedUnixTime = s.now()
			_, err = db.NewSession(c).Cols("pending", "decision", "updated_unix_time").Where("uid=? AND item_row_id=?", uid, item.ItemRowId).Update(item)
			return err == nil, err
		}
		posting := &models.ReconciliationPostedEvent{}
		hasPosting, postingErr := db.NewSession(c).Where("uid=? AND event_id=?", uid, item.EventId).Get(posting)
		if postingErr != nil {
			return false, postingErr
		}
		if !hasPosting || postingStatus(posting) != "reopened" {
			// Only an explicitly reopened posting or a deferred event can be
			// resumed. Unresolved funding/competition questions must not be
			// cleared without a real posting.
			return false, errs.ErrReconciliationConflict
		}
		event := previewEventFromPosting(posting)
		if err := s.validateRefundPosting(c, uid, event, posting.PostedId); err != nil {
			return false, err
		}
		if _, _, processErr := s.processEvent(c, uid, posting.BatchId, event); processErr != nil {
			return false, processErr
		}
	}
	if action == "fix" && item.Kind == "conflict" && item.TransactionId > 0 {
		transaction := &models.Transaction{}
		txHas, txErr := db.NewSession(c).Where("uid=? AND deleted=? AND transaction_id=?", uid, false, item.TransactionId).Get(transaction)
		if txErr != nil {
			return false, txErr
		}
		if !txHas {
			return false, errs.ErrTransactionNotFound
		}
		if item.BillAmount < 0 {
			transaction.Type = models.TRANSACTION_DB_TYPE_EXPENSE
			transaction.Amount = -item.BillAmount
		} else if item.BillAmount > 0 {
			transaction.Type = models.TRANSACTION_DB_TYPE_INCOME
			transaction.Amount = item.BillAmount
		}
		if err = Transactions.ModifyTransaction(c, transaction, false, 0, nil, nil, nil, nil); err != nil {
			return false, err
		}
	}
	item.Pending = false
	item.Decision = action
	item.UpdatedUnixTime = s.now()
	_, err = db.NewSession(c).Cols("pending", "decision", "updated_unix_time").Where("uid=? AND item_row_id=?", uid, item.ItemRowId).Update(item)
	return err == nil, err
}

func (s *ReconciliationService) validateRefundPosting(c core.Context, uid int64, event *models.ReconciliationPreviewEvent, ownPostedId string) error {
	if event == nil || !event.IsRefund || event.DependsOn == "" {
		return nil
	}
	db := s.UserDataDB(uid)
	original := &models.ReconciliationPostedEvent{}
	hasOriginal, err := db.NewSession(c).Where("uid=? AND event_id=?", uid, event.DependsOn).Get(original)
	if err != nil {
		return err
	}
	if !hasOriginal || !isActivePosting(original) {
		return errs.ErrReconciliationConflict
	}
	var activeRefunds []*models.ReconciliationPostedEvent
	if err = db.NewSession(c).Where("uid=? AND refund_of_event_id=?", uid, event.DependsOn).Find(&activeRefunds); err != nil {
		return err
	}
	var refunded int64
	for _, refund := range activeRefunds {
		if refund != nil && isActivePosting(refund) && (ownPostedId == "" || refund.PostedId != ownPostedId) {
			refunded += absMinor(refund.Amount)
		}
	}
	if refunded+absMinor(event.Amount) > absMinor(original.Amount) {
		return errs.ErrReconciliationConflict
	}
	return nil
}

func (s *ReconciliationService) resumeDeferredEvent(c core.Context, uid int64, item *models.ReconciliationReviewItem) error {
	if item == nil || item.BatchId == "" || item.Rev <= 0 {
		return errs.ErrReconciliationConflict
	}
	preview, err := s.loadPreviewRevision(c, uid, item.BatchId, item.Rev)
	if err != nil {
		return errs.ErrReconciliationConflict
	}
	var event *models.ReconciliationPreviewEvent
	for _, candidate := range preview.Events {
		if candidate != nil && candidate.EventId == item.EventId {
			event = candidate
			break
		}
	}
	if event == nil || !event.Selectable || (event.Group != rc.GroupNew && event.Group != rc.GroupMerge) {
		return errs.ErrReconciliationConflict
	}
	if err = s.validateRefundPosting(c, uid, event, ""); err != nil {
		return err
	}
	if event.DependsOn != "" {
		dep := &models.ReconciliationPostedEvent{}
		has, depErr := s.UserDataDB(uid).NewSession(c).Where("uid=? AND event_id=?", uid, event.DependsOn).Get(dep)
		if depErr != nil {
			return depErr
		}
		if !has || !isActivePosting(dep) {
			return errs.ErrReconciliationConflict
		}
	}
	if _, _, err = s.processEvent(c, uid, item.BatchId, event); err != nil {
		return err
	}
	return nil
}

// RetryReview is a placeholder for retrying failed pending events; the current import
// pipeline creates pending items only for decisions, not for retryable write failures.
func (s *ReconciliationService) RetryReview(c core.Context, uid int64) (bool, error) {
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	return true, nil
}

// EditCategory updates the category of native transactions and optionally saves a merchant rule.
func (s *ReconciliationService) EditCategory(c core.Context, uid int64, req *models.ReconciliationCategoryRequest) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	if strings.TrimSpace(req.Category) == "" || len(req.TransactionIds) == 0 {
		return false, errs.ErrIncompleteOrIncorrectSubmission
	}
	transactionIds := make([]int64, 0, len(req.TransactionIds))
	for _, idText := range req.TransactionIds {
		id, err := strconv.ParseInt(strings.TrimSpace(idText), 10, 64)
		if err != nil || id <= 0 {
			return false, errs.ErrTransactionIdInvalid
		}
		transactionIds = append(transactionIds, id)
	}
	transactionIds = utilsUniqueInt64(transactionIds)
	categories, err := s.getAllCategories(c, uid)
	if err != nil {
		return false, err
	}
	resolved := make(map[int64][]int64)
	for _, id := range transactionIds {
		transaction := &models.Transaction{}
		has, txErr := s.UserDataDB(uid).NewSession(c).Where("uid=? AND deleted=? AND transaction_id=?", uid, false, id).Get(transaction)
		if txErr != nil {
			return false, txErr
		}
		if !has {
			return false, errs.ErrTransactionNotFound
		}
		categoryType := models.CATEGORY_TYPE_EXPENSE
		if transaction.Type == models.TRANSACTION_DB_TYPE_INCOME {
			categoryType = models.CATEGORY_TYPE_INCOME
		} else if transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_OUT || transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_IN {
			categoryType = models.CATEGORY_TYPE_TRANSFER
		}
		categoryId := findCategoryByName(categories, categoryType, req.Category)
		if categoryId == 0 {
			return false, errs.ErrTransactionCategoryNotFound
		}
		resolved[categoryId] = append(resolved[categoryId], id)
	}
	for categoryId, ids := range resolved {
		if err = Transactions.BatchUpdateTransactionsCategory(c, uid, ids, categoryId); err != nil {
			return false, err
		}
	}
	if req.SaveRule && strings.TrimSpace(req.RuleMerchant) != "" {
		db := s.UserDataDB(uid)
		rule := &models.ReconciliationRule{}
		has, ruleErr := db.NewSession(c).Where("uid=? AND merchant=?", uid, req.RuleMerchant).Get(rule)
		if ruleErr != nil {
			return false, ruleErr
		}
		now := s.now()
		if has {
			rule.Category = req.Category
			rule.Enabled = true
			rule.UpdatedUnixTime = now
			_, err = db.NewSession(c).Cols("category", "enabled", "updated_unix_time").Where("uid=? AND rule_row_id=?", uid, rule.RuleRowId).Update(rule)
		} else {
			rule = &models.ReconciliationRule{
				RuleRowId:       s.generateId("rule"),
				Uid:             uid,
				Merchant:        req.RuleMerchant,
				Category:        req.Category,
				Enabled:         true,
				CreatedUnixTime: now,
				UpdatedUnixTime: now,
			}
			_, err = db.NewSession(c).Insert(rule)
		}
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

func utilsUniqueInt64(values []int64) []int64 {
	seen := make(map[int64]bool)
	result := make([]int64, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

func findCategoryByName(categories []*models.TransactionCategory, categoryType models.TransactionCategoryType, name string) int64 {
	byId := make(map[int64]*models.TransactionCategory, len(categories))
	for _, category := range categories {
		if category != nil && !category.Deleted {
			byId[category.CategoryId] = category
		}
	}
	usable := func(category *models.TransactionCategory) bool {
		if category == nil || category.Hidden || category.Deleted || category.Type != categoryType || category.ParentCategoryId == 0 {
			return false
		}
		parent, exists := byId[category.ParentCategoryId]
		return exists && !parent.Hidden && !parent.Deleted
	}
	for _, category := range categories {
		if !usable(category) {
			continue
		}
		parent := byId[category.ParentCategoryId]
		if category.Name == name || (parent != nil && parent.Name == name) {
			return category.CategoryId
		}
	}
	return 0
}

// SaveValuations stores an investment valuation snapshot (yuan with at most two decimals).
func (s *ReconciliationService) SaveValuations(c core.Context, uid int64, req *models.ReconciliationInvestValuationsRequest) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	values := make([]*int64, len(req.Values))
	for i, raw := range req.Values {
		if raw == nil {
			continue
		}
		minor, err := rc.ParseAmountMinor(*raw)
		if err != nil {
			return false, errs.ErrReconciliationAmountInvalid
		}
		values[i] = &minor
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return false, err
	}
	if err = s.saveSetting(c, uid, "invest:values", string(encoded)); err != nil {
		return false, err
	}
	versions := make([][]*int64, 0)
	if raw, exists, settingErr := s.getSetting(c, uid, "invest:versions"); settingErr == nil && exists {
		_ = json.Unmarshal([]byte(raw), &versions)
	}
	versions = append([][]*int64{values}, versions...)
	if len(versions) > 50 {
		versions = versions[:50]
	}
	versionsJson, _ := json.Marshal(versions)
	if err = s.saveSetting(c, uid, "invest:versions", string(versionsJson)); err != nil {
		return false, err
	}
	return true, nil
}

// SavePlan changes an existing plan or adds a new plan.
func (s *ReconciliationService) SavePlan(c core.Context, uid int64, req *models.ReconciliationInvestPlanRequest) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	if req.Mode != "change" && req.Mode != "add" {
		return false, errs.ErrParameterInvalid
	}
	if strings.TrimSpace(req.Frequency) == "" {
		return false, errs.ErrParameterInvalid
	}
	amount, err := rc.ParseAmountMinor(req.Amount)
	if err != nil || amount <= 0 {
		return false, errs.ErrReconciliationAmountInvalid
	}
	plans := make([]*models.ReconciliationWorkspacePlan, 0)
	if raw, exists, settingErr := s.getSetting(c, uid, "invest:plans"); settingErr == nil && exists {
		_ = json.Unmarshal([]byte(raw), &plans)
	}
	others := make([]*models.ReconciliationWorkspaceOtherPlan, 0)
	if raw, exists, settingErr := s.getSetting(c, uid, "invest:others"); settingErr == nil && exists {
		_ = json.Unmarshal([]byte(raw), &others)
	}
	today := time.Now().In(cstLocation).Format("2006-01-02")
	if req.Mode == "change" {
		if len(plans) == 0 {
			plans = append(plans, &models.ReconciliationWorkspacePlan{Amount: amount, Frequency: req.Frequency, EffectiveDate: today})
		} else {
			plans[0].Amount = amount
			plans[0].Frequency = req.Frequency
			plans[0].EffectiveDate = today
		}
		if raw, exists, settingErr := s.getSetting(c, uid, "invest:planNote"); settingErr == nil && exists {
			_ = raw
		}
	} else {
		if product := strings.TrimSpace(req.Product); product != "" {
			others = append(others, &models.ReconciliationWorkspaceOtherPlan{Product: product, Frequency: req.Frequency, Amount: amount})
		} else {
			plans = append(plans, &models.ReconciliationWorkspacePlan{Amount: amount, Frequency: req.Frequency, EffectiveDate: today})
		}
	}
	plansJson, _ := json.Marshal(plans)
	if err = s.saveSetting(c, uid, "invest:plans", string(plansJson)); err != nil {
		return false, err
	}
	othersJson, _ := json.Marshal(others)
	if err = s.saveSetting(c, uid, "invest:others", string(othersJson)); err != nil {
		return false, err
	}
	return true, nil
}

// SetPlanNote stores the plan note.
func (s *ReconciliationService) SetPlanNote(c core.Context, uid int64, req *models.ReconciliationInvestPlanNoteRequest) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	return true, s.saveSetting(c, uid, "invest:planNote", truncateRunes(req.Note, 2000))
}

// SetAllocations stores investment extra-allocation targets.
func (s *ReconciliationService) SetAllocations(c core.Context, uid int64, req *models.ReconciliationInvestAllocationsRequest) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	alloc := make([]float64, 0)
	if raw, exists, settingErr := s.getSetting(c, uid, "invest:alloc"); settingErr == nil && exists {
		_ = json.Unmarshal([]byte(raw), &alloc)
	}
	if req.Alloc != nil {
		for _, value := range req.Alloc {
			if value < 0 || value > 1e12 {
				return false, errs.ErrReconciliationAmountInvalid
			}
		}
		alloc = append([]float64(nil), req.Alloc...)
	} else if req.Index != nil && req.Target != nil {
		if *req.Index < 0 || *req.Target < 0 || *req.Target > 1e12 {
			return false, errs.ErrReconciliationAmountInvalid
		}
		for len(alloc) <= *req.Index {
			alloc = append(alloc, 0)
		}
		alloc[*req.Index] = *req.Target
	} else {
		return false, errs.ErrParameterInvalid
	}
	encoded, _ := json.Marshal(alloc)
	return true, s.saveSetting(c, uid, "invest:alloc", string(encoded))
}

// BindBroker confirms the third-party custody binding.
func (s *ReconciliationService) BindBroker(c core.Context, uid int64) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	return true, s.saveSetting(c, uid, "thirdPartyBound", "1")
}

// RemoveRule disables a merchant classification rule.
func (s *ReconciliationService) RemoveRule(c core.Context, uid int64, req *models.ReconciliationSettingsRuleRemoveRequest) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	_, err := s.UserDataDB(uid).NewSession(c).Cols("enabled", "updated_unix_time").Where("uid=? AND merchant=?", uid, req.Merchant).Update(&models.ReconciliationRule{Enabled: false, UpdatedUnixTime: s.now()})
	return err == nil, err
}

// SetSuggestion switches model suggestions off/on.
func (s *ReconciliationService) SetSuggestion(c core.Context, uid int64, req *models.ReconciliationSettingsSuggestionRequest) (bool, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return false, err
	}
	value := "0"
	if req.Off {
		value = "1"
	}
	return true, s.saveSetting(c, uid, "modelSuggestionOff", value)
}

// PreviewUndo returns the events of a batch that could be undone.
func (s *ReconciliationService) PreviewUndo(c core.Context, uid int64, req *models.ReconciliationUndoPreviewRequest) (*models.ReconciliationUndoPreview, error) {
	if err := s.ensureReadable(); err != nil {
		return nil, err
	}
	preview, _, err := s.buildUndoPreview(c, uid, req.BatchSeq)
	return preview, err
}
