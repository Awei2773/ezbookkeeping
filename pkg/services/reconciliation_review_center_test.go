package services

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

func reviewQuestionEvent(t *testing.T, env *recTestEnv, batchId string, rev int32, predicate func(*models.ReconciliationPreviewEvent) bool) *models.ReconciliationPreviewEvent {
	t.Helper()
	preview := env.preview(batchId, rev)
	for _, event := range preview.Events {
		if event != nil && event.Group == rc.GroupQuestion && predicate(event) {
			return event
		}
	}
	t.Fatalf("question event not found in preview %s rev %d", batchId, rev)
	return nil
}

func reviewPostingForEvent(t *testing.T, env *recTestEnv, eventId string) *models.ReconciliationPostedEvent {
	t.Helper()
	posting := &models.ReconciliationPostedEvent{}
	has, err := datastore.Container.UserDataStore.Choose(env.uid).NewSession(core.NewNullContext()).Where("uid=? AND event_id=?", env.uid, eventId).Get(posting)
	require.NoError(t, err)
	require.True(t, has)
	return posting
}

func TestReconciliationReviewRefundMergePostsLinkedRefund(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	csv := []byte("date,description,amount\n" +
		"2026-12-18,滴滴出行,-20.00\n" +
		"2026-12-19,滴滴出行,-19.90\n" +
		"2026-12-20,滴滴出行退款,17.90\n")
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", csv)
	rev := env.analyze(batch.BatchId, []string{"bank"}, []string{"11"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	originalIds := make([]string, 0)
	var refund *models.ReconciliationPreviewEvent
	for _, event := range preview.Events {
		if event == nil {
			continue
		}
		if event.IsRefund {
			refund = event
		} else if event.Selectable {
			originalIds = append(originalIds, event.EventId)
		}
	}
	require.NotNil(t, refund)
	require.Equal(t, rc.GroupQuestion, refund.Group)
	require.Contains(t, refund.Reason, "多个候选原交易")
	require.Len(t, originalIds, 2)
	command, err := env.commit("originals", batch.BatchId, rev, originalIds, nil)
	require.NoError(t, err)
	require.Equal(t, "completed", command.State)

	detail, err := Reconciliations.GetWorkspaceReviewDetail(env.ctx, env.uid, refund.EventId)
	require.NoError(t, err)
	assert.Equal(t, "refund", detail.ResolutionKind)
	assert.Equal(t, "refund-multiple", detail.Event.ReasonKey)
	assert.Equal(t, int64(1790), detail.Event.Amount)
	assert.NotEmpty(t, detail.Event.BookDay)
	assert.NotEmpty(t, detail.Event.AccountName)
	assert.Contains(t, detail.Actions, "merge")
	require.Len(t, detail.Candidates, 2)
	for _, candidate := range detail.Candidates {
		assert.Equal(t, "refundOriginal", candidate.Kind)
		assert.True(t, candidate.Posted)
		assert.NotEmpty(t, candidate.EventId)
		assert.NotEmpty(t, candidate.MatchTags)
	}
	chosen := detail.Candidates[0]
	transactionsBefore := countTransactions(t, env.uid)
	ok, err := Reconciliations.DecideReviewEvent(env.ctx, env.uid, &models.ReconciliationReviewDecideRequest{
		RequestId:   "refund-merge-1",
		EventId:     refund.EventId,
		Action:      "merge",
		CandidateId: chosen.EventId,
	})
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, transactionsBefore+1, countTransactions(t, env.uid))
	posting := reviewPostingForEvent(t, env, refund.EventId)
	assert.True(t, isActivePosting(posting))
	assert.Equal(t, chosen.EventId, posting.RefundOfEventId)
	assert.Equal(t, int64(57800), accountBalances(t, env.uid)[11])
	review, err := Reconciliations.GetWorkspaceReview(env.ctx, env.uid, "")
	require.NoError(t, err)
	for _, todo := range review.Todo {
		assert.NotEqual(t, refund.EventId, todo.EventId)
	}

	// Repeating the same requestId is idempotent and does not post twice.
	ok, err = Reconciliations.DecideReviewEvent(env.ctx, env.uid, &models.ReconciliationReviewDecideRequest{
		RequestId:   "refund-merge-1",
		EventId:     refund.EventId,
		Action:      "merge",
		CandidateId: chosen.EventId,
	})
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, transactionsBefore+1, countTransactions(t, env.uid))
	_, err = Reconciliations.DecideReviewEvent(env.ctx, env.uid, &models.ReconciliationReviewDecideRequest{
		RequestId:   "refund-merge-1",
		EventId:     refund.EventId,
		Action:      "merge",
		CandidateId: detail.Candidates[1].EventId,
	})
	assert.ErrorIs(t, err, errs.ErrReconciliationRequestConflict)
}

