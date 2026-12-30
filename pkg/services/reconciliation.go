package services

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/converters/reconciliation"
	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/log"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

// ReconciliationService owns reconciliation batches, files, previews, commands and
// the read models used by the P1-P10 workspace.
type ReconciliationService struct {
	ServiceUsingDB
	ServiceUsingConfig
	ServiceUsingUuid
}

// Initialize a reconciliation service singleton instance.
var (
	Reconciliations = &ReconciliationService{
		ServiceUsingDB: ServiceUsingDB{
			container: datastore.Container,
		},
		ServiceUsingConfig: ServiceUsingConfig{
			container: settings.Container,
		},
		ServiceUsingUuid: ServiceUsingUuid{
			container: uuid.Container,
		},
	}
)

const reconciliationTimezoneOffset = 480

var reconciliationUserLocks sync.Map

func (s *ReconciliationService) lockUser(uid int64) func() {
	value, _ := reconciliationUserLocks.LoadOrStore(uid, &sync.Mutex{})
	mutex := value.(*sync.Mutex)
	mutex.Lock()
	return mutex.Unlock
}

func (s *ReconciliationService) now() int64 {
	return time.Now().Unix()
}

func (s *ReconciliationService) generateId(prefix string) string {
	buffer := make([]byte, 12)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(buffer)
}

func (s *ReconciliationService) ensureReadable() error {
	config := s.CurrentConfig()
	if config == nil || !config.EnableReconciliation {
		return errs.ErrReconciliationDisabled
	}
	return nil
}

func (s *ReconciliationService) ensureWritable() error {
	if err := s.ensureReadable(); err != nil {
		return err
	}
	if !s.CurrentConfig().EnableReconciliationWrite {
		return errs.ErrReconciliationWriteDisabled
	}
	return nil
}

func (s *ReconciliationService) getBatch(c core.Context, uid int64, batchId string) (*models.ReconciliationBatch, error) {
	if uid <= 0 {
		return nil, errs.ErrUserIdInvalid
	}
	if strings.TrimSpace(batchId) == "" {
		return nil, errs.ErrReconciliationBatchNotFound
	}
	batch := &models.ReconciliationBatch{}
	has, err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND batch_id=?", uid, batchId).Get(batch)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, errs.ErrReconciliationBatchNotFound
	}
	return batch, nil
}

func (s *ReconciliationService) getFilesByBatch(c core.Context, uid int64, batchId string) ([]*models.ReconciliationFile, error) {
	var files []*models.ReconciliationFile
	err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND batch_id=?", uid, batchId).OrderBy("created_unix_time asc, file_row_id asc").Find(&files)
	return files, err
}

func (s *ReconciliationService) getAllFiles(c core.Context, uid int64) ([]*models.ReconciliationFile, error) {
	var files []*models.ReconciliationFile
	err := s.UserDataDB(uid).NewSession(c).Where("uid=?", uid).OrderBy("created_unix_time asc, file_row_id asc").Find(&files)
	return files, err
}

func (s *ReconciliationService) getFileByClientId(c core.Context, uid int64, batchId string, fileId string) (*models.ReconciliationFile, error) {
	file := &models.ReconciliationFile{}
	has, err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND batch_id=? AND client_file_id=?", uid, batchId, fileId).Get(file)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, errs.ErrReconciliationFileNotFound
	}
	return file, nil
}

func (s *ReconciliationService) fileStorageDir(uid int64) string {
	base := ""
	if config := s.CurrentConfig(); config != nil {
		base = config.WorkingPath
	}
	if base == "" {
		base = filepath.Join(os.TempDir(), "ezbookkeeping-reconciliation")
	}
	return filepath.Join(base, "reconciliation-files", strconv.FormatInt(uid, 10))
}

func (s *ReconciliationService) storeFileContent(uid int64, digest string, data []byte) (string, error) {
	dir := s.fileStorageDir(uid)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	target := filepath.Join(dir, digest+".bin")
	if info, err := os.Stat(target); err == nil && info.Size() == int64(len(data)) {
		return target, nil
	}
	temp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return "", err
	}
	tempName := temp.Name()
	if _, err = temp.Write(data); err != nil {
		temp.Close()
		os.Remove(tempName)
		return "", err
	}
	if err = temp.Close(); err != nil {
		os.Remove(tempName)
		return "", err
	}
	if err = os.Rename(tempName, target); err != nil {
		os.Remove(tempName)
		return "", err
	}
	return target, nil
}

func (s *ReconciliationService) readFileContent(file *models.ReconciliationFile) ([]byte, error) {
	if file == nil || file.StoragePath == "" {
		return nil, errs.ErrReconciliationFileInvalid
	}
	data, err := os.ReadFile(file.StoragePath)
	if err != nil {
		return nil, errs.ErrReconciliationFileInvalid
	}
	return data, nil
}

func reconcileSha256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *ReconciliationService) recomputeDuplicates(c core.Context, uid int64, digest string) error {
	if digest == "" {
		return nil
	}
	var files []*models.ReconciliationFile
	err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND sha256=?", uid, digest).OrderBy("created_unix_time asc, file_row_id asc").Find(&files)
	if err != nil {
		return err
	}
	hasCommitted := false
	for _, file := range files {
		if file.Committed {
			hasCommitted = true
			break
		}
	}
	committedPrimary := false
	batchSeen := make(map[string]bool)
	for _, file := range files {
		duplicate := false
		if hasCommitted {
			// A committed file is the canonical content for this user. Everything else with the
			// same digest, including other committed copies, is duplicate evidence.
			duplicate = true
			if file.Committed && !committedPrimary {
				duplicate = false
				committedPrimary = true
			}
		} else {
			// Uncommitted batches may be retried independently. Deduplicate only within one batch
			// until some copy is committed; otherwise a failed/timed-out upload blocks every retry.
			duplicate = batchSeen[file.BatchId]
			if !duplicate {
				batchSeen[file.BatchId] = true
			}
		}
		if file.Duplicate == duplicate {
			continue
		}
		file.Duplicate = duplicate
		file.UpdatedUnixTime = s.now()
		if duplicate {
			file.Note = "与已上传文件内容重复，不重复入账"
		} else {
			file.Note = ""
		}
		_, err = s.UserDataDB(uid).NewSession(c).Cols("duplicate", "note", "updated_unix_time").Where("uid=? AND file_row_id=?", uid, file.FileRowId).Update(file)
		if err != nil {
			return err
		}
	}
	return nil
}

// CreateBatch creates a new import batch for the current user.
func (s *ReconciliationService) CreateBatch(c core.Context, uid int64) (*models.ReconciliationBatchCreateResult, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return nil, err
	}
	count, err := s.UserDataDB(uid).NewSession(c).Where("uid=?", uid).Count(&models.ReconciliationBatch{})
	if err != nil {
		return nil, err
	}
	now := s.now()
	batch := &models.ReconciliationBatch{
		BatchId:         s.generateId("batch"),
		Uid:             uid,
		Seq:             int32(count + 1),
		Period:          currentPeriod(),
		Status:          "collecting",
		AccountIds:      "[]",
		Rev:             0,
		CreatedUnixTime: now,
		UpdatedUnixTime: now,
	}
	if _, err = s.UserDataDB(uid).NewSession(c).Insert(batch); err != nil {
		return nil, err
	}
	return &models.ReconciliationBatchCreateResult{BatchId: batch.BatchId}, nil
}

// UploadFile stores an uploaded original file for a batch. The raw bytes are kept in
// a private per-user directory keyed by content digest; only metadata is persisted in DB.
func (s *ReconciliationService) UploadFile(c core.Context, uid int64, batchId string, fileId string, kind string, name string, data []byte) (*models.ReconciliationUploadResult, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errs.ErrUploadedFileEmpty
	}
	batch, err := s.getBatch(c, uid, batchId)
	if err != nil {
		return nil, err
	}
	if batch.Status == "completed" {
		return nil, errs.ErrReconciliationConflict
	}
	fileId = strings.TrimSpace(fileId)
	if fileId == "" {
		return nil, errs.ErrParameterInvalid
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = fileId
	}
	if kind == "" {
		kind = rc.InferSourceKind(name)
	}
	if !rc.IsValidSourceKind(kind) {
		return nil, errs.ErrReconciliationFileInvalid
	}
	digest := reconcileSha256(data)
	storagePath, err := s.storeFileContent(uid, digest, data)
	if err != nil {
		log.Errorf(c, "[reconciliations.UploadFile] failed to store file content for user \"uid:%d\", because %s", uid, err.Error())
		return nil, errs.ErrOperationFailed
	}
	now := s.now()
	db := s.UserDataDB(uid)
	sess := db.NewSession(c)
	existing := &models.ReconciliationFile{}
	has, err := sess.Where("uid=? AND batch_id=? AND client_file_id=?", uid, batchId, fileId).Get(existing)
	if err != nil {
		return nil, err
	}
	if has {
		if existing.Committed {
			return nil, errs.ErrReconciliationConflict
		}
		oldDigest := existing.Sha256
		existing.Name = name
		existing.Kind = kind
		existing.Size = int64(len(data))
		existing.Sha256 = digest
		existing.StoragePath = storagePath
		existing.Status = "uploaded"
		existing.Error = ""
		existing.Template = ""
		existing.Pages = 0
		existing.RowCount = 0
		existing.Total = ""
		existing.RangeStart = ""
		existing.RangeEnd = ""
		existing.DeclaredRangeStart = ""
		existing.DeclaredRangeEnd = ""
		existing.Duplicate = false
		existing.Note = ""
		existing.UpdatedUnixTime = now
		_, err = db.NewSession(c).Cols("name", "kind", "size", "sha256", "storage_path", "status", "error", "template", "pages", "row_count", "total", "range_start", "range_end", "declared_range_start", "declared_range_end", "duplicate", "note", "updated_unix_time").Where("uid=? AND file_row_id=?", uid, existing.FileRowId).Update(existing)
		if err != nil {
			return nil, err
		}
		if oldDigest != "" && oldDigest != digest {
			_ = s.recomputeDuplicates(c, uid, oldDigest)
		}
	} else {
		file := &models.ReconciliationFile{
			FileRowId:       s.generateId("file"),
			Uid:             uid,
			BatchId:         batchId,
			ClientFileId:    fileId,
			Name:            name,
			Kind:            kind,
			Size:            int64(len(data)),
			Sha256:          digest,
			StoragePath:     storagePath,
			Status:          "uploaded",
			CreatedUnixTime: now,
			UpdatedUnixTime: now,
		}
		if _, err = db.NewSession(c).Insert(file); err != nil {
			return nil, err
		}
	}
	if err = s.recomputeDuplicates(c, uid, digest); err != nil {
		return nil, err
	}
	batch.Status = "collecting"
	batch.Rev++
	batch.UpdatedUnixTime = now
	_, err = db.NewSession(c).Cols("status", "rev", "updated_unix_time").Where("uid=? AND batch_id=?", uid, batchId).Update(batch)
	if err != nil {
		return nil, err
	}
	return &models.ReconciliationUploadResult{BatchId: batchId, FileId: fileId}, nil
}

