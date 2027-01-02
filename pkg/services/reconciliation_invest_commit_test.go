package services

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

func TestReconciliationRepeatedSameDayInvestmentTransfersCommit(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	csv := []byte("date,description,amount\n" +
		"2026-12-24,天天基金申购A,-80.00\n" +
		"2026-12-24,天天基金申购B,-80.00\n")
	env.upload(batch.BatchId, "file-savings", rc.SourceKindSavings, "savings.csv", csv)
	analyzed := env.analyze(batch.BatchId, []string{"file-savings"}, []string{"11", "17"})
	preview := env.preview(batch.BatchId, analyzed.BatchRev)

	eventIds := selectableIds(preview)
	require.Len(t, eventIds, 2)
	for _, event := range preview.Events {
		if event == nil || event.Group != rc.GroupNew {
			continue
		}
		assert.Equal(t, "17", event.TransferAccountId)
	}

	command, err := env.commit("commit-repeated-investment", batch.BatchId, analyzed.BatchRev, eventIds, fullMonthRanges("file-savings"))
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	require.NotNil(t, command.Counts)
	assert.Equal(t, 2, command.Counts.Succeeded)
	assert.Equal(t, 0, command.Counts.Failed)
	assert.Equal(t, int64(6), countTransactions(t, env.uid))
	balances := accountBalances(t, env.uid)
	assert.Equal(t, int64(44000), balances[11])
	assert.Equal(t, int64(16000), balances[17])
}

func TestCheckCrossSourceDuplicateIgnoresInvestmentTransferPostings(t *testing.T) {
	event := &models.ReconciliationPreviewEvent{
		EventId:           "evt-transfer",
		Time:              rc.DateAtNoonUnix("2026-12-20"),
		TransferAccountId: "17",
		Components: []*models.ReconciliationPreviewComponent{
			{AccountId: "11", SourceAmount: 1000},
			{AccountId: "17", SourceAmount: -1000},
		},
	}
	eventData, err := json.Marshal(event)
	require.NoError(t, err)
	posting := &models.ReconciliationPostedEvent{
		SourceKind:      rc.SourceKindSavings,
		AccountId:       11,
		Amount:          1000,
		TransactionTime: rc.DateAtNoonUnix("2026-12-20"),
		EventData:       string(eventData),
	}
	service := &ReconciliationService{}
	err = service.checkCrossSourceDuplicate(nil, 1, []*models.ReconciliationPostedEvent{posting}, 11, 1000, "2026-12-20", rc.SourceKindWechat)
	require.NoError(t, err)

	event.TransferAccountId = ""
	eventData, err = json.Marshal(event)
	require.NoError(t, err)
	posting.EventData = string(eventData)
	err = service.checkCrossSourceDuplicate(nil, 1, []*models.ReconciliationPostedEvent{posting}, 11, 1000, "2026-12-20", rc.SourceKindWechat)
	assert.ErrorIs(t, err, errs.ErrReconciliationConflict)
}
