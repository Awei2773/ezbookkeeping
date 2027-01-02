package services

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
)

func TestReconciliationBankFirstThenPlatformDoesNotDoubleDebit(t *testing.T) {
	env := setupRecTest(t)
	firstBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(firstBatch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-06,组合支付-储蓄卡出资,-50.00\n"))
	firstRev := env.analyze(firstBatch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	firstPreview := env.preview(firstBatch.BatchId, firstRev)
	_, err = env.commit("bank-first", firstBatch.BatchId, firstRev, selectableIds(firstPreview), fullMonthRanges("bank"))
	require.NoError(t, err)
	require.Equal(t, int64(55000), accountBalances(t, env.uid)[11])

	secondBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	combined := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-06 12:00:00,日用,青禾百货,组合支付,支出,75.00,招商银行储蓄卡(1234):50.00；零钱:25.00,交易成功,ORD-REVERSE-1\n")
	env.upload(secondBatch.BatchId, "platform", rc.SourceKindAlipay, "platform.csv", combined)
	secondRev := env.analyze(secondBatch.BatchId, []string{"platform"}, []string{"11", "12", "14", "15"}).BatchRev
	secondPreview := env.preview(secondBatch.BatchId, secondRev)
	require.Len(t, secondPreview.Events, 1)
	event := secondPreview.Events[0]
	assert.Equal(t, rc.GroupQuestion, event.Group)
	assert.False(t, event.Selectable)
	assert.Contains(t, event.Reason, "部分出资分量")

	command, err := env.commit("platform-after-bank", secondBatch.BatchId, secondRev, []string{event.EventId}, fullMonthRanges("platform"))
	require.NoError(t, err)
	assert.Equal(t, "stale", command.Items[0].State)
	assert.Equal(t, int64(3), countTransactions(t, env.uid))
	assert.Equal(t, int64(55000), accountBalances(t, env.uid)[11])
}

func TestReconciliationMultipleBankRowsDoNotShareOnePlatformClaim(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	combined := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-06 12:00:00,日用,青禾百货,组合支付,支出,75.00,招商银行储蓄卡(1234):50.00；零钱:25.00,交易成功,ORD-COMPETE-1\n")
	env.upload(batch.BatchId, "platform", rc.SourceKindAlipay, "platform.csv", combined)
	env.upload(batch.BatchId, "bank-a", rc.SourceKindSavings, "bank-a.csv", []byte("date,description,amount\n2026-12-06,真实消费A,-50.00\n"))
	env.upload(batch.BatchId, "bank-b", rc.SourceKindSavings, "bank-b.csv", []byte("date,description,amount\n2026-12-06,真实消费B,-50.00\n"))
	rev := env.analyze(batch.BatchId, []string{"platform", "bank-a", "bank-b"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	assert.Equal(t, 1, preview.Counts.New)
	assert.Equal(t, 2, preview.Counts.Question)
	bankEvents := 0
	for _, event := range preview.Events {
		if event.Source == rc.SourceKindSavings {
			bankEvents++
			assert.Equal(t, rc.GroupQuestion, event.Group)
			assert.Contains(t, event.Reason, "竞争")
		}
	}
	assert.Equal(t, 2, bankEvents)
}

func TestReconciliationStableOrderIdSurvivesChangedExport(t *testing.T) {
	env := setupRecTest(t)
	firstBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	header := "交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n"
	env.upload(firstBatch.BatchId, "alipay", rc.SourceKindAlipay, "alipay.csv", []byte(header+
		"2026-12-25 10:00:00,学习,稳定身份测试商户,测试商品,支出,18.00,余额,交易成功,ORD-STABLE-1\n"))
	firstRev := env.analyze(firstBatch.BatchId, []string{"alipay"}, []string{"11", "12", "14", "15"}).BatchRev
	firstPreview := env.preview(firstBatch.BatchId, firstRev)
	_, err = env.commit("stable-first", firstBatch.BatchId, firstRev, selectableIds(firstPreview), fullMonthRanges("alipay"))
	require.NoError(t, err)

	// Same order id, changed amount and description: a conflict, never a new identity.
	secondBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(secondBatch.BatchId, "alipay", rc.SourceKindAlipay, "alipay.csv", []byte(header+
		"2026-12-25 10:00:00,学习,稳定身份测试商户,测试商品改版,支出,19.00,余额,交易成功,ORD-STABLE-1\n"))
	secondRev := env.analyze(secondBatch.BatchId, []string{"alipay"}, []string{"11", "12", "14", "15"}).BatchRev
	secondPreview := env.preview(secondBatch.BatchId, secondRev)
	require.Len(t, secondPreview.Events, 1)
	assert.Equal(t, rc.GroupQuestion, secondPreview.Events[0].Group)
	assert.Contains(t, secondPreview.Events[0].Reason, "同一流水此前按不同金额入账")

	// Same order id and amount, changed description: already posted, ignore.
	thirdBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(thirdBatch.BatchId, "alipay", rc.SourceKindAlipay, "alipay.csv", []byte(header+
		"2026-12-25 10:00:00,学习,稳定身份测试商户,测试商品再版,支出,18.00,余额,交易成功,ORD-STABLE-1\n"))
	thirdRev := env.analyze(thirdBatch.BatchId, []string{"alipay"}, []string{"11", "12", "14", "15"}).BatchRev
	thirdPreview := env.preview(thirdBatch.BatchId, thirdRev)
	require.Len(t, thirdPreview.Events, 1)
	assert.Equal(t, rc.GroupIgnore, thirdPreview.Events[0].Group)
	assert.Equal(t, int64(3), countTransactions(t, env.uid))
}

func TestReconciliationPartialCommitKeepsDeferredEventRecoverable(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-20,保留待处理一,-10.00\n2026-12-21,保留待处理二,-20.00\n"))
	rev := env.analyze(batch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	selected := selectableIds(preview)
	require.Len(t, selected, 2)
	command, err := env.commit("partial", batch.BatchId, rev, selected[:1], fullMonthRanges("bank"))
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	assert.Equal(t, int64(3), countTransactions(t, env.uid))
	assert.Equal(t, int64(59000), accountBalances(t, env.uid)[11])

	review, err := Reconciliations.GetWorkspaceReview(env.ctx, env.uid, "")
	require.NoError(t, err)
	var deferredEventId string
	for _, todo := range review.Todo {
		if todo.EventId == selected[1] {
			deferredEventId = todo.EventId
			assert.True(t, todo.CanResume)
		}
	}
	require.NotEmpty(t, deferredEventId)
	ok, err := Reconciliations.ResolveEvent(env.ctx, env.uid, &models.ReconciliationResolveEventRequest{EventId: deferredEventId, Action: "resume"})
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, int64(4), countTransactions(t, env.uid))
	assert.Equal(t, int64(57000), accountBalances(t, env.uid)[11])
}

func TestReconciliationQuestionResumeIsRejectedWithoutPosting(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	csv := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-07 12:00:00,日用,未知商户,商品,支出,20.00,某银行储蓄卡(9999),交易成功,ALI-QUESTION-1\n")
	env.upload(batch.BatchId, "question", rc.SourceKindAlipay, "question.csv", csv)
	rev := env.analyze(batch.BatchId, []string{"question"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.Len(t, preview.Events, 1)
	require.Equal(t, rc.GroupQuestion, preview.Events[0].Group)
	_, err = Reconciliations.ResolveEvent(env.ctx, env.uid, &models.ReconciliationResolveEventRequest{EventId: preview.Events[0].EventId, Action: "resume"})
	assert.ErrorIs(t, err, errs.ErrReconciliationConflict)
	review, err := Reconciliations.GetWorkspaceReview(env.ctx, env.uid, "")
	require.NoError(t, err)
	found := false
	for _, todo := range review.Todo {
		if todo.EventId == preview.Events[0].EventId {
			found = true
			assert.False(t, todo.CanResume)
		}
	}
	assert.True(t, found)
	assert.Equal(t, int64(2), countTransactions(t, env.uid))
}

func TestReconciliationReviewUncategorizedSpansAllPeriods(t *testing.T) {
	env := setupRecTest(t)
	now := time.Now().Unix()
	session := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx)

	_, err := session.Insert(&models.TransactionCategory{
		CategoryId: 308, Uid: env.uid, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 0,
		Name: "待分类", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now,
	})
	require.NoError(t, err)

	transactions := []*models.Transaction{
		{
			TransactionId: 9101, Uid: env.uid, Type: models.TRANSACTION_DB_TYPE_EXPENSE, CategoryId: 308,
			AccountId: 11, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-11-18")),
			TimezoneUtcOffset: 480, Amount: 1800, Comment: "便利店 购物", CreatedUnixTime: now, UpdatedUnixTime: now,
		},
		{
			TransactionId: 9102, Uid: env.uid, Type: models.TRANSACTION_DB_TYPE_EXPENSE, CategoryId: 308,
			AccountId: 11, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-12-21")),
			TimezoneUtcOffset: 480, Amount: 2600, Comment: "咖啡店 消费", CreatedUnixTime: now, UpdatedUnixTime: now,
		},
		{
			TransactionId: 9103, Uid: env.uid, Type: models.TRANSACTION_DB_TYPE_EXPENSE, CategoryId: 301,
			AccountId: 11, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-12-22")),
			TimezoneUtcOffset: 480, Amount: 1200, Comment: "已分类交易", CreatedUnixTime: now, UpdatedUnixTime: now,
		},
	}
	for _, transaction := range transactions {
		_, err = session.Insert(transaction)
		require.NoError(t, err)
	}

	review, err := Reconciliations.GetWorkspaceReview(env.ctx, env.uid, "2026-12")
	require.NoError(t, err)
	require.Len(t, review.Uncategorized, 2)
	assert.Equal(t, "咖啡店 消费", review.Uncategorized[0].Title)
	assert.Equal(t, "便利店 购物", review.Uncategorized[1].Title)

	payload, err := json.Marshal(review)
	require.NoError(t, err)
	assert.Contains(t, string(payload), `"dateText":"2026-12-21"`)
	assert.Contains(t, string(payload), `"dateText":"2026-11-18"`)

	overview, err := Reconciliations.GetWorkspaceOverview(env.ctx, env.uid, "2026-12")
	require.NoError(t, err)
	assert.Equal(t, 2, overview.Home.TodoCount)
}

func TestReconciliationRefundProjectsAsNegativeExpense(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "refunds", rc.SourceKindAlipay, "refunds.csv", refundDependencyCsv())
	rev := env.analyze(batch.BatchId, []string{"refunds"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	original := findPreviewEventByExternalId(preview, "ORIG-1")
	refund := findPreviewEventByExternalId(preview, "REF-1")
	require.NotNil(t, original)
	require.NotNil(t, refund)
	command, err := env.commit("refund-projection", batch.BatchId, rev, []string{original.EventId, refund.EventId}, nil)
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)

	var refundPosting models.ReconciliationPostedEvent
	has, err := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND refund_of_event_id=?", env.uid, original.EventId).Get(&refundPosting)
	require.NoError(t, err)
	require.True(t, has)
	refundTxId := parseTransactionIds(refundPosting.TransactionIds)
	require.Len(t, refundTxId, 1)
	refundTransaction := &models.Transaction{}
	has, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND transaction_id=?", env.uid, refundTxId[0]).Get(refundTransaction)
	require.NoError(t, err)
	require.True(t, has)
	assert.Equal(t, models.TRANSACTION_DB_TYPE_EXPENSE, refundTransaction.Type)
	assert.Equal(t, int64(-6000), refundTransaction.Amount)

	var originalPosting models.ReconciliationPostedEvent
	has, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND event_id=?", env.uid, original.EventId).Get(&originalPosting)
	require.NoError(t, err)
	require.True(t, has)
	originalTxId := parseTransactionIds(originalPosting.TransactionIds)
	require.Len(t, originalTxId, 1)
	originalTransaction := &models.Transaction{}
	has, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND transaction_id=?", env.uid, originalTxId[0]).Get(originalTransaction)
	require.NoError(t, err)
	require.True(t, has)
	assert.Equal(t, models.TRANSACTION_DB_TYPE_EXPENSE, originalTransaction.Type)
	assert.Equal(t, int64(10000), originalTransaction.Amount)
	assert.Equal(t, originalTransaction.CategoryId, refundTransaction.CategoryId)

	rows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	refundKind := false
	for _, row := range rows {
		if row.Kind == "退款" {
			refundKind = true
		}
	}
	assert.True(t, refundKind)
	assert.Equal(t, int64(-5600), accountBalances(t, env.uid)[14])
}

func TestReconciliationOpeningCorrectionReplacesNativeBaseline(t *testing.T) {
	env := setupRecTest(t)
	now := time.Now().Unix()
	session := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx)
	_, err := session.Insert(&models.Account{
		AccountId: 20, Uid: env.uid, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT,
		Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "历史活期", DisplayOrder: 10,
		Icon: 1, Color: "123456", Currency: "CNY", Balance: -4000,
		CreatedUnixTime: now, UpdatedUnixTime: now,
	})
	require.NoError(t, err)
	transactions := []*models.Transaction{
		{TransactionId: 9101, Uid: env.uid, Type: models.TRANSACTION_DB_TYPE_INCOME, CategoryId: 312, AccountId: 20, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-01-15")), TimezoneUtcOffset: 480, Amount: 10000, Comment: "一月收入"},
		{TransactionId: 9102, Uid: env.uid, Type: models.TRANSACTION_DB_TYPE_EXPENSE, CategoryId: 302, AccountId: 20, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-03-05")), TimezoneUtcOffset: 480, Amount: 6000, Comment: "三月支出一"},
		{TransactionId: 9103, Uid: env.uid, Type: models.TRANSACTION_DB_TYPE_EXPENSE, CategoryId: 302, AccountId: 20, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-03-20")), TimezoneUtcOffset: 480, Amount: 5000, Comment: "三月支出二"},
		{TransactionId: 9104, Uid: env.uid, Type: models.TRANSACTION_DB_TYPE_EXPENSE, CategoryId: 302, AccountId: 20, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-04-10")), TimezoneUtcOffset: 480, Amount: 3000, Comment: "四月支出"},
	}
	for _, transaction := range transactions {
		transaction.CreatedUnixTime = now
		transaction.UpdatedUnixTime = now
		_, err = session.Insert(transaction)
		require.NoError(t, err)
	}
	insertCoverageFile := func(name, start, end string) {
		_, insertErr := session.Insert(&models.ReconciliationFile{
			FileRowId: "file-" + name, Uid: env.uid, BatchId: "batch-" + name,
			ClientFileId: "file-" + name, Name: name + ".csv", Kind: rc.SourceKindSavings,
			AccountId: 20, Committed: true, Size: 1, Sha256: "sha-" + name, StoragePath: "x",
			Status: "ok", RangeStart: start, RangeEnd: end,
			CreatedUnixTime: now, UpdatedUnixTime: now,
		})
		require.NoError(t, insertErr)
	}
	insertCoverageFile("2026-03", "2026-03-01", "2026-03-31")
	_, err = Reconciliations.SetAnchor(env.ctx, env.uid, &models.ReconciliationAnchorRequest{AccountId: "20", Period: "2026-03", Amount: "490.00"})
	require.NoError(t, err)
	// January history is not covered yet; a March-only preview must not absorb
	// the unverified opening difference.
	_, err = Reconciliations.PreviewOpening(env.ctx, env.uid, &models.ReconciliationOpeningPreviewRequest{AccountId: "20", Period: "2026-03"})
	assert.ErrorIs(t, err, errs.ErrReconciliationBlocked)
	insertCoverageFile("2026-01", "2026-01-01", "2026-01-31")
	insertCoverageFile("2026-02", "2026-02-01", "2026-02-28")
	preview, err := Reconciliations.PreviewOpening(env.ctx, env.uid, &models.ReconciliationOpeningPreviewRequest{AccountId: "20", Period: "2026-03"})
	require.NoError(t, err)
	assert.Equal(t, int64(50000), preview.Suggestion)
	assert.Nil(t, preview.Base)
	assert.Equal(t, int64(-4000), *preview.Current)
	ok, err := Reconciliations.ConfirmOpening(env.ctx, env.uid, &models.ReconciliationOpeningConfirmRequest{
		RequestId: "opening-native-1", AccountId: "20", Period: "2026-03",
		PreviewVersion: preview.PreviewVersion, Baseline: preview.Suggestion, Reason: "历史净额反推",
	})
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, int64(46000), accountBalances(t, env.uid)[20])

	var baselineRows []*models.Transaction
	require.NoError(t, datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND account_id=? AND type=?", env.uid, 20, models.TRANSACTION_DB_TYPE_MODIFY_BALANCE).Find(&baselineRows))
	require.Len(t, baselineRows, 1)
	assert.Equal(t, int64(50000), baselineRows[0].Amount)
	assert.Equal(t, int64(50000), baselineRows[0].RelatedAccountAmount)

	statements, err := Reconciliations.GetWorkspaceStatements(env.ctx, env.uid, "2026-03")
	require.NoError(t, err)
	var marchStatement *models.ReconciliationWorkspaceStatementView
	for _, statement := range statements {
		if statement.AccountIndex == 5 { // 历史活期 is the sixth account
			marchStatement = statement
		}
	}
	require.NotNil(t, marchStatement)
	require.NotNil(t, marchStatement.Base)
	assert.Equal(t, int64(50000), *marchStatement.Base)
	assert.Equal(t, int64(49000), *marchStatement.Anchor)
	assert.Equal(t, int64(49000), *marchStatement.End)
	require.Len(t, marchStatement.Rows, 2)
	require.NotNil(t, marchStatement.Rows[0].RunningBalance)
	require.NotNil(t, marchStatement.Rows[1].RunningBalance)
	assert.Equal(t, int64(54000), *marchStatement.Rows[0].RunningBalance)
	assert.Equal(t, int64(49000), *marchStatement.Rows[1].RunningBalance)

	// Re-confirming the same period keeps an immutable history record instead
	// of silently overwriting the previous baseline.
	nextPreview, err := Reconciliations.PreviewOpening(env.ctx, env.uid, &models.ReconciliationOpeningPreviewRequest{AccountId: "20", Period: "2026-03"})
	require.NoError(t, err)
	ok, err = Reconciliations.ConfirmOpening(env.ctx, env.uid, &models.ReconciliationOpeningConfirmRequest{
		RequestId: "opening-native-2", AccountId: "20", Period: "2026-03",
		PreviewVersion: nextPreview.PreviewVersion, Baseline: 51000, Reason: "再次确认",
	})
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, int64(47000), accountBalances(t, env.uid)[20])
	var historyCount int64
	historyCount, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND account_id=?", env.uid, 20).Count(&models.ReconciliationBaselineHistory{})
	require.NoError(t, err)
	assert.Equal(t, int64(2), historyCount)

	// A legacy baseline row outside the new history table must still appear in
	// the account history rather than being hidden by history records.
	_, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Insert(&models.ReconciliationBaseline{
		BaselineId: "legacy-feb-baseline", Uid: env.uid, AccountId: 20, Period: "2026-02",
		Amount: 40000, Reason: "旧版二月基准", CreatedUnixTime: now, UpdatedUnixTime: now,
	})
	require.NoError(t, err)
	statements, err = Reconciliations.GetWorkspaceStatements(env.ctx, env.uid, "2026-03")
	require.NoError(t, err)
	var historyView *models.ReconciliationWorkspaceStatementView
	for _, statement := range statements {
		if statement.AccountIndex == 5 {
			historyView = statement
		}
	}
	require.NotNil(t, historyView)
	require.GreaterOrEqual(t, len(historyView.History), 3)
	historyValues := make(map[int64]bool)
	for _, item := range historyView.History {
		historyValues[item.Value] = true
	}
	assert.True(t, historyValues[40000])
	assert.True(t, historyValues[50000])
	assert.True(t, historyValues[51000])
}

func TestReconciliationAnchorsAreScopedByPeriod(t *testing.T) {
	env := setupRecTest(t)
	_, err := Reconciliations.SetAnchor(env.ctx, env.uid, &models.ReconciliationAnchorRequest{AccountId: "11", Period: "2026-10", Amount: "100.00"})
	require.NoError(t, err)
	_, err = Reconciliations.SetAnchor(env.ctx, env.uid, &models.ReconciliationAnchorRequest{AccountId: "11", Period: "2026-11", Amount: "200.00"})
	require.NoError(t, err)
	octStatements, err := Reconciliations.GetWorkspaceStatements(env.ctx, env.uid, "2026-10")
	require.NoError(t, err)
	require.NotNil(t, octStatements[0].Anchor)
	assert.Equal(t, int64(10000), *octStatements[0].Anchor)
	novStatements, err := Reconciliations.GetWorkspaceStatements(env.ctx, env.uid, "2026-11")
	require.NoError(t, err)
	require.NotNil(t, novStatements[0].Anchor)
	assert.Equal(t, int64(20000), *novStatements[0].Anchor)
}

func TestReconciliationRequestIdIsSharedAcrossOperations(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-20,请求号测试,-10.00\n"))
	rev := env.analyze(batch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	command, err := env.commit("shared-request", batch.BatchId, rev, selectableIds(preview), fullMonthRanges("bank"))
	require.NoError(t, err)
	require.Equal(t, "completed", command.State)

	_, err = Reconciliations.UndoBatch(env.ctx, env.uid, &models.ReconciliationUndoRequest{
		RequestId: "shared-request", BatchSeq: 1, EventIds: selectableIds(preview),
	})
	assert.ErrorIs(t, err, errs.ErrReconciliationRequestConflict)
	_, err = Reconciliations.ReopenBatch(env.ctx, env.uid, &models.ReconciliationReopenRequest{RequestId: "shared-request", BatchSeq: 1})
	assert.ErrorIs(t, err, errs.ErrReconciliationRequestConflict)
	_, err = Reconciliations.RetryBatch(env.ctx, env.uid, &models.ReconciliationRetryRequest{
		RequestId: "retry-unknown-event", CommandId: command.CommandId, EventIds: []string{"not-in-command"},
	})
	assert.ErrorIs(t, err, errs.ErrReconciliationConflict)
}

func TestReconciliationCommitRevalidatesNativeCandidate(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-20,并发手记,-30.00\n"))
	rev := env.analyze(batch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	selected := selectableIds(preview)
	require.Len(t, selected, 1)

	now := time.Now().Unix()
	manual := &models.Transaction{
		Uid: env.uid, Type: models.TRANSACTION_DB_TYPE_EXPENSE, CategoryId: 301, AccountId: 11,
		TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-12-20")),
		TimezoneUtcOffset: 480, Amount: 3000, Comment: "并发手记", CreatedUnixTime: now, UpdatedUnixTime: now,
	}
	require.NoError(t, Transactions.CreateTransaction(env.ctx, manual, nil, nil))
	command, err := env.commit("revalidate", batch.BatchId, rev, selected, fullMonthRanges("bank"))
	require.NoError(t, err)
	assert.Equal(t, "partial", command.State)
	require.Len(t, command.Items, 1)
	assert.Equal(t, "failed", command.Items[0].State)
	assert.Equal(t, int64(3), countTransactions(t, env.uid))
	assert.Equal(t, int64(57000), accountBalances(t, env.uid)[11])
}

func TestReconciliationClearAllInvalidatesPreviewAndMappings(t *testing.T) {
	env := setupRecTest(t)
	csv := []byte("date,description,amount\n2026-12-20,清账保护,-12.00\n")
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", csv)
	rev := env.analyze(batch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	selected := selectableIds(preview)
	require.Len(t, selected, 1)

	require.NoError(t, Transactions.DeleteAllTransactions(env.ctx, env.uid, false))
	_, err = env.commit("after-clear-preview", batch.BatchId, rev, selected, fullMonthRanges("bank"))
	assert.ErrorIs(t, err, errs.ErrReconciliationPreviewStale)
	assert.Equal(t, int64(0), countTransactions(t, env.uid))

	// A committed mapping is moved to undone by the clear; re-importing the same
	// statement must not silently reuse a mapping whose transaction is gone.
	nextBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(nextBatch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", csv)
	nextRev := env.analyze(nextBatch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	nextPreview := env.preview(nextBatch.BatchId, nextRev)
	command, err := env.commit("after-clear-commit", nextBatch.BatchId, nextRev, selectableIds(nextPreview), fullMonthRanges("bank"))
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	require.Equal(t, int64(1), countTransactions(t, env.uid))
	require.NoError(t, Transactions.DeleteAllTransactions(env.ctx, env.uid, false))

	thirdBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(thirdBatch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", csv)
	thirdRev := env.analyze(thirdBatch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	thirdPreview := env.preview(thirdBatch.BatchId, thirdRev)
	require.Len(t, thirdPreview.Events, 1)
	assert.Equal(t, rc.GroupIgnore, thirdPreview.Events[0].Group)
	assert.Contains(t, thirdPreview.Events[0].Reason, "已撤销")
}

func TestReconciliationLegacyPreviewMigrationHonorsReadOnly(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	legacy := &models.ReconciliationPreviewResponse{
		BatchId:     batch.BatchId,
		PreviewRev:  0,
		SourceCount: 1,
		Events: []*models.ReconciliationPreviewEvent{{
			EventId:    "legacy-event-1",
			Group:      rc.GroupNew,
			Time:       rc.DateAtNoonUnix("2026-12-20"),
			Source:     rc.SourceKindSavings,
			Name:       "旧预览",
			Amount:     -1200,
			AccountId:  "11",
			Selectable: true,
			Index:      0,
		}},
	}
	data, err := json.Marshal(legacy)
	require.NoError(t, err)
	now := time.Now().Unix()
	_, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Insert(&models.ReconciliationPreview{
		PreviewRowId: "legacy-preview", Uid: env.uid, BatchId: batch.BatchId, Rev: 0, Data: string(data), CreatedUnixTime: now,
	})
	require.NoError(t, err)

	env.config.EnableReconciliationWrite = false
	settings.SetCurrentConfig(env.config)
	t.Cleanup(func() {
		if env.config != nil {
			env.config.EnableReconciliationWrite = true
			settings.SetCurrentConfig(env.config)
		}
	})
	preview, err := Reconciliations.GetPreview(env.ctx, env.uid, batch.BatchId, nil)
	require.NoError(t, err)
	require.Len(t, preview.Events, 1)
	assert.Equal(t, "legacy-event-1", preview.Events[0].EventId)
	var migrated int64
	migrated, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND batch_id=? AND rev=?", env.uid, batch.BatchId, 0).Count(&models.ReconciliationEvent{})
	require.NoError(t, err)
	assert.Equal(t, int64(0), migrated)

	env.config.EnableReconciliationWrite = true
	settings.SetCurrentConfig(env.config)
	preview, err = Reconciliations.GetPreview(env.ctx, env.uid, batch.BatchId, nil)
	require.NoError(t, err)
	require.Len(t, preview.Events, 1)
	migrated, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND batch_id=? AND rev=?", env.uid, batch.BatchId, 0).Count(&models.ReconciliationEvent{})
	require.NoError(t, err)
	assert.Equal(t, int64(1), migrated)
}
