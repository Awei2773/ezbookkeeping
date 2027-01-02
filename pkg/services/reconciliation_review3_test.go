package services

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
)

func insertTransferCategory(t *testing.T, env *recTestEnv) {
	t.Helper()
	now := time.Now().Unix()
	session := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx)
	_, err := session.Insert(&models.TransactionCategory{CategoryId: 400, Uid: env.uid, Type: models.CATEGORY_TYPE_TRANSFER, ParentCategoryId: 0, Name: "转账", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now})
	require.NoError(t, err)
	_, err = session.Insert(&models.TransactionCategory{CategoryId: 401, Uid: env.uid, Type: models.CATEGORY_TYPE_TRANSFER, ParentCategoryId: 400, Name: "基金转账", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now})
	require.NoError(t, err)
}

func createNativeTransfer(t *testing.T, env *recTestEnv, day string) {
	t.Helper()
	now := time.Now().Unix()
	transfer := &models.Transaction{
		Uid: env.uid, Type: models.TRANSACTION_DB_TYPE_TRANSFER_OUT, CategoryId: 401,
		AccountId: 11, RelatedAccountId: 17, Amount: 8000, RelatedAccountAmount: 8000,
		TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix(day)),
		TimezoneUtcOffset: 480, Comment: "天天基金申购", CreatedUnixTime: now, UpdatedUnixTime: now,
	}
	require.NoError(t, Transactions.CreateTransaction(env.ctx, transfer, nil, nil))
}

