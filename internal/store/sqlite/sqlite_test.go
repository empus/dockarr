package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/store/storetest"
)

func TestContract(t *testing.T) {
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	storetest.Run(t, s)
}

func TestReopenIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	for range 2 {
		s, err := Open(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		s.Close()
	}
}

// TestSchemaMatchesMigrations fails when schema.sql and migrations/ drift
// apart: a database built by running every migration must have exactly the
// same tables, columns, indexes and foreign keys as one built from schema.sql.
func TestSchemaMatchesMigrations(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	fromSchema, err := Open(ctx, filepath.Join(dir, "schema.db")) // fresh: loads schema.sql
	if err != nil {
		t.Fatal(err)
	}
	defer fromSchema.Close()

	migrated := openRaw(t, filepath.Join(dir, "migrated.db"))
	m, err := newMigrator(migrated)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Up(); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	want, got := describe(t, fromSchema.db), describe(t, migrated)
	if want != got {
		t.Fatalf("schema.sql and migrations differ.\n--- schema.sql ---\n%s\n--- migrations ---\n%s", want, got)
	}

	v1, _, _ := m.Version()
	m2, _ := newMigrator(fromSchema.db)
	v2, _, _ := m2.Version()
	if v1 != v2 {
		t.Fatalf("fresh install recorded version %d, migrations reach %d", v2, v1)
	}
}

func openRaw(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return db
}

// describe renders a database's structure as comparable text.
func describe(t *testing.T, db *sql.DB) string {
	t.Helper()
	var b strings.Builder
	dump := func(label, query string, args ...any) {
		rows, err := db.Query(query, args...)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		defer rows.Close()
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&b, "%s %v\n", label, vals)
		}
	}

	var tables []string
	rows, err := db.Query(`SELECT name FROM sqlite_schema
		WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name != 'schema_migrations' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		rows.Scan(&n)
		tables = append(tables, n)
	}
	rows.Close()

	for _, tbl := range tables {
		dump("column "+tbl, `SELECT name, type, "notnull", dflt_value, pk FROM pragma_table_info(?) ORDER BY name`, tbl)
		dump("fk "+tbl, `SELECT "table", "from", "to", on_update, on_delete FROM pragma_foreign_key_list(?) ORDER BY "from"`, tbl)
		dump("index "+tbl, `SELECT il.name, il."unique", il.origin, group_concat(ii.name)
			FROM pragma_index_list(?) il, pragma_index_info(il.name) ii GROUP BY il.name ORDER BY il.name`, tbl)
	}
	dump("collation", `SELECT m.name, p.name, p.coll FROM sqlite_schema m, pragma_index_xinfo(m.name) p
		WHERE m.type = 'index' AND p.key = 1 ORDER BY m.name, p.cid`)
	return b.String()
}