func TestReconciliationReviewRefundIndependentAndHold(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	csv := []byte("date,description,amount\n2026-12-20,微信红包退款,17.90\n")
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", csv)
	rev := env.analyze(batch.BatchId, []string{"bank"}, []string{"11"}).BatchRev
	refund := reviewQuestionEvent(t, env, batch.BatchId, rev, func(event *models.ReconciliationPreviewEvent) bool {
		return event.IsRefund
	})
	require.Contains(t, refund.Reason, "退款未找到原交易")

	detail, err := Reconciliations.GetWorkspaceReviewDetail(env.ctx, env.uid, refund.EventId)
	require.NoError(t, err)
	assert.Equal(t, "refund", detail.ResolutionKind)
	assert.Empty(t, detail.Candidates)
	assert.Equal(t, "refund-missing", detail.Event.ReasonKey)
	assert.Contains(t, detail.Actions, "independent")
	assert.NotContains(t, detail.Actions, "merge")

	ok, err := Reconciliations.DecideReviewEvent(env.ctx, env.uid, &models.ReconciliationReviewDecideRequest{
		RequestId: "refund-hold-1",
		EventId:   refund.EventId,
		Action:    "hold",
	})
	require.NoError(t, err)
	assert.True(t, ok)
	review, err := Reconciliations.GetWorkspaceReview(env.ctx, env.uid, "")
	require.NoError(t, err)
	foundHeld := false
	for _, todo := range review.Todo {
		if todo.EventId == refund.EventId {
			foundHeld = true
			assert.True(t, todo.Held)
			assert.Equal(t, "question", todo.Kind)
		}
	}
	assert.True(t, foundHeld)
	detail, err = Reconciliations.GetWorkspaceReviewDetail(env.ctx, env.uid, refund.EventId)
	require.NoError(t, err)
	assert.Contains(t, detail.Actions, "unhold")

	ok, err = Reconciliations.DecideReviewEvent(env.ctx, env.uid, &models.ReconciliationReviewDecideRequest{
		RequestId: "refund-unhold-1",
		EventId:   refund.EventId,
		Action:    "unhold",
	})
	require.NoError(t, err)
	assert.True(t, ok)

	transactionsBefore := countTransactions(t, env.uid)
	ok, err = Reconciliations.DecideReviewEvent(env.ctx, env.uid, &models.ReconciliationReviewDecideRequest{
		RequestId: "refund-independent-1",
		EventId:   refund.EventId,
		Action:    "independent",
	})
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, transactionsBefore+1, countTransactions(t, env.uid))
	assert.Equal(t, int64(61790), accountBalances(t, env.uid)[11])
	review, err = Reconciliations.GetWorkspaceReview(env.ctx, env.uid, "")
	require.NoError(t, err)
	for _, todo := range review.Todo {
		assert.NotEqual(t, refund.EventId, todo.EventId)
	}
}

func TestReconciliationReviewInvestmentTransferResolution(t *testing.T) {
	env := setupRecTest(t)
	now := time.Now().Unix()
	_, err := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Insert(&models.Account{
		AccountId: 18, Uid: env.uid, Category: models.ACCOUNT_CATEGORY_INVESTMENT, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT,
		Name: "朝朝宝", DisplayOrder: 6, Icon: 1, Color: "123456", Currency: "CNY", Balance: 0, CreatedUnixTime: now, UpdatedUnixTime: now,
	})
	require.NoError(t, err)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	csv := []byte("date,description,amount\n2026-12-20,基金申购,-100.00\n")
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", csv)
	rev := env.analyze(batch.BatchId, []string{"bank"}, []string{"11", "17", "18"}).BatchRev
	investment := reviewQuestionEvent(t, env, batch.BatchId, rev, func(event *models.ReconciliationPreviewEvent) bool {
		return !event.IsRefund
	})
	require.Contains(t, investment.Reason, "无法确定投资账户")

	detail, err := Reconciliations.GetWorkspaceReviewDetail(env.ctx, env.uid, investment.EventId)
	require.NoError(t, err)
	assert.Equal(t, "investment", detail.ResolutionKind)
	assert.ElementsMatch(t, []string{"17", "18"}, []string{detail.AccountOptions[0].AccountId, detail.AccountOptions[1].AccountId})
	assert.Contains(t, detail.Actions, "transfer")
	transactionsBefore := countTransactions(t, env.uid)
	ok, err := Reconciliations.DecideReviewEvent(env.ctx, env.uid, &models.ReconciliationReviewDecideRequest{
		RequestId: "investment-transfer-1",
		EventId:   investment.EventId,
		Action:    "transfer",
		AccountId: "18",
	})
	require.NoError(t, err)
	assert.True(t, ok)
	// A transfer is stored as two linked native transactions.
	assert.Equal(t, transactionsBefore+2, countTransactions(t, env.uid))
	balances := accountBalances(t, env.uid)
	assert.Equal(t, int64(50000), balances[11])
	assert.Equal(t, int64(10000), balances[18])
	posting := reviewPostingForEvent(t, env, investment.EventId)
	assert.Len(t, parseTransactionIds(posting.TransactionIds), 2)
	review, err := Reconciliations.GetWorkspaceReview(env.ctx, env.uid, "")
	require.NoError(t, err)
	for _, todo := range review.Todo {
		assert.NotEqual(t, investment.EventId, todo.EventId)
	}
}