func (s *ReconciliationService) saveSetting(c core.Context, uid int64, key string, value string) error {
	if uid <= 0 || key == "" {
		return errs.ErrParameterInvalid
	}
	now := s.now()
	db := s.UserDataDB(uid)
	setting := &models.ReconciliationSetting{}
	has, err := db.NewSession(c).Where("uid=? AND setting_key=?", uid, key).Get(setting)
	if err != nil {
		return err
	}
	if has {
		setting.SettingValue = value
		setting.UpdatedUnixTime = now
		_, err = db.NewSession(c).Cols("setting_value", "updated_unix_time").Where("uid=? AND setting_row_id=?", uid, setting.SettingRowId).Update(setting)
		return err
	}
	setting = &models.ReconciliationSetting{
		SettingRowId:    s.generateId("setting"),
		Uid:             uid,
		SettingKey:      key,
		SettingValue:    value,
		CreatedUnixTime: now,
		UpdatedUnixTime: now,
	}
	_, err = db.NewSession(c).Insert(setting)
	return err
}

func (s *ReconciliationService) getSetting(c core.Context, uid int64, key string) (string, bool, error) {
	setting := &models.ReconciliationSetting{}
	has, err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND setting_key=?", uid, key).Get(setting)
	if err != nil {
		return "", false, err
	}
	if !has {
		return "", false, nil
	}
	return setting.SettingValue, true, nil
}

func (s *ReconciliationService) getAllAccounts(c core.Context, uid int64) ([]*models.Account, error) {
	var accounts []*models.Account
	err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND deleted=?", uid, false).OrderBy("parent_account_id asc, display_order asc, account_id asc").Find(&accounts)
	return accounts, err
}

func (s *ReconciliationService) getAllCategories(c core.Context, uid int64) ([]*models.TransactionCategory, error) {
	var categories []*models.TransactionCategory
	err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND deleted=?", uid, false).OrderBy("type asc, parent_category_id asc, display_order asc, category_id asc").Find(&categories)
	return categories, err
}

func parseAccountId(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, errs.ErrAccountIdInvalid
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, errs.ErrAccountIdInvalid
	}
	return id, nil
}

