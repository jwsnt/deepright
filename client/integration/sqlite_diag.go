package main

// This driver wrapper is used only by cronDB while diagnosing SQLite pool
// exhaustion. It records live Rows (the usual reason database/sql keeps a
// connection checked out) and long-running driver calls without logging args.
import (
	"database/sql"
	"database/sql/driver"
	"log"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	sqlite "github.com/glebarez/go-sqlite"
)

const diagnosticSQLiteDriverName = "sqlite-diagnostic"

var (
	diagnosticSQLiteRowsMu sync.Mutex
	diagnosticSQLiteRows   = map[uint64]diagnosticSQLiteRowInfo{}
	diagnosticSQLiteTxs    = map[uint64]diagnosticSQLiteRowInfo{}
	diagnosticSQLiteSeq    atomic.Uint64
)

type diagnosticSQLiteRowInfo struct {
	id        uint64
	connID    uint64
	startedAt time.Time
	query     string
	stack     string
}

func init() {
	sql.Register(diagnosticSQLiteDriverName, diagnosticSQLiteDriver{base: &sqlite.Driver{}})
}

type diagnosticSQLiteDriver struct{ base driver.Driver }

func (d diagnosticSQLiteDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.base.Open(name)
	if err != nil {
		return nil, err
	}
	return &diagnosticSQLiteConn{Conn: conn, id: diagnosticSQLiteSeq.Add(1)}, nil
}

type diagnosticSQLiteConn struct {
	driver.Conn
	id uint64
}

func (c *diagnosticSQLiteConn) Query(query string, args []driver.Value) (driver.Rows, error) {
	started := time.Now()
	queryer, ok := c.Conn.(driver.Queryer)
	if !ok {
		return nil, driver.ErrSkip
	}
	rows, err := queryer.Query(query, args)
	if err != nil {
		logSlowDiagnosticSQLiteCall(c.id, "query_error", query, started, err)
		return nil, err
	}
	if rows == nil {
		return nil, nil
	}
	id := diagnosticSQLiteSeq.Add(1)
	info := diagnosticSQLiteRowInfo{id: id, connID: c.id, startedAt: started, query: compactDiagnosticSQLiteQuery(query), stack: string(debug.Stack())}
	diagnosticSQLiteRowsMu.Lock()
	diagnosticSQLiteRows[id] = info
	diagnosticSQLiteRowsMu.Unlock()
	return &diagnosticSQLiteRowsWrapper{Rows: rows, info: info}, nil
}

func (c *diagnosticSQLiteConn) Exec(query string, args []driver.Value) (driver.Result, error) {
	started := time.Now()
	execer, ok := c.Conn.(driver.Execer)
	if !ok {
		return nil, driver.ErrSkip
	}
	result, err := execer.Exec(query, args)
	logSlowDiagnosticSQLiteCall(c.id, "exec", query, started, err)
	return result, err
}

func (c *diagnosticSQLiteConn) Begin() (driver.Tx, error) {
	tx, err := c.Conn.Begin()
	if err != nil {
		return nil, err
	}
	id := diagnosticSQLiteSeq.Add(1)
	info := diagnosticSQLiteRowInfo{id: id, connID: c.id, startedAt: time.Now(), query: "<transaction>", stack: string(debug.Stack())}
	diagnosticSQLiteRowsMu.Lock()
	diagnosticSQLiteTxs[id] = info
	diagnosticSQLiteRowsMu.Unlock()
	return &diagnosticSQLiteTx{Tx: tx, info: info}, nil
}

type diagnosticSQLiteTx struct {
	driver.Tx
	info diagnosticSQLiteRowInfo
	once sync.Once
}

func (tx *diagnosticSQLiteTx) Commit() error {
	err := tx.Tx.Commit()
	tx.release()
	return err
}

func (tx *diagnosticSQLiteTx) Rollback() error {
	err := tx.Tx.Rollback()
	tx.release()
	return err
}

func (tx *diagnosticSQLiteTx) release() {
	tx.once.Do(func() {
		diagnosticSQLiteRowsMu.Lock()
		delete(diagnosticSQLiteTxs, tx.info.id)
		diagnosticSQLiteRowsMu.Unlock()
		if elapsed := time.Since(tx.info.startedAt); elapsed >= 5*time.Second {
			log.Printf("[sqlite-diag] event=tx_released conn=%d tx=%d age_ms=%d", tx.info.connID, tx.info.id, elapsed.Milliseconds())
		}
	})
}

func (c *diagnosticSQLiteConn) Prepare(query string) (driver.Stmt, error) {
	stmt, err := c.Conn.Prepare(query)
	if err != nil {
		return nil, err
	}
	return stmt, nil
}

type diagnosticSQLiteRowsWrapper struct {
	driver.Rows
	info diagnosticSQLiteRowInfo
	once sync.Once
}

func (r *diagnosticSQLiteRowsWrapper) Next(dest []driver.Value) error {
	err := r.Rows.Next(dest)
	if err != nil {
		r.release()
	}
	return err
}

func (r *diagnosticSQLiteRowsWrapper) Close() error {
	err := r.Rows.Close()
	r.release()
	return err
}

func (r *diagnosticSQLiteRowsWrapper) release() {
	r.once.Do(func() {
		diagnosticSQLiteRowsMu.Lock()
		delete(diagnosticSQLiteRows, r.info.id)
		diagnosticSQLiteRowsMu.Unlock()
		if elapsed := time.Since(r.info.startedAt); elapsed >= 5*time.Second {
			log.Printf("[sqlite-diag] event=rows_released conn=%d rows=%d age_ms=%d query=%q", r.info.connID, r.info.id, elapsed.Milliseconds(), r.info.query)
		}
	})
}

func logSlowDiagnosticSQLiteCall(connID uint64, event, query string, started time.Time, err error) {
	if elapsed := time.Since(started); elapsed >= 5*time.Second {
		log.Printf("[sqlite-diag] event=%s conn=%d elapsed_ms=%d err=%v query=%q", event, connID, elapsed.Milliseconds(), err, compactDiagnosticSQLiteQuery(query))
	}
}

func compactDiagnosticSQLiteQuery(query string) string {
	return strings.Join(strings.Fields(query), " ")
}

func logDiagnosticSQLiteRows() {
	diagnosticSQLiteRowsMu.Lock()
	active := make([]diagnosticSQLiteRowInfo, 0, len(diagnosticSQLiteRows))
	for _, row := range diagnosticSQLiteRows {
		active = append(active, row)
	}
	for _, tx := range diagnosticSQLiteTxs {
		active = append(active, tx)
	}
	diagnosticSQLiteRowsMu.Unlock()
	sort.Slice(active, func(i, j int) bool { return active[i].startedAt.Before(active[j].startedAt) })
	for _, row := range active {
		event := "rows_in_use"
		if row.query == "<transaction>" {
			event = "tx_in_use"
		}
		log.Printf("[sqlite-diag] event=%s conn=%d id=%d age_ms=%d query=%q\n%s", event, row.connID, row.id, time.Since(row.startedAt).Milliseconds(), row.query, row.stack)
	}
}