func TestReconciliationReviewComponentSplitResolution(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	csv := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-26 12:00:00,日用,青禾百货,组合支付,支出,75.00,招商银行储蓄卡(1234)；余额,交易成功,ORD-SPLIT-1\n")
	env.upload(batch.BatchId, "platform", rc.SourceKindAlipay, "platform.csv", csv)
	rev := env.analyze(batch.BatchId, []string{"platform"}, []string{"11", "12", "14", "15"}).BatchRev
	component := reviewQuestionEvent(t, env, batch.BatchId, rev, func(event *models.ReconciliationPreviewEvent) bool {
		return true
	})
	require.Contains(t, component.Reason, "组合支付缺少出资分项金额")
	detail, err := Reconciliations.GetWorkspaceReviewDetail(env.ctx, env.uid, component.EventId)
	require.NoError(t, err)
	assert.Equal(t, "component", detail.ResolutionKind)
	assert.NotEmpty(t, detail.AccountOptions)
	assert.Contains(t, detail.Actions, "independent")
	transactionsBefore := countTransactions(t, env.uid)
	ok, err := Reconciliations.DecideReviewEvent(env.ctx, env.uid, &models.ReconciliationReviewDecideRequest{
		RequestId: "component-split-1",
		EventId:   component.EventId,
		Action:    "independent",
		Components: []*models.ReconciliationReviewComponentRequest{
			{AccountId: "11", SourceAmount: -5000},
			{AccountId: "14", SourceAmount: -2500},
		},
	})
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, transactionsBefore+2, countTransactions(t, env.uid))
	balances := accountBalances(t, env.uid)
	assert.Equal(t, int64(55000), balances[11])
	assert.Equal(t, int64(-4100), balances[14])
	posting := reviewPostingForEvent(t, env, component.EventId)
	assert.Len(t, parseTransactionIds(posting.TransactionIds), 2)
}

func TestReconciliationReviewPlatformEvidenceResolution(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	platformCsv := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-06 12:00:00,日用,青禾百货,订单一,支出,50.00,招商银行储蓄卡(1234):50.00,交易成功,ORD-COMP-1\n" +
		"2026-12-06 12:05:00,日用,青禾百货,订单二,支出,50.00,招商银行储蓄卡(1234):50.00,交易成功,ORD-COMP-2\n")
	env.upload(batch.BatchId, "platform", rc.SourceKindAlipay, "platform.csv", platformCsv)
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", []byte("date,description,amount\n2026-12-06,真实消费,-50.00\n"))
	rev := env.analyze(batch.BatchId, []string{"platform", "bank"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	var bankQuestion *models.ReconciliationPreviewEvent
	platformOrders := 0
	for _, event := range preview.Events {
		if event == nil {
			continue
		}
		if event.Source == rc.SourceKindAlipay && event.Selectable {
			platformOrders++
		}
		if event.Source == rc.SourceKindSavings && event.Group == rc.GroupQuestion {
			bankQuestion = event
		}
	}
	require.NotNil(t, bankQuestion)
	require.Equal(t, 2, platformOrders)
	require.Contains(t, bankQuestion.Reason, "平台订单分量候选")
	detail, err := Reconciliations.GetWorkspaceReviewDetail(env.ctx, env.uid, bankQuestion.EventId)
	require.NoError(t, err)
	assert.Equal(t, "platformEvidence", detail.ResolutionKind)
	require.Len(t, detail.Candidates, 2)
	assert.Contains(t, detail.Actions, "merge")
	assert.NotContains(t, detail.Actions, "independent")
	transactionsBefore := countTransactions(t, env.uid)
	chosen := detail.Candidates[0]
	ok, err := Reconciliations.DecideReviewEvent(env.ctx, env.uid, &models.ReconciliationReviewDecideRequest{
		RequestId:   "platform-evidence-1",
		EventId:     bankQuestion.EventId,
		Action:      "merge",
		CandidateId: chosen.EventId,
	})
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, transactionsBefore, countTransactions(t, env.uid))
	record := &models.ReconciliationEvent{}
	has, err := datastore.Container.UserDataStore.Choose(env.uid).NewSession(core.NewNullContext()).Where("uid=? AND event_id=?", env.uid, bankQuestion.EventId).Get(record)
	require.NoError(t, err)
	require.True(t, has)
	assert.Equal(t, rc.GroupIgnore, record.Group)
	assert.False(t, record.Selectable)
	claim := &models.ReconciliationComponentClaim{}
	has, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(core.NewNullContext()).Where("uid=? AND claim_kind=? AND claim_event_id=? AND evidence_event_id=?", env.uid, "platform", chosen.EventId, bankQuestion.EventId).Get(claim)
	require.NoError(t, err)
	assert.True(t, has)
	review, err := Reconciliations.GetWorkspaceReview(env.ctx, env.uid, "")
	require.NoError(t, err)
	for _, todo := range review.Todo {
		assert.NotEqual(t, bankQuestion.EventId, todo.EventId)
	}
}
