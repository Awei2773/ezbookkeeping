package services

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
)

const reconciliationLedgerEpochSetting = "ledgerEpoch"

func normalizeLedgerEpoch(value string) string {
	if strings.TrimSpace(value) == "" {
		return "0"
	}
	return value
}

func ledgerEpochFromSession(sess datastore.DatabaseSession, uid int64) (string, error) {
	setting := &models.ReconciliationSetting{}
	has, err := sess.Where("uid=? AND setting_key=?", uid, reconciliationLedgerEpochSetting).Get(setting)
	if err != nil {
		return "", err
	}
	if !has {
		return "0", nil
	}
	return normalizeLedgerEpoch(setting.SettingValue), nil
}

func isMissingReconciliationTableError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "no such table") ||
		strings.Contains(message, "doesn't exist") ||
		strings.Contains(message, "unknown table") ||
		strings.Contains(message, "does not exist")
}

func supportsReconciliationRowLocking() bool {
	config := settings.Container.GetCurrentConfig()
	if config == nil || config.DatabaseConfig == nil {
		return false
	}
	return config.DatabaseConfig.DatabaseType == settings.MySqlDbType || config.DatabaseConfig.DatabaseType == settings.PostgresDbType
}

func isDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "duplicate") ||
		strings.Contains(message, "unique")
}

// lockReconciliationSettingRowInSession acquires a database row lock shared by
// transactions that must serialize across service instances. On MySQL/Postgres
// the first read is a locking read so a REPEATABLE READ snapshot is not created
// before the lock is held. SQLite relies on its database write lock.
func lockReconciliationSettingRowInSession(sess datastore.DatabaseSession, uid int64, settingKey string, rowId string, now int64, useForUpdate bool, tolerateMissingTable bool) error {
	// The savepoint is created before the first SQL so PostgreSQL can recover
	// from a missing optional table or a duplicate-key insert without leaving
	// the transaction aborted. Any savepoint/rollback failure is fatal: the
	// caller must not continue issuing business SQL on an invalid transaction.
	if _, saveErr := sess.Exec("SAVEPOINT rc_setting_lock"); saveErr != nil {
		return saveErr
	}
	releaseSavepoint := func() error {
		_, err := sess.Exec("RELEASE SAVEPOINT rc_setting_lock")
		return err
	}
	rollbackSavepoint := func() error {
		_, err := sess.Exec("ROLLBACK TO SAVEPOINT rc_setting_lock")
		return err
	}
	setting := &models.ReconciliationSetting{}
	readSetting := func(target *models.ReconciliationSetting) (bool, error) {
		query := sess.Where("uid=? AND setting_key=?", uid, settingKey)
		if useForUpdate {
			query = query.ForUpdate()
		}
		return query.Get(target)
	}
	has, err := readSetting(setting)
	if err != nil {
		if tolerateMissingTable && isMissingReconciliationTableError(err) {
			if rollbackErr := rollbackSavepoint(); rollbackErr != nil {
				return rollbackErr
			}
			return releaseSavepoint()
		}
		return err
	}
	if has {
		if _, updateErr := sess.Cols("setting_value", "updated_unix_time").
			Where("uid=? AND setting_row_id=?", uid, setting.SettingRowId).
			Update(&models.ReconciliationSetting{SettingValue: "1", UpdatedUnixTime: now}); updateErr != nil {
			return updateErr
		}
		return releaseSavepoint()
	}
	row := &models.ReconciliationSetting{
		SettingRowId:    rowId,
		Uid:             uid,
		SettingKey:      settingKey,
		SettingValue:    "1",
		CreatedUnixTime: now,
		UpdatedUnixTime: now,
	}
	if _, insertErr := sess.Insert(row); insertErr != nil {
		if tolerateMissingTable && isMissingReconciliationTableError(insertErr) {
			if rollbackErr := rollbackSavepoint(); rollbackErr != nil {
				return rollbackErr
			}
			return releaseSavepoint()
		}
		if !isDuplicateKeyError(insertErr) {
			return insertErr
		}
		if rollbackErr := rollbackSavepoint(); rollbackErr != nil {
			return rollbackErr
		}
		// Another transaction may have created the lock row. Re-read it
		// and update below so we block on the same row.
		has, err = readSetting(setting)
		if err != nil {
			if tolerateMissingTable && isMissingReconciliationTableError(err) {
				if rollbackErr := rollbackSavepoint(); rollbackErr != nil {
					return rollbackErr
				}
				return releaseSavepoint()
			}
			return err
		}
		if !has {
			return insertErr
		}
	} else {
		setting = row
	}
	if _, err = sess.Cols("setting_value", "updated_unix_time").
		Where("uid=? AND setting_row_id=?", uid, setting.SettingRowId).
		Update(&models.ReconciliationSetting{SettingValue: "1", UpdatedUnixTime: now}); err != nil {
		return err
	}
	return releaseSavepoint()
}

// lockReconciliationLedgerRow acquires a database row lock shared by every
// transaction that changes reconciliation mappings, epoch or publishable batch
// state.
func lockReconciliationLedgerRowInSession(sess datastore.DatabaseSession, uid int64, now int64) error {
	return lockReconciliationSettingRowInSession(sess, uid, "ledger-write-lock", "ledger-lock-"+strconv.FormatInt(uid, 10), now, supportsReconciliationRowLocking(), true)
}

