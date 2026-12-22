//go:build s04probe

package services

import (
	"database/sql"
	"errors"
	"github.com/mattn/go-sqlite3"
	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
	"github.com/stretchr/testify/require"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

type session = datastore.DatabaseSession
type fixture struct {
	a, b datastore.Database
	path string
}

func setup04(t *testing.T) fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "probe.db")
	open := func() datastore.Database {
		d, closeDB, e := datastore.S04Open(path)
		require.NoError(t, e)
		t.Cleanup(func() { require.NoError(t, closeDB()) })
		return d
	}
	f := fixture{open(), open(), path}
	require.NoError(t, f.a.SyncStructs(&models.Account{}, &models.Transaction{}, &models.TransactionCategory{}))
	require.NoError(t, f.a.DoTransaction(nil, func(s session) error {
		for _, q := range []string{
			"create table probe_link(uid integer,event text,leg integer,tx integer,primary key(uid,event,leg),unique(uid,tx))",
			"create table probe_request(uid integer,rid text,body text,primary key(uid,rid))",
			"create table probe_lease(uid integer primary key,epoch integer,done integer)",
			"insert into probe_lease values(1,1,0)"} {
			if _, e := s.Exec(q); e != nil {
				return e
			}
		}
		for i, n := range []int64{60000, 9000} {
			if _, e := s.Insert(&models.Account{AccountId: int64(11 + i), Uid: 1, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Currency: "CNY", Balance: n}); e != nil {
				return e
			}
		}
		for i, p := range []int64{0, 30} {
			if _, e := s.Insert(&models.TransactionCategory{CategoryId: int64(30 + i), Uid: 1, ParentCategoryId: p, Type: models.CATEGORY_TYPE_EXPENSE}); e != nil {
				return e
			}
		}
		return nil
	}))
	return f
}
func (f fixture) read(t *testing.T) *sql.DB {
	db, e := sql.Open("sqlite3", "file:"+f.path+"?mode=ro&cache=private")
	require.NoError(t, e)
	t.Cleanup(func() { db.Close() })
	return db
}
func (f fixture) check(t *testing.T, want [4]int) {
	t.Helper()
	db := f.read(t)
	var x [4]int
	require.NoError(t, db.QueryRow("select (select balance from account where account_id=11),(select balance from account where account_id=12),(select count(*) from [transaction]),(select count(*) from probe_link)").Scan(&x[0], &x[1], &x[2], &x[3]))
	require.Equal(t, want, x)
	t.Log("balances, transactions, links", x)
}

var initial04 = [4]int{60000, 9000, 0, 0}
var paid04 = [4]int{55000, 6500, 2, 2}
var injected04 = errors.New("injected before commit")

func pay04(s session, d datastore.Database, fail string) error {
	for i, amt := range []int64{5000, 2500} {
		id := int64(i + 901)
		cat := int64(31)
		if i == 1 && fail == "category" {
			cat = 999
		}
		tx := &models.Transaction{TransactionId: id, Uid: 1, Type: models.TRANSACTION_DB_TYPE_EXPENSE, CategoryId: cat, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(1772755200), AccountId: int64(11 + i), Amount: amt}
		if e := Transactions.doCreateTransaction(core.NewNullContext(), d, s, tx, nil, nil, nil, nil); e != nil {
			return e
		}
		if _, e := s.Exec("insert into probe_link values(1,'pay',?,?)", i, id); e != nil {
			return e
		}
	}
	if fail == "late" {
		return injected04
	}
	return nil
}
func TestS04Native(t *testing.T) {
	f := setup04(t)
	run := func(fail string) error {
		return f.a.DoTransaction(nil, func(s session) error { return pay04(s, f.a, fail) })
	}
	require.ErrorIs(t, run("category"), errs.ErrTransactionCategoryNotFound)
	f.check(t, initial04)
	require.ErrorIs(t, run("late"), injected04)
	f.check(t, initial04)
	require.NoError(t, run(""))
	f.check(t, paid04)
	var n int
	require.NoError(t, f.read(t).QueryRow("select count(distinct transaction_time) from [transaction]").Scan(&n))
	require.Equal(t, 2, n)
	e := f.a.DoTransaction(nil, func(s session) error {
		return Transactions.doCreateTransaction(core.NewNullContext(), f.a, s, &models.Transaction{TransactionId: 903, AccountId: 11, Uid: 1, Type: models.TRANSACTION_DB_TYPE_MODIFY_BALANCE, Amount: 58500, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(1772700000)}, nil, nil, nil, nil)
	})
	require.ErrorIs(t, e, errs.ErrBalanceModificationTransactionCannotAddWhenNotEmpty)
	f.check(t, paid04)
}

