package services

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
)

func TestReconciliationMergeBankPostingBlocksPlatformComponent(t *testing.T) {
	env := setupRecTest(t)
	now := time.Now().Unix()
	manual := &models.Transaction{
		Uid: env.uid, Type: models.TRANSACTION_DB_TYPE_EXPENSE, CategoryId: 301, AccountId: 11,
		TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-12-06")),
		TimezoneUtcOffset: 480, Amount: 5000, Comment: "组合支付-储蓄卡出资", CreatedUnixTime: now, UpdatedUnixTime: now,
	}
	require.NoError(t, Transactions.CreateTransaction(env.ctx, manual, nil, nil))
	require.Equal(t, int64(55000), accountBalances(t, env.uid)[11])

	firstBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(firstBatch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-06,组合支付-储蓄卡出资,-50.00\n"))
	firstRev := env.analyze(firstBatch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	firstPreview := env.preview(firstBatch.BatchId, firstRev)
	require.Len(t, firstPreview.Events, 1)
	assert.Equal(t, rc.GroupMerge, firstPreview.Events[0].Group)
	command, err := env.commit("merge-bank", firstBatch.BatchId, firstRev, selectableIds(firstPreview), fullMonthRanges("bank"))
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	assert.Equal(t, int64(3), countTransactions(t, env.uid))
	assert.Equal(t, int64(55000), accountBalances(t, env.uid)[11])

	secondBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	combined := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-06 12:00:00,日用,青禾百货,组合支付,支出,75.00,招商银行储蓄卡(1234):50.00；零钱:25.00,交易成功,ORD-MERGE-BANK-1\n")
	env.upload(secondBatch.BatchId, "platform", rc.SourceKindAlipay, "platform.csv", combined)
	secondRev := env.analyze(secondBatch.BatchId, []string{"platform"}, []string{"11", "12", "14", "15"}).BatchRev
	secondPreview := env.preview(secondBatch.BatchId, secondRev)
	require.Len(t, secondPreview.Events, 1)
	assert.Equal(t, rc.GroupQuestion, secondPreview.Events[0].Group)
	assert.Contains(t, secondPreview.Events[0].Reason, "部分出资分量")
	assert.Equal(t, int64(3), countTransactions(t, env.uid))
}

func TestReconciliationComponentClaimPersistsAcrossBatches(t *testing.T) {
	env := setupRecTest(t)
	platformBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	combined := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-06 12:00:00,日用,青禾百货,组合支付,支出,75.00,招商银行储蓄卡(1234):50.00；零钱:25.00,交易成功,ORD-CLAIM-1\n")
	env.upload(platformBatch.BatchId, "platform", rc.SourceKindAlipay, "platform.csv", combined)
	platformRev := env.analyze(platformBatch.BatchId, []string{"platform"}, []string{"11", "12", "14", "15"}).BatchRev
	platformPreview := env.preview(platformBatch.BatchId, platformRev)
	_, err = env.commit("platform-claim-base", platformBatch.BatchId, platformRev, selectableIds(platformPreview), fullMonthRanges("platform"))
	require.NoError(t, err)

	firstBankBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(firstBankBatch.BatchId, "bank-a", rc.SourceKindSavings, "bank-a.csv", []byte("date,description,amount\n2026-12-06,组合支付-储蓄卡出资A,-50.00\n"))
	firstBankRev := env.analyze(firstBankBatch.BatchId, []string{"bank-a"}, []string{"11", "12", "14", "15"}).BatchRev
	firstBankPreview := env.preview(firstBankBatch.BatchId, firstBankRev)
	require.Len(t, firstBankPreview.Events, 1)
	assert.Equal(t, rc.GroupIgnore, firstBankPreview.Events[0].Group)

	secondBankBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(secondBankBatch.BatchId, "bank-b", rc.SourceKindSavings, "bank-b.csv", []byte("date,description,amount\n2026-12-06,组合支付-储蓄卡出资B,-50.00\n"))
	secondBankRev := env.analyze(secondBankBatch.BatchId, []string{"bank-b"}, []string{"11", "12", "14", "15"}).BatchRev
	secondBankPreview := env.preview(secondBankBatch.BatchId, secondBankRev)
	require.Len(t, secondBankPreview.Events, 1)
	assert.Equal(t, rc.GroupQuestion, secondBankPreview.Events[0].Group)
	assert.Contains(t, secondBankPreview.Events[0].Reason, "平台出资分量已由其他银行流水认领")

	thirdBankBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(thirdBankBatch.BatchId, "bank-a", rc.SourceKindSavings, "bank-a.csv", []byte("date,description,amount\n2026-12-06,组合支付-储蓄卡出资A,-50.00\n"))
	thirdBankRev := env.analyze(thirdBankBatch.BatchId, []string{"bank-a"}, []string{"11", "12", "14", "15"}).BatchRev
	thirdBankPreview := env.preview(thirdBankBatch.BatchId, thirdBankRev)
	require.Len(t, thirdBankPreview.Events, 1)
	assert.Equal(t, rc.GroupIgnore, thirdBankPreview.Events[0].Group)
}

func TestReconciliationReverseComponentClaimPersists(t *testing.T) {
	env := setupRecTest(t)
	bankBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(bankBatch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-06,银行卡先到,-50.00\n"))
	bankRev := env.analyze(bankBatch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	bankPreview := env.preview(bankBatch.BatchId, bankRev)
	_, err = env.commit("bank-first-claim", bankBatch.BatchId, bankRev, selectableIds(bankPreview), fullMonthRanges("bank"))
	require.NoError(t, err)

	platformCSV := "交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n"
	firstPlatformBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(firstPlatformBatch.BatchId, "platform", rc.SourceKindAlipay, "platform.csv", []byte(platformCSV+
		"2026-12-06 12:00:00,日用,青禾百货,第一次,支出,50.00,招商银行储蓄卡(1234),交易成功,ORD-FIRST-PLATFORM\n"))
	firstPlatformRev := env.analyze(firstPlatformBatch.BatchId, []string{"platform"}, []string{"11", "12", "14", "15"}).BatchRev
	firstPlatformPreview := env.preview(firstPlatformBatch.BatchId, firstPlatformRev)
	require.Len(t, firstPlatformPreview.Events, 1)
	assert.Equal(t, rc.GroupIgnore, firstPlatformPreview.Events[0].Group)

	sameOrderBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(sameOrderBatch.BatchId, "platform", rc.SourceKindAlipay, "platform.csv", []byte(platformCSV+
		"2026-12-06 12:00:00,日用,青禾百货,第一次,支出,50.00,招商银行储蓄卡(1234),交易成功,ORD-FIRST-PLATFORM\n"))
	sameOrderRev := env.analyze(sameOrderBatch.BatchId, []string{"platform"}, []string{"11", "12", "14", "15"}).BatchRev
	sameOrderPreview := env.preview(sameOrderBatch.BatchId, sameOrderRev)
	require.Len(t, sameOrderPreview.Events, 1)
	assert.Equal(t, rc.GroupIgnore, sameOrderPreview.Events[0].Group)

	secondPlatformBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(secondPlatformBatch.BatchId, "platform", rc.SourceKindAlipay, "platform.csv", []byte(platformCSV+
		"2026-12-06 12:00:00,日用,青禾百货,第二次,支出,50.00,招商银行储蓄卡(1234),交易成功,ORD-SECOND-PLATFORM\n"))
	secondPlatformRev := env.analyze(secondPlatformBatch.BatchId, []string{"platform"}, []string{"11", "12", "14", "15"}).BatchRev
	secondPlatformPreview := env.preview(secondPlatformBatch.BatchId, secondPlatformRev)
	require.Len(t, secondPlatformPreview.Events, 1)
	assert.Equal(t, rc.GroupQuestion, secondPlatformPreview.Events[0].Group)
	assert.Contains(t, secondPlatformPreview.Events[0].Reason, "部分出资分量已由银行流水入账")
}

func TestReconciliationClearAllRejectsDeferredResume(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-20,清账延迟一,-10.00\n2026-12-21,清账延迟二,-20.00\n"))
	rev := env.analyze(batch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	selected := selectableIds(preview)
	require.Len(t, selected, 2)
	_, err = env.commit("clear-deferred-partial", batch.BatchId, rev, selected[:1], fullMonthRanges("bank"))
	require.NoError(t, err)
	require.NoError(t, Transactions.DeleteAllTransactions(env.ctx, env.uid, false))
	_, err = Reconciliations.ResolveEvent(env.ctx, env.uid, &models.ReconciliationResolveEventRequest{EventId: selected[1], Action: "resume"})
	assert.ErrorIs(t, err, errs.ErrReconciliationConflict)
	assert.Equal(t, int64(0), countTransactions(t, env.uid))
}

func TestReconciliationSameBatchConflictAmountIsQuestion(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	csv := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-25 10:00:00,学习,同单商户,商品,支出,10.00,余额,交易成功,ORD-DUP-AMOUNT\n" +
		"2026-12-25 10:00:00,学习,同单商户,商品,支出,11.00,余额,交易成功,ORD-DUP-AMOUNT\n")
	env.upload(batch.BatchId, "alipay", rc.SourceKindAlipay, "alipay.csv", csv)
	rev := env.analyze(batch.BatchId, []string{"alipay"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.Len(t, preview.Events, 2)
	assert.Equal(t, 1, preview.Counts.New)
	assert.Equal(t, 1, preview.Counts.Question)
	foundConflict := false
	for _, event := range preview.Events {
		if event.Group == rc.GroupQuestion {
			foundConflict = true
			assert.Contains(t, event.Reason, "不同金额")
		}
	}
	assert.True(t, foundConflict)
}

func TestReconciliationOccurrenceUsesBalanceAnchorAcrossFiles(t *testing.T) {
	env := setupRecTest(t)
	firstBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(firstBatch.BatchId, "bank-a", rc.SourceKindSavings, "bank-a.csv", []byte("date,description,amount,balance\n2026-12-15,同日同额,-10.00,990.00\n"))
	env.upload(firstBatch.BatchId, "bank-b", rc.SourceKindSavings, "bank-b.csv", []byte("date,description,amount,balance\n2026-12-15,同日同额,-10.00,980.00\n"))
	firstRev := env.analyze(firstBatch.BatchId, []string{"bank-a", "bank-b"}, []string{"11", "12", "14", "15"}).BatchRev
	firstPreview := env.preview(firstBatch.BatchId, firstRev)
	require.Equal(t, 2, firstPreview.Counts.New)
	_, err = env.commit("occurrence-base", firstBatch.BatchId, firstRev, selectableIds(firstPreview), fullMonthRanges("bank-a", "bank-b"))
	require.NoError(t, err)

	secondBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(secondBatch.BatchId, "bank-full", rc.SourceKindSavings, "bank-full.csv", []byte("date,description,amount,balance\n2026-12-15,同日同额,-10.00,990.00\n2026-12-15,同日同额,-10.00,980.00\n"))
	secondRev := env.analyze(secondBatch.BatchId, []string{"bank-full"}, []string{"11", "12", "14", "15"}).BatchRev
	secondPreview := env.preview(secondBatch.BatchId, secondRev)
	require.Len(t, secondPreview.Events, 2)
	assert.Equal(t, 0, secondPreview.Counts.New)
	assert.Equal(t, 2, secondPreview.Counts.Ignore)
}

func TestReconciliationRefundSourceCompatibility(t *testing.T) {
	assert.True(t, refundSourceCompatible(rc.SourceKindWechat, rc.SourceKindWechat))
	assert.True(t, refundSourceCompatible(rc.SourceKindSavings, rc.SourceKindAlipay))
	assert.False(t, refundSourceCompatible(rc.SourceKindWechat, rc.SourceKindAlipay))
	assert.False(t, refundSourceCompatible(rc.SourceKindAlipay, rc.SourceKindWechat))
}

func TestReconciliationPlatformFundedInvestmentTransferUsesBankAccount(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	csv := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-24 10:00:00,投资,天天基金,基金申购,支出,80.00,招商银行储蓄卡(1234),交易成功,ORD-INVEST-1\n")
	env.upload(batch.BatchId, "alipay", rc.SourceKindAlipay, "alipay.csv", csv)
	rev := env.analyze(batch.BatchId, []string{"alipay"}, []string{"11", "12", "14", "15", "17"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.Len(t, preview.Events, 1)
	event := preview.Events[0]
	assert.Equal(t, rc.GroupNew, event.Group)
	assert.Equal(t, "11", event.AccountId)
	assert.Equal(t, "17", event.TransferAccountId)
	assert.Equal(t, "out", event.TransferDirection)
	command, err := env.commit("platform-invest", batch.BatchId, rev, []string{event.EventId}, fullMonthRanges("alipay"))
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	assert.Equal(t, int64(52000), accountBalances(t, env.uid)[11])
	assert.Equal(t, int64(-1600), accountBalances(t, env.uid)[14])
	assert.Equal(t, int64(8000), accountBalances(t, env.uid)[17])
}

func TestReconciliationInvestmentTransferMergesExistingNativeTransferAndRejectsWrongSign(t *testing.T) {
	env := setupRecTest(t)
	now := time.Now().Unix()
	session := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx)
	_, err := session.Insert(&models.TransactionCategory{CategoryId: 400, Uid: env.uid, Type: models.CATEGORY_TYPE_TRANSFER, ParentCategoryId: 0, Name: "转账", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now})
	require.NoError(t, err)
	_, err = session.Insert(&models.TransactionCategory{CategoryId: 401, Uid: env.uid, Type: models.CATEGORY_TYPE_TRANSFER, ParentCategoryId: 400, Name: "基金转账", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now})
	require.NoError(t, err)
	transfer := &models.Transaction{
		Uid: env.uid, Type: models.TRANSACTION_DB_TYPE_TRANSFER_OUT, CategoryId: 401,
		AccountId: 11, RelatedAccountId: 17, Amount: 8000, RelatedAccountAmount: 8000,
		TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-12-24")),
		TimezoneUtcOffset: 480, Comment: "天天基金申购", CreatedUnixTime: now, UpdatedUnixTime: now,
	}
	require.NoError(t, Transactions.CreateTransaction(env.ctx, transfer, nil, nil))
	require.Equal(t, int64(52000), accountBalances(t, env.uid)[11])
	require.Equal(t, int64(8000), accountBalances(t, env.uid)[17])
	require.Equal(t, int64(4), countTransactions(t, env.uid))

	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "savings", rc.SourceKindSavings, "savings.csv", []byte("date,description,amount\n2026-12-24,天天基金申购,-80.00\n"))
	rev := env.analyze(batch.BatchId, []string{"savings"}, []string{"11", "12", "14", "15", "17"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.Len(t, preview.Events, 1)
	assert.Equal(t, rc.GroupMerge, preview.Events[0].Group)
	command, err := env.commit("merge-invest", batch.BatchId, rev, []string{preview.Events[0].EventId}, fullMonthRanges("savings"))
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	assert.Equal(t, int64(4), countTransactions(t, env.uid))
	assert.Equal(t, int64(52000), accountBalances(t, env.uid)[11])

	// Positive sign with 申购 contradicts a bank outflow.
	wrongSignBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(wrongSignBatch.BatchId, "savings", rc.SourceKindSavings, "savings.csv", []byte("date,description,amount\n2026-12-25,基金申购,+80.00\n"))
	wrongSignRev := env.analyze(wrongSignBatch.BatchId, []string{"savings"}, []string{"11", "12", "14", "15", "17"}).BatchRev
	wrongSignPreview := env.preview(wrongSignBatch.BatchId, wrongSignRev)
	require.Len(t, wrongSignPreview.Events, 1)
	assert.Equal(t, rc.GroupQuestion, wrongSignPreview.Events[0].Group)
	assert.Contains(t, wrongSignPreview.Events[0].Reason, "方向与金额")
}

func TestReconciliationInvestmentTransferUndoReopenResume(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "savings", rc.SourceKindSavings, "savings.csv", []byte("date,description,amount\n2026-12-24,天天基金申购,-80.00\n"))
	rev := env.analyze(batch.BatchId, []string{"savings"}, []string{"11", "12", "14", "15", "17"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.Len(t, preview.Events, 1)
	event := preview.Events[0]
	require.Equal(t, rc.GroupNew, event.Group)
	command, err := env.commit("invest-transfer-base", batch.BatchId, rev, []string{event.EventId}, fullMonthRanges("savings"))
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	assert.Equal(t, int64(52000), accountBalances(t, env.uid)[11])
	assert.Equal(t, int64(8000), accountBalances(t, env.uid)[17])
	require.Equal(t, int64(4), countTransactions(t, env.uid))

	undoPreview, err := Reconciliations.PreviewUndo(env.ctx, env.uid, &models.ReconciliationUndoPreviewRequest{BatchSeq: 1})
	require.NoError(t, err)
	assert.Contains(t, undoPreview.Removable, event.EventId)
	ok, err := Reconciliations.UndoBatch(env.ctx, env.uid, &models.ReconciliationUndoRequest{
		RequestId: "undo-invest", BatchSeq: 1, EventIds: []string{event.EventId},
	})
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, int64(60000), accountBalances(t, env.uid)[11])
	assert.Equal(t, int64(0), accountBalances(t, env.uid)[17])
	assert.Equal(t, int64(2), countTransactions(t, env.uid))

	ok, err = Reconciliations.ReopenBatch(env.ctx, env.uid, &models.ReconciliationReopenRequest{RequestId: "reopen-invest", BatchSeq: 1})
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = Reconciliations.ResolveEvent(env.ctx, env.uid, &models.ReconciliationResolveEventRequest{EventId: event.EventId, Action: "resume"})
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, int64(52000), accountBalances(t, env.uid)[11])
	assert.Equal(t, int64(8000), accountBalances(t, env.uid)[17])
	assert.Equal(t, int64(4), countTransactions(t, env.uid))
}

func TestReconciliationPreviewPeriodComesFromFileRangeRegardlessOfClock(t *testing.T) {
	env := setupRecTest(t)
	previousNow := reconciliationNow
	reconciliationNow = func() time.Time {
		return time.Date(2027, 1, 15, 10, 0, 0, 0, cstLocation)
	}
	t.Cleanup(func() { reconciliationNow = previousNow })
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-20,跨月夹具,-10.00\n"))
	rev := env.analyze(batch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.NotNil(t, preview.Coverage)
	assert.Equal(t, "2026-12", preview.Coverage.Period)
}

func TestReconciliationRetryRequiresRetryableState(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-25,重试状态,-10.00\n"))
	rev := env.analyze(batch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	selected := selectableIds(preview)
	require.Len(t, selected, 1)
	command, err := env.commit("retry-state-base", batch.BatchId, rev, selected, fullMonthRanges("bank"))
	require.NoError(t, err)
	require.Equal(t, "completed", command.State)
	_, err = Reconciliations.RetryBatch(env.ctx, env.uid, &models.ReconciliationRetryRequest{
		RequestId: "retry-succeeded", CommandId: command.CommandId, EventIds: selected,
	})
	assert.ErrorIs(t, err, errs.ErrReconciliationConflict)
}

func TestReconciliationRefundUsesCurrentOriginalCategory(t *testing.T) {
	env := setupRecTest(t)
	header := "交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号,原交易订单号\n"
	originalBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(originalBatch.BatchId, "alipay", rc.SourceKindAlipay, "alipay.csv", []byte(header+
		"2026-12-05 10:00:00,购物,某商店,商品A,支出,100.00,余额,交易成功,ORIG-CAT,\n"))
	originalRev := env.analyze(originalBatch.BatchId, []string{"alipay"}, []string{"11", "12", "14", "15"}).BatchRev
	originalPreview := env.preview(originalBatch.BatchId, originalRev)
	originalEvent := findPreviewEventByExternalId(originalPreview, "ORIG-CAT")
	require.NotNil(t, originalEvent)
	_, err = env.commit("original-category", originalBatch.BatchId, originalRev, []string{originalEvent.EventId}, fullMonthRanges("alipay"))
	require.NoError(t, err)

	var originalPosting models.ReconciliationPostedEvent
	has, err := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND event_id=?", env.uid, originalEvent.EventId).Get(&originalPosting)
	require.NoError(t, err)
	require.True(t, has)
	originalTxId := parseTransactionIds(originalPosting.TransactionIds)
	require.Len(t, originalTxId, 1)
	originalTransaction := &models.Transaction{}
	has, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND transaction_id=?", env.uid, originalTxId[0]).Get(originalTransaction)
	require.NoError(t, err)
	require.True(t, has)
	originalTransaction.CategoryId = 302
	require.NoError(t, Transactions.ModifyTransaction(env.ctx, originalTransaction, false, 0, nil, nil, nil, nil))

	refundBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(refundBatch.BatchId, "alipay", rc.SourceKindAlipay, "alipay.csv", []byte(header+
		"2026-12-06 10:00:00,购物,某商店,商品A退款,收入,60.00,余额,退款成功,REF-CAT,ORIG-CAT\n"))
	refundRev := env.analyze(refundBatch.BatchId, []string{"alipay"}, []string{"11", "12", "14", "15"}).BatchRev
	refundPreview := env.preview(refundBatch.BatchId, refundRev)
	refundEvent := findPreviewEventByExternalId(refundPreview, "REF-CAT")
	require.NotNil(t, refundEvent)
	require.Equal(t, rc.GroupNew, refundEvent.Group)
	command, err := env.commit("refund-current-category", refundBatch.BatchId, refundRev, []string{refundEvent.EventId}, fullMonthRanges("alipay"))
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	var refundPosting models.ReconciliationPostedEvent
	has, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND refund_of_event_id=?", env.uid, originalEvent.EventId).Get(&refundPosting)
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
	assert.Equal(t, int64(302), refundTransaction.CategoryId)
}

func TestReconciliationSourceAccountAcceptsOnlyValidCategories(t *testing.T) {
	cash := &models.Account{AccountId: 1, Category: models.ACCOUNT_CATEGORY_CASH, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "招行信用卡备用金"}
	checking := &models.Account{AccountId: 2, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "招行储蓄卡"}
	credit := &models.Account{AccountId: 3, Category: models.ACCOUNT_CATEGORY_CREDIT_CARD, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "招行信用卡"}
	virtual := &models.Account{AccountId: 4, Category: models.ACCOUNT_CATEGORY_VIRTUAL, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "微信零钱"}
	assert.False(t, sourceKindAcceptsAccount(rc.SourceKindSavings, cash))
	assert.True(t, sourceKindAcceptsAccount(rc.SourceKindSavings, checking))
	assert.False(t, sourceKindAcceptsAccount(rc.SourceKindSavings, credit))
	assert.True(t, sourceKindAcceptsAccount(rc.SourceKindCard, credit))
	assert.False(t, sourceKindAcceptsAccount(rc.SourceKindCard, cash))
	assert.True(t, sourceKindAcceptsAccount(rc.SourceKindWechat, virtual))
}

func TestReconciliationMergeRevalidatesCompetingCandidate(t *testing.T) {
	env := setupRecTest(t)
	now := time.Now().Unix()
	first := &models.Transaction{
		Uid: env.uid, Type: models.TRANSACTION_DB_TYPE_EXPENSE, CategoryId: 301, AccountId: 11,
		TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-12-20")),
		TimezoneUtcOffset: 480, Amount: 5000, Comment: "合并候选", CreatedUnixTime: now, UpdatedUnixTime: now,
	}
	require.NoError(t, Transactions.CreateTransaction(env.ctx, first, nil, nil))
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-20,合并候选,-50.00\n"))
	rev := env.analyze(batch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.Len(t, preview.Events, 1)
	require.Equal(t, rc.GroupMerge, preview.Events[0].Group)
	selected := selectableIds(preview)
	require.Len(t, selected, 1)

	second := &models.Transaction{
		Uid: env.uid, Type: models.TRANSACTION_DB_TYPE_EXPENSE, CategoryId: 301, AccountId: 11,
		TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-12-20")) + 1000,
		TimezoneUtcOffset: 480, Amount: 5000, Comment: "合并候选二", CreatedUnixTime: now, UpdatedUnixTime: now,
	}
	require.NoError(t, Transactions.CreateTransaction(env.ctx, second, nil, nil))
	command, err := env.commit("merge-revalidate", batch.BatchId, rev, selected, fullMonthRanges("bank"))
	require.NoError(t, err)
	assert.Equal(t, "partial", command.State)
	require.Len(t, command.Items, 1)
	assert.Equal(t, "failed", command.Items[0].State)
	assert.Equal(t, int64(4), countTransactions(t, env.uid))
}