func (s *ReconciliationService) flushPreviewUpdates(c core.Context, uid int64, batch *models.ReconciliationBatch, fileRecords []*models.ReconciliationFile) error {
	db := s.UserDataDB(uid)
	for _, file := range fileRecords {
		file.UpdatedUnixTime = s.now()
		_, err := db.NewSession(c).Cols("kind", "account_id", "status", "error", "duplicate", "note", "range_start", "range_end", "declared_range_start", "declared_range_end", "template", "pages", "row_count", "total", "updated_unix_time").Where("uid=? AND file_row_id=?", uid, file.FileRowId).Update(file)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *ReconciliationService) resolveAccountForKind(c core.Context, uid int64, accounts []*models.Account, selected map[int64]bool, kind string) (int64, error) {
	// Persisted binding wins if still valid and selected.
	if raw, exists, err := s.getSetting(c, uid, "binding:"+kind); err == nil && exists {
		if id, parseErr := strconv.ParseInt(raw, 10, 64); parseErr == nil && id > 0 {
			for _, account := range accounts {
				if account.AccountId == id && !account.Deleted && (len(selected) == 0 || selected[id]) {
					return id, nil
				}
			}
		}
	}
	var candidates []*models.Account
	for _, account := range accounts {
		if account.Deleted || account.Hidden || account.Type != models.ACCOUNT_TYPE_SINGLE_ACCOUNT {
			continue
		}
		if len(selected) > 0 && !selected[account.AccountId] {
			continue
		}
		candidates = append(candidates, account)
	}
	choose := func(predicate func(*models.Account) bool) int64 {
		for _, account := range candidates {
			if predicate(account) {
				return account.AccountId
			}
		}
		return 0
	}
	nameContains := func(account *models.Account, needles ...string) bool {
		for _, needle := range needles {
			if strings.Contains(account.Name, needle) {
				return true
			}
		}
		return false
	}
	var id int64
	switch kind {
	case rc.SourceKindSavings:
		id = choose(func(a *models.Account) bool {
			return a.Category != models.ACCOUNT_CATEGORY_CREDIT_CARD && (nameContains(a, "储蓄", "活期", "招行", "银行") || a.Category == models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT || a.Category == models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT || a.Category == models.ACCOUNT_CATEGORY_CASH)
		})
		if id == 0 {
			id = choose(func(a *models.Account) bool {
				return a.Category == models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT || a.Category == models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT
			})
		}
	case rc.SourceKindCard:
		id = choose(func(a *models.Account) bool {
			return a.Category == models.ACCOUNT_CATEGORY_CREDIT_CARD || nameContains(a, "信用卡")
		})
	case rc.SourceKindWechat:
		id = choose(func(a *models.Account) bool { return nameContains(a, "微信") })
		if id == 0 {
			id = choose(func(a *models.Account) bool { return a.Category == models.ACCOUNT_CATEGORY_VIRTUAL })
		}
	case rc.SourceKindAlipay:
		id = choose(func(a *models.Account) bool { return nameContains(a, "支付宝") })
		if id == 0 {
			id = choose(func(a *models.Account) bool {
				return a.Category == models.ACCOUNT_CATEGORY_VIRTUAL && !nameContains(a, "微信")
			})
		}
	}
	if id > 0 {
		_ = s.saveSetting(c, uid, "binding:"+kind, strconv.FormatInt(id, 10))
	}
	return id, nil
}

func splitAllRows(files []*models.ReconciliationFile, parsed map[string]*rc.ParsedFile) []*rowsWithFile {
	var result []*rowsWithFile
	for _, file := range files {
		if file == nil || file.Status != "ok" || file.Duplicate || file.AccountId <= 0 {
			continue
		}
		parsedFile := parsed[file.FileRowId]
		if parsedFile == nil {
			continue
		}
		for _, row := range parsedFile.Rows {
			result = append(result, &rowsWithFile{File: file, Row: row})
		}
	}
	return result
}

type rowsWithFile struct {
	File *models.ReconciliationFile
	Row  *rc.ParsedRow
}

func buildPreviewFile(file *models.ReconciliationFile) *models.ReconciliationPreviewFile {
	view := &models.ReconciliationPreviewFile{
		FileId:   file.ClientFileId,
		Name:     file.Name,
		Kind:     file.Kind,
		Template: file.Template,
		Pages:    file.Pages,
		Count:    file.RowCount,
		Total:    file.Total,
		Status:   "ok",
	}
	if file.DeclaredRangeStart != "" && file.DeclaredRangeEnd != "" {
		view.DeclaredRange = file.DeclaredRangeStart + " ~ " + file.DeclaredRangeEnd
	}
	if file.RangeStart != "" && file.RangeEnd != "" {
		view.RangeStart = file.RangeStart
		view.RangeEnd = file.RangeEnd
		view.Range = file.RangeStart + " ~ " + file.RangeEnd
	}
	if file.Status == "error" {
		view.Status = "error"
		view.Error = file.Error
		view.Count = 0
		view.Total = "0.00"
	}
	if file.Duplicate {
		view.Duplicate = true
		if view.Note == "" && file.Note == "" {
			view.Note = "与已导入文件内容重复，不重复入账。"
		}
	}
	if file.Note != "" {
		view.Note = file.Note
	}
	return view
}

func categoryTypeForAmount(amount int64) models.TransactionCategoryType {
	if amount > 0 {
		return models.CATEGORY_TYPE_INCOME
	}
	return models.CATEGORY_TYPE_EXPENSE
}

func categoryKeywordNames(categoryType models.TransactionCategoryType, description string) []string {
	if categoryType == models.CATEGORY_TYPE_INCOME {
		if strings.Contains(description, "退款") {
			return []string{"退款", "其他收入", "收入"}
		}
		return []string{"其他收入", "收入", "工资"}
	}
	switch {
	case strings.Contains(description, "面馆") || strings.Contains(description, "餐") || strings.Contains(description, "饭") || strings.Contains(description, "食"):
		return []string{"餐饮", "饮食", "食品"}
	case strings.Contains(description, "书店") || strings.Contains(description, "书") || strings.Contains(description, "学习"):
		return []string{"学习", "教育", "书籍"}
	case strings.Contains(description, "车票") || strings.Contains(description, "出行") || strings.Contains(description, "交通") || strings.Contains(description, "票"):
		return []string{"出行", "交通"}
	case strings.Contains(description, "基金") || strings.Contains(description, "投资") || strings.Contains(description, "申购"):
		return []string{"投资", "金融"}
	case strings.Contains(description, "百货") || strings.Contains(description, "超市") || strings.Contains(description, "购物") || strings.Contains(description, "便利店"):
		return []string{"购物", "日用", "生活"}
	default:
		return []string{"待分类", "其他", "日用"}
	}
}

// findUsableCategory resolves a child category of the requested type. It never creates
// categories during preview; commit creates a pending category lazily if none exists.
func findUsableCategory(categories []*models.TransactionCategory, categoryType models.TransactionCategoryType, categoryId string, description string) (int64, string) {
	byId := make(map[int64]*models.TransactionCategory, len(categories))
	parents := make(map[int64]*models.TransactionCategory)
	for _, category := range categories {
		if category == nil || category.Deleted {
			continue
		}
		byId[category.CategoryId] = category
		if category.ParentCategoryId == 0 {
			parents[category.CategoryId] = category
		}
	}
	usable := func(category *models.TransactionCategory) bool {
		if category == nil || category.Hidden || category.Deleted || category.Type != categoryType || category.ParentCategoryId == 0 {
			return false
		}
		parent, exists := byId[category.ParentCategoryId]
		return exists && !parent.Hidden && !parent.Deleted
	}
	if id, err := strconv.ParseInt(strings.TrimSpace(categoryId), 10, 64); err == nil && id > 0 {
		if category, exists := byId[id]; exists && usable(category) {
			return category.CategoryId, category.Name
		}
	}
	names := categoryKeywordNames(categoryType, description)
	for _, name := range names {
		for _, category := range categories {
			if category == nil {
				continue
			}
			if !usable(category) {
				continue
			}
			parent := parents[category.ParentCategoryId]
			if category.Name == name || (parent != nil && parent.Name == name) {
				return category.CategoryId, category.Name
			}
		}
	}
	for _, category := range categories {
		if usable(category) {
			return category.CategoryId, category.Name
		}
	}
	return 0, "待分类"
}

type candidateSource struct {
	Postings     []*models.ReconciliationPostedEvent
	Candidates   map[int64]*rc.NativeCandidate
	Transactions map[int64][]*rc.NativeCandidate
}

func (s *ReconciliationService) loadCandidates(c core.Context, uid int64) (*candidateSource, error) {
	db := s.UserDataDB(uid)
	var postings []*models.ReconciliationPostedEvent
	if err := db.NewSession(c).Where("uid=?", uid).Find(&postings); err != nil {
		return nil, err
	}
	var transactions []*models.Transaction
	if err := db.NewSession(c).Where("uid=? AND deleted=?", uid, false).OrderBy("transaction_time asc, transaction_id asc").Find(&transactions); err != nil {
		return nil, err
	}
	postedTxIds := make(map[int64]bool)
	result := &candidateSource{
		Postings:     postings,
		Candidates:   make(map[int64]*rc.NativeCandidate),
		Transactions: make(map[int64][]*rc.NativeCandidate),
	}
	for _, posting := range postings {
		if !isActivePosting(posting) {
			continue
		}
		for _, idText := range parseTransactionIds(posting.TransactionIds) {
			postedTxIds[idText] = true
		}
	}
	for _, transaction := range transactions {
		amount := int64(0)
		switch transaction.Type {
		case models.TRANSACTION_DB_TYPE_INCOME:
			amount = transaction.Amount
		case models.TRANSACTION_DB_TYPE_EXPENSE:
			amount = -transaction.Amount
		default:
			continue
		}
		offset := int(transaction.TimezoneUtcOffset)
		if offset == 0 {
			offset = reconciliationTimezoneOffset
		}
		bookDay := time.Unix(transaction.TransactionTime/1000, 0).In(time.FixedZone("local", offset*60)).Format("2006-01-02")
		candidate := &rc.NativeCandidate{
			TransactionId:    transaction.TransactionId,
			AccountId:        transaction.AccountId,
			BookDay:          bookDay,
			Amount:           amount,
			Description:      transaction.Comment,
			OwnedByReconcile: postedTxIds[transaction.TransactionId],
		}
		key := transaction.AccountId*1000003 + int64(len(result.Transactions[transaction.AccountId]))
		result.Candidates[key] = candidate
		result.Transactions[transaction.AccountId] = append(result.Transactions[transaction.AccountId], candidate)
	}
	return result, nil
}

func parseTransactionIds(raw string) []int64 {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var values []string
	if json.Unmarshal([]byte(raw), &values) != nil {
		values = strings.Split(raw, ",")
	}
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		if id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

func filterCandidatesForRow(candidateSource *candidateSource, accountId int64, row *rc.ParsedRow, used map[int64]bool) []*rc.NativeCandidate {
	result := make([]*rc.NativeCandidate, 0)
	for _, candidate := range candidateSource.Transactions[accountId] {
		if candidate == nil || candidate.OwnedByReconcile || used[candidate.TransactionId] {
			continue
		}
		if candidate.BookDay != row.BookDay {
			continue
		}
		result = append(result, candidate)
	}
	return result
}

func (s *ReconciliationService) buildPreviewCoverage(c core.Context, uid int64, batchId string, selected map[int64]bool, accounts []*models.Account) (*models.ReconciliationCoverageMatrix, error) {
	files, err := s.getAllFiles(c, uid)
	if err != nil {
		return nil, err
	}
	ranges := make([]rc.CoverageRange, 0)
	for _, file := range files {
		if file.AccountId <= 0 || file.Status != "ok" || file.RangeStart == "" || file.RangeEnd == "" {
			continue
		}
		if !file.Committed && file.BatchId != batchId {
			continue
		}
		rowCount := int(file.RowCount)
		ranges = append(ranges, rc.CoverageRange{AccountId: file.AccountId, Start: file.RangeStart, End: file.RangeEnd, RowCount: rowCount})
	}
	period := currentPeriod()
	batch := &models.ReconciliationBatch{}
	has, err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND batch_id=?", uid, batchId).Get(batch)
	if err != nil {
		return nil, err
	}
	if has && batch.Period != "" {
		period = batch.Period
	}
	matrix := &models.ReconciliationCoverageMatrix{Period: period, Cells: make([]*models.ReconciliationCoverageCell, 0), CrossMonthCandidates: []string{}}
	for _, account := range accounts {
		if account == nil || account.Deleted {
			continue
		}
		if len(selected) > 0 && !selected[account.AccountId] {
			continue
		}
		coverage := rc.ComputeCoverage(period, account.AccountId, ranges)
		cell := &models.ReconciliationCoverageCell{
			AccountId:   strconv.FormatInt(account.AccountId, 10),
			AccountName: account.Name,
			Status:      coverage.Status,
		}
		if len(coverage.Gaps) > 0 {
			parts := make([]string, 0, len(coverage.Gaps))
			for _, gap := range coverage.Gaps {
				parts = append(parts, fmt.Sprintf("%02d-%02d", gap[0], gap[1]))
			}
			cell.Note = "缺口 " + strings.Join(parts, "、")
		} else if coverage.Status == "missing" {
			cell.Note = "未提供账单"
		}
		matrix.Cells = append(matrix.Cells, cell)
	}
	return matrix, nil
}

func (s *ReconciliationService) AnalyzeBatch(c core.Context, uid int64, req *models.ReconciliationAnalyzeRequest) (*models.ReconciliationAnalyzeResult, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return nil, err
	}
	batch, err := s.getBatch(c, uid, req.BatchId)
	if err != nil {
		return nil, err
	}
	if batch.Status == "completed" {
		return nil, errs.ErrReconciliationConflict
	}
	accounts, err := s.getAllAccounts(c, uid)
	if err != nil {
		return nil, err
	}
	selected := make(map[int64]bool)
	ownedAccounts := make(map[int64]bool)
	for _, account := range accounts {
		if account != nil && !account.Deleted {
			ownedAccounts[account.AccountId] = true
		}
	}
	for _, raw := range req.AccountIds {
		id, parseErr := parseAccountId(raw)
		if parseErr != nil || !ownedAccounts[id] {
			return nil, errs.ErrReconciliationAccountNotFound
		}
		selected[id] = true
	}
	if len(selected) == 0 {
		for _, account := range accounts {
			if account != nil && !account.Deleted && !account.Hidden {
				selected[account.AccountId] = true
			}
		}
	}
	files, err := s.getFilesByBatch(c, uid, req.BatchId)
	if err != nil {
		return nil, err
	}
	requested := make(map[string]bool)
	if len(req.FileIds) > 0 {
		known := make(map[string]bool)
		for _, file := range files {
			known[file.ClientFileId] = true
		}
		for _, fileId := range req.FileIds {
			if !known[fileId] {
				return nil, errs.ErrReconciliationFileNotFound
			}
			requested[fileId] = true
		}
	}

	batch.Rev++
	batch.Status = "preview"
	batch.UpdatedUnixTime = s.now()
	accountIdStrings := make([]string, 0, len(selected))
	for id := range selected {
		accountIdStrings = append(accountIdStrings, strconv.FormatInt(id, 10))
	}
	sort.Strings(accountIdStrings)
	accountIdsJson, _ := json.Marshal(accountIdStrings)
	batch.AccountIds = string(accountIdsJson)

	categories, err := s.getAllCategories(c, uid)
	if err != nil {
		return nil, err
	}

	parsed := make(map[string]*rc.ParsedFile)
	fileRecords := make([]*models.ReconciliationFile, 0)
	for _, file := range files {
		if len(requested) > 0 && !requested[file.ClientFileId] {
			continue
		}
		if file.Kind == "" {
			file.Kind = rc.InferSourceKind(file.Name)
		}
		data, readErr := s.readFileContent(file)
		if readErr != nil {
			file.Status = "error"
			file.Error = "原件不可读，请重新上传"
			file.RowCount = 0
			file.Total = "0.00"
			file.RangeStart = ""
			file.RangeEnd = ""
			file.Template = ""
			file.Pages = 0
			fileRecords = append(fileRecords, file)
			continue
		}
		parsedFile, parseErr := reconciliation.ParseFile(file.Kind, file.Name, data)
		if parseErr != nil {
			file.Status = "error"
			file.Error = parseErr.Error()
			file.RowCount = 0
			file.Total = "0.00"
			file.RangeStart = ""
			file.RangeEnd = ""
			file.Template = ""
			file.Pages = 0
			fileRecords = append(fileRecords, file)
			continue
		}
		file.Status = "ok"
		file.Error = ""
		file.Template = parsedFile.Template
		file.Pages = int32(parsedFile.Pages)
		file.DeclaredRangeStart = parsedFile.DeclaredRangeStart
		file.DeclaredRangeEnd = parsedFile.DeclaredRangeEnd
		file.RangeStart = parsedFile.RangeStart
		file.RangeEnd = parsedFile.RangeEnd
		file.Total = rc.FormatMinor(parsedFile.TotalMinor)
		if file.Duplicate {
			file.RowCount = 0
			if file.Note == "" {
				file.Note = "与已导入文件内容重复，不重复入账。"
			}
		} else {
			file.RowCount = int32(len(parsedFile.Rows))
			file.Note = ""
		}
		accountId, accountErr := s.resolveAccountForKind(c, uid, accounts, selected, file.Kind)
		if accountErr != nil {
			return nil, accountErr
		}
		if accountId == 0 {
			file.Status = "error"
			file.Error = "未找到该来源绑定的账户，请先在原生账户中创建对应账户"
			file.RowCount = 0
			file.Total = "0.00"
		} else {
			file.AccountId = accountId
			if !file.Duplicate {
				parsed[file.FileRowId] = parsedFile
			}
		}
		fileRecords = append(fileRecords, file)
	}
	if err = s.flushPreviewUpdates(c, uid, batch, fileRecords); err != nil {
		return nil, err
	}
	// Reload all files so the preview lists every file in the batch, including previously uploaded ones.
	files, err = s.getFilesByBatch(c, uid, req.BatchId)
	if err != nil {
		return nil, err
	}
	candidateSource, err := s.loadCandidates(c, uid)
	if err != nil {
		return nil, err
	}
	postingBySource := make(map[string]*models.ReconciliationPostedEvent)
	for _, posting := range candidateSource.Postings {
		postingBySource[posting.SourceKey] = posting
	}

	rows := splitAllRows(files, parsed)
	events := make([]*models.ReconciliationPreviewEvent, 0, len(rows))
	eventRows := make([]*rowsWithFile, 0, len(rows))
	counts := &models.ReconciliationPreviewCounts{}
	seenSourceKeys := make(map[string]bool)
	usedNativeIds := make(map[int64]bool)
	occurrenceByFile := make(map[string]map[string]int)
	reviewItems := make([]*models.ReconciliationReviewItem, 0)
	now := s.now()

	fundingAccounts := make([]rc.FundingAccount, 0, len(accounts))
	accountNameById := make(map[int64]string)
	for _, account := range accounts {
		if account == nil || account.Deleted || account.Hidden || account.Type != models.ACCOUNT_TYPE_SINGLE_ACCOUNT {
			continue
		}
		fundingAccounts = append(fundingAccounts, rc.FundingAccount{AccountId: account.AccountId, Name: account.Name, Kind: accountKindName(account)})
		accountNameById[account.AccountId] = account.Name
	}

	preDecisions := make(map[int]rc.GroupingDecision)
	{
		preOccurrence := make(map[string]map[string]int)
		preSeen := make(map[string]bool)
		type preMatchItem struct {
			rowIndex int
			item     rc.MatchItem
		}
		preItems := make([]preMatchItem, 0)
		for index, item := range rows {
			row := item.Row
			file := item.File
			if row == nil || file == nil {
				continue
			}
			occurrenceKey := fmt.Sprintf("%s|%d|%s|%d|%s|%s", file.Kind, file.AccountId, row.BookDay, row.AmountMinor, row.ExternalId, strings.TrimSpace(row.FullText()))
			if preOccurrence[file.FileRowId] == nil {
				preOccurrence[file.FileRowId] = make(map[string]int)
			}
			preOccurrence[file.FileRowId][occurrenceKey]++
			occurrence := preOccurrence[file.FileRowId][occurrenceKey]
			sourceKey := rc.BuildSourceKey(file.Kind, file.AccountId, row, occurrence)
			if preSeen[sourceKey] {
				preSeen[sourceKey] = true
				continue
			}
			preSeen[sourceKey] = true
			if row.AmountMinor == 0 || row.DeclaredClosed || row.IsRefund {
				continue
			}
			if posting, exists := postingBySource[sourceKey]; exists && posting != nil {
				_ = posting
				continue
			}
			components, reason := rc.ResolveFundingComponents(row, file.AccountId, fundingAccounts)
			if reason != "" || len(components) != 1 || components[0].AccountId <= 0 || !selected[components[0].AccountId] {
				continue
			}
			primaryAccount := components[0].AccountId
			candidates := filterCandidatesForRow(candidateSource, primaryAccount, row, nil)
			exactIds := make([]int64, 0)
			strong := make(map[int64]bool)
			for _, candidate := range candidates {
				if candidate == nil || candidate.Amount != row.AmountMinor {
					continue
				}
				exactIds = append(exactIds, candidate.TransactionId)
				if strings.TrimSpace(candidate.Description) == strings.TrimSpace(row.FullText()) ||
					(row.ExternalId != "" && strings.Contains(candidate.Description, row.ExternalId)) ||
					(rc.CanonicalMerchantName(candidate.Description) != "" && rc.CanonicalMerchantName(candidate.Description) == rc.CanonicalMerchantName(row.FullText())) {
					strong[candidate.TransactionId] = true
				}
			}
			if len(exactIds) == 0 {
				continue
			}
			preItems = append(preItems, preMatchItem{
				rowIndex: index,
				item: rc.MatchItem{
					Key:                strconv.Itoa(index),
					CandidateIds:       exactIds,
					StrongCandidateIds: strong,
				},
			})
		}
		if len(preItems) > 0 {
			matchItems := make([]rc.MatchItem, len(preItems))
			for i := range preItems {
				matchItems[i] = preItems[i].item
			}
			decisions := rc.ResolveExactMatchGroups(matchItems)
			for _, preItem := range preItems {
				decision, exists := decisions[preItem.item.Key]
				if !exists {
					continue
				}
				grouping := rc.GroupingDecision{Group: decision.Group, Reason: decision.Reason}
				if decision.Group == rc.GroupMerge {
					grouping.MatchedTransactionIds = []string{strconv.FormatInt(decision.MatchedId, 10)}
				} else {
					grouping.MatchedTransactionIds = int64SliceToStrings(decision.MatchedIds)
				}
				preDecisions[preItem.rowIndex] = grouping
			}
		}
	}

	for index, item := range rows {
		row := item.Row
		file := item.File
		if row == nil || file == nil {
			continue
		}
		occurrenceKey := fmt.Sprintf("%s|%d|%s|%d|%s|%s", file.Kind, file.AccountId, row.BookDay, row.AmountMinor, row.ExternalId, strings.TrimSpace(row.FullText()))
		if occurrenceByFile[file.FileRowId] == nil {
			occurrenceByFile[file.FileRowId] = make(map[string]int)
		}
		occurrenceByFile[file.FileRowId][occurrenceKey]++
		occurrence := occurrenceByFile[file.FileRowId][occurrenceKey]
		sourceKey := rc.BuildSourceKey(file.Kind, file.AccountId, row, occurrence)

		decision := rc.GroupingDecision{}
		primaryAccountId := file.AccountId
		var resolvedComponents []*rc.FundingComponent
		if seenSourceKeys[sourceKey] {
			decision = rc.GroupingDecision{Group: rc.GroupIgnore, Reason: "同一流水在本批次重复出现，不重复入账"}
		} else if posting, exists := postingBySource[sourceKey]; exists && posting != nil {
			switch postingStatus(posting) {
			case "undone":
				decision = rc.GroupingDecision{Group: rc.GroupIgnore, Reason: "该流水已撤销，需在所属批次中显式重新打开后再处理"}
			case "reopened":
				decision = rc.GroupingDecision{Group: rc.GroupIgnore, Reason: "该流水已重新打开，待再次确认入账"}
			default:
				existing := &rc.ExistingPosting{
					EventId:        posting.EventId,
					SourceKey:      posting.SourceKey,
					AccountId:      posting.AccountId,
					Amount:         posting.Amount,
					BookDay:        row.BookDay,
					TransactionIds: int64SliceToStrings(parseTransactionIds(posting.TransactionIds)),
				}
				decision = rc.DecideGroup(rc.FileRow{Row: row, AccountId: file.AccountId, SourceKey: sourceKey}, existing, nil)
			}
		} else if row.AmountMinor == 0 || row.DeclaredClosed {
			decision = rc.DecideGroup(rc.FileRow{Row: row, AccountId: file.AccountId, SourceKey: sourceKey}, nil, nil)
		} else {
			var fundingReason string
			resolvedComponents, fundingReason = rc.ResolveFundingComponents(row, file.AccountId, fundingAccounts)
			if fundingReason == "" {
				for _, component := range resolvedComponents {
					if component == nil || component.AccountId <= 0 {
						fundingReason = "无法确定出资账户"
						break
					}
					if !selected[component.AccountId] {
						fundingReason = fmt.Sprintf("出资账户不在本次导入范围：%s", accountNameById[component.AccountId])
						break
					}
				}
			}
			if fundingReason != "" {
				decision = rc.GroupingDecision{Group: rc.GroupQuestion, Reason: fundingReason}
			} else if preDecision, exists := preDecisions[index]; exists {
				decision = preDecision
			} else if row.IsRefund {
				// Refunds are linked to their original event in the second pass; never
				// merge them blindly with an unrelated native transaction.
				decision = rc.GroupingDecision{Group: rc.GroupNew}
			} else if len(resolvedComponents) > 1 {
				primaryAccountId = resolvedComponents[0].AccountId
				hasExistingComponent := false
				for _, component := range resolvedComponents {
					componentRow := &rc.ParsedRow{
						BookDay:     row.BookDay,
						AmountMinor: component.AmountMinor,
						Name:        row.Name,
						Description: row.Description,
					}
					candidates := filterCandidatesForRow(candidateSource, component.AccountId, componentRow, usedNativeIds)
					componentDecision := rc.DecideGroup(rc.FileRow{Row: componentRow, AccountId: component.AccountId, SourceKey: sourceKey}, nil, candidates)
					if componentDecision.Group == rc.GroupMerge || componentDecision.Group == rc.GroupQuestion {
						hasExistingComponent = true
						break
					}
				}
				if hasExistingComponent {
					decision = rc.GroupingDecision{Group: rc.GroupQuestion, Reason: "组合支付存在已入账或待裁定的分量，需人工裁决"}
				} else {
					decision = rc.GroupingDecision{Group: rc.GroupNew}
				}
			} else if len(resolvedComponents) == 1 {
				primaryAccountId = resolvedComponents[0].AccountId
				candidates := filterCandidatesForRow(candidateSource, primaryAccountId, row, usedNativeIds)
				decision = rc.DecideGroup(rc.FileRow{Row: row, AccountId: primaryAccountId, SourceKey: sourceKey}, nil, candidates)
			} else {
				decision = rc.GroupingDecision{Group: rc.GroupQuestion, Reason: "无法确定出资分量"}
			}
		}
		seenSourceKeys[sourceKey] = true
		if decision.Group == rc.GroupMerge {
			for _, idText := range decision.MatchedTransactionIds {
				if id, parseErr := strconv.ParseInt(idText, 10, 64); parseErr == nil {
					usedNativeIds[id] = true
				}
			}
		}

		categoryType := categoryTypeForAmount(row.AmountMinor)
		if row.AmountMinor == 0 {
			categoryType = models.CATEGORY_TYPE_EXPENSE
		}
		categoryId, categoryName := findUsableCategory(categories, categoryType, "", row.FullText())
		selectable := (decision.Group == rc.GroupNew || decision.Group == rc.GroupMerge) && row.AmountMinor != 0
		eventTime := row.TimeUnix
		if eventTime == 0 {
			eventTime = rc.DateAtNoonUnix(row.BookDay)
		}
		eventName := strings.TrimSpace(row.Name)
		if eventName == "" {
			if row.IsRefund {
				eventName = rc.RefundFallbackName(row, file.Kind)
			} else if detail := strings.TrimSpace(row.Description); detail != "" {
				eventName = detail
			} else {
				eventName = rc.SourceDisplayName(file.Kind)
			}
		}
		eventDescription := strings.TrimSpace(row.Description)
		if eventDescription == eventName {
			eventDescription = ""
		}
		event := &models.ReconciliationPreviewEvent{
			EventId:               s.generateId("evt"),
			Group:                 decision.Group,
			Time:                  eventTime,
			Source:                file.Kind,
			TransactionType:       row.Type,
			Currency:              row.Currency,
			Status:                row.Status,
			Description:           eventDescription,
			Amount:                row.AmountMinor,
			AccountId:             strconv.FormatInt(primaryAccountId, 10),
			CategoryId:            formatOptionalId(categoryId),
			Confidence:            95,
			Reason:                decision.Reason,
			Name:                  eventName,
			Category:              categoryName,
			Selectable:            selectable,
			EditableCategory:      true,
			NewRowCount:           0,
			MatchedTransactionIds: decision.MatchedTransactionIds,
			DependencyReady:       true,
			Index:                 index,
			SourceKey:             sourceKey,
			IsRefund:              row.IsRefund,
			ExternalId:            row.ExternalId,
			RelatedExternalId:     row.RelatedExternalId,
		}
		if decision.Group == rc.GroupNew {
			components := make([]*models.ReconciliationPreviewComponent, 0, len(resolvedComponents))
			if len(resolvedComponents) == 0 {
				resolvedComponents = []*rc.FundingComponent{{
					AccountId:   primaryAccountId,
					AmountMinor: row.AmountMinor,
					Description: eventName,
				}}
			}
			for _, component := range resolvedComponents {
				components = append(components, &models.ReconciliationPreviewComponent{
					AccountId:    strconv.FormatInt(component.AccountId, 10),
					CategoryId:   formatOptionalId(categoryId),
					SourceAmount: component.AmountMinor,
					Description:  eventName,
				})
			}
			event.Components = components
			event.NewRowCount = len(components)
		}
		if decision.Group == rc.GroupIgnore {
			if decision.Reason == "" {
				decision.Reason = "无资金变化或已处理"
			}
			event.Reason = decision.Reason
			event.Note = decision.Reason
		}
		if decision.Group == rc.GroupQuestion {
			event.Reason = decision.Reason
		}
		events = append(events, event)
		eventRows = append(eventRows, item)
		counts.Total++
		switch decision.Group {
		case rc.GroupNew:
			counts.New++
		case rc.GroupMerge:
			counts.Merge++
		case rc.GroupQuestion:
			counts.Question++
		case rc.GroupIgnore:
			counts.Ignore++
		}

		if decision.Group == rc.GroupQuestion {
			reviewItem := &models.ReconciliationReviewItem{
				ItemRowId:       s.generateId("review"),
				Uid:             uid,
				EventId:         event.EventId,
				BatchId:         batch.BatchId,
				EventIndex:      event.Index,
				Kind:            "todo",
				Name:            event.Name,
				Description:     event.Description,
				Reason:          decision.Reason,
				SourceKind:      file.Kind,
				AccountId:       primaryAccountId,
				Amount:          row.AmountMinor,
				BookDay:         row.BookDay,
				BillAmount:      row.AmountMinor,
				Pending:         true,
				CreatedUnixTime: now,
				UpdatedUnixTime: now,
			}
			if len(decision.MatchedTransactionIds) > 0 {
				if id, parseErr := strconv.ParseInt(decision.MatchedTransactionIds[0], 10, 64); parseErr == nil {
					reviewItem.TransactionId = id
					for _, candidate := range candidateSource.Transactions[primaryAccountId] {
						if candidate != nil && candidate.TransactionId == id {
							reviewItem.HandAmount = candidate.Amount
							reviewItem.Kind = "conflict"
							diff := reviewItem.BillAmount - reviewItem.HandAmount
							if diff < 0 {
								diff = -diff
							}
							reviewItem.Diff = diff
							break
						}
					}
				}
			}
			reviewItems = append(reviewItems, reviewItem)
		}
	}

	refundReviewItems := s.resolveRefundDependencies(uid, events, eventRows, candidateSource.Postings, batch.BatchId, now)
	reviewItems = append(reviewItems, refundReviewItems...)
	evidenceReviewItems := s.resolveComponentEvidence(uid, events, eventRows, candidateSource.Postings, batch.BatchId, now)
	reviewItems = append(reviewItems, evidenceReviewItems...)
	applyRefundDisplayNames(events, eventRows, candidateSource.Postings)
	eventById := make(map[string]*models.ReconciliationPreviewEvent, len(events))
	for _, event := range events {
		if event != nil {
			eventById[event.EventId] = event
		}
	}
	for _, item := range reviewItems {
		if item == nil {
			continue
		}
		if event, exists := eventById[item.EventId]; exists && event != nil {
			item.Name = event.Name
			item.Description = event.Description
		}
	}
	counts = &models.ReconciliationPreviewCounts{Total: len(events)}
	for _, event := range events {
		if event == nil {
			continue
		}
		switch event.Group {
		case rc.GroupNew:
			counts.New++
		case rc.GroupMerge:
			counts.Merge++
		case rc.GroupQuestion:
			counts.Question++
		case rc.GroupIgnore:
			counts.Ignore++
		}
	}
	previewFiles := make([]*models.ReconciliationPreviewFile, 0, len(files))
	for _, file := range files {
		previewFiles = append(previewFiles, buildPreviewFile(file))
	}
	coverage, err := s.buildPreviewCoverage(c, uid, batch.BatchId, selected, accounts)
	if err != nil {
		return nil, err
	}
	newRows := 0
	impacts := make(map[int64]int64)
	accountNames := make(map[int64]string)
	for _, account := range accounts {
		if account != nil {
			accountNames[account.AccountId] = account.Name
		}
	}
	for _, event := range events {
		if event.Group != rc.GroupNew {
			continue
		}
		if len(event.Components) == 0 {
			newRows++
			if accountId, parseErr := strconv.ParseInt(event.AccountId, 10, 64); parseErr == nil {
				impacts[accountId] += event.Amount
			}
			continue
		}
		for _, component := range event.Components {
			if component == nil {
				continue
			}
			newRows++
			if accountId, parseErr := strconv.ParseInt(component.AccountId, 10, 64); parseErr == nil {
				impacts[accountId] += component.SourceAmount
			}
		}
	}
	impactList := make([]*models.ReconciliationPreviewAccountImpact, 0, len(impacts))
	for accountId, net := range impacts {
		impactList = append(impactList, &models.ReconciliationPreviewAccountImpact{
			AccountId:   strconv.FormatInt(accountId, 10),
			AccountName: accountNames[accountId],
			Net:         net,
		})
	}
	sort.Slice(impactList, func(i, j int) bool { return impactList[i].AccountId < impactList[j].AccountId })
	preview := &models.ReconciliationPreviewResponse{
		BatchId:     batch.BatchId,
		PreviewRev:  batch.Rev,
		SourceCount: len(files),
		Counts:      counts,
		Files:       previewFiles,
		Events:      events,
		Coverage:    coverage,
		Summary: &models.ReconciliationPreviewSummary{
			NewRows:        newRows,
			AccountImpacts: impactList,
			Bad:            counts.Question > 0,
		},
	}
	previewForStorage := &reconciliationPreviewMetadata{
		BatchId:     preview.BatchId,
		PreviewRev:  preview.PreviewRev,
		SourceCount: preview.SourceCount,
		Counts:      preview.Counts,
		Files:       preview.Files,
		Coverage:    preview.Coverage,
		NextCursor:  preview.NextCursor,
		Summary:     preview.Summary,
	}
	previewJson, err := json.Marshal(previewForStorage)
	if err != nil {
		return nil, err
	}
	eventRecords := make([]*models.ReconciliationEvent, 0, len(events))
	for _, event := range events {
		eventRecord, recordErr := newReconciliationEventRecord(uid, batch.BatchId, batch.Rev, event, now)
		if recordErr != nil {
			return nil, recordErr
		}
		eventRecords = append(eventRecords, eventRecord)
	}
	previewRecord := &models.ReconciliationPreview{
		PreviewRowId:    s.generateId("preview"),
		Uid:             uid,
		BatchId:         batch.BatchId,
		Rev:             batch.Rev,
		Data:            string(previewJson),
		CreatedUnixTime: now,
	}
	db := s.UserDataDB(uid)
	err = db.DoTransaction(c, func(sess datastore.DatabaseSession) error {
		if _, err := sess.Insert(previewRecord); err != nil {
			return err
		}
		if _, err := sess.Where("uid=? AND batch_id=?", uid, batch.BatchId).Delete(&models.ReconciliationEvent{}); err != nil {
			return err
		}
		for _, eventRecord := range eventRecords {
			if _, err := sess.Insert(eventRecord); err != nil {
				return err
			}
		}
		if _, err := sess.Where("uid=? AND batch_id=?", uid, batch.BatchId).Delete(&models.ReconciliationReviewItem{}); err != nil {
			return err
		}
		for _, item := range reviewItems {
			if _, err := sess.Insert(item); err != nil {
				return err
			}
		}
		_, err := sess.Cols("rev", "status", "account_ids", "updated_unix_time").Where("uid=? AND batch_id=?", uid, batch.BatchId).Update(batch)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &models.ReconciliationAnalyzeResult{
		BatchId:  batch.BatchId,
		JobId:    "job-" + batch.BatchId + "-" + strconv.Itoa(int(batch.Rev)),
		BatchRev: batch.Rev,
	}, nil
}

func formatOptionalId(id int64) string {
	if id <= 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

func int64SliceToStrings(values []int64) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, strconv.FormatInt(value, 10))
	}
	return result
}

// GetPreview returns a persisted preview revision for the current user.
func (s *ReconciliationService) GetPreview(c core.Context, uid int64, batchId string, previewRev *int32) (*models.ReconciliationPreviewResponse, error) {
	if err := s.ensureReadable(); err != nil {
		return nil, err
	}
	batch, err := s.getBatch(c, uid, batchId)
	if err != nil {
		return nil, err
	}
	if previewRev != nil && *previewRev != batch.Rev {
		return nil, errs.ErrReconciliationPreviewStale
	}
	rev := batch.Rev
	if previewRev != nil {
		rev = *previewRev
	}
	return s.loadPreviewRevision(c, uid, batchId, rev)
}

func commandPayloadHash(req *models.ReconciliationCommitRequest) string {
	eventIds := append([]string(nil), req.EventIds...)
	sort.Strings(eventIds)
	ranges := make([]*models.ReconciliationFileRange, 0, len(req.FileRanges))
	for _, item := range req.FileRanges {
		if item != nil {
			ranges = append(ranges, &models.ReconciliationFileRange{FileId: item.FileId, Start: item.Start, End: item.End})
		}
	}
	sort.Slice(ranges, func(i, j int) bool {
		if ranges[i].FileId == ranges[j].FileId {
			if ranges[i].Start == ranges[j].Start {
				return ranges[i].End < ranges[j].End
			}
			return ranges[i].Start < ranges[j].Start
		}
		return ranges[i].FileId < ranges[j].FileId
	})
	payload := struct {
		BatchId    string                            `json:"batchId"`
		PreviewRev int32                             `json:"previewRev"`
		EventIds   []string                          `json:"eventIds"`
		FileRanges []*models.ReconciliationFileRange `json:"fileRanges"`
	}{req.BatchId, req.PreviewRev, eventIds, ranges}
	data, _ := json.Marshal(payload)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *ReconciliationService) getCommandByRequestId(c core.Context, uid int64, requestId string) (*models.ReconciliationCommandRecord, error) {
	record := &models.ReconciliationCommandRecord{}
	has, err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND request_id=?", uid, requestId).Get(record)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, nil
	}
	return record, nil
}

