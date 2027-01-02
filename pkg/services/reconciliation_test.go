package services

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

type recTestEnv struct {
	t       *testing.T
	uid     int64
	dir     string
	config  *settings.Config
	ctx     core.Context
	cleanup func()
}

func setupRecTest(t *testing.T) *recTestEnv {
	t.Helper()
	previousNow := reconciliationNow
	reconciliationNow = func() time.Time {
		return time.Date(2026, 12, 28, 10, 0, 0, 0, cstLocation)
	}
	t.Cleanup(func() { reconciliationNow = previousNow })

	dir := t.TempDir()
	config := &settings.Config{
		WorkingPath: dir,
		DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType:          settings.Sqlite3DbType,
			DatabasePath:          filepath.Join(dir, "test.db"),
			MaxOpenConnection:     2,
			MaxIdleConnection:     1,
			ConnectionMaxLifeTime: 30,
		},
		EnableReconciliation:      true,
		EnableReconciliationWrite: true,
		MaxReconciliationFileSize: 20 * 1024 * 1024,
		UuidGeneratorType:         settings.InternalUuidGeneratorType,
		UuidServerId:              1,
	}
	require.NoError(t, datastore.InitializeDataStore(config))
	registerRecTestDatabaseCleanup(t)
	require.NoError(t, uuid.InitializeUuidGenerator(config))
	settings.SetCurrentConfig(config)

	db := datastore.Container.UserDataStore
	require.NoError(t, db.SyncStructs(
		&models.Account{},
		&models.Transaction{},
		&models.TransactionCategory{},
		&models.TransactionTagGroup{},
		&models.TransactionTag{},
		&models.TransactionTagIndex{},
		&models.TransactionTemplate{},
		&models.TransactionPictureInfo{},
		&models.ReconciliationBatch{},
		&models.ReconciliationFile{},
		&models.ReconciliationPreview{},
		&models.ReconciliationEvent{},
		&models.ReconciliationCommandRecord{},
		&models.ReconciliationPostedEvent{},
		&models.ReconciliationAnchor{},
		&models.ReconciliationBaseline{},
		&models.ReconciliationBaselineHistory{},
		&models.ReconciliationComponentClaim{},
		&models.ReconciliationSetting{},
		&models.ReconciliationRule{},
		&models.ReconciliationReviewItem{},
	))

	env := &recTestEnv{t: t, uid: 1, dir: dir, config: config, ctx: core.NewNullContext()}
	now := time.Now().Unix()
	session := db.Choose(1).NewSession(env.ctx)
	accounts := []*models.Account{
		{AccountId: 11, Uid: 1, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "招行储蓄卡", DisplayOrder: 1, Icon: 1, Color: "123456", Currency: "CNY", Balance: 60000, CreatedUnixTime: now, UpdatedUnixTime: now},
		{AccountId: 12, Uid: 1, Category: models.ACCOUNT_CATEGORY_VIRTUAL, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "微信零钱", DisplayOrder: 2, Icon: 1, Color: "123456", Currency: "CNY", Balance: -2200, CreatedUnixTime: now, UpdatedUnixTime: now},
		{AccountId: 14, Uid: 1, Category: models.ACCOUNT_CATEGORY_VIRTUAL, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "支付宝余额", DisplayOrder: 3, Icon: 1, Color: "123456", Currency: "CNY", Balance: -1600, CreatedUnixTime: now, UpdatedUnixTime: now},
		{AccountId: 15, Uid: 1, Category: models.ACCOUNT_CATEGORY_CREDIT_CARD, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "招行信用卡", DisplayOrder: 4, Icon: 1, Color: "123456", Currency: "CNY", Balance: 0, CreatedUnixTime: now, UpdatedUnixTime: now},
		{AccountId: 17, Uid: 1, Category: models.ACCOUNT_CATEGORY_INVESTMENT, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "天天基金", DisplayOrder: 5, Icon: 1, Color: "123456", Currency: "CNY", Balance: 0, CreatedUnixTime: now, UpdatedUnixTime: now},
	}
	for _, account := range accounts {
		_, err := session.Insert(account)
		require.NoError(t, err)
	}
	categories := []*models.TransactionCategory{
		{CategoryId: 200, Uid: 1, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 0, Name: "日常", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now},
		{CategoryId: 210, Uid: 1, Type: models.CATEGORY_TYPE_INCOME, ParentCategoryId: 0, Name: "收入", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now},
		{CategoryId: 301, Uid: 1, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 200, Name: "餐饮", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now},
		{CategoryId: 302, Uid: 1, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 200, Name: "日用", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now},
		{CategoryId: 303, Uid: 1, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 200, Name: "学习", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now},
		{CategoryId: 304, Uid: 1, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 200, Name: "投资", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now},
		{CategoryId: 305, Uid: 1, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 200, Name: "出行", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now},
		{CategoryId: 306, Uid: 1, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 200, Name: "购物", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now},
		{CategoryId: 307, Uid: 1, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 200, Name: "其他", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now},
		{CategoryId: 311, Uid: 1, Type: models.CATEGORY_TYPE_INCOME, ParentCategoryId: 210, Name: "退款", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now},
		{CategoryId: 312, Uid: 1, Type: models.CATEGORY_TYPE_INCOME, ParentCategoryId: 210, Name: "其他收入", Icon: 1, Color: "123456", CreatedUnixTime: now, UpdatedUnixTime: now},
	}
	for _, category := range categories {
		_, err := session.Insert(category)
		require.NoError(t, err)
	}
	manualTransactions := []*models.Transaction{
		{TransactionId: 9001, Uid: 1, Type: models.TRANSACTION_DB_TYPE_EXPENSE, CategoryId: 301, AccountId: 12, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-12-15")), TimezoneUtcOffset: 480, Amount: 2200, Comment: "巷口面馆 工作午餐", CreatedUnixTime: now, UpdatedUnixTime: now},
		{TransactionId: 9002, Uid: 1, Type: models.TRANSACTION_DB_TYPE_EXPENSE, CategoryId: 303, AccountId: 14, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-12-08")), TimezoneUtcOffset: 480, Amount: 1600, Comment: "山间书店 图书", CreatedUnixTime: now, UpdatedUnixTime: now},
	}
	for _, transaction := range manualTransactions {
		_, err := session.Insert(transaction)
		require.NoError(t, err)
	}
	return env
}

func registerRecTestDatabaseCleanup(t *testing.T) {
	t.Helper()
	if datastore.Container.UserDataStore == nil {
		return
	}
	if db, ok := datastore.Container.UserDataStore.Get(0).(*datastore.XOrmDatabase); ok {
		t.Cleanup(func() {
			_ = db.Close()
		})
	}
}

func fixtureData(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "reconciliation", "fixtures", name))
	require.NoError(t, err)
	return data
}

func requirePDFTool(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("PDF text extraction behavior differs on Windows")
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}
}

func (e *recTestEnv) upload(batchId string, fileId string, kind string, name string, data []byte) *models.ReconciliationUploadResult {
	e.t.Helper()
	result, err := Reconciliations.UploadFile(e.ctx, e.uid, batchId, fileId, kind, name, data)
	require.NoError(e.t, err)
	return result
}

func (e *recTestEnv) analyze(batchId string, fileIds []string, accountIds []string) *models.ReconciliationAnalyzeResult {
	e.t.Helper()
	result, err := Reconciliations.AnalyzeBatch(e.ctx, e.uid, &models.ReconciliationAnalyzeRequest{BatchId: batchId, FileIds: fileIds, AccountIds: accountIds})
	require.NoError(e.t, err)
	return result
}

func (e *recTestEnv) preview(batchId string, rev int32) *models.ReconciliationPreviewResponse {
	e.t.Helper()
	preview, err := Reconciliations.GetPreview(e.ctx, e.uid, batchId, &rev)
	require.NoError(e.t, err)
	return preview
}

func selectableIds(preview *models.ReconciliationPreviewResponse) []string {
	result := make([]string, 0)
	for _, event := range preview.Events {
		if event.Selectable && (event.Group == rc.GroupNew || event.Group == rc.GroupMerge) {
			result = append(result, event.EventId)
		}
	}
	return result
}

func (e *recTestEnv) commit(prefix string, batchId string, rev int32, events []string, ranges []*models.ReconciliationFileRange) (*models.ReconciliationCommand, error) {
	return Reconciliations.CommitBatch(e.ctx, e.uid, &models.ReconciliationCommitRequest{
		RequestId:  prefix,
		BatchId:    batchId,
		PreviewRev: rev,
		EventIds:   events,
		FileRanges: ranges,
	})
}

func fullMonthRanges(fileIds ...string) []*models.ReconciliationFileRange {
	ranges := make([]*models.ReconciliationFileRange, 0, len(fileIds))
	for _, id := range fileIds {
		ranges = append(ranges, &models.ReconciliationFileRange{FileId: id, Start: "2026-12-01", End: "2026-12-31"})
	}
	return ranges
}

func countTransactions(t *testing.T, uid int64) int64 {
	t.Helper()
	count, err := datastore.Container.UserDataStore.Choose(uid).NewSession(core.NewNullContext()).Where("uid=? AND deleted=?", uid, false).Count(&models.Transaction{})
	require.NoError(t, err)
	return count
}

func accountBalances(t *testing.T, uid int64) map[int64]int64 {
	t.Helper()
	var accounts []*models.Account
	require.NoError(t, datastore.Container.UserDataStore.Choose(uid).NewSession(core.NewNullContext()).Where("uid=? AND deleted=?", uid, false).Find(&accounts))
	result := make(map[int64]int64)
	for _, account := range accounts {
		result[account.AccountId] = account.Balance
	}
	return result
}

