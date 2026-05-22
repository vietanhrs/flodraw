package repository

import (
	"fmt"
	"strings"
)

// queryBuilder helps assemble dynamic SQL clauses without the fragile
// "compute placeholder index from len(args)" dance. Each `Add` call
// appends a value and returns its placeholder ("$N"), so callers
// concatenate clauses by name rather than by hand-threading indices.
//
// Usage:
//
//	qb := newQueryBuilder()
//	sql := "SELECT * FROM pages WHERE deleted_at IS NULL"
//	if opts.TeamID != nil {
//	    sql += " AND team_id = " + qb.Add(*opts.TeamID)
//	}
//	if q := strings.TrimSpace(opts.Query); q != "" {
//	    sql += " AND title ILIKE " + qb.Add("%" + q + "%")
//	}
//	rows, err := db.Query(ctx, sql, qb.Args()...)
//
// A bare fmt.Sprintf("$%d", len(args)) is shorter for one or two
// clauses but breaks the instant a refactor reorders them — the
// `$N` literals desynchronise from the args slice silently. This
// helper keeps the two in lockstep by construction.
type queryBuilder struct {
	args []any
}

func newQueryBuilder() *queryBuilder {
	return &queryBuilder{}
}

// Add appends v to the args list and returns the placeholder bound
// to it ("$1", "$2", …). Call once per value, in the order they
// appear in the assembled SQL.
func (b *queryBuilder) Add(v any) string {
	b.args = append(b.args, v)
	return "$" + fmtInt(len(b.args))
}

// Args returns the accumulated args slice in placeholder order for
// the caller to pass to db.Query / db.Exec.
func (b *queryBuilder) Args() []any {
	return b.args
}

// And joins clauses with " AND " separators, dropping empty ones.
// Convenience for callers that build a list of WHERE fragments.
func And(clauses ...string) string {
	nonEmpty := make([]string, 0, len(clauses))
	for _, c := range clauses {
		if strings.TrimSpace(c) != "" {
			nonEmpty = append(nonEmpty, c)
		}
	}
	return strings.Join(nonEmpty, " AND ")
}

// fmtInt is a tiny strconv.Itoa replacement that doesn't pull in the
// strconv import for a single call site.
func fmtInt(n int) string {
	return fmt.Sprintf("%d", n)
}