func (s *ReconciliationService) getCommandById(c core.Context, uid int64, commandId string) (*models.ReconciliationCommandRecord, error) {
	record := &models.ReconciliationCommandRecord{}
	has, err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND command_id=?", uid, commandId).Get(record)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, nil
	}
	return record, nil
}

func decodeCommandRecord(record *models.ReconciliationCommandRecord) (*models.ReconciliationCommand, error) {
	command := &models.ReconciliationCommand{
		CommandId: record.CommandId,
		RequestId: record.RequestId,
		BatchId:   record.BatchId,
		State:     record.State,
	}
	if record.Counts != "" {
		counts := &models.ReconciliationCommandCounts{}
		if err := json.Unmarshal([]byte(record.Counts), counts); err != nil {
			return nil, err
		}
		command.Counts = counts
	}
	if record.Items != "" {
		items := make([]*models.ReconciliationCommandItem, 0)
		if err := json.Unmarshal([]byte(record.Items), &items); err != nil {
			return nil, err
		}
		command.Items = items
	}
	if command.Counts == nil {
		command.Counts = &models.ReconciliationCommandCounts{}
	}
	if command.Items == nil {
		command.Items = []*models.ReconciliationCommandItem{}
	}
	return command, nil
}

func commandCounts(items []*models.ReconciliationCommandItem) *models.ReconciliationCommandCounts {
	counts := &models.ReconciliationCommandCounts{Total: len(items)}
	for _, item := range items {
		switch item.State {
		case "queued":
			counts.Queued++
		case "running":
			counts.Running++
		case "waiting":
			counts.Waiting++
		case "failed":
			counts.Failed++
		case "stale":
			counts.Stale++
		case "stopped":
			counts.Stopped++
		case "succeeded":
			counts.Succeeded++
		}
	}
	return counts
}