func TestReconciliationFourSourceImportCommitAndReadback(t *testing.T) {
	requirePDFTool(t)
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)

	files := map[string]struct {
		fileId string
		kind   string
		name   string
	}{
		"savings": {"file-savings", rc.SourceKindSavings, "招行储蓄卡_2026-12.pdf"},
		"card":    {"file-card", rc.SourceKindCard, "招行信用卡_2026-12.pdf"},
		"wechat":  {"file-wechat", rc.SourceKindWechat, "微信支付_2026-12.xlsx"},
		"alipay":  {"file-alipay", rc.SourceKindAlipay, "支付宝_2026-12.csv"},
	}
	fileIds := make([]string, 0)
	for _, item := range files {
		env.upload(batch.BatchId, item.fileId, item.kind, item.name, fixtureData(t, item.name))
		fileIds = append(fileIds, item.fileId)
	}
	analyzed := env.analyze(batch.BatchId, fileIds, []string{"11", "12", "14", "15", "17"})
	assert.Equal(t, int32(5), analyzed.BatchRev)
	preview := env.preview(batch.BatchId, analyzed.BatchRev)
	require.Len(t, preview.Files, 4)
	assert.Equal(t, 6, preview.Counts.New)
	assert.Equal(t, 1, preview.Counts.Merge)
	assert.Equal(t, 2, preview.Counts.Question)
	assert.Equal(t, 1, preview.Counts.Ignore)

	fileById := make(map[string]*models.ReconciliationPreviewFile)
	for _, file := range preview.Files {
		fileById[file.FileId] = file
	}
	assert.Equal(t, "2026-12-06", fileById["file-savings"].RangeStart)
	assert.Equal(t, "2026-12-24", fileById["file-savings"].RangeEnd)
	assert.Equal(t, "2026-12-09", fileById["file-card"].RangeStart)
	assert.Equal(t, "2026-12-12", fileById["file-wechat"].RangeStart)
	assert.Equal(t, "2026-12-08", fileById["file-alipay"].RangeStart)

	// Every source row is persisted into the same unified event table; preview
	// metadata no longer embeds the event list as JSON.
	var unifiedEvents []*models.ReconciliationEvent
	require.NoError(t, datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND batch_id=? AND rev=?", env.uid, batch.BatchId, analyzed.BatchRev).Find(&unifiedEvents))
	require.Len(t, unifiedEvents, len(preview.Events))
	foundWechatName := false
	for _, eventRecord := range unifiedEvents {
		assert.NotEmpty(t, eventRecord.Name)
		assert.NotEqual(t, "/", eventRecord.Name)
		assert.NotEqual(t, eventRecord.Name, eventRecord.Description)
		if eventRecord.SourceKind == rc.SourceKindWechat && eventRecord.Name == "巷口面馆" {
			assert.Equal(t, "工作午餐", eventRecord.Description)
			foundWechatName = true
		}
	}
	assert.True(t, foundWechatName)
	previewRecord := &models.ReconciliationPreview{}
	hasPreview, previewErr := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).
		Where("uid=? AND batch_id=? AND rev=?", env.uid, batch.BatchId, analyzed.BatchRev).Get(previewRecord)
	require.NoError(t, previewErr)
	require.True(t, hasPreview)
	assert.NotContains(t, previewRecord.Data, `"events"`)

	selected := selectableIds(preview)
	require.Len(t, selected, 7)
	ranges := fullMonthRanges("file-savings", "file-card", "file-wechat", "file-alipay")
	command, err := env.commit("commit-1", batch.BatchId, analyzed.BatchRev, selected, ranges)
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	require.NotNil(t, command.Counts)
	assert.Equal(t, 7, command.Counts.Succeeded)
	assert.Equal(t, 0, command.Counts.Failed)

	// Progress can be queried by the original requestId and by commandId.
	byRequest, err := Reconciliations.GetProgress(env.ctx, env.uid, "commit-1", "")
	require.NoError(t, err)
	assert.Equal(t, command.CommandId, byRequest.CommandId)
	byCommand, err := Reconciliations.GetProgress(env.ctx, env.uid, "", command.CommandId)
	require.NoError(t, err)
	assert.Equal(t, command.RequestId, byCommand.RequestId)

	// Native ledger: 2 manual + 7 new transactions.
	assert.Equal(t, int64(9), countTransactions(t, env.uid))
	balances := accountBalances(t, env.uid)
	assert.Equal(t, int64(45500), balances[11])
	assert.Equal(t, int64(8000), balances[17])
	assert.Equal(t, int64(-9000), balances[15])
	assert.Equal(t, int64(-2200), balances[12])
	assert.Equal(t, int64(-1600), balances[14])

	// Native transaction readback through the native service.
	nativeTransactions, err := Transactions.GetAllTransactions(env.ctx, env.uid, 100, false)
	require.NoError(t, err)
	assert.Len(t, nativeTransactions, 9)

	rows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Len(t, rows, 9)
	byTitle := make(map[string]*models.ReconciliationWorkspaceRow)
	for _, row := range rows {
		byTitle[row.Title] = row
	}
	merged := byTitle["巷口面馆 工作午餐"]
	require.NotNil(t, merged)
	assert.Equal(t, "微信支付 · 补证", merged.Source)
	assert.Equal(t, "voucher", merged.Verify)
	assert.Equal(t, "wechat", merged.Channel)
	savingsRow := byTitle["青禾百货-储蓄卡出资"]
	require.NotNil(t, savingsRow)
	assert.Equal(t, "招行储蓄卡", savingsRow.Source)
	assert.Equal(t, "bank", savingsRow.Channel)
	assert.Equal(t, int64(-5000), savingsRow.Amount)
	assert.Equal(t, "购物", savingsRow.Category)

	accounts, err := Reconciliations.GetWorkspaceAccounts(env.ctx, env.uid, "")
	require.NoError(t, err)
	require.Len(t, accounts, 5)
	assert.Equal(t, int64(-14500), accounts[0].Net)
	assert.Equal(t, "complete", string(workspaceCoverageStatus(t, env, "11")))
	coverage, err := Reconciliations.GetWorkspaceCoverage(env.ctx, env.uid, "")
	require.NoError(t, err)
	for _, item := range coverage {
		assert.Empty(t, item.Gaps, item.Name)
	}
	assert.NotEmpty(t, coverage[0].FileNames)

	statements, err := Reconciliations.GetWorkspaceStatements(env.ctx, env.uid, "")
	require.NoError(t, err)
	savingsStatement := statements[0]
	assert.Equal(t, int64(-14500), savingsStatement.Net)
	assert.Equal(t, int64(45500), *savingsStatement.Current)
	assert.Equal(t, int64(45500), *savingsStatement.End)
	assert.Nil(t, savingsStatement.Anchor)
	assert.Equal(t, "need-voucher", savingsStatement.ActionKey)

	review, err := Reconciliations.GetWorkspaceReview(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.True(t, review.Conflict.Pending)
	assert.Equal(t, int64(-1600), review.Conflict.HandAmount)
	assert.Equal(t, int64(-1800), review.Conflict.BillAmount)
	assert.Equal(t, int64(200), review.Conflict.Diff)

	batches, err := Reconciliations.GetWorkspaceBatches(env.ctx, env.uid)
	require.NoError(t, err)
	require.Len(t, batches, 1)
	assert.Equal(t, 1, batches[0].Seq)
	assert.Equal(t, 6, batches[0].NewRows)
	assert.Equal(t, 1, batches[0].MergeCount)
	assert.Equal(t, 7, batches[0].Counts.Done)

	stats, err := Reconciliations.GetWorkspaceStats(env.ctx, env.uid, "", "")
	require.NoError(t, err)
	assert.NotNil(t, stats.Assets)

	// Idempotent replay returns the same command and never posts duplicate transactions.
	replay, err := env.commit("commit-1", batch.BatchId, analyzed.BatchRev, selected, ranges)
	require.NoError(t, err)
	assert.Equal(t, command.CommandId, replay.CommandId)
	assert.Equal(t, int64(9), countTransactions(t, env.uid))

	// Same requestId with a different payload is rejected.
	_, err = env.commit("commit-1", batch.BatchId, analyzed.BatchRev, selected[:1], ranges)
	assert.ErrorIs(t, err, errs.ErrReconciliationRequestConflict)

	// Re-login simulation: reinitialize the datastore on the same database file.
	require.NoError(t, datastore.InitializeDataStore(env.config))
	registerRecTestDatabaseCleanup(t)
	settings.SetCurrentConfig(env.config)
	require.NoError(t, uuid.InitializeUuidGenerator(env.config))
	rowsAfterRelogin, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Len(t, rowsAfterRelogin, 9)
	balancesAfterRelogin := accountBalances(t, env.uid)
	assert.Equal(t, int64(45500), balancesAfterRelogin[11])
}

func workspaceCoverageStatus(t *testing.T, env *recTestEnv, accountId string) string {
	t.Helper()
	db := datastore.Container.UserDataStore
	var files []*models.ReconciliationFile
	require.NoError(t, db.Choose(env.uid).NewSession(env.ctx).Where("uid=? AND committed=? AND status=?", env.uid, true, "ok").Find(&files))
	accountIdValue, _ := parseAccountId(accountId)
	ranges := make([]rc.CoverageRange, 0)
	for _, file := range files {
		if file.AccountId == accountIdValue && file.RangeStart != "" {
			ranges = append(ranges, rc.CoverageRange{AccountId: file.AccountId, Start: file.RangeStart, End: file.RangeEnd, RowCount: int(file.RowCount)})
		}
	}
	return rc.ComputeCoverage("2026-12", accountIdValue, ranges).Status
}