func lockReconciliationAccountRowsInSession(sess datastore.DatabaseSession, uid int64, accountIds []int64, now int64, useForUpdate bool) error {
	seen := make(map[int64]bool)
	unique := make([]int64, 0, len(accountIds))
	for _, accountId := range accountIds {
		if accountId <= 0 || seen[accountId] {
			continue
		}
		seen[accountId] = true
		unique = append(unique, accountId)
	}
	sort.Slice(unique, func(i, j int) bool { return unique[i] < unique[j] })
	for _, accountId := range unique {
		key := "account-write-lock:" + strconv.FormatInt(accountId, 10)
		rowId := "account-lock-" + strconv.FormatInt(uid, 10) + "-" + strconv.FormatInt(accountId, 10)
		if err := lockReconciliationSettingRowInSession(sess, uid, key, rowId, now, useForUpdate, true); err != nil {
			return err
		}
	}
	return nil
}

func runOptionalReconciliationSQL(sess datastore.DatabaseSession, fn func() error) (bool, error) {
	if _, err := sess.Exec("SAVEPOINT rc_optional"); err != nil {
		return false, err
	}
	opErr := fn()
	if opErr != nil {
		if _, rollbackErr := sess.Exec("ROLLBACK TO SAVEPOINT rc_optional"); rollbackErr != nil {
			return false, rollbackErr
		}
		if _, releaseErr := sess.Exec("RELEASE SAVEPOINT rc_optional"); releaseErr != nil {
			return false, releaseErr
		}
		if isMissingReconciliationTableError(opErr) {
			return true, nil
		}
		return false, opErr
	}
	if _, releaseErr := sess.Exec("RELEASE SAVEPOINT rc_optional"); releaseErr != nil {
		return false, releaseErr
	}
	return false, nil
}

func consumeReopenEpochAuthorization(sess datastore.DatabaseSession, uid int64, eventId string) error {
	_, err := sess.Where("uid=? AND setting_key=?", uid, "reopen-epoch:"+eventId).Delete(&models.ReconciliationSetting{})
	return err
}

// currentLedgerEpoch returns the user's ledger epoch used to invalidate previews
// created before a native clear-all operation. Missing setting means epoch "0".
func (s *ReconciliationService) currentLedgerEpoch(c core.Context, uid int64) (string, error) {
	raw, exists, err := s.getSetting(c, uid, reconciliationLedgerEpochSetting)
	if err != nil {
		return "", err
	}
	if !exists || raw == "" {
		return "0", nil
	}
	return normalizeLedgerEpoch(raw), nil
}

// bumpReconciliationLedgerEpoch advances the epoch and invalidates active
// reconciliation mappings after the native ledger is cleared. It is intentionally
// best-effort: native clear-all must still work on deployments where the
// optional reconciliation tables have not been created yet.
func bumpReconciliationLedgerEpoch(sess datastore.DatabaseSession, uid int64, now int64) error {
	if err := lockReconciliationLedgerRowInSession(sess, uid, now); err != nil {
		return err
	}
	value := strconv.FormatInt(time.Now().UnixNano(), 10)
	setting := &models.ReconciliationSetting{}
	has := false
	missing, err := runOptionalReconciliationSQL(sess, func() error {
		var getErr error
		has, getErr = sess.Where("uid=? AND setting_key=?", uid, reconciliationLedgerEpochSetting).Get(setting)
		if getErr != nil {
			return getErr
		}
		if has {
			_, updateErr := sess.Cols("setting_value", "updated_unix_time").Where("uid=? AND setting_row_id=?", uid, setting.SettingRowId).
				Update(&models.ReconciliationSetting{SettingValue: value, UpdatedUnixTime: now})
			return updateErr
		}
		_, insertErr := sess.Insert(&models.ReconciliationSetting{
			SettingRowId:    "ledger-epoch-" + value,
			Uid:             uid,
			SettingKey:      reconciliationLedgerEpochSetting,
			SettingValue:    value,
			CreatedUnixTime: now,
			UpdatedUnixTime: now,
		})
		return insertErr
	})
	if err != nil || missing {
		return err
	}
	// Native transactions created by reconciliation are now gone. Keep the
	// audit record but move the mapping to undone so a later reopen/resume is an
	// explicit user action rather than a silent reuse of deleted transaction ids.
	missing, err = runOptionalReconciliationSQL(sess, func() error {
		_, updateErr := sess.Cols("status", "undone_unix_time", "updated_unix_time").
			Where("uid=? AND (status=? OR status IS NULL OR status=? OR status=?)", uid, "posted", "", "reopened").
			Update(&models.ReconciliationPostedEvent{Status: "undone", UndoneUnixTime: now, UpdatedUnixTime: now})
		return updateErr
	})
	if err != nil || missing {
		return err
	}
	// File evidence belonged to the cleared ledger. Unmark committed files so a
	// fresh upload is not discarded as a duplicate while every mapping is undone.
	missing, err = runOptionalReconciliationSQL(sess, func() error {
		_, updateErr := sess.Cols("committed", "updated_unix_time").
			Where("uid=? AND committed=?", uid, true).
			Update(&models.ReconciliationFile{Committed: false, UpdatedUnixTime: now})
		return updateErr
	})
	if err != nil || missing {
		return err
	}
	missing, err = runOptionalReconciliationSQL(sess, func() error {
		_, updateErr := sess.Cols("pending", "decision", "updated_unix_time").
			Where("uid=? AND pending=?", uid, true).
			Update(&models.ReconciliationReviewItem{Pending: false, Decision: "cleared", UpdatedUnixTime: now})
		return updateErr
	})
	if err != nil || missing {
		return err
	}
	return nil
}