func commandState(counts *models.ReconciliationCommandCounts) string {
	if counts.Failed > 0 || counts.Waiting > 0 || counts.Stale > 0 {
		return "partial"
	}
	if counts.Stopped > 0 && counts.Succeeded == 0 {
		return "stopped"
	}
	if counts.Queued > 0 || counts.Running > 0 {
		return "running"
	}
	return "completed"
}

func (s *ReconciliationService) updateCommand(c core.Context, uid int64, record *models.ReconciliationCommandRecord, command *models.ReconciliationCommand) error {
	counts := commandCounts(command.Items)
	command.Counts = counts
	if command.State == "" || command.State == "running" {
		command.State = commandState(counts)
	}
	countsJson, err := json.Marshal(counts)
	if err != nil {
		return err
	}
	itemsJson, err := json.Marshal(command.Items)
	if err != nil {
		return err
	}
	record.State = command.State
	record.Counts = string(countsJson)
	record.Items = string(itemsJson)
	record.UpdatedUnixTime = s.now()
	_, err = s.UserDataDB(uid).NewSession(c).Cols("state", "counts", "items", "updated_unix_time").Where("uid=? AND command_id=?", uid, record.CommandId).Update(record)
	return err
}

func truncateRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}

func (s *ReconciliationService) ensurePendingCategory(c core.Context, sess datastore.DatabaseSession, uid int64, categoryType models.TransactionCategoryType, description string) (int64, error) {
	var categories []*models.TransactionCategory
	if err := sess.Where("uid=? AND deleted=?", uid, false).OrderBy("type asc, parent_category_id asc, display_order asc, category_id asc").Find(&categories); err != nil {
		return 0, err
	}
	if id, _ := findUsableCategory(categories, categoryType, "", description); id > 0 {
		return id, nil
	}
	parentId := int64(0)
	for _, category := range categories {
		if category != nil && !category.Deleted && !category.Hidden && category.Type == categoryType && category.ParentCategoryId == 0 && category.Name == "待分类" {
			parentId = category.CategoryId
			break
		}
	}
	now := s.now()
	if parentId == 0 {
		parentId = s.GenerateUuid(uuid.UUID_TYPE_CATEGORY)
		if parentId <= 0 {
			return 0, errs.ErrSystemIsBusy
		}
		parent := &models.TransactionCategory{
			CategoryId:       parentId,
			Uid:              uid,
			Deleted:          false,
			Type:             categoryType,
			ParentCategoryId: 0,
			Name:             "待分类",
			DisplayOrder:     0,
			Icon:             1,
			IconType:         0,
			Color:            "999999",
			Hidden:           false,
			Comment:          "",
			CreatedUnixTime:  now,
			UpdatedUnixTime:  now,
		}
		if _, err := sess.Insert(parent); err != nil {
			return 0, err
		}
	}
	childId := s.GenerateUuid(uuid.UUID_TYPE_CATEGORY)
	if childId <= 0 {
		return 0, errs.ErrSystemIsBusy
	}
	child := &models.TransactionCategory{
		CategoryId:       childId,
		Uid:              uid,
		Deleted:          false,
		Type:             categoryType,
		ParentCategoryId: parentId,
		Name:             "未分类",
		DisplayOrder:     0,
		Icon:             1,
		IconType:         0,
		Color:            "999999",
		Hidden:           false,
		Comment:          "",
		CreatedUnixTime:  now,
		UpdatedUnixTime:  now,
	}
	if _, err := sess.Insert(child); err != nil {
		return 0, err
	}
	return childId, nil
}

