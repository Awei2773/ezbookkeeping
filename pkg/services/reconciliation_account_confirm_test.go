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
)

func TestReconciliationAccountConfirmationFlow(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	files := []struct {
		fileId  string
		kind    string
		name    string
		account string
	}{
		{"file-savings", rc.SourceKindSavings, "招行储蓄卡_2026-12.pdf", "11"},
		{"file-card", rc.SourceKindCard, "招行信用卡_2026-12.pdf", "15"},
		{"file-wechat", rc.SourceKindWechat, "微信支付_2026-12.xlsx", "12"},
		{"file-alipay", rc.SourceKindAlipay, "支付宝_2026-12.csv", "14"},
	}
	fileIds := make([]string, 0, len(files))
	for _, file := range files {
		env.upload(batch.BatchId, file.fileId, file.kind, file.name, fixtureData(t, file.name))
		fileIds = append(fileIds, file.fileId)
	}
	analyzed, err := Reconciliations.AnalyzeBatch(env.ctx, env.uid, &models.ReconciliationAnalyzeRequest{
		BatchId:                    batch.BatchId,
		FileIds:                    fileIds,
		RequireAccountConfirmation: true,
	})
	require.NoError(t, err)
	preview := env.preview(batch.BatchId, analyzed.BatchRev)
	require.Len(t, preview.Files, 4)
	for _, file := range preview.Files {
		assert.False(t, file.AccountConfirmed)
		assert.NotEmpty(t, file.AccountCandidates)
	}
	_, exists, settingErr := Reconciliations.getSetting(env.ctx, env.uid, "binding:savings")
	require.NoError(t, settingErr)
	assert.False(t, exists, "new-mode analysis must not persist source bindings")

	selected := selectableIds(preview)
	_, err = env.commit("commit-before-confirm", batch.BatchId, analyzed.BatchRev, selected, nil)
	assert.ErrorIs(t, err, errs.ErrReconciliationConflict, "unconfirmed files must not be committed")

	makeConfirmFiles := func(invalidSavings bool) []*models.ReconciliationConfirmAccountFile {
		result := make([]*models.ReconciliationConfirmAccountFile, 0, len(preview.Files))
		for _, file := range preview.Files {
			accountId := ""
			for _, item := range files {
				if item.fileId == file.FileId {
					accountId = item.account
				}
			}
			if invalidSavings && file.FileId == "file-savings" {
				accountId = "12"
			}
			result = append(result, &models.ReconciliationConfirmAccountFile{
				FileId: file.FileId, AccountId: accountId, Start: "2026-12-01", End: "2026-12-31",
			})
		}
		return result
	}
	_, err = Reconciliations.ConfirmAccounts(env.ctx, env.uid, &models.ReconciliationConfirmAccountsRequest{
		BatchId: batch.BatchId, PreviewRev: analyzed.BatchRev, Files: makeConfirmFiles(true),
	})
	assert.ErrorIs(t, err, errs.ErrReconciliationAccountNotFound)
	_, exists, settingErr = Reconciliations.getSetting(env.ctx, env.uid, "binding:savings")
	require.NoError(t, settingErr)
	assert.False(t, exists)

	confirmed, err := Reconciliations.ConfirmAccounts(env.ctx, env.uid, &models.ReconciliationConfirmAccountsRequest{
		BatchId: batch.BatchId, PreviewRev: analyzed.BatchRev, Files: makeConfirmFiles(false),
	})
	require.NoError(t, err)
	require.Len(t, confirmed.Files, 4)
	for _, file := range confirmed.Files {
		assert.True(t, file.AccountConfirmed)
		assert.Equal(t, "2026-12-01", file.RangeStart)
		assert.Equal(t, "2026-12-31", file.RangeEnd)
	}
	batchRecord, err := Reconciliations.getBatch(env.ctx, env.uid, batch.BatchId)
	require.NoError(t, err)
	assert.True(t, batchRecord.RequireAccountConfirmation)
	for kind, expected := range map[string]string{
		rc.SourceKindSavings: "11",
		rc.SourceKindCard:    "15",
		rc.SourceKindWechat:  "12",
		rc.SourceKindAlipay:  "14",
	} {
		value, found, settingErr := Reconciliations.getSetting(env.ctx, env.uid, "binding:"+kind)
		require.NoError(t, settingErr)
		require.True(t, found)
		assert.Equal(t, expected, value)
	}

	selected = selectableIds(confirmed)
	command, err := env.commit("commit-after-confirm", batch.BatchId, confirmed.PreviewRev, selected, nil)
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	require.NotNil(t, command.Counts)
	assert.Equal(t, 7, command.Counts.Succeeded)
}

func TestReconciliationAccountCandidatesWithoutSuggestion(t *testing.T) {
	env := setupRecTest(t)
	now := time.Now().Unix()
	_, err := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Insert(&models.Account{
		AccountId: 18, Uid: env.uid, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT,
		Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "招行备用卡", DisplayOrder: 6,
		Icon: 1, Color: "123456", Currency: "CNY", Balance: 0,
		CreatedUnixTime: now, UpdatedUnixTime: now,
	})
	require.NoError(t, err)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "file-savings", rc.SourceKindSavings, "招行储蓄卡_2026-12.pdf",
		fixtureData(t, "招行储蓄卡_2026-12.pdf"))
	analyzed, err := Reconciliations.AnalyzeBatch(env.ctx, env.uid, &models.ReconciliationAnalyzeRequest{
		BatchId: batch.BatchId, FileIds: []string{"file-savings"}, RequireAccountConfirmation: true,
	})
	require.NoError(t, err)
	preview := env.preview(batch.BatchId, analyzed.BatchRev)
	require.Len(t, preview.Files, 1)
	file := preview.Files[0]
	assert.Equal(t, "ok", file.Status)
	assert.Empty(t, file.Error)
	assert.Empty(t, file.AccountId)
	assert.False(t, file.AccountConfirmed)
	assert.Len(t, file.AccountCandidates, 2)
	assert.Empty(t, preview.Events, "a file without a confirmed account must not generate entry events")

	confirmed, err := Reconciliations.ConfirmAccounts(env.ctx, env.uid, &models.ReconciliationConfirmAccountsRequest{
		BatchId: batch.BatchId, PreviewRev: analyzed.BatchRev,
		Files: []*models.ReconciliationConfirmAccountFile{{
			FileId: "file-savings", AccountId: "11", Start: "2026-12-01", End: "2026-12-31",
		}},
	})
	require.NoError(t, err)
	require.Len(t, confirmed.Files, 1)
	assert.Equal(t, "11", confirmed.Files[0].AccountId)
	assert.True(t, confirmed.Files[0].AccountConfirmed)
	assert.NotEmpty(t, confirmed.Events)
	for _, event := range confirmed.Events {
		assert.Equal(t, "11", event.AccountId)
	}
	value, found, settingErr := Reconciliations.getSetting(env.ctx, env.uid, "binding:savings")
	require.NoError(t, settingErr)
	require.True(t, found)
	assert.Equal(t, "11", value)
}
