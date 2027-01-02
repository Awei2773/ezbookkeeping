package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
)

func TestReconciliationTransactionEvidenceReadback(t *testing.T) {
	env := setupRecTest(t)
	runFourSourceImport(t, env)

	rows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "2026-12")
	require.NoError(t, err)
	rowsByTitle := make(map[string]*models.ReconciliationWorkspaceRow, len(rows))
	for _, row := range rows {
		rowsByTitle[row.Title] = row
	}

	mergedRow := rowsByTitle["巷口面馆 工作午餐"]
	require.NotNil(t, mergedRow)
	evidence, err := Reconciliations.GetTransactionEvidence(env.ctx, env.uid, mergedRow.Id)
	require.NoError(t, err)
	require.Len(t, evidence.Evidence, 1)
	item := evidence.Evidence[0]
	assert.Equal(t, "wechat", item.SourceKind)
	assert.Equal(t, "wechat", item.Channel)
	assert.Equal(t, "微信零钱", item.AccountName)
	assert.Equal(t, int32(1), item.BatchSeq)
	assert.Contains(t, item.FileNames, "微信支付_2026-12.xlsx")
	assert.Equal(t, "merge", item.Group)
	assert.Equal(t, "voucher", item.Verify)
	assert.Equal(t, mergedRow.Id, item.TransactionId)
	assert.Contains(t, item.RelatedTransactionIds, mergedRow.Id)

	manualRow := rowsByTitle["山间书店 图书"]
	require.NotNil(t, manualRow)
	manualEvidence, err := Reconciliations.GetTransactionEvidence(env.ctx, env.uid, manualRow.Id)
	require.NoError(t, err)
	assert.Empty(t, manualEvidence.Evidence)

	_, err = Reconciliations.GetTransactionEvidence(env.ctx, env.uid, "999999")
	assert.ErrorIs(t, err, errs.ErrTransactionNotFound)
}