func runFourSourceImport(t *testing.T, env *recTestEnv) (*models.ReconciliationPreviewResponse, *models.ReconciliationCommand, string) {
	t.Helper()
	requirePDFTool(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	fixtures := []struct {
		fileId string
		kind   string
		name   string
	}{
		{"file-savings", rc.SourceKindSavings, "招行储蓄卡_2026-12.pdf"},
		{"file-card", rc.SourceKindCard, "招行信用卡_2026-12.pdf"},
		{"file-wechat", rc.SourceKindWechat, "微信支付_2026-12.xlsx"},
		{"file-alipay", rc.SourceKindAlipay, "支付宝_2026-12.csv"},
	}
	fileIds := make([]string, 0, len(fixtures))
	for _, item := range fixtures {
		env.upload(batch.BatchId, item.fileId, item.kind, item.name, fixtureData(t, item.name))
		fileIds = append(fileIds, item.fileId)
	}
	analyzed := env.analyze(batch.BatchId, fileIds, []string{"11", "12", "14", "15", "17"})
	preview := env.preview(batch.BatchId, analyzed.BatchRev)
	command, err := env.commit("commit-main-"+batch.BatchId, batch.BatchId, analyzed.BatchRev, selectableIds(preview), fullMonthRanges(fileIds...))
	require.NoError(t, err)
	require.Equal(t, "completed", command.State)
	return preview, command, batch.BatchId
}

func TestReconciliationPreviewStaleAndInvalidRange(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	firstCsv := []byte("date,description,amount\n2026-12-25,测试一,-12.00\n")
	secondCsv := []byte("date,description,amount\n2026-12-26,测试二,-13.00\n")
	env.upload(batch.BatchId, "file-a", rc.SourceKindSavings, "first.csv", firstCsv)
	rev1 := env.analyze(batch.BatchId, []string{"file-a"}, []string{"11"}).BatchRev
	preview1 := env.preview(batch.BatchId, rev1)
	events1 := selectableIds(preview1)
	require.Len(t, events1, 1)

	_, err = env.commit("req-invalid-range", batch.BatchId, rev1, events1, []*models.ReconciliationFileRange{{FileId: "file-a", Start: "2026-12-31", End: "2026-12-01"}})
	assert.ErrorIs(t, err, errs.ErrReconciliationDateRangeInvalid)
	_, err = env.commit("req-invalid-range-format", batch.BatchId, rev1, events1, []*models.ReconciliationFileRange{{FileId: "file-a", Start: "2026-12-1", End: "2026-12-31"}})
	assert.ErrorIs(t, err, errs.ErrReconciliationDateRangeInvalid)
	_, err = env.commit("req-invalid-file", batch.BatchId, rev1, events1, []*models.ReconciliationFileRange{{FileId: "missing-file", Start: "2026-12-01", End: "2026-12-31"}})
	assert.ErrorIs(t, err, errs.ErrReconciliationFileNotFound)
	assert.Equal(t, int64(2), countTransactions(t, env.uid))

	// Uploading a new file advances the batch revision; the old preview becomes stale.
	env.upload(batch.BatchId, "file-b", rc.SourceKindSavings, "second.csv", secondCsv)
	assert.Equal(t, int32(3), currentBatchRev(t, env, batch.BatchId))
	_, err = env.commit("req-stale-1", batch.BatchId, rev1, events1, nil)
	assert.ErrorIs(t, err, errs.ErrReconciliationPreviewStale)
	_, err = Reconciliations.GetPreview(env.ctx, env.uid, batch.BatchId, &rev1)
	assert.ErrorIs(t, err, errs.ErrReconciliationPreviewStale)

	rev3 := env.analyze(batch.BatchId, []string{"file-a", "file-b"}, []string{"11"}).BatchRev
	preview3 := env.preview(batch.BatchId, rev3)
	assert.Equal(t, 2, preview3.Counts.New)
	_, err = env.commit("req-stale-2", batch.BatchId, rev1, events1, nil)
	assert.ErrorIs(t, err, errs.ErrReconciliationPreviewStale)
	command, err := env.commit("req-ok", batch.BatchId, rev3, selectableIds(preview3), fullMonthRanges("file-a", "file-b"))
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	assert.Equal(t, int64(4), countTransactions(t, env.uid))
}

func currentBatchRev(t *testing.T, env *recTestEnv, batchId string) int32 {
	t.Helper()
	batch := &models.ReconciliationBatch{}
	has, err := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Where("uid=? AND batch_id=?", env.uid, batchId).Get(batch)
	require.NoError(t, err)
	require.True(t, has)
	return batch.Rev
}

func TestReconciliationFailedFileIsolationAndReupload(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	goodCsv := []byte("date,description,amount\n2026-12-27,失败隔离测试,-15.00\n")
	env.upload(batch.BatchId, "file-good", rc.SourceKindSavings, "good.csv", goodCsv)
	env.upload(batch.BatchId, "file-bad", rc.SourceKindSavings, "broken.pdf", []byte("%PDF-1.4\nthis is not a pdf"))
	rev := env.analyze(batch.BatchId, []string{"file-good", "file-bad"}, []string{"11"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	byId := make(map[string]*models.ReconciliationPreviewFile)
	for _, file := range preview.Files {
		byId[file.FileId] = file
	}
	assert.Equal(t, "ok", byId["file-good"].Status)
	assert.Equal(t, "error", byId["file-bad"].Status)
	assert.NotEmpty(t, byId["file-bad"].Error)
	assert.NotEmpty(t, byId["file-bad"].Error)
	assert.Equal(t, 1, preview.Counts.New)
	events := selectableIds(preview)
	require.Len(t, events, 1)
	command, err := env.commit("commit-isolation", batch.BatchId, rev, events, fullMonthRanges("file-good", "file-bad"))
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	assert.Equal(t, int64(3), countTransactions(t, env.uid))

	// A failed file can be replaced by the same client fileId and re-analysed.
	batch2, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch2.BatchId, "file-bad", rc.SourceKindSavings, "broken.pdf", []byte("%PDF-1.4\nthis is not a pdf"))
	rev2 := env.analyze(batch2.BatchId, []string{"file-bad"}, []string{"11"}).BatchRev
	previewFailed := env.preview(batch2.BatchId, rev2)
	require.Len(t, previewFailed.Files, 1)
	assert.Equal(t, "error", previewFailed.Files[0].Status)
	replacementCsv := []byte("date,description,amount\n2026-12-28,重传修复,-9.00\n")
	env.upload(batch2.BatchId, "file-bad", rc.SourceKindSavings, "fixed.csv", replacementCsv)
	rev3 := env.analyze(batch2.BatchId, []string{"file-bad"}, []string{"11"}).BatchRev
	previewFixed := env.preview(batch2.BatchId, rev3)
	require.Len(t, previewFixed.Files, 1)
	assert.Equal(t, "ok", previewFixed.Files[0].Status)
	assert.Equal(t, "fixed.csv", previewFixed.Files[0].Name)
	assert.Equal(t, 1, previewFixed.Counts.New)
	_, err = env.commit("commit-reupload", batch2.BatchId, rev3, selectableIds(previewFixed), nil)
	require.NoError(t, err)
	assert.Equal(t, int64(4), countTransactions(t, env.uid))
}

func TestReconciliationDuplicateContentDeduplicated(t *testing.T) {
	env := setupRecTest(t)
	content := []byte("date,description,amount\n2026-12-25,重复内容,-12.00\n")
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "file-a", rc.SourceKindSavings, "a.csv", content)
	env.upload(batch.BatchId, "file-b", rc.SourceKindSavings, "b.csv", content)
	rev := env.analyze(batch.BatchId, []string{"file-a", "file-b"}, []string{"11"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.Len(t, preview.Files, 2)
	assert.False(t, preview.Files[0].Duplicate)
	assert.True(t, preview.Files[1].Duplicate)
	assert.Equal(t, 1, preview.Counts.New)
	assert.Equal(t, 1, preview.Counts.Total)
	_, err = env.commit("commit-dup", batch.BatchId, rev, selectableIds(preview), fullMonthRanges("file-a", "file-b"))
	require.NoError(t, err)
	assert.Equal(t, int64(3), countTransactions(t, env.uid))

	// Uploading the same bytes again in a new batch is marked duplicate and generates no events.
	batch2, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch2.BatchId, "file-c", rc.SourceKindSavings, "c.csv", content)
	rev2 := env.analyze(batch2.BatchId, []string{"file-c"}, []string{"11"}).BatchRev
	preview2 := env.preview(batch2.BatchId, rev2)
	require.Len(t, preview2.Files, 1)
	assert.True(t, preview2.Files[0].Duplicate)
	assert.Equal(t, 0, preview2.Counts.Total)
	assert.Equal(t, int64(3), countTransactions(t, env.uid))
}

func TestReconciliationUncommittedBatchRetryIsNotDuplicate(t *testing.T) {
	env := setupRecTest(t)
	content := []byte("date,description,amount\n2026-12-25,重复内容重试,-12.00\n")
	firstBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(firstBatch.BatchId, "file-first", rc.SourceKindSavings, "first.csv", content)
	firstRev := env.analyze(firstBatch.BatchId, []string{"file-first"}, []string{"11"}).BatchRev
	firstPreview := env.preview(firstBatch.BatchId, firstRev)
	require.Len(t, firstPreview.Files, 1)
	assert.False(t, firstPreview.Files[0].Duplicate)
	assert.Equal(t, 1, firstPreview.Counts.New)

	// The first batch was never committed (e.g. the browser timed out); re-uploading the
	// same bytes to a new batch must still produce a usable preview.
	retryBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(retryBatch.BatchId, "file-retry", rc.SourceKindSavings, "retry.csv", content)
	retryRev := env.analyze(retryBatch.BatchId, []string{"file-retry"}, []string{"11"}).BatchRev
	retryPreview := env.preview(retryBatch.BatchId, retryRev)
	require.Len(t, retryPreview.Files, 1)
	assert.False(t, retryPreview.Files[0].Duplicate)
	assert.Equal(t, 1, retryPreview.Counts.New)
	_, err = env.commit("commit-retry", retryBatch.BatchId, retryRev, selectableIds(retryPreview), fullMonthRanges("file-retry"))
	require.NoError(t, err)
	assert.Equal(t, int64(3), countTransactions(t, env.uid))

	// After a committed copy exists, duplicate uploads in a new batch are ignored again.
	thirdBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(thirdBatch.BatchId, "file-third", rc.SourceKindSavings, "third.csv", content)
	thirdRev := env.analyze(thirdBatch.BatchId, []string{"file-third"}, []string{"11"}).BatchRev
	thirdPreview := env.preview(thirdBatch.BatchId, thirdRev)
	require.Len(t, thirdPreview.Files, 1)
	assert.True(t, thirdPreview.Files[0].Duplicate)
	assert.Equal(t, 0, thirdPreview.Counts.New)
}

func TestReconciliationRefundDisplayNames(t *testing.T) {
	original := &models.ReconciliationPreviewEvent{EventId: "orig", Name: "发给周志成 (№0)"}
	linked := &models.ReconciliationPreviewEvent{
		EventId:    "ref-linked",
		Name:       "微信红包退款",
		DependsOn:  "orig",
		IsRefund:   true,
		Components: []*models.ReconciliationPreviewComponent{{Description: "微信红包退款"}},
	}
	fallback := &models.ReconciliationPreviewEvent{EventId: "ref-fallback", Name: "微信红包退款", IsRefund: true}
	fallbackTransfer := &models.ReconciliationPreviewEvent{EventId: "ref-transfer", Source: rc.SourceKindWechat, Name: "微信转账退款", IsRefund: true}
	named := &models.ReconciliationPreviewEvent{EventId: "ref-named", Source: rc.SourceKindAlipay, Name: "山间书店", IsRefund: true}
	events := []*models.ReconciliationPreviewEvent{original, linked, fallback, fallbackTransfer, named}
	eventRows := []*rowsWithFile{
		{Row: &rc.ParsedRow{Type: "微信红包（单发）"}},
		{Row: &rc.ParsedRow{IsRefund: true, Type: "微信红包-退款", Status: "已全额退款"}},
		{Row: &rc.ParsedRow{IsRefund: true, Type: "微信红包-退款", Status: "已全额退款"}},
		{Row: &rc.ParsedRow{IsRefund: true, Type: "转账-退款", Status: "已全额退款"}},
		{Row: &rc.ParsedRow{Name: "山间书店", IsRefund: true, Type: "退款成功"}},
	}
	applyRefundDisplayNames(events, eventRows, nil)
	assert.Equal(t, "退款 · 周志成 (№0)", linked.Name)
	assert.Equal(t, "退款 · 周志成 (№0)", linked.Components[0].Description)
	assert.Equal(t, "微信红包退款", fallback.Name)
	assert.Equal(t, "微信转账退款", fallbackTransfer.Name)
	assert.Equal(t, "退款 · 山间书店", named.Name)
}

func TestReconciliationUserIsolation(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "file-a", rc.SourceKindSavings, "a.csv", []byte("date,description,amount\n2026-12-25,隔离测试,-12.00\n"))
	rev := env.analyze(batch.BatchId, []string{"file-a"}, []string{"11"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	events := selectableIds(preview)

	otherUid := int64(2)
	_, err = Reconciliations.GetPreview(env.ctx, otherUid, batch.BatchId, &rev)
	assert.ErrorIs(t, err, errs.ErrReconciliationBatchNotFound)
	_, err = Reconciliations.UploadFile(env.ctx, otherUid, batch.BatchId, "x", rc.SourceKindSavings, "x.csv", []byte("date,description,amount\n2026-12-25,x,-1.00\n"))
	assert.ErrorIs(t, err, errs.ErrReconciliationBatchNotFound)
	_, err = Reconciliations.AnalyzeBatch(env.ctx, otherUid, &models.ReconciliationAnalyzeRequest{BatchId: batch.BatchId, FileIds: []string{"file-a"}, AccountIds: []string{"11"}})
	assert.ErrorIs(t, err, errs.ErrReconciliationBatchNotFound)
	_, err = Reconciliations.CommitBatch(env.ctx, otherUid, &models.ReconciliationCommitRequest{RequestId: "other-request", BatchId: batch.BatchId, PreviewRev: rev, EventIds: events})
	assert.ErrorIs(t, err, errs.ErrReconciliationBatchNotFound)
	_, err = Reconciliations.GetProgress(env.ctx, otherUid, "other-request", "")
	assert.ErrorIs(t, err, errs.ErrReconciliationCommandNotFound)

	otherRows, err := Reconciliations.GetWorkspaceRows(env.ctx, otherUid, "")
	require.NoError(t, err)
	assert.Empty(t, otherRows)

	// The owner is unaffected and the same requestId is still usable by the owner.
	command, err := env.commit("other-request", batch.BatchId, rev, events, nil)
	require.NoError(t, err)
	_, err = Reconciliations.RetryBatch(env.ctx, otherUid, &models.ReconciliationRetryRequest{RequestId: "retry-other", CommandId: command.CommandId, EventIds: events})
	assert.ErrorIs(t, err, errs.ErrReconciliationCommandNotFound)
	assert.Equal(t, int64(3), countTransactions(t, env.uid))
}

func TestReconciliationOpeningAnchorFlow(t *testing.T) {
	env := setupRecTest(t)
	_, _, _ = runFourSourceImport(t, env)

	_, err := Reconciliations.SetAnchor(env.ctx, env.uid, &models.ReconciliationAnchorRequest{AccountId: "11", Period: "2026-12", Amount: "not-a-number"})
	assert.ErrorIs(t, err, errs.ErrReconciliationAmountInvalid)
	ok, err := Reconciliations.SetAnchor(env.ctx, env.uid, &models.ReconciliationAnchorRequest{AccountId: "11", Period: "2026-12", Amount: "455.00"})
	require.NoError(t, err)
	assert.True(t, ok)

	// The seeded account starts with an implicit 600.00 opening. Native account
	// creation stores that as a MODIFY_BALANCE row; add the equivalent row
	// before previewing so the preview version binds to it.
	nowUnix := time.Now().Unix()
	_, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Insert(&models.Transaction{
		TransactionId:        9900,
		Uid:                  env.uid,
		Type:                 models.TRANSACTION_DB_TYPE_MODIFY_BALANCE,
		AccountId:            11,
		RelatedAccountId:     11,
		TransactionTime:      utils.GetMinTransactionTimeFromUnixTime(rc.DateAtNoonUnix("2026-12-01")),
		TimezoneUtcOffset:    480,
		Amount:               60000,
		RelatedAccountAmount: 60000,
		Comment:              "期初余额",
		CreatedUnixTime:      nowUnix,
		UpdatedUnixTime:      nowUnix,
	})
	require.NoError(t, err)

	preview, err := Reconciliations.PreviewOpening(env.ctx, env.uid, &models.ReconciliationOpeningPreviewRequest{AccountId: "11", Period: "2026-12"})
	require.NoError(t, err)
	assert.Nil(t, preview.Base)
	assert.Equal(t, int64(60000), preview.Suggestion)
	assert.Equal(t, int64(45500), *preview.Anchor)
	assert.Equal(t, int64(45500), *preview.End)
	assert.Equal(t, int64(45500), *preview.Current)
	assert.Empty(t, preview.Gaps)
	assert.Equal(t, 4, preview.AffectedRows)
	version := preview.PreviewVersion
	require.NotEmpty(t, version)

	ok, err = Reconciliations.ConfirmOpening(env.ctx, env.uid, &models.ReconciliationOpeningConfirmRequest{RequestId: "opening-1", AccountId: "11", Period: "2026-12", PreviewVersion: version, Baseline: 60000, Reason: "期末反推"})
	require.NoError(t, err)
	assert.True(t, ok)
	accounts, err := Reconciliations.GetWorkspaceAccounts(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Equal(t, int64(60000), *accounts[0].Base)
	assert.Equal(t, int64(45500), *accounts[0].Anchor)
	assert.Equal(t, "matches-voucher", accounts[0].StatusKey)
	statements, err := Reconciliations.GetWorkspaceStatements(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Equal(t, "match", statements[0].ActionKey)
	require.NotNil(t, statements[0].Delta)
	assert.Equal(t, int64(0), *statements[0].Delta)

	// Same requestId + same payload replays; same requestId + different payload conflicts.
	ok, err = Reconciliations.ConfirmOpening(env.ctx, env.uid, &models.ReconciliationOpeningConfirmRequest{RequestId: "opening-1", AccountId: "11", Period: "2026-12", PreviewVersion: version, Baseline: 60000, Reason: "期末反推"})
	require.NoError(t, err)
	assert.True(t, ok)
	_, err = Reconciliations.ConfirmOpening(env.ctx, env.uid, &models.ReconciliationOpeningConfirmRequest{RequestId: "opening-1", AccountId: "11", Period: "2026-12", PreviewVersion: version, Baseline: 59000, Reason: "改变金额"})
	assert.ErrorIs(t, err, errs.ErrReconciliationRequestConflict)

	// A changed preview version is stale.
	_, err = Reconciliations.ConfirmOpening(env.ctx, env.uid, &models.ReconciliationOpeningConfirmRequest{RequestId: "opening-2", AccountId: "11", Period: "2026-12", PreviewVersion: "v-stale", Baseline: 60000})
	assert.ErrorIs(t, err, errs.ErrReconciliationPreviewStale)

	// An account without an anchor cannot derive an opening; an uncovered account is blocked by coverage.
	_, err = Reconciliations.PreviewOpening(env.ctx, env.uid, &models.ReconciliationOpeningPreviewRequest{AccountId: "12", Period: "2026-12"})
	assert.ErrorIs(t, err, errs.ErrReconciliationBlocked)
	now := time.Now().Unix()
	_, err = datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Insert(&models.Account{AccountId: 16, Uid: env.uid, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "未覆盖账户", DisplayOrder: 5, Icon: 1, Color: "123456", Currency: "CNY", Balance: 0, CreatedUnixTime: now, UpdatedUnixTime: now})
	require.NoError(t, err)
	_, err = Reconciliations.SetAnchor(env.ctx, env.uid, &models.ReconciliationAnchorRequest{AccountId: "16", Period: "2026-12", Amount: "0.00"})
	require.NoError(t, err)
	_, err = Reconciliations.PreviewOpening(env.ctx, env.uid, &models.ReconciliationOpeningPreviewRequest{AccountId: "16", Period: "2026-12"})
	assert.ErrorIs(t, err, errs.ErrReconciliationBlocked)
}

func TestReconciliationReviewFixAndKeep(t *testing.T) {
	env := setupRecTest(t)
	_, _, _ = runFourSourceImport(t, env)
	review, err := Reconciliations.GetWorkspaceReview(env.ctx, env.uid, "")
	require.NoError(t, err)
	require.True(t, review.Conflict.Pending)
	eventId := review.Conflict.EventId
	require.NotEmpty(t, eventId)

	ok, err := Reconciliations.ResolveEvent(env.ctx, env.uid, &models.ReconciliationResolveEventRequest{EventId: eventId, Action: "fix"})
	require.NoError(t, err)
	assert.True(t, ok)
	reviewAfter, err := Reconciliations.GetWorkspaceReview(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.False(t, reviewAfter.Conflict.Pending)
	balances := accountBalances(t, env.uid)
	assert.Equal(t, int64(-1800), balances[14])

	var fixedTransaction models.Transaction
	has, err := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Where("uid=? AND transaction_id=?", env.uid, 9002).Get(&fixedTransaction)
	require.NoError(t, err)
	require.True(t, has)
	assert.Equal(t, int64(1800), fixedTransaction.Amount)
	rows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	found := false
	for _, row := range rows {
		if row.Title == "山间书店 图书" {
			found = true
			assert.Equal(t, int64(-1800), row.Amount)
		}
	}
	assert.True(t, found)

	// Keep leaves the original ledger untouched.
	env2 := setupRecTest(t)
	_, _, _ = runFourSourceImport(t, env2)
	review2, err := Reconciliations.GetWorkspaceReview(env2.ctx, env2.uid, "")
	require.NoError(t, err)
	ok, err = Reconciliations.ResolveEvent(env2.ctx, env2.uid, &models.ReconciliationResolveEventRequest{EventId: review2.Conflict.EventId, Action: "keep"})
	require.NoError(t, err)
	assert.True(t, ok)
	balances2 := accountBalances(t, env2.uid)
	assert.Equal(t, int64(-1600), balances2[14])
	var keptTransaction models.Transaction
	has, err = datastore.Container.UserDataStore.Choose(env2.uid).NewSession(env2.ctx).Where("uid=? AND transaction_id=?", env2.uid, 9002).Get(&keptTransaction)
	require.NoError(t, err)
	require.True(t, has)
	assert.Equal(t, int64(1600), keptTransaction.Amount)
	review2After, err := Reconciliations.GetWorkspaceReview(env2.ctx, env2.uid, "")
	require.NoError(t, err)
	assert.False(t, review2After.Conflict.Pending)
}

func TestReconciliationCategoryEditAndRules(t *testing.T) {
	env := setupRecTest(t)
	_, _, _ = runFourSourceImport(t, env)
	rows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	var targetId string
	for _, row := range rows {
		if row.Title == "青禾百货-储蓄卡出资" {
			targetId = row.Id
			assert.Equal(t, "购物", row.Category)
		}
	}
	require.NotEmpty(t, targetId)
	ok, err := Reconciliations.EditCategory(env.ctx, env.uid, &models.ReconciliationCategoryRequest{
		TransactionIds: []string{targetId},
		Category:       "出行",
		SaveRule:       true,
		RuleMerchant:   "青禾百货",
	})
	require.NoError(t, err)
	assert.True(t, ok)
	rowsAfter, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	for _, row := range rowsAfter {
		if row.Id == targetId {
			assert.Equal(t, "出行", row.Category)
		}
	}
	settingsView, err := Reconciliations.GetWorkspaceSettings(env.ctx, env.uid)
	require.NoError(t, err)
	require.Len(t, settingsView.Rules, 1)
	assert.Equal(t, "青禾百货", settingsView.Rules[0].Merchant)
	assert.Equal(t, "出行", settingsView.Rules[0].Category)
	ok, err = Reconciliations.RemoveRule(env.ctx, env.uid, &models.ReconciliationSettingsRuleRemoveRequest{Merchant: "青禾百货"})
	require.NoError(t, err)
	assert.True(t, ok)
	settingsAfter, err := Reconciliations.GetWorkspaceSettings(env.ctx, env.uid)
	require.NoError(t, err)
	assert.Empty(t, settingsAfter.Rules)

	_, err = Reconciliations.EditCategory(env.ctx, env.uid, &models.ReconciliationCategoryRequest{TransactionIds: []string{targetId}, Category: "不存在的分类"})
	assert.ErrorIs(t, err, errs.ErrTransactionCategoryNotFound)
	_, err = Reconciliations.EditCategory(env.ctx, env.uid, &models.ReconciliationCategoryRequest{TransactionIds: []string{"999999"}, Category: "出行"})
	assert.ErrorIs(t, err, errs.ErrTransactionNotFound)
}

func TestReconciliationFeatureSwitches(t *testing.T) {
	env := setupRecTest(t)
	env.config.EnableReconciliationWrite = false
	_, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	assert.ErrorIs(t, err, errs.ErrReconciliationWriteDisabled)
	_, err = Reconciliations.SaveValuations(env.ctx, env.uid, &models.ReconciliationInvestValuationsRequest{Values: []*string{}})
	assert.ErrorIs(t, err, errs.ErrReconciliationWriteDisabled)
	rows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Len(t, rows, 2)
	env.config.EnableReconciliation = false
	_, err = Reconciliations.GetWorkspaceMeta(env.ctx, env.uid, "")
	assert.ErrorIs(t, err, errs.ErrReconciliationDisabled)
}

func TestReconciliationConcurrentCommitsPostOnce(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	csv := []byte("date,description,amount\n2026-12-25,并发提交,-12.00\n")
	env.upload(batch.BatchId, "file-a", rc.SourceKindSavings, "a.csv", csv)
	rev := env.analyze(batch.BatchId, []string{"file-a"}, []string{"11"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	events := selectableIds(preview)
	require.Len(t, events, 1)

	type commitResult struct {
		command *models.ReconciliationCommand
		err     error
	}
	results := make(chan commitResult, 2)
	for _, requestId := range []string{"concurrent-a", "concurrent-b"} {
		requestId := requestId
		go func() {
			command, commitErr := Reconciliations.CommitBatch(env.ctx, env.uid, &models.ReconciliationCommitRequest{
				RequestId:  requestId,
				BatchId:    batch.BatchId,
				PreviewRev: rev,
				EventIds:   events,
			})
			results <- commitResult{command: command, err: commitErr}
		}()
	}
	seenTransactionIds := make(map[string]bool)
	for i := 0; i < 2; i++ {
		result := <-results
		require.NoError(t, result.err)
		require.Equal(t, "completed", result.command.State)
		require.Len(t, result.command.Items, 1)
		require.NotEmpty(t, result.command.Items[0].TransactionIds)
		for _, id := range result.command.Items[0].TransactionIds {
			seenTransactionIds[id] = true
		}
	}
	assert.Len(t, seenTransactionIds, 1, "both commands must observe the same single posted transaction")
	assert.Equal(t, int64(3), countTransactions(t, env.uid), "the concurrent commits must not create a duplicate transaction")

	// Concurrent duplicate requestIds with the same payload must resolve to one command.
	secondBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(secondBatch.BatchId, "file-b", rc.SourceKindSavings, "b.csv", []byte("date,description,amount\n2026-12-26,并发幂等,-13.00\n"))
	rev2 := env.analyze(secondBatch.BatchId, []string{"file-b"}, []string{"11"}).BatchRev
	preview2 := env.preview(secondBatch.BatchId, rev2)
	events2 := selectableIds(preview2)
	require.Len(t, events2, 1)
	sameResults := make(chan commitResult, 2)
	for i := 0; i < 2; i++ {
		go func() {
			command, commitErr := Reconciliations.CommitBatch(env.ctx, env.uid, &models.ReconciliationCommitRequest{
				RequestId:  "same-request",
				BatchId:    secondBatch.BatchId,
				PreviewRev: rev2,
				EventIds:   events2,
			})
			sameResults <- commitResult{command: command, err: commitErr}
		}()
	}
	commandIds := make(map[string]bool)
	for i := 0; i < 2; i++ {
		result := <-sameResults
		require.NoError(t, result.err)
		commandIds[result.command.CommandId] = true
	}
	assert.Len(t, commandIds, 1, "concurrent duplicate requestIds must return the same command")
	assert.Equal(t, int64(4), countTransactions(t, env.uid))
}

func findPreviewEvent(preview *models.ReconciliationPreviewResponse, group string, description string) *models.ReconciliationPreviewEvent {
	for _, event := range preview.Events {
		if event == nil || event.Group != group {
			continue
		}
		if event.Name == description || event.Description == description ||
			strings.TrimSpace(event.Name+" "+event.Description) == description ||
			rc.JoinDisplayParts(event.Name, event.Description) == description {
			return event
		}
	}
	return nil
}

func TestReconciliationUndoReopenAndResume(t *testing.T) {
	env := setupRecTest(t)
	preview, _, _ := runFourSourceImport(t, env)
	target := findPreviewEvent(preview, rc.GroupNew, "社区超市")
	require.NotNil(t, target)

	rows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Len(t, rows, 9)
	assert.Equal(t, int64(45500), accountBalances(t, env.uid)[11])

	undoPreview, err := Reconciliations.PreviewUndo(env.ctx, env.uid, &models.ReconciliationUndoPreviewRequest{BatchSeq: 1})
	require.NoError(t, err)
	assert.Contains(t, undoPreview.Removable, target.EventId)
	assert.Equal(t, 7, len(undoPreview.Events))

	ok, err := Reconciliations.UndoBatch(env.ctx, env.uid, &models.ReconciliationUndoRequest{
		RequestId: "undo-1", BatchSeq: 1, EventIds: []string{target.EventId},
	})
	require.NoError(t, err)
	assert.True(t, ok)
	rows, err = Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Len(t, rows, 8)
	assert.Equal(t, int64(49000), accountBalances(t, env.uid)[11])

	batches, err := Reconciliations.GetWorkspaceBatches(env.ctx, env.uid)
	require.NoError(t, err)
	require.Len(t, batches, 1)
	assert.Equal(t, 1, batches[0].Counts.Removed)
	assert.Equal(t, 6, batches[0].Counts.Done)
	assert.Equal(t, 5, batches[0].NewRows)
	assert.Equal(t, 1, batches[0].MergeCount)

	// Same requestId is idempotent; a different payload conflicts.
	ok, err = Reconciliations.UndoBatch(env.ctx, env.uid, &models.ReconciliationUndoRequest{
		RequestId: "undo-1", BatchSeq: 1, EventIds: []string{target.EventId},
	})
	require.NoError(t, err)
	assert.True(t, ok)
	mergeEvent := findPreviewEvent(preview, rc.GroupMerge, "巷口面馆 工作午餐")
	require.NotNil(t, mergeEvent)
	_, err = Reconciliations.UndoBatch(env.ctx, env.uid, &models.ReconciliationUndoRequest{
		RequestId: "undo-1", BatchSeq: 1, EventIds: []string{mergeEvent.EventId},
	})
	assert.ErrorIs(t, err, errs.ErrReconciliationRequestConflict)

	// Preview no longer lists the undone event.
	undoPreview, err = Reconciliations.PreviewUndo(env.ctx, env.uid, &models.ReconciliationUndoPreviewRequest{BatchSeq: 1})
	require.NoError(t, err)
	assert.NotContains(t, undoPreview.Removable, target.EventId)
	assert.Equal(t, 6, len(undoPreview.Events))

	// Reopen puts the event back to pending review without auto-posting it.
	ok, err = Reconciliations.ReopenBatch(env.ctx, env.uid, &models.ReconciliationReopenRequest{RequestId: "reopen-1", BatchSeq: 1})
	require.NoError(t, err)
	assert.True(t, ok)
	rows, err = Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Len(t, rows, 8)
	assert.Equal(t, int64(49000), accountBalances(t, env.uid)[11])
	batches, err = Reconciliations.GetWorkspaceBatches(env.ctx, env.uid)
	require.NoError(t, err)
	assert.Equal(t, 0, batches[0].Counts.Removed)
	assert.Equal(t, 1, batches[0].Counts.Wait)
	assert.Equal(t, 6, batches[0].Counts.Done)
	review, err := Reconciliations.GetWorkspaceReview(env.ctx, env.uid, "")
	require.NoError(t, err)
	foundTodo := false
	for _, todo := range review.Todo {
		if todo.EventId == target.EventId {
			foundTodo = true
		}
	}
	assert.True(t, foundTodo, "reopened event should appear in pending review")

	// Explicit resume reposts the event and restores the ledger.
	ok, err = Reconciliations.ResolveEvent(env.ctx, env.uid, &models.ReconciliationResolveEventRequest{EventId: target.EventId, Action: "resume"})
	require.NoError(t, err)
	assert.True(t, ok)
	rows, err = Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Len(t, rows, 9)
	assert.Equal(t, int64(45500), accountBalances(t, env.uid)[11])
	batches, err = Reconciliations.GetWorkspaceBatches(env.ctx, env.uid)
	require.NoError(t, err)
	assert.Equal(t, 0, batches[0].Counts.Wait)
	assert.Equal(t, 7, batches[0].Counts.Done)
	assert.Equal(t, 6, batches[0].NewRows)
	review, err = Reconciliations.GetWorkspaceReview(env.ctx, env.uid, "")
	require.NoError(t, err)
	for _, todo := range review.Todo {
		assert.NotEqual(t, target.EventId, todo.EventId)
	}
}

func TestReconciliationUndoAfterResume(t *testing.T) {
	env := setupRecTest(t)
	preview, _, _ := runFourSourceImport(t, env)
	target := findPreviewEvent(preview, rc.GroupNew, "社区超市")
	require.NotNil(t, target)
	ok, err := Reconciliations.UndoBatch(env.ctx, env.uid, &models.ReconciliationUndoRequest{
		RequestId: "undo-first", BatchSeq: 1, EventIds: []string{target.EventId},
	})
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = Reconciliations.ReopenBatch(env.ctx, env.uid, &models.ReconciliationReopenRequest{RequestId: "reopen-first", BatchSeq: 1})
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = Reconciliations.ResolveEvent(env.ctx, env.uid, &models.ReconciliationResolveEventRequest{EventId: target.EventId, Action: "resume"})
	require.NoError(t, err)
	assert.True(t, ok)
	// The resumed transactions were created after the original posting; a second undo must still work.
	ok, err = Reconciliations.UndoBatch(env.ctx, env.uid, &models.ReconciliationUndoRequest{
		RequestId: "undo-second", BatchSeq: 1, EventIds: []string{target.EventId},
	})
	require.NoError(t, err)
	assert.True(t, ok)
	rows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Len(t, rows, 8)
	assert.Equal(t, int64(49000), accountBalances(t, env.uid)[11])
}

func TestReconciliationUndoProtection(t *testing.T) {
	env := setupRecTest(t)
	preview, _, _ := runFourSourceImport(t, env)
	now := time.Now().Unix()
	_, err := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Insert(&models.ReconciliationBaseline{
		BaselineId: "baseline-test", Uid: env.uid, AccountId: 11, Period: "2026-12",
		Amount: 60000, Reason: "测试", CreatedUnixTime: now, UpdatedUnixTime: now,
	})
	require.NoError(t, err)

	savingsEvent := findPreviewEvent(preview, rc.GroupNew, "天天基金申购")
	require.NotNil(t, savingsEvent)
	undoPreview, err := Reconciliations.PreviewUndo(env.ctx, env.uid, &models.ReconciliationUndoPreviewRequest{BatchSeq: 1})
	require.NoError(t, err)
	var savingsPreview *models.ReconciliationUndoPreviewEvent
	for _, event := range undoPreview.Events {
		if event.EventId == savingsEvent.EventId {
			savingsPreview = event
		}
	}
	require.NotNil(t, savingsPreview)
	assert.Equal(t, "期初基准已确认", savingsPreview.Protect)
	assert.NotContains(t, undoPreview.Removable, savingsEvent.EventId)
	_, err = Reconciliations.UndoBatch(env.ctx, env.uid, &models.ReconciliationUndoRequest{
		RequestId: "undo-protected", BatchSeq: 1, EventIds: []string{savingsEvent.EventId},
	})
	assert.ErrorIs(t, err, errs.ErrReconciliationConflict)

	// An evidence-only merge event does not depend on the savings baseline and can be undone.
	mergeEvent := findPreviewEvent(preview, rc.GroupMerge, "巷口面馆 工作午餐")
	require.NotNil(t, mergeEvent)
	ok, err := Reconciliations.UndoBatch(env.ctx, env.uid, &models.ReconciliationUndoRequest{
		RequestId: "undo-merge", BatchSeq: 1, EventIds: []string{mergeEvent.EventId},
	})
	require.NoError(t, err)
	assert.True(t, ok)
	rows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Len(t, rows, 9)
	for _, row := range rows {
		if row.Title == "巷口面馆 工作午餐" {
			assert.Equal(t, "手工记录", row.Source)
			assert.Equal(t, "manual", row.Verify)
		}
	}
	ok, err = Reconciliations.ReopenBatch(env.ctx, env.uid, &models.ReconciliationReopenRequest{RequestId: "reopen-merge", BatchSeq: 1})
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = Reconciliations.ResolveEvent(env.ctx, env.uid, &models.ReconciliationResolveEventRequest{EventId: mergeEvent.EventId, Action: "resume"})
	require.NoError(t, err)
	assert.True(t, ok)
	rows, err = Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	for _, row := range rows {
		if row.Title == "巷口面馆 工作午餐" {
			assert.Equal(t, "微信支付 · 补证", row.Source)
			assert.Equal(t, "voucher", row.Verify)
		}
	}
}

func TestReconciliationUndoProtectsManualEdits(t *testing.T) {
	env := setupRecTest(t)
	preview, _, _ := runFourSourceImport(t, env)
	event := findPreviewEvent(preview, rc.GroupNew, "青禾百货-储蓄卡出资")
	require.NotNil(t, event)
	rows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	var targetId int64
	for _, row := range rows {
		if row.Title == "青禾百货-储蓄卡出资" {
			targetId, err = strconv.ParseInt(row.Id, 10, 64)
			require.NoError(t, err)
		}
	}
	require.NotZero(t, targetId)
	transaction := &models.Transaction{}
	has, err := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Where("uid=? AND deleted=? AND transaction_id=?", env.uid, false, targetId).Get(transaction)
	require.NoError(t, err)
	require.True(t, has)
	time.Sleep(1100 * time.Millisecond)
	transaction.Amount = 5500
	require.NoError(t, Transactions.ModifyTransaction(env.ctx, transaction, false, 0, nil, nil, nil, nil))

	undoPreview, err := Reconciliations.PreviewUndo(env.ctx, env.uid, &models.ReconciliationUndoPreviewRequest{BatchSeq: 1})
	require.NoError(t, err)
	var protected *models.ReconciliationUndoPreviewEvent
	for _, item := range undoPreview.Events {
		if item.EventId == event.EventId {
			protected = item
		}
	}
	require.NotNil(t, protected)
	assert.Equal(t, "交易已被手改", protected.Protect)
	assert.NotContains(t, undoPreview.Removable, event.EventId)
	_, err = Reconciliations.UndoBatch(env.ctx, env.uid, &models.ReconciliationUndoRequest{
		RequestId: "undo-manual-edit", BatchSeq: 1, EventIds: []string{event.EventId},
	})
	assert.ErrorIs(t, err, errs.ErrReconciliationConflict)
}

func TestReconciliationCombinedFundingComponents(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	combinedCsv := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-06 12:00:00,日用,青禾百货,组合支付,支出,75.00,招商银行储蓄卡(1234):50.00；零钱:25.00,交易成功,WX-COMBINED-1\n")
	env.upload(batch.BatchId, "combined", rc.SourceKindAlipay, "combined.csv", combinedCsv)
	rev := env.analyze(batch.BatchId, []string{"combined"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.Equal(t, 1, preview.Counts.New)
	require.NotNil(t, preview.Summary)
	assert.Equal(t, 2, preview.Summary.NewRows)
	require.Len(t, preview.Events, 1)
	event := preview.Events[0]
	require.Len(t, event.Components, 2)
	assert.Equal(t, "11", event.Components[0].AccountId)
	assert.Equal(t, int64(-5000), event.Components[0].SourceAmount)
	assert.Equal(t, "12", event.Components[1].AccountId)
	assert.Equal(t, int64(-2500), event.Components[1].SourceAmount)

	command, err := env.commit("combined-commit", batch.BatchId, rev, []string{event.EventId}, fullMonthRanges("combined"))
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	assert.Equal(t, int64(4), countTransactions(t, env.uid))
	balances := accountBalances(t, env.uid)
	assert.Equal(t, int64(55000), balances[11])
	assert.Equal(t, int64(-4700), balances[12])
	assert.Equal(t, int64(-1600), balances[14])
	assert.Equal(t, int64(0), balances[15])
	rows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Len(t, rows, 4)
}

func TestReconciliationUnresolvedFundingHintIsQuestion(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	csv := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-07 12:00:00,日用,未知商户,商品,支出,20.00,某银行储蓄卡(9999),交易成功,ALI-UNKNOWN-1\n")
	env.upload(batch.BatchId, "unresolved", rc.SourceKindAlipay, "unresolved.csv", csv)
	rev := env.analyze(batch.BatchId, []string{"unresolved"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.Len(t, preview.Events, 1)
	event := preview.Events[0]
	assert.Equal(t, rc.GroupQuestion, event.Group)
	assert.False(t, event.Selectable)
	assert.Contains(t, event.Reason, "无法确定出资账户")
	_, err = env.commit("unresolved-commit", batch.BatchId, rev, []string{event.EventId}, nil)
	require.NoError(t, err)
	assert.Equal(t, int64(2), countTransactions(t, env.uid))
}

func findPreviewEventByExternalId(preview *models.ReconciliationPreviewResponse, externalId string) *models.ReconciliationPreviewEvent {
	for _, event := range preview.Events {
		if event != nil && event.ExternalId == externalId {
			return event
		}
	}
	return nil
}

func refundDependencyCsv() []byte {
	return []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号,商家订单号,原交易订单号\n" +
		"2026-12-06 10:00:00,购物,某商店,商品A退款,收入,60.00,余额,退款成功,REF-1,M2,ORIG-1\n" +
		"2026-12-05 10:00:00,购物,某商店,商品A,支出,100.00,余额,交易成功,ORIG-1,M1,\n" +
		"2026-12-07 10:00:00,购物,某商店,商品A退款,收入,50.00,余额,退款成功,REF-2,M3,ORIG-1\n")
}

func TestReconciliationRefundDependencyLimitAndUndo(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	env.upload(batch.BatchId, "refunds", rc.SourceKindAlipay, "refunds.csv", refundDependencyCsv())
	rev := env.analyze(batch.BatchId, []string{"refunds"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	original := findPreviewEventByExternalId(preview, "ORIG-1")
	refund1 := findPreviewEventByExternalId(preview, "REF-1")
	refund2 := findPreviewEventByExternalId(preview, "REF-2")
	require.NotNil(t, original)
	require.NotNil(t, refund1)
	require.NotNil(t, refund2)
	assert.Equal(t, rc.GroupNew, original.Group)
	assert.Equal(t, rc.GroupNew, refund1.Group)
	assert.Equal(t, original.EventId, refund1.DependsOn)
	assert.True(t, refund1.DependencyReady)
	assert.Equal(t, rc.GroupQuestion, refund2.Group)
	assert.Contains(t, refund2.Reason, "累计退款超过原交易金额")
	assert.Equal(t, 2, preview.Counts.New)
	assert.Equal(t, 1, preview.Counts.Question)

	command, err := env.commit("refund-commit", batch.BatchId, rev, []string{refund1.EventId, original.EventId}, nil)
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	require.NotNil(t, command.Counts)
	assert.Equal(t, 2, command.Counts.Succeeded)
	assert.Equal(t, int64(4), countTransactions(t, env.uid))
	assert.Equal(t, int64(-5600), accountBalances(t, env.uid)[14])
	var refundPostings []*models.ReconciliationPostedEvent
	require.NoError(t, datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Where("uid=? AND refund_of_event_id<>?", env.uid, "").Find(&refundPostings))
	require.Len(t, refundPostings, 1)
	assert.Equal(t, original.EventId, refundPostings[0].RefundOfEventId)

	// The original cannot be undone without its active refund.
	_, err = Reconciliations.UndoBatch(env.ctx, env.uid, &models.ReconciliationUndoRequest{
		RequestId: "undo-original-alone", BatchSeq: 1, EventIds: []string{original.EventId},
	})
	assert.ErrorIs(t, err, errs.ErrReconciliationConflict)
	ok, err := Reconciliations.UndoBatch(env.ctx, env.uid, &models.ReconciliationUndoRequest{
		RequestId: "undo-refund-group", BatchSeq: 1, EventIds: []string{original.EventId, refund1.EventId},
	})
	require.NoError(t, err)
	assert.True(t, ok)
	rows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Len(t, rows, 2)
	assert.Equal(t, int64(-1600), accountBalances(t, env.uid)[14])
}

func TestReconciliationRefundWaitsForOriginal(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	csv := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号,商家订单号,原交易订单号\n" +
		"2026-12-06 10:00:00,购物,某商店,商品B退款,收入,30.00,余额,退款成功,REF-B,M2,ORIG-B\n" +
		"2026-12-05 10:00:00,购物,某商店,商品B,支出,80.00,余额,交易成功,ORIG-B,M1,\n")
	env.upload(batch.BatchId, "refund-wait", rc.SourceKindAlipay, "refund-wait.csv", csv)
	rev := env.analyze(batch.BatchId, []string{"refund-wait"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	original := findPreviewEventByExternalId(preview, "ORIG-B")
	refund := findPreviewEventByExternalId(preview, "REF-B")
	require.NotNil(t, original)
	require.NotNil(t, refund)
	assert.Equal(t, original.EventId, refund.DependsOn)

	command, err := env.commit("refund-only", batch.BatchId, rev, []string{refund.EventId}, nil)
	require.NoError(t, err)
	assert.Equal(t, "partial", command.State)
	require.Len(t, command.Items, 1)
	assert.Equal(t, "waiting", command.Items[0].State)
	assert.Equal(t, int64(2), countTransactions(t, env.uid))

	command, err = env.commit("refund-with-original", batch.BatchId, rev, []string{refund.EventId, original.EventId}, nil)
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	require.NotNil(t, command.Counts)
	assert.Equal(t, 2, command.Counts.Succeeded)
	assert.Equal(t, int64(4), countTransactions(t, env.uid))
}

func TestReconciliationSameAmountCompetitionIsQuestion(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	csv := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-15 12:00:00,餐饮,巷口面馆,工作午餐,支出,22.00,零钱,交易成功,WX-COMPETE-1\n" +
		"2026-12-15 12:00:00,餐饮,巷口面馆,工作午餐,支出,22.00,零钱,交易成功,WX-COMPETE-2\n")
	env.upload(batch.BatchId, "competition", rc.SourceKindAlipay, "competition.csv", csv)
	rev := env.analyze(batch.BatchId, []string{"competition"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.Len(t, preview.Events, 2)
	assert.Equal(t, 0, preview.Counts.New)
	assert.Equal(t, 2, preview.Counts.Question)
	for _, event := range preview.Events {
		assert.Equal(t, rc.GroupQuestion, event.Group)
		assert.False(t, event.Selectable)
		assert.Contains(t, event.Reason, "竞争")
	}
	command, err := env.commit("competition-commit", batch.BatchId, rev, []string{preview.Events[0].EventId}, nil)
	require.NoError(t, err)
	assert.Equal(t, "partial", command.State)
	require.Len(t, command.Items, 1)
	assert.Equal(t, "stale", command.Items[0].State)
	assert.Equal(t, int64(2), countTransactions(t, env.uid))
}

func TestReconciliationPlatformComponentEvidencePreventsDuplicate(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	combinedCsv := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-06 12:00:00,日用,青禾百货,组合支付,支出,75.00,招商银行储蓄卡(1234):50.00；零钱:25.00,交易成功,WX-EVIDENCE-1\n")
	bankCsv := []byte("date,description,amount\n2026-12-06,组合支付-储蓄卡出资,-50.00\n")
	env.upload(batch.BatchId, "platform", rc.SourceKindAlipay, "platform.csv", combinedCsv)
	env.upload(batch.BatchId, "bank", rc.SourceKindSavings, "bank.csv", bankCsv)
	rev := env.analyze(batch.BatchId, []string{"platform", "bank"}, []string{"11", "12", "14", "15"}).BatchRev
	preview := env.preview(batch.BatchId, rev)
	require.Equal(t, 1, preview.Counts.New)
	require.Equal(t, 1, preview.Counts.Ignore)
	var platformEvent *models.ReconciliationPreviewEvent
	var bankEvent *models.ReconciliationPreviewEvent
	for _, event := range preview.Events {
		if event.Source == rc.SourceKindAlipay {
			platformEvent = event
		}
		if event.Source == rc.SourceKindSavings {
			bankEvent = event
		}
	}
	require.NotNil(t, platformEvent)
	require.NotNil(t, bankEvent)
	assert.Equal(t, rc.GroupNew, platformEvent.Group)
	assert.Equal(t, rc.GroupIgnore, bankEvent.Group)
	assert.Contains(t, bankEvent.Reason, "平台订单出资分量")

	command, err := env.commit("evidence-commit", batch.BatchId, rev, []string{platformEvent.EventId}, fullMonthRanges("platform", "bank"))
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)
	assert.Equal(t, int64(4), countTransactions(t, env.uid))
	assert.Equal(t, int64(55000), accountBalances(t, env.uid)[11])
	assert.Equal(t, int64(-4700), accountBalances(t, env.uid)[12])

	// Re-uploading the same bank evidence resolves to the already claimed
	// platform component; a different bank row is not silently swallowed.
	nextBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	// Add an unrelated row so the file fingerprint differs while the claimed
	// bank row keeps the same source key.
	nextBankCsv := []byte("date,description,amount\n2026-12-06,组合支付-储蓄卡出资,-50.00\n2026-12-07,其他流水,-1.00\n")
	env.upload(nextBatch.BatchId, "bank2", rc.SourceKindSavings, "bank2.csv", nextBankCsv)
	rev2 := env.analyze(nextBatch.BatchId, []string{"bank2"}, []string{"11", "12", "14", "15"}).BatchRev
	preview2 := env.preview(nextBatch.BatchId, rev2)
	require.Len(t, preview2.Events, 2)
	foundIgnored := false
	for _, event := range preview2.Events {
		if event.Amount == -5000 {
			foundIgnored = true
			assert.Equal(t, rc.GroupIgnore, event.Group)
			assert.Contains(t, event.Reason, "平台订单出资分量")
		}
	}
	assert.True(t, foundIgnored)
	assert.Equal(t, int64(4), countTransactions(t, env.uid))

	thirdBatch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)
	thirdBankCsv := []byte("date,description,amount\n2026-12-06,组合支付-储蓄卡出资-再次,-50.00\n")
	env.upload(thirdBatch.BatchId, "bank3", rc.SourceKindSavings, "bank3.csv", thirdBankCsv)
	rev3 := env.analyze(thirdBatch.BatchId, []string{"bank3"}, []string{"11", "12", "14", "15"}).BatchRev
	preview3 := env.preview(thirdBatch.BatchId, rev3)
	require.Len(t, preview3.Events, 1)
	assert.Equal(t, rc.GroupQuestion, preview3.Events[0].Group)
	assert.Contains(t, preview3.Events[0].Reason, "平台出资分量已由其他银行流水认领")
}

func TestReconciliationHistoricalMultiSourceImportAndPeriodReadback(t *testing.T) {
	env := setupRecTest(t)
	batch, err := Reconciliations.CreateBatch(env.ctx, env.uid)
	require.NoError(t, err)

	historyFiles := []struct {
		fileId string
		kind   string
		name   string
		data   []byte
		start  string
		end    string
	}{
		{
			fileId: "file-savings-oct",
			kind:   rc.SourceKindSavings,
			name:   "savings-2026-10.csv",
			data:   []byte("date,description,amount\n2026-10-05,历史超市购物,-123.45\n"),
			start:  "2026-10-01",
			end:    "2026-10-31",
		},
		{
			fileId: "file-card-oct",
			kind:   rc.SourceKindCard,
			name:   "card-2026-10.csv",
			data:   []byte("date,description,amount\n2026-10-12,历史信用卡消费,-200.00\n"),
			start:  "2026-10-01",
			end:    "2026-10-31",
		},
		{
			fileId: "file-savings-nov",
			kind:   rc.SourceKindSavings,
			name:   "savings-2026-11.csv",
			data:   []byte("date,description,amount\n2026-11-10,历史水电缴费,-50.00\n"),
			start:  "2026-11-01",
			end:    "2026-11-30",
		},
		{
			fileId: "file-wechat-nov",
			kind:   rc.SourceKindWechat,
			name:   "wechat-2026-11.csv",
			data:   []byte("date,description,amount,payment\n2026-11-15,历史午餐,-30.00,零钱\n"),
			start:  "2026-11-01",
			end:    "2026-11-30",
		},
		{
			fileId: "file-alipay-nov",
			kind:   rc.SourceKindAlipay,
			name:   "alipay-2026-11.csv",
			data:   []byte("date,description,amount,payment\n2026-11-16,历史图书,-18.00,余额\n"),
			start:  "2026-11-01",
			end:    "2026-11-30",
		},
	}
	fileIds := make([]string, 0, len(historyFiles))
	ranges := make([]*models.ReconciliationFileRange, 0, len(historyFiles))
	for _, file := range historyFiles {
		env.upload(batch.BatchId, file.fileId, file.kind, file.name, file.data)
		fileIds = append(fileIds, file.fileId)
		ranges = append(ranges, &models.ReconciliationFileRange{FileId: file.fileId, Start: file.start, End: file.end})
	}

	analyzed := env.analyze(batch.BatchId, fileIds, []string{"11", "12", "14", "15"})
	preview := env.preview(batch.BatchId, analyzed.BatchRev)
	selected := selectableIds(preview)
	require.Len(t, selected, 5)
	command, err := env.commit("history-commit", batch.BatchId, analyzed.BatchRev, selected, ranges)
	require.NoError(t, err)
	assert.Equal(t, "completed", command.State)

	// Native ledger: 2 manual December rows + 5 historical imported rows.
	assert.Equal(t, int64(7), countTransactions(t, env.uid))
	balances := accountBalances(t, env.uid)
	assert.Equal(t, int64(42655), balances[11])
	assert.Equal(t, int64(-5200), balances[12])
	assert.Equal(t, int64(-3400), balances[14])
	assert.Equal(t, int64(-20000), balances[15])

	// Native transaction back-read by month keeps historical rows in their own period.
	octNative, err := Transactions.GetTransactionsInMonthByPage(env.ctx, env.uid, 2026, 10, 0, nil, nil, nil, false, "", "", core.MATCH_MODE_DEFAULT, false)
	require.NoError(t, err)
	require.Len(t, octNative, 2)
	novNative, err := Transactions.GetTransactionsInMonthByPage(env.ctx, env.uid, 2026, 11, 0, nil, nil, nil, false, "", "", core.MATCH_MODE_DEFAULT, false)
	require.NoError(t, err)
	require.Len(t, novNative, 3)
	decNative, err := Transactions.GetTransactionsInMonthByPage(env.ctx, env.uid, 2026, 12, 0, nil, nil, nil, false, "", "", core.MATCH_MODE_DEFAULT, false)
	require.NoError(t, err)
	require.Len(t, decNative, 2)

	// Workspace read endpoints use the requested historical period instead of the current month.
	octMeta, err := Reconciliations.GetWorkspaceMeta(env.ctx, env.uid, "2026-10")
	require.NoError(t, err)
	assert.Equal(t, "2026-10", octMeta.Period)
	assert.Equal(t, 2026, octMeta.Year)
	assert.Equal(t, 10, octMeta.Month)

	defaultRows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "")
	require.NoError(t, err)
	assert.Len(t, defaultRows, 2)
	octRows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "2026-10")
	require.NoError(t, err)
	require.Len(t, octRows, 2)
	assert.Equal(t, "历史超市购物", octRows[0].Title)
	assert.Equal(t, int64(-12345), octRows[0].Amount)
	assert.Equal(t, "历史信用卡消费", octRows[1].Title)
	assert.Equal(t, int64(-20000), octRows[1].Amount)
	novRows, err := Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "2026-11")
	require.NoError(t, err)
	assert.Len(t, novRows, 3)

	// Coverage is computed for the selected month only.
	octCoverage, err := Reconciliations.GetWorkspaceCoverage(env.ctx, env.uid, "2026-10")
	require.NoError(t, err)
	octCoverageByName := make(map[string]*models.ReconciliationWorkspaceCoverageView, len(octCoverage))
	for _, item := range octCoverage {
		octCoverageByName[item.Name] = item
	}
	assert.Empty(t, octCoverageByName["招行储蓄卡"].Gaps)
	assert.Empty(t, octCoverageByName["招行信用卡"].Gaps)
	assert.NotEmpty(t, octCoverageByName["微信零钱"].Gaps)
	assert.NotEmpty(t, octCoverageByName["支付宝余额"].Gaps)
	novCoverage, err := Reconciliations.GetWorkspaceCoverage(env.ctx, env.uid, "2026-11")
	require.NoError(t, err)
	novCoverageByName := make(map[string]*models.ReconciliationWorkspaceCoverageView, len(novCoverage))
	for _, item := range novCoverage {
		novCoverageByName[item.Name] = item
	}
	assert.Empty(t, novCoverageByName["招行储蓄卡"].Gaps)
	assert.Empty(t, novCoverageByName["微信零钱"].Gaps)
	assert.Empty(t, novCoverageByName["支付宝余额"].Gaps)
	assert.NotEmpty(t, novCoverageByName["招行信用卡"].Gaps)

	// Statements and account nets only include rows in the selected period.
	octStatements, err := Reconciliations.GetWorkspaceStatements(env.ctx, env.uid, "2026-10")
	require.NoError(t, err)
	octStatementByIndex := make(map[int]*models.ReconciliationWorkspaceStatementView, len(octStatements))
	for _, item := range octStatements {
		octStatementByIndex[item.AccountIndex] = item
	}
	assert.Equal(t, int64(-12345), octStatementByIndex[0].Net)
	assert.Equal(t, int64(-20000), octStatementByIndex[3].Net)
	novStatements, err := Reconciliations.GetWorkspaceStatements(env.ctx, env.uid, "2026-11")
	require.NoError(t, err)
	novStatementByIndex := make(map[int]*models.ReconciliationWorkspaceStatementView, len(novStatements))
	for _, item := range novStatements {
		novStatementByIndex[item.AccountIndex] = item
	}
	assert.Equal(t, int64(-5000), novStatementByIndex[0].Net)
	assert.Equal(t, int64(-3000), novStatementByIndex[1].Net)
	assert.Equal(t, int64(-1800), novStatementByIndex[2].Net)
	assert.Equal(t, int64(0), novStatementByIndex[3].Net)

	// Statistics supports both a single period and an inclusive period range.
	octStats, err := Reconciliations.GetWorkspaceStats(env.ctx, env.uid, "2026-10", "")
	require.NoError(t, err)
	assert.Equal(t, int64(32345), octStats.DailyTotal)
	novStats, err := Reconciliations.GetWorkspaceStats(env.ctx, env.uid, "2026-11", "")
	require.NoError(t, err)
	assert.Equal(t, int64(9800), novStats.DailyTotal)
	rangeStats, err := Reconciliations.GetWorkspaceStats(env.ctx, env.uid, "2026-10", "2026-11")
	require.NoError(t, err)
	assert.Equal(t, int64(42145), rangeStats.DailyTotal)
	var rangeCategories int64
	for _, item := range rangeStats.Categories {
		rangeCategories += item.Amount
	}
	assert.Equal(t, int64(42145), rangeCategories)
	defaultStats, err := Reconciliations.GetWorkspaceStats(env.ctx, env.uid, "", "")
	require.NoError(t, err)
	assert.Equal(t, int64(3800), defaultStats.DailyTotal)

	// Invalid periods and reversed ranges are rejected.
	_, err = Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "2026-13")
	assert.ErrorIs(t, err, errs.ErrReconciliationPeriodInvalid)
	_, err = Reconciliations.GetWorkspaceStats(env.ctx, env.uid, "2026-11", "2026-10")
	assert.ErrorIs(t, err, errs.ErrReconciliationPeriodInvalid)
	_, err = Reconciliations.GetWorkspaceRows(env.ctx, env.uid, "2026-1")
	assert.ErrorIs(t, err, errs.ErrReconciliationPeriodInvalid)
}
