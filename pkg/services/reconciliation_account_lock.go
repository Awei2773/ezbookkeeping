package services

import (
	"sort"
	"sync"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
)

var reconciliationAccountMutexes sync.Map

// lockReconciliationAccounts serializes native transaction writes with the
// opening-balance confirmation for the same accounts. Callers must pass every
// affected account id; ids are locked in ascending order to avoid deadlocks.
func lockReconciliationAccounts(uid int64, accountIds ...int64) func() {
	unique := make([]int64, 0, len(accountIds))
	seen := make(map[int64]bool)
	for _, accountId := range accountIds {
		if accountId <= 0 || seen[accountId] {
			continue
		}
		seen[accountId] = true
		unique = append(unique, accountId)
	}
	sort.Slice(unique, func(i, j int) bool { return unique[i] < unique[j] })
	locked := make([]*sync.Mutex, 0, len(unique))
	for _, accountId := range unique {
		key := uid*1_000_000_000_000 + accountId
		value, _ := reconciliationAccountMutexes.LoadOrStore(key, &sync.Mutex{})
		mutex := value.(*sync.Mutex)
		mutex.Lock()
		locked = append(locked, mutex)
	}
	return func() {
		for index := len(locked) - 1; index >= 0; index-- {
			locked[index].Unlock()
		}
	}
}

// lockTransactionAccounts acquires the lock for the target accounts and the
// current stored accounts of an existing transaction. It re-reads the stored
// transaction after locking and retries if another writer moved it first.
func (s *TransactionService) lockTransactionAccounts(c core.Context, uid int64, transactionId int64, newAccountIds ...int64) (func(), []int64, error) {
	for attempt := 0; attempt < 3; attempt++ {
		accountIds := append([]int64(nil), newAccountIds...)
		existing := &models.Transaction{}
		found := false
		if transactionId > 0 {
			has, err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND transaction_id=?", uid, transactionId).Get(existing)
			if err != nil {
				return nil, nil, err
			}
			found = has
			if has {
				accountIds = append(accountIds, existing.AccountId, existing.RelatedAccountId)
			}
		}
		unlock := lockReconciliationAccounts(uid, accountIds...)
		if transactionId <= 0 {
			return unlock, accountIds, nil
		}
		verify := &models.Transaction{}
		has, err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND transaction_id=?", uid, transactionId).Get(verify)
		if err != nil {
			unlock()
			return nil, nil, err
		}
		if (!found && !has) || (found && has && verify.AccountId == existing.AccountId && verify.RelatedAccountId == existing.RelatedAccountId) {
			return unlock, accountIds, nil
		}
		unlock()
	}
	return nil, nil, errs.ErrSystemIsBusy
}