var replay04 = errors.New("existing request")
var conflict04 = errors.New("different command")
var stale04 = errors.New("stale epoch")

func submit04(d datastore.Database, uid int, rid, body string) error {
	return d.DoTransaction(nil, func(s session) error {
		r, e := s.Exec("insert into probe_request values(?,?,?) on conflict(uid,rid) do nothing", uid, rid, body)
		if e != nil {
			return e
		}
		n, e := r.RowsAffected()
		if e != nil {
			return e
		}
		if n == 0 {
			same, e := s.Exec("update probe_request set body=body where uid=? and rid=? and body=?", uid, rid, body)
			if e != nil {
				return e
			}
			n, e := same.RowsAffected()
			if e != nil {
				return e
			}
			if n == 1 {
				return replay04
			}
			return conflict04
		}
		if uid == 1 {
			return pay04(s, d, "")
		}
		return nil
	})
}
func TestS04Requests(t *testing.T) {
	f := setup04(t)
	start := make(chan struct{})
	ready := make(chan struct{}, 2)
	out := make(chan error, 2)
	for _, d := range []datastore.Database{f.a, f.b} {
		go func() {
			ready <- struct{}{}
			<-start
			for j := 0; j < 100; j++ {
				e := submit04(d, 1, "Q", "commit/pay/rev1")
				var se sqlite3.Error
				if errors.As(e, &se) && (se.Code == sqlite3.ErrBusy || se.Code == sqlite3.ErrLocked) {
					time.Sleep(time.Millisecond)
					continue
				}
				out <- e
				return
			}
			out <- errors.New("contention limit")
		}()
	}
	<-ready
	<-ready
	close(start)
	a, b := <-out, <-out
	if a != nil {
		a, b = b, a
	}
	require.NoError(t, a)
	require.ErrorIs(t, b, replay04)
	require.ErrorIs(t, submit04(f.b, 1, "Q", "retry/pay/rev1"), conflict04)
	require.ErrorIs(t, submit04(f.a, 1, "Q", "commit/pay/rev2"), conflict04)
	require.NoError(t, submit04(f.b, 2, "Q", "commit/pay/rev1"))
	var n int
	require.NoError(t, f.read(t).QueryRow("select count(*) from probe_request where rid='Q'").Scan(&n))
	require.Equal(t, 2, n)
	f.check(t, paid04)
}
func TestS04Lease(t *testing.T) {
	f := setup04(t)
	// A reads its epoch before doing work, B takes over before A publishes.
	var epoch int
	require.NoError(t, f.read(t).QueryRow("select epoch from probe_lease where uid=1").Scan(&epoch))
	require.NoError(t, f.b.DoTransaction(nil, func(s session) error { _, e := s.Exec("update probe_lease set epoch=epoch+1 where uid=1"); return e }))
	publish := func(d datastore.Database, v int) error {
		return d.DoTransaction(nil, func(s session) error {
			r, e := s.Exec("update probe_lease set done=1 where uid=1 and epoch=? and done=0", v)
			if e != nil {
				return e
			}
			n, e := r.RowsAffected()
			if e != nil {
				return e
			}
			if n != 1 {
				return stale04
			}
			return pay04(s, d, "")
		})
	}
	require.ErrorIs(t, publish(f.a, epoch), stale04)
	f.check(t, initial04)
	require.NoError(t, publish(f.b, epoch+1))
	require.ErrorIs(t, publish(f.a, epoch), stale04)
	require.ErrorIs(t, publish(f.b, epoch+1), stale04)
	f.check(t, paid04)
}
func TestS04Crash(t *testing.T) {
	if mode := os.Getenv("S04_PROBE_CHILD"); mode == "pre" || mode == "post" {
		// The child works only in the isolated directory set by its parent.
		d, _, e := datastore.S04Open("probe.db")
		require.NoError(t, e)
		e = d.DoTransaction(nil, func(s session) error {
			if _, e := s.Exec("insert into probe_request values(1,'Q','commit/pay/rev1')"); e != nil {
				return e
			}
			if e := pay04(s, d, ""); e != nil {
				return e
			}
			if mode == "pre" {
				os.Exit(71)
			}
			return nil
		})
		require.NoError(t, e)
		os.Exit(72)
	}
	for _, mode := range []string{"pre", "post"} {
		t.Run(mode, func(t *testing.T) {
			f := setup04(t)
			bin, e := os.Executable()
			require.NoError(t, e)
			cmd := exec.Command(bin, "-test.run=^TestS04Crash$")
			cmd.Dir = filepath.Dir(f.path)
			cmd.Env = append(os.Environ(), "S04_PROBE_CHILD="+mode)
			msg, e := cmd.CombinedOutput()
			var exit *exec.ExitError
			require.ErrorAs(t, e, &exit)
			expected := 71
			if mode == "post" {
				expected = 72
			}
			require.Equal(t, expected, exit.ExitCode(), string(msg))
			if mode == "pre" {
				f.check(t, initial04)
				require.NoError(t, submit04(f.a, 1, "Q", "commit/pay/rev1"))
			} else {
				f.check(t, paid04)
				require.ErrorIs(t, submit04(f.a, 1, "Q", "commit/pay/rev1"), replay04)
			}
			f.check(t, paid04)
		})
	}
}
func TestS04Transfer(t *testing.T) {
	f := setup04(t)
	require.NoError(t, f.a.DoTransaction(nil, func(s session) error {
		for i, p := range []int64{0, 40} {
			if _, e := s.Insert(&models.TransactionCategory{CategoryId: int64(40 + i), Uid: 1, ParentCategoryId: p, Type: models.CATEGORY_TYPE_TRANSFER}); e != nil {
				return e
			}
		}
		_, e := s.Exec("create trigger probe_refuse before update of balance on account when new.account_id=12 begin select raise(abort,'probe_target_failure'); end")
		return e
	}))
	run := func() error {
		return f.a.DoTransaction(nil, func(s session) error {
			return Transactions.doCreateTransaction(core.NewNullContext(), f.a, s, &models.Transaction{TransactionId: 903, RelatedId: 904, Uid: 1, AccountId: 11, RelatedAccountId: 12, Amount: 8000, RelatedAccountAmount: 8000, CategoryId: 41, Type: models.TRANSACTION_DB_TYPE_TRANSFER_OUT, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(1772755200)}, nil, nil, nil, nil)
		})
	}
	require.ErrorContains(t, run(), "probe_target_failure")
	f.check(t, initial04)
	require.NoError(t, f.b.DoTransaction(nil, func(s session) error { _, e := s.Exec("drop trigger probe_refuse"); return e }))
	require.NoError(t, run())
	f.check(t, [4]int{52000, 17000, 2, 0})
	var n int
	require.NoError(t, f.read(t).QueryRow("select count(*) from [transaction] a join [transaction] b on a.related_id=b.transaction_id and b.related_id=a.transaction_id where a.transaction_time+1=b.transaction_time").Scan(&n))
	require.Equal(t, 1, n)
}
func TestS04BusinessKey(t *testing.T) {
	f := setup04(t)
	claim := func(rid string) error {
		return f.a.DoTransaction(nil, func(s session) error {
			_, e := s.Exec("insert into probe_request values(1,?,?)", rid, "commit/pay/rev1")
			if e != nil {
				return e
			}
			_, e = s.Exec("create table if not exists probe_event(uid integer, business text,primary key(uid,business))")
			if e != nil {
				return e
			}
			r, e := s.Exec("insert into probe_event values(1,'purchase:42') on conflict(uid,business) do nothing")
			if e != nil {
				return e
			}
			n, e := r.RowsAffected()
			if e != nil {
				return e
			}
			if n == 0 {
				return nil
			}
			return pay04(s, f.a, "")
		})
	}
	require.NoError(t, claim("A"))
	require.NoError(t, claim("B"))
	f.check(t, paid04)
	var n int
	require.NoError(t, f.read(t).QueryRow("select count(*) from probe_request").Scan(&n))
	require.Equal(t, 2, n)
}
