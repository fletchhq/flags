// Package nock is a flags.Store backed by a SQL database through
// github.com/fletchhq/fletch/nock. It works on SQLite and Postgres.
package nock

import (
	"context"
	"errors"
	"fmt"

	"github.com/fletchhq/flags"
	fnock "github.com/fletchhq/fletch/nock"
)

// TableName is the table the Store uses.
const TableName = "feature_flags"

// Schema is the DDL for the Store's table. It is valid on SQLite and
// Postgres; copy it into an application migration or run Migrate.
const Schema = `CREATE TABLE IF NOT EXISTS "feature_flags" (
  "flag" TEXT NOT NULL,
  "scope" TEXT NOT NULL,
  "value" TEXT NOT NULL,
  PRIMARY KEY ("flag", "scope")
)`

var (
	table    = fnock.T(TableName)
	flagCol  = fnock.NewCol[string](TableName, "flag")
	scopeCol = fnock.NewCol[string](TableName, "scope")
	valueCol = fnock.NewCol[string](TableName, "value")
)

type row struct {
	Flag  string
	Scope string
	Value string
}

// Migrate creates the Store's table if it does not exist. It returns an error
// for a dialect other than SQLite and Postgres.
func Migrate(ctx context.Context, db fnock.Executor) error {
	switch d := db.Dialect(); d {
	case fnock.SQLite, fnock.Postgres:
	default:
		return fmt.Errorf("flags/nock: unsupported dialect %q", d)
	}
	if _, err := db.ExecContext(ctx, Schema); err != nil {
		return fmt.Errorf("flags/nock: migrate: %w", err)
	}
	return nil
}

// Store implements flags.Store on a nock database.
type Store struct {
	db fnock.Executor
}

var _ flags.Store = (*Store)(nil)

// New returns a Store that runs on db, a *nock.Database or *nock.Transaction.
// The table must exist; see Migrate.
func New(db fnock.Executor) *Store { return &Store{db: db} }

// Get implements flags.Store.
func (s *Store) Get(ctx context.Context, flag, scope string) ([]byte, bool, error) {
	q := fnock.Select(valueCol).From(table).Where(flagCol.Eq(flag), scopeCol.Eq(scope)).Limit(1)
	v, err := fnock.One[row](ctx, s.db, q)
	if err != nil {
		if errors.Is(err, fnock.ErrNotFound) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("flags/nock: get: %w", err)
	}
	return []byte(v.Value), true, nil
}

// Set implements flags.Store.
func (s *Store) Set(ctx context.Context, flag, scope string, value []byte) error {
	q := fnock.Insert(table).
		Values(flagCol.Set(flag), scopeCol.Set(scope), valueCol.Set(string(value))).
		OnConflict(flagCol, scopeCol).DoUpdate(valueCol.Set(string(value)))
	if _, err := fnock.Exec(ctx, s.db, q); err != nil {
		return fmt.Errorf("flags/nock: set: %w", err)
	}
	return nil
}

// Delete implements flags.Store.
func (s *Store) Delete(ctx context.Context, flag, scope string) error {
	q := fnock.Delete(table).Where(flagCol.Eq(flag), scopeCol.Eq(scope))
	if _, err := fnock.Exec(ctx, s.db, q); err != nil {
		return fmt.Errorf("flags/nock: delete: %w", err)
	}
	return nil
}

// List implements flags.Store.
func (s *Store) List(ctx context.Context, flag string) ([]flags.Entry, error) {
	q := fnock.Select(flagCol, scopeCol, valueCol).From(table).
		Where(fnock.When(flag != "", flagCol.Eq(flag))).
		OrderBy(fnock.Asc(flagCol), fnock.Asc(scopeCol))
	rows, err := fnock.All[row](ctx, s.db, q)
	if err != nil {
		return nil, fmt.Errorf("flags/nock: list: %w", err)
	}
	out := make([]flags.Entry, len(rows))
	for i, r := range rows {
		out[i] = flags.Entry{Flag: r.Flag, Scope: r.Scope, Value: []byte(r.Value)}
	}
	return out, nil
}

// Purge implements flags.Store.
func (s *Store) Purge(ctx context.Context, names ...string) error {
	q := fnock.Delete(table)
	if len(names) == 0 {
		q = q.AllowUnscoped()
	} else {
		q = q.Where(flagCol.In(names...))
	}
	if _, err := fnock.Exec(ctx, s.db, q); err != nil {
		return fmt.Errorf("flags/nock: purge: %w", err)
	}
	return nil
}
