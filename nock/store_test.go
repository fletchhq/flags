package nock_test

import (
	"context"
	"strings"
	"testing"

	fnock "github.com/fletchhq/fletch/nock"
	"github.com/fletchhq/fletch/nock/sqlite"

	"github.com/fletchhq/flags"
	"github.com/fletchhq/flags/flagstest"
	flagsnock "github.com/fletchhq/flags/nock"
)

func newDB(tb testing.TB) *sqlite.DB {
	tb.Helper()
	db := sqlite.Memory(tb)
	if err := flagsnock.Migrate(context.Background(), db); err != nil {
		tb.Fatal(err)
	}
	return db
}

func TestStoreContract(t *testing.T) {
	flagstest.RunStoreContract(t, func(tb testing.TB) flags.Store {
		tb.Helper()
		return flagsnock.New(newDB(tb))
	})
}

func TestMigrateIsIdempotent(t *testing.T) {
	db := newDB(t)
	if err := flagsnock.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateRejectsUnknownDialect(t *testing.T) {
	db := sqlite.Memory(t)
	ex := dialectOverride{Executor: db, d: "mysql"}
	if err := flagsnock.Migrate(context.Background(), ex); err == nil || !strings.Contains(err.Error(), "unsupported dialect") {
		t.Fatalf("err = %v", err)
	}
}

type dialectOverride struct {
	fnock.Executor
	d fnock.Dialect
}

func (o dialectOverride) Dialect() fnock.Dialect { return o.d }

func TestStoreInTransaction(t *testing.T) {
	ctx := context.Background()
	db := newDB(t)
	err := fnock.Tx(ctx, db, func(tx fnock.Executor) error {
		return flagsnock.New(tx).Set(ctx, "f", "s", []byte("true"))
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := flagsnock.New(db).Get(ctx, "f", "s"); !ok {
		t.Error("committed value missing")
	}
}

func TestManagerOnNockStore(t *testing.T) {
	ctx := context.Background()
	db := newDB(t)
	m := flags.NewManager(flagsnock.New(db))
	flags.DefineBool(m, "beta", flags.Rollout(50))
	var on int
	for i := range 200 {
		ok, err := m.Active(ctx, "beta", flags.UserIDScope(int64(i)))
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			on++
		}
	}
	if on < 60 || on > 140 {
		t.Errorf("%d of 200 active at 50%%", on)
	}
	if err := m.SetForEveryone(ctx, "beta", true); err != nil {
		t.Fatal(err)
	}
	if ok, _ := m.Active(ctx, "beta", flags.UserScope("anyone")); !ok {
		t.Error("everyone override should win")
	}
}

func TestPostgresSQLRenders(t *testing.T) {
	q := fnock.Insert(fnock.T(flagsnock.TableName)).
		Values(fnock.NewCol[string](flagsnock.TableName, "flag").Set("f"),
			fnock.NewCol[string](flagsnock.TableName, "scope").Set("s"),
			fnock.NewCol[string](flagsnock.TableName, "value").Set("v")).
		OnConflict(fnock.NewCol[string](flagsnock.TableName, "flag"), fnock.NewCol[string](flagsnock.TableName, "scope")).
		DoUpdate(fnock.NewCol[string](flagsnock.TableName, "value").Set("v"))
	sql, _, err := q.ToSQL(fnock.Postgres)
	if err != nil || !strings.Contains(sql, "ON CONFLICT") || !strings.Contains(sql, "$1") {
		t.Fatalf("postgres SQL = %q, %v", sql, err)
	}
}
