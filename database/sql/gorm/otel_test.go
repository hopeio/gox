package gorm

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
	"gorm.io/gorm/utils/tests"
)

func TestDBOperation(t *testing.T) {
	cases := []struct {
		q, want string
	}{
		{"SELECT * FROM users", "select"},
		{"/* comment */ INSERT INTO t VALUES (1)", "insert"},
		{"-- c\nUPDATE users SET a=1", "update"},
		{"", ""},
		{";  delete from t", "delete"},
		{"# comment\nSELECT * FROM users", "select"},
		{"/* a */ /* b */ SeLeCt * FROM users", "select"},
		{"SELECT--comment", "select"},
		{"SEL#comment", "sel"},
		{"/* unclosed", ""},
		{"\vSELECT * FROM users", ""},
		{"WITH q AS (SELECT 1) SELECT * FROM q", "with"},
		{"123abc", "123abc"},
		{"éselect", ""},
	}
	for _, c := range cases {
		require.Equal(t, c.want, dbOperation(c.q), c.q)
	}
}

func TestIsError(t *testing.T) {
	require.False(t, isError(nil))
	require.False(t, isError(gorm.ErrRecordNotFound))
	require.False(t, isError(driver.ErrSkip))
	require.False(t, isError(io.EOF))
	require.False(t, isError(sql.ErrNoRows))
	require.True(t, isError(errors.New("boom")))
}

func TestErrorType(t *testing.T) {
	require.Equal(t, "", errorType(nil))
	require.Equal(t, "record_not_found", errorType(gorm.ErrRecordNotFound))
	require.Equal(t, "", errorType(sql.ErrNoRows))
	require.Equal(t, "unknown", errorType(errors.New("boom")))
}

func TestFormatQuery(t *testing.T) {
	p := NewOTelPlugin(WithQueryFormatter(func(q string) string { return "masked" }))
	require.Equal(t, "masked", p.formatQuery("select 1"))
	p2 := NewOTelPlugin()
	require.Equal(t, "select 1", p2.formatQuery("select 1"))
}

func BenchmarkDBOperation(b *testing.B) {
	query := "SELECT * FROM `users` WHERE `id` = ? AND `name` = ?"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = dbOperation(query)
	}
}

func BenchmarkOTelAfterNoop(b *testing.B) {
	p := NewOTelPlugin(WithoutMetrics())
	tx := &gorm.DB{
		Config: &gorm.Config{Dialector: tests.DummyDialector{}},
		Statement: &gorm.Statement{
			TableExpr: &clause.Expr{SQL: "users u"},
			Schema:    &schema.Schema{Table: "users"},
			Vars:      []any{int64(1001), "hello"},
		},
	}
	tx.Statement.DB = tx
	tx.Statement.SQL.WriteString("SELECT * FROM `users` WHERE `id` = ? AND `name` = ?")
	tx.Statement.RowsAffected = 1
	after := p.after("query")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tx.Statement.Context = contextWrapper{
			Context: context.Background(),
			parent:  context.Background(),
			start:   time.Now(),
		}
		after(tx)
	}
}