func (s *ReconciliationService) processEvent(c core.Context, uid int64, batchId string, event *models.ReconciliationPreviewEvent) ([]string, bool, error) {
	if event == nil {
		return nil, false, errs.ErrReconciliationEventNotFound
	}
	sourceKey := event.SourceKey
	if strings.TrimSpace(sourceKey) == "" {
		sourceKey = "event:" + event.EventId
	}
	if event.Group != rc.GroupNew && event.Group != rc.GroupMerge {
		return nil, false, errs.ErrReconciliationConflict
	}
	db := s.UserDataDB(uid)
	var resultTransactionIds []string
	reused := false
	err := db.DoTransaction(c, func(sess datastore.DatabaseSession) error {
		existing := &models.ReconciliationPostedEvent{}
		has, err := sess.Where("uid=? AND (source_key=? OR event_id=?)", uid, sourceKey, event.EventId).Get(existing)
		if err != nil {
			return err
		}
		reactivating := false
		if has {
			switch postingStatus(existing) {
			case "posted":
				ids := parseTransactionIds(existing.TransactionIds)
				resultTransactionIds = int64SliceToStrings(ids)
				reused = true
				return nil
			case "reopened":
				reactivating = true
			default:
				return errs.ErrReconciliationConflict
			}
		}
		now := s.now()
		eventDataBytes, _ := json.Marshal(event)
		eventData := string(eventDataBytes)
		if event.Group == rc.GroupMerge {
			matchedIds := make([]int64, 0, len(event.MatchedTransactionIds))
			for _, idText := range event.MatchedTransactionIds {
				id, parseErr := strconv.ParseInt(idText, 10, 64)
				if parseErr != nil || id <= 0 {
					return errs.ErrReconciliationConflict
				}
				var count int64
				count, err = sess.Where("uid=? AND deleted=? AND transaction_id=?", uid, false, id).Count(&models.Transaction{})
				if err != nil {
					return err
				}
				if count == 0 {
					return errs.ErrReconciliationConflict
				}
				matchedIds = append(matchedIds, id)
			}
			if len(matchedIds) == 0 {
				return errs.ErrReconciliationConflict
			}
			idsJson, _ := json.Marshal(int64SliceToStrings(matchedIds))
			posting := existing
			if !reactivating {
				posting = &models.ReconciliationPostedEvent{}
			}
			s.populatePosting(posting, uid, batchId, sourceKey, event, string(idsJson), eventData, now)
			if reactivating {
				if _, err = sess.Cols("event_id", "source_key", "batch_id", "group", "source_kind", "external_id", "related_external_id", "refund_of_event_id", "name", "description", "amount", "account_id", "category_id", "transaction_time", "transaction_ids", "status", "event_data", "undone_unix_time", "created_unix_time", "updated_unix_time").Where("uid=? AND posted_id=?", uid, posting.PostedId).Update(posting); err != nil {
					return err
				}
			} else if _, err = sess.Insert(posting); err != nil {
				return err
			}
			resultTransactionIds = int64SliceToStrings(matchedIds)
			return nil
		}

		components := event.Components
		if len(components) == 0 {
			components = []*models.ReconciliationPreviewComponent{{
				AccountId:    event.AccountId,
				CategoryId:   event.CategoryId,
				SourceAmount: event.Amount,
				Description:  event.Name,
			}}
		}
		transactionIds := make([]int64, 0, len(components))
		for _, component := range components {
			if component == nil || component.SourceAmount == 0 {
				continue
			}
			accountId, parseErr := parseAccountId(component.AccountId)
			if parseErr != nil {
				return parseErr
			}
			amount := component.SourceAmount
			transactionType := models.TRANSACTION_DB_TYPE_EXPENSE
			categoryType := models.CATEGORY_TYPE_EXPENSE
			if amount > 0 {
				transactionType = models.TRANSACTION_DB_TYPE_INCOME
				categoryType = models.CATEGORY_TYPE_INCOME
			} else {
				amount = -amount
			}
			if amount > models.MaximumTransactionAmount {
				return errs.ErrReconciliationAmountInvalid
			}
			categoryId, categoryErr := s.ensurePendingCategory(c, sess, uid, categoryType, component.Description+" "+event.Description)
			if component.CategoryId != "" {
				if id, parseErr := strconv.ParseInt(component.CategoryId, 10, 64); parseErr == nil && id > 0 {
					categoryId = id
				}
			}
			if categoryErr != nil {
				return categoryErr
			}
			transactionUuid := s.GenerateUuid(uuid.UUID_TYPE_TRANSACTION)
			if transactionUuid <= 0 {
				return errs.ErrSystemIsBusy
			}
			commentSource := event.Name
			if strings.TrimSpace(commentSource) == "" {
				commentSource = component.Description
			}
			if strings.TrimSpace(commentSource) == "" {
				commentSource = event.Description
			}
			transactionTime := event.Time
			if transactionTime <= 0 {
				transactionTime = rc.DateAtNoonUnix(time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02"))
			}
			transaction := &models.Transaction{
				TransactionId:     transactionUuid,
				Uid:               uid,
				Deleted:           false,
				Type:              transactionType,
				CategoryId:        categoryId,
				AccountId:         accountId,
				TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(transactionTime),
				TimezoneUtcOffset: reconciliationTimezoneOffset,
				Amount:            amount,
				HideAmount:        false,
				Comment:           truncateRunes(commentSource, 255),
				CreatedUnixTime:   now,
				UpdatedUnixTime:   now,
			}
			if err := Transactions.doCreateTransaction(c, db, sess, transaction, nil, nil, nil, nil); err != nil {
				return err
			}
			transactionIds = append(transactionIds, transaction.TransactionId)
		}
		if len(transactionIds) == 0 {
			return errs.ErrReconciliationEmptySelection
		}
		idsJson, _ := json.Marshal(int64SliceToStrings(transactionIds))
		posting := existing
		if !reactivating {
			posting = &models.ReconciliationPostedEvent{}
		}
		s.populatePosting(posting, uid, batchId, sourceKey, event, string(idsJson), eventData, now)
		if reactivating {
			if _, err = sess.Cols("event_id", "source_key", "batch_id", "group", "source_kind", "external_id", "related_external_id", "refund_of_event_id", "name", "description", "amount", "account_id", "category_id", "transaction_time", "transaction_ids", "status", "event_data", "undone_unix_time", "created_unix_time", "updated_unix_time").Where("uid=? AND posted_id=?", uid, posting.PostedId).Update(posting); err != nil {
				return err
			}
		} else if _, err = sess.Insert(posting); err != nil {
			return err
		}
		resultTransactionIds = int64SliceToStrings(transactionIds)
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return resultTransactionIds, reused, nil
}

func postingStatus(posting *models.ReconciliationPostedEvent) string {
	if posting == nil {
		return ""
	}
	if posting.Status == "" {
		return "posted"
	}
	return posting.Status
}

func isActivePosting(posting *models.ReconciliationPostedEvent) bool {
	return postingStatus(posting) == "posted"
}

func (s *ReconciliationService) populatePosting(posting *models.ReconciliationPostedEvent, uid int64, batchId string, sourceKey string, event *models.ReconciliationPreviewEvent, transactionIdsJson string, eventData string, now int64) {
	if posting.PostedId == "" {
		posting.PostedId = s.generateId("posted")
	}
	posting.Uid = uid
	posting.EventId = event.EventId
	posting.SourceKey = sourceKey
	posting.BatchId = batchId
	posting.Group = event.Group
	posting.SourceKind = event.Source
	posting.ExternalId = event.ExternalId
	posting.RelatedExternalId = event.RelatedExternalId
	posting.RefundOfEventId = ""
	if event.IsRefund && event.DependsOn != "" {
		posting.RefundOfEventId = event.DependsOn
	}
	posting.Name = truncateRunes(event.Name, 255)
	posting.Description = truncateRunes(event.Description, 512)
	posting.Amount = event.Amount
	posting.AccountId = parseAccountIdNoError(event.AccountId)
	posting.CategoryId = parseAccountIdNoError(event.CategoryId)
	posting.TransactionTime = event.Time
	posting.TransactionIds = transactionIdsJson
	posting.Status = "posted"
	posting.EventData = eventData
	posting.UndoneUnixTime = 0
	posting.CreatedUnixTime = now
	posting.UpdatedUnixTime = now
}

func parseAccountIdNoError(value string) int64 {
	id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

// CommitBatch persists an idempotent commit command and posts each selected event in
// its own database transaction. Re-running the same requestId returns the stored result.
func (s *ReconciliationService) CommitBatch(c core.Context, uid int64, req *models.ReconciliationCommitRequest) (*models.ReconciliationCommand, error) {
	unlock := s.lockUser(uid)
	defer unlock()
	if err := s.ensureWritable(); err != nil {
		return nil, err
	}
	req.RequestId = strings.TrimSpace(req.RequestId)
	if req.RequestId == "" || strings.TrimSpace(req.BatchId) == "" {
		return nil, errs.ErrIncompleteOrIncorrectSubmission
	}
	batch, err := s.getBatch(c, uid, req.BatchId)
	if err != nil {
		return nil, err
	}
	payloadHash := commandPayloadHash(req)
	existingRecord, err := s.getCommandByRequestId(c, uid, req.RequestId)
	if err != nil {
		return nil, err
	}
	if existingRecord != nil {
		if existingRecord.PayloadHash != payloadHash {
			return nil, errs.ErrReconciliationRequestConflict
		}
		return decodeCommandRecord(existingRecord)
	}
	if req.PreviewRev != batch.Rev {
		return nil, errs.ErrReconciliationPreviewStale
	}
	preview, err := s.loadPreviewRevision(c, uid, req.BatchId, req.PreviewRev)
	if err != nil {
		if err == errs.ErrReconciliationPreviewNotFound {
			return nil, errs.ErrReconciliationPreviewStale
		}
		return nil, err
	}
	// Validate and persist operator-confirmed ranges before starting the command.
	db := s.UserDataDB(uid)
	if req.FileRanges != nil {
		for _, fileRange := range req.FileRanges {
			if fileRange == nil || !rc.ValidateFileRange(fileRange.Start, fileRange.End) {
				return nil, errs.ErrReconciliationDateRangeInvalid
			}
			file, fileErr := s.getFileByClientId(c, uid, req.BatchId, fileRange.FileId)
			if fileErr != nil {
				return nil, fileErr
			}
			now := s.now()
			file.RangeStart = fileRange.Start
			file.RangeEnd = fileRange.End
			file.UpdatedUnixTime = now
			if _, err = db.NewSession(c).Cols("range_start", "range_end", "updated_unix_time").Where("uid=? AND file_row_id=?", uid, file.FileRowId).Update(file); err != nil {
				return nil, err
			}
		}
	}

	items := make([]*models.ReconciliationCommandItem, 0, len(req.EventIds))
	for _, eventId := range req.EventIds {
		items = append(items, &models.ReconciliationCommandItem{EventId: eventId, State: "queued", TransactionIds: []string{}})
	}
	command := &models.ReconciliationCommand{
		CommandId: s.generateId("cmd"),
		RequestId: req.RequestId,
		BatchId:   req.BatchId,
		State:     "running",
		Counts:    &models.ReconciliationCommandCounts{Total: len(items)},
		Items:     items,
	}
	countsJson, _ := json.Marshal(command.Counts)
	itemsJson, _ := json.Marshal(command.Items)
	now := s.now()
	record := &models.ReconciliationCommandRecord{
		CommandId:       command.CommandId,
		Uid:             uid,
		RequestId:       req.RequestId,
		BatchId:         req.BatchId,
		PayloadHash:     payloadHash,
		State:           "running",
		Counts:          string(countsJson),
		Items:           string(itemsJson),
		CreatedUnixTime: now,
		UpdatedUnixTime: now,
	}
	if _, err = db.NewSession(c).Insert(record); err != nil {
		// A concurrent request with the same requestId may have won the unique insert.
		existingRecord, loadErr := s.getCommandByRequestId(c, uid, req.RequestId)
		if loadErr != nil {
			return nil, loadErr
		}
		if existingRecord != nil {
			if existingRecord.PayloadHash != payloadHash {
				return nil, errs.ErrReconciliationRequestConflict
			}
			return decodeCommandRecord(existingRecord)
		}
		return nil, err
	}

	itemById := make(map[string]*models.ReconciliationCommandItem)
	for _, item := range items {
		itemById[item.EventId] = item
	}
	selected := make(map[string]bool)
	for _, eventId := range req.EventIds {
		selected[eventId] = true
	}
	orderedEvents := make([]*models.ReconciliationPreviewEvent, 0, len(req.EventIds))
	for _, event := range preview.Events {
		if event != nil && selected[event.EventId] {
			orderedEvents = append(orderedEvents, event)
			delete(selected, event.EventId)
		}
	}
	// Unknown event ids remain stale items.
	for eventId := range selected {
		if item, exists := itemById[eventId]; exists {
			item.State = "stale"
			item.Reason = "事件已变化或不存在"
		}
	}

	selectedIds := make(map[string]bool, len(orderedEvents))
	for _, event := range orderedEvents {
		if event != nil {
			selectedIds[event.EventId] = true
		}
	}
	remaining := append([]*models.ReconciliationPreviewEvent(nil), orderedEvents...)
	for len(remaining) > 0 {
		next := make([]*models.ReconciliationPreviewEvent, 0)
		progressed := false
		for _, event := range remaining {
			item := itemById[event.EventId]
			if item == nil {
				continue
			}
			if !event.Selectable || (event.Group != rc.GroupNew && event.Group != rc.GroupMerge) {
				item.State = "stale"
				item.Reason = "事件已变化或不可提交"
				progressed = true
				continue
			}
			if event.DependsOn != "" {
				dependency := &models.ReconciliationPostedEvent{}
				hasDependency, dependencyErr := db.NewSession(c).Where("uid=? AND event_id=?", uid, event.DependsOn).Get(dependency)
				if dependencyErr != nil {
					item.State = "failed"
					item.Reason = "读取前置事件失败，请重试"
					progressed = true
					continue
				}
				if !hasDependency || !isActivePosting(dependency) {
					if selectedIds[event.DependsOn] {
						next = append(next, event)
						continue
					}
					item.State = "waiting"
					item.Reason = "等待原交易先入账"
					progressed = true
					continue
				}
				if event.IsRefund {
					ownPosting := &models.ReconciliationPostedEvent{}
					hasOwn, ownErr := db.NewSession(c).Where("uid=? AND event_id=?", uid, event.EventId).Get(ownPosting)
					if ownErr != nil {
						item.State = "failed"
						item.Reason = "读取退款状态失败，请重试"
						progressed = true
						continue
					}
					if !hasOwn || !isActivePosting(ownPosting) {
						var postedRefunds []*models.ReconciliationPostedEvent
						if err := db.NewSession(c).Where("uid=? AND refund_of_event_id=?", uid, event.DependsOn).Find(&postedRefunds); err != nil {
							item.State = "failed"
							item.Reason = "读取退款记录失败，请重试"
							progressed = true
							continue
						}
						var existingRefundSum int64
						for _, postedRefund := range postedRefunds {
							if postedRefund != nil && isActivePosting(postedRefund) {
								existingRefundSum += absMinor(postedRefund.Amount)
							}
						}
						if existingRefundSum+absMinor(event.Amount) > absMinor(dependency.Amount) {
							item.State = "failed"
							item.Reason = "累计退款超过原交易金额"
							progressed = true
							continue
						}
					}
				}
			}
			item.State = "running"
			_ = s.updateCommand(c, uid, record, command)
			transactionIds, reused, processErr := s.processEvent(c, uid, req.BatchId, event)
			if processErr != nil {
				item.State = "failed"
				item.Reason = "写入失败，请重试"
				item.TransactionIds = []string{}
				log.Errorf(c, "[reconciliations.CommitBatch] failed to post event for user \"uid:%d\", because %s", uid, processErr.Error())
			} else {
				item.State = "succeeded"
				item.Reused = reused
				item.TransactionIds = transactionIds
				item.Reason = ""
			}
			_ = s.updateCommand(c, uid, record, command)
			progressed = true
		}
		if len(next) == 0 {
			break
		}
		if !progressed {
			for _, event := range next {
				if item := itemById[event.EventId]; item != nil {
					item.State = "waiting"
					item.Reason = "等待原交易先入账"
				}
			}
			break
		}
		remaining = next
	}
	_, _ = db.NewSession(c).Cols("status", "updated_unix_time").Where("uid=? AND batch_id=?", uid, req.BatchId).Update(&models.ReconciliationBatch{Status: "completed", UpdatedUnixTime: s.now()})
	// Mark analysed files of this batch as committed date evidence.
	for _, file := range preview.Files {
		if file == nil || file.Status != "ok" || file.Duplicate {
			continue
		}
		_, _ = db.NewSession(c).Cols("committed", "updated_unix_time").Where("uid=? AND batch_id=? AND client_file_id=?", uid, req.BatchId, file.FileId).Update(&models.ReconciliationFile{Committed: true, UpdatedUnixTime: s.now()})
	}
	if err = s.updateCommand(c, uid, record, command); err != nil {
		return nil, err
	}
	// Return the decoded command so callers observe the same shape as progress queries.
	stored, err := s.getCommandById(c, uid, command.CommandId)
	if err != nil {
		return nil, err
	}
	if stored != nil {
		return decodeCommandRecord(stored)
	}
	return command, nil
}

// GetProgress returns a stored command by exactly one of requestId or commandId.
func (s *ReconciliationService) GetProgress(c core.Context, uid int64, requestId string, commandId string) (*models.ReconciliationCommand, error) {
	if err := s.ensureReadable(); err != nil {
		return nil, err
	}
	requestId = strings.TrimSpace(requestId)
	commandId = strings.TrimSpace(commandId)
	if (requestId == "" && commandId == "") || (requestId != "" && commandId != "") {
		return nil, errs.ErrReconciliationCommandInvalid
	}
	var record *models.ReconciliationCommandRecord
	var err error
	if requestId != "" {
		record, err = s.getCommandByRequestId(c, uid, requestId)
	} else {
		record, err = s.getCommandById(c, uid, commandId)
	}
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, errs.ErrReconciliationCommandNotFound
	}
	return decodeCommandRecord(record)
}

// RetryBatch creates a new command for failed/selected events of an old command.
func (s *ReconciliationService) RetryBatch(c core.Context, uid int64, req *models.ReconciliationRetryRequest) (*models.ReconciliationCommand, error) {
	if err := s.ensureWritable(); err != nil {
		return nil, err
	}
	oldRecord, err := s.getCommandById(c, uid, req.CommandId)
	if err != nil {
		return nil, err
	}
	if oldRecord == nil {
		return nil, errs.ErrReconciliationCommandNotFound
	}
	batch, err := s.getBatch(c, uid, oldRecord.BatchId)
	if err != nil {
		return nil, err
	}
	eventIds := req.EventIds
	if len(eventIds) == 0 {
		return nil, errs.ErrReconciliationEmptySelection
	}
	return s.CommitBatch(c, uid, &models.ReconciliationCommitRequest{
		RequestId:  req.RequestId,
		BatchId:    oldRecord.BatchId,
		PreviewRev: batch.Rev,
		EventIds:   eventIds,
	})
}