func TestReconciliationInvestmentTransferRevalidatesNewAtCommit(t *testing.T) {
	env := setupRecTest(t)
	insertTransferCategory(t, env)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "savings", rc.SourceKindSavings, "savings.csv", []byte("date,description,amount\n2026-12-24,天天基金申购,-80.00\n"))
	rev := env.analyze(batch.BatchId, []string{"savings"}, []string{"11", "12", "14", "15", "17"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.Len(t, preview.Events, 1)
	require.Equal(t, rc.GroupNew, preview.Events[0].Group)

	createNativeTransfer(t, env, "2026-12-24")
	require.Equal(t, int64(4), countTransactions(t, env.uid))
	command, err := env.commit("invest-revalidate", batch.BatchId, rev, []string{preview.Events[0].EventId}, fullMonthRanges("savings"))
	require.NoError(t, err)
	assert.Equal(t, "partial", command.State)
	require.Len(t, command.Items, 1)
	assert.Equal(t, "failed", command.Items[0].State)
	assert.Equal(t, int64(4), countTransactions(t, env.uid))
	assert.Equal(t, int64(52000), accountBalances(t, env.uid)[11])
	assert.Equal(t, int64(8000), accountBalances(t, env.uid)[17])
}

func TestReconciliationInvestmentTransferMergeRevalidatesUniqueness(t *testing.T) {
	env := setupRecTest(t)
	insertTransferCategory(t, env)
	createNativeTransfer(t, env, "2026-12-24")
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "savings", rc.SourceKindSavings, "savings.csv", []byte("date,description,amount\n2026-12-24,天天基金申购,-80.00\n"))
	rev := env.analyze(batch.BatchId, []string{"savings"}, []string{"11", "12", "14", "15", "17"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.Len(t, preview.Events, 1)
	require.Equal(t, rc.GroupMerge, preview.Events[0].Group)

	// A second identical native transfer makes the merge ambiguous at commit.
	createNativeTransfer(t, env, "2026-12-24")
	command, err := env.commit("invest-merge-revalidate", batch.BatchId, rev, []string{preview.Events[0].EventId}, fullMonthRanges("savings"))
	require.NoError(t, err)
	assert.Equal(t, "partial", command.State)
	require.Len(t, command.Items, 1)
	assert.Equal(t, "failed", command.Items[0].State)
	assert.Equal(t, int64(6), countTransactions(t, env.uid))
}

func TestReconciliationDifferentInvestmentOrderIsNotSilentlyIgnored(t *testing.T) {
	env := setupRecTest(t)
	header := "交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n"
	firstBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(firstBatch.BatchId, "alipay", rc.SourceKindAlipay, "alipay.csv", []byte(header+
		"2026-12-24 10:00:00,投资,天天基金,基金申购,支出,80.00,招商银行储蓄卡(1234),交易成功,INV-ORDER-A\n"))
	firstRev := env.analyze(firstBatch.BatchId, []string{"alipay"}, []string{"11", "12", "14", "15", "17"}).BatchRev
	firstPreview := env.preview(firstBatch.BatchId, firstRev)
	require.Len(t, firstPreview.Events, 1)
	_, err = env.commit("invest-order-a", firstBatch.BatchId, firstRev, []string{firstPreview.Events[0].EventId}, fullMonthRanges("alipay"))
	require.NoError(t, err)

	secondBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(secondBatch.BatchId, "alipay", rc.SourceKindAlipay, "alipay.csv", []byte(header+
		"2026-12-24 10:00:00,投资,天天基金,基金申购,支出,80.00,招商银行储蓄卡(1234),交易成功,INV-ORDER-B\n"))
	secondRev := env.analyze(secondBatch.BatchId, []string{"alipay"}, []string{"11", "12", "14", "15", "17"}).BatchRev
	secondPreview := env.preview(secondBatch.BatchId, secondRev)
	require.Len(t, secondPreview.Events, 1)
	assert.Equal(t, rc.GroupQuestion, secondPreview.Events[0].Group)
	assert.Contains(t, secondPreview.Events[0].Reason, "已被其他订单占用")
}

func TestReconciliationDeferredPlatformResumeRecordsEvidenceClaim(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	platformCSV := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-06 12:00:00,日用,青禾百货,组合支付,支出,75.00,招商银行储蓄卡(1234):50.00；零钱:25.00,交易成功,DEFER-PLATFORM-A\n")
	env.upload(batch.BatchId, "platform", rc.SourceKindAlipay, "platform.csv", platformCSV)
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-06,组合支付-储蓄卡出资B1,-50.00\n"))
	env.upload(batch.BatchId, "other", rc.SourceKindSavings, "other.csv", []byte("date,description,amount\n2026-12-20,另一笔可提交,-10.00\n"))
	rev := env.analyze(batch.BatchId, []string{"platform", "bank", "other"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	var platformEvent, otherEvent *models.ReconciliationPreviewEvent
	for _, event := range preview.Events {
		if event.Source == rc.SourceKindAlipay {
			platformEvent = event
		}
		if event.Amount == -1000 {
			otherEvent = event
		}
	}
	require.NotNil(t, platformEvent)
	require.NotNil(t, otherEvent)
	require.Equal(t, rc.GroupNew, platformEvent.Group)
	_, err = env.commit("defer-platform", batch.BatchId, rev, []string{otherEvent.EventId}, fullMonthRanges("platform", "bank", "other"))
	require.NoError(t, err)

	ok, err := Reconciliations.ResolveEvent(env.ctx, env.uid, &models.ReconciliationResolveEventRequest{EventId: platformEvent.EventId, Action: "resume"})
	require.NoError(t, err)
	assert.True(t, ok)
	var claimCount int64
	claimCount, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND claim_kind=?", env.uid, "platform").Count(&models.ReconciliationComponentClaim{})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, claimCount, int64(1))

	nextBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(nextBatch.BatchId, "bank2", rc.SourceKindSavings, "bank2.csv", []byte("date,description,amount\n2026-12-06,组合支付-储蓄卡出资B2,-50.00\n"))
	nextRev := env.analyze(nextBatch.BatchId, []string{"bank2"}, []string{"11", "12", "14", "15"}).BatchRev
	nextPreview := env.preview(nextBatch.BatchId, nextRev)
	require.Len(t, nextPreview.Events, 1)
	assert.Equal(t, rc.GroupQuestion, nextPreview.Events[0].Group)
	assert.Contains(t, nextPreview.Events[0].Reason, "平台出资分量已由其他银行流水认领")
}

func TestReconciliationClearThenExplicitReopenResume(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-20,清账后显式恢复,-12.00\n"))
	rev := env.analyze(batch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	selected := selectableIds(preview)
	require.Len(t, selected, 1)
	_, err = env.commit("clear-reopen-base", batch.BatchId, rev, selected, fullMonthRanges("bank"))
	require.NoError(t, err)
	require.Equal(t, int64(3), countTransactions(t, env.uid))
	require.NoError(t, Transactions.DeleteAllTransactions(env.ctx, env.uid, false))
	require.Equal(t, int64(0), countTransactions(t, env.uid))

	ok, err := Reconciliations.ReopenBatch(env.ctx, env.uid, &models.ReconciliationReopenRequest{RequestId: "reopen-after-clear", BatchSeq: 1})
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = Reconciliations.ResolveEvent(env.ctx, env.uid, &models.ReconciliationResolveEventRequest{EventId: selected[0], Action: "resume"})
	require.NoError(t, err)
	assert.True(t, ok)
	// Clear-all intentionally removed the two manual seed transactions as well;
	// explicit reopen restores only the reopened batch's transaction.
	assert.Equal(t, int64(1), countTransactions(t, env.uid))
	assert.Equal(t, int64(-1200), accountBalances(t, env.uid)[11])

	reimportBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(reimportBatch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-20,清账后显式恢复,-12.00\n"))
	reimportRev := env.analyze(reimportBatch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	reimportPreview := env.preview(reimportBatch.BatchId, reimportRev)
	require.Len(t, reimportPreview.Events, 1)
	assert.Equal(t, rc.GroupIgnore, reimportPreview.Events[0].Group)
}

func TestReconciliationRepeatedClearAllowsExplicitReopen(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-21,重复清账后重开,-15.00\n"))
	rev := env.analyze(batch.BatchId, []string{"bank"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	selected := selectableIds(preview)
	require.Len(t, selected, 1)
	_, err = env.commit("repeat-clear-base", batch.BatchId, rev, selected, fullMonthRanges("bank"))
	require.NoError(t, err)
	require.NoError(t, Transactions.DeleteAllTransactions(env.ctx, env.uid, false))
	ok, err := Reconciliations.ReopenBatch(env.ctx, env.uid, &models.ReconciliationReopenRequest{RequestId: "repeat-reopen-1", BatchSeq: 1})
	require.NoError(t, err)
	assert.True(t, ok)
	// Clear again before resuming the reopened posting.
	require.NoError(t, Transactions.DeleteAllTransactions(env.ctx, env.uid, false))
	ok, err = Reconciliations.ReopenBatch(env.ctx, env.uid, &models.ReconciliationReopenRequest{RequestId: "repeat-reopen-2", BatchSeq: 1})
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = Reconciliations.ResolveEvent(env.ctx, env.uid, &models.ReconciliationResolveEventRequest{EventId: selected[0], Action: "resume"})
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, int64(1), countTransactions(t, env.uid))
	assert.Equal(t, int64(-1500), accountBalances(t, env.uid)[11])
}

func TestReconciliationCrossPreviewReuseUsesActivePostingClaimId(t *testing.T) {
	env := setupRecTest(t)
	platformHeader := "交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n"
	firstBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(firstBatch.BatchId, "platform", rc.SourceKindAlipay, "platform.csv", []byte(platformHeader+
		"2026-12-06 12:00:00,日用,青禾百货,组合支付,支出,75.00,招商银行储蓄卡(1234):50.00；零钱:25.00,交易成功,ORD-REUSE-CLAIM\n"))
	env.upload(firstBatch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-06,组合支付-储蓄卡出资REUSE,-50.00\n"))
	env.upload(firstBatch.BatchId, "other", rc.SourceKindSavings, "other.csv", []byte("date,description,amount\n2026-12-20,另一笔,-10.00\n"))
	firstRev := env.analyze(firstBatch.BatchId, []string{"platform", "bank", "other"}, []string{"11", "12", "14", "15"}).BatchRev
	firstPreview := env.preview(firstBatch.BatchId, firstRev)
	var platformEvent, otherEvent *models.ReconciliationPreviewEvent
	for _, event := range firstPreview.Events {
		if event.Source == rc.SourceKindAlipay {
			platformEvent = event
		}
		if event.Amount == -1000 {
			otherEvent = event
		}
	}
	require.NotNil(t, platformEvent)
	require.NotNil(t, otherEvent)
	require.Equal(t, rc.GroupNew, platformEvent.Group)
	_, err = env.commit("reuse-defer", firstBatch.BatchId, firstRev, []string{otherEvent.EventId}, fullMonthRanges("platform", "bank", "other"))
	require.NoError(t, err)

	secondBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(secondBatch.BatchId, "platform", rc.SourceKindAlipay, "platform.csv", []byte(platformHeader+
		"2026-12-06 12:00:00,日用,青禾百货,同一订单另一导出,支出,75.00,招商银行储蓄卡(1234):50.00；零钱:25.00,交易成功,ORD-REUSE-CLAIM\n"))
	secondRev := env.analyze(secondBatch.BatchId, []string{"platform"}, []string{"11", "12", "14", "15"}).BatchRev
	secondPreview := env.preview(secondBatch.BatchId, secondRev)
	require.Len(t, secondPreview.Events, 1)
	require.Equal(t, rc.GroupNew, secondPreview.Events[0].Group)
	secondEventId := secondPreview.Events[0].EventId
	_, err = env.commit("reuse-post-second", secondBatch.BatchId, secondRev, []string{secondEventId}, fullMonthRanges("platform"))
	require.NoError(t, err)

	ok, err := Reconciliations.ResolveEvent(env.ctx, env.uid, &models.ReconciliationResolveEventRequest{EventId: platformEvent.EventId, Action: "resume"})
	require.NoError(t, err)
	assert.True(t, ok)

	var claims []*models.ReconciliationComponentClaim
	require.NoError(t, datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND claim_kind=?", env.uid, "platform").Find(&claims))
	foundActiveClaim := false
	for _, claim := range claims {
		if claim != nil && claim.ClaimEventId == secondEventId {
			foundActiveClaim = true
		}
	}
	assert.True(t, foundActiveClaim)

	thirdBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(thirdBatch.BatchId, "bank2", rc.SourceKindSavings, "bank2.csv", []byte("date,description,amount\n2026-12-06,组合支付-储蓄卡出资REUSE2,-50.00\n"))
	thirdRev := env.analyze(thirdBatch.BatchId, []string{"bank2"}, []string{"11", "12", "14", "15"}).BatchRev
	thirdPreview := env.preview(thirdBatch.BatchId, thirdRev)
	require.Len(t, thirdPreview.Events, 1)
	assert.Equal(t, rc.GroupQuestion, thirdPreview.Events[0].Group)
	assert.Contains(t, thirdPreview.Events[0].Reason, "平台出资分量已由其他银行流水认领")
}
