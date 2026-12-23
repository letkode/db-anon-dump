package doctor

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
)

// fakeRows is the answer to the queries that contain a given text.
type fakeRows struct {
	match string
	cols  []string
	rows  [][]driver.Value
	fail  error // the query itself fails with this
	after error // reading the rows fails with this once they are over
}

type fakeDriver struct{ answers []fakeRows }

var fakeCount atomic.Int32

// fakeOpen registers a database that answers like the source and returns an Open function for Deps.
func fakeOpen(answers ...fakeRows) func(string, string) (*sql.DB, error) {
	name := fmt.Sprintf("fakedoc%d", fakeCount.Add(1))
	sql.Register(name, &fakeDriver{answers})
	return func(string, string) (*sql.DB, error) { return sql.Open(name, "") }
}

func (d *fakeDriver) Open(string) (driver.Conn, error) { return &fakeConn{d}, nil }

type fakeConn struct{ d *fakeDriver }

func (c *fakeConn) Prepare(q string) (driver.Stmt, error) { return &fakeStmt{c.d, q}, nil }
func (c *fakeConn) Close() error                          { return nil }
func (c *fakeConn) Begin() (driver.Tx, error)             { return nil, errors.New("no transactions") }

type fakeStmt struct {
	d *fakeDriver
	q string
}

func (s *fakeStmt) Close() error                               { return nil }
func (s *fakeStmt) NumInput() int                              { return -1 }
func (s *fakeStmt) Exec([]driver.Value) (driver.Result, error) { return nil, errors.New("read only") }
func (s *fakeStmt) Query([]driver.Value) (driver.Rows, error) {
	for _, a := range s.d.answers {
		if strings.Contains(s.q, a.match) {
			if a.fail != nil {
				return nil, a.fail
			}
			return &rowSet{a, 0}, nil
		}
	}
	return nil, fmt.Errorf("unexpected query: %s", s.q)
}

type rowSet struct {
	fakeRows
	i int
}

func (r *rowSet) Columns() []string { return r.cols }
func (r *rowSet) Close() error      { return nil }
func (r *rowSet) Next(dest []driver.Value) error {
	if r.i >= len(r.rows) {
		if r.after != nil {
			return r.after
		}
		return io.EOF
	}
	copy(dest, r.rows[r.i])
	r.i++
	return nil
}

func tablesAnswer(names ...string) fakeRows {
	a := fakeRows{match: "information_schema.tables", cols: []string{"table_name"}}
	for _, n := range names {
		a.rows = append(a.rows, []driver.Value{n})
	}
	return a
}

// columnsAnswer lists "table.column" pairs as text columns.
func columnsAnswer(pairs ...string) fakeRows {
	a := fakeRows{match: "information_schema.columns", cols: []string{"t", "c", "n", "d", "m", "u"}}
	for _, p := range pairs {
		t, c, _ := strings.Cut(p, ".")
		a.rows = append(a.rows, []driver.Value{t, c, "NO", "varchar", int64(100), int64(0)})
	}
	return a
}

func oneValue(match, value string) fakeRows {
	return fakeRows{match: match, cols: []string{"v"}, rows: [][]driver.Value{{value}}}
}

// failing makes the queries that contain match fail with err.
func failing(match string, err error) fakeRows { return fakeRows{match: match, fail: err} }
