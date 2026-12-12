// Package sqlite uses the local SQLite library through the database/sql interfaces.
package sqlite

/*
#cgo LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>
static int bind_text_copy(sqlite3_stmt *stmt, int index, const char *value, int length) {
	return sqlite3_bind_text(stmt, index, value, length, SQLITE_TRANSIENT);
}
static int bind_blob_copy(sqlite3_stmt *stmt, int index, const void *value, int length) {
	return sqlite3_bind_blob(stmt, index, value, length, SQLITE_TRANSIENT);
}
*/
import "C"

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unsafe"
)

type connector struct {
	path     string
	readOnly bool
}

func (c connector) Connect(context.Context) (driver.Conn, error) { return c.Open(c.path) }
func (c connector) Driver() driver.Driver                        { return c }

func (c connector) Open(path string) (driver.Conn, error) {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	var database *C.sqlite3
	flags := C.int(C.SQLITE_OPEN_READWRITE | C.SQLITE_OPEN_CREATE)
	if c.readOnly {
		flags = C.SQLITE_OPEN_READONLY
	}
	code := C.sqlite3_open_v2(name, &database, flags|C.SQLITE_OPEN_FULLMUTEX, nil)
	conn := &connection{database: database}
	if code != C.SQLITE_OK {
		err := conn.failure(code)
		_ = conn.Close()
		return nil, err
	}
	C.sqlite3_extended_result_codes(database, 1)
	C.sqlite3_busy_timeout(database, 2000)
	if err := conn.execSQL(context.Background(), "PRAGMA foreign_keys = ON"); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

type connection struct{ database *C.sqlite3 }

var (
	_ driver.ConnBeginTx    = (*connection)(nil)
	_ driver.ExecerContext  = (*connection)(nil)
	_ driver.QueryerContext = (*connection)(nil)
)

func (c *connection) Close() error {
	if c.database == nil {
		return nil
	}
	if code := C.sqlite3_close_v2(c.database); code != C.SQLITE_OK {
		return c.failure(code)
	}
	c.database = nil
	return nil
}

func (c *connection) Prepare(query string) (driver.Stmt, error) {
	statement, err := c.prepare(context.Background(), query)
	if err != nil {
		return nil, err
	}
	defer C.sqlite3_finalize(statement)
	return &prepared{conn: c, query: query, inputs: int(C.sqlite3_bind_parameter_count(statement))}, nil
}

func (c *connection) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *connection) BeginTx(ctx context.Context, options driver.TxOptions) (driver.Tx, error) {
	if options.Isolation != 0 {
		return nil, errors.New("sqlite: only default isolation is supported")
	}
	query := "BEGIN IMMEDIATE"
	if options.ReadOnly {
		query = "BEGIN"
	}
	if err := c.execSQL(ctx, query); err != nil {
		// Cancellation can arrive just after SQLite begins the transaction.
		_ = c.execSQL(context.Background(), "ROLLBACK")
		return nil, err
	}
	return transaction{conn: c}, nil
}

type transaction struct{ conn *connection }

func (t transaction) Commit() error {
	if err := t.conn.execSQL(context.Background(), "COMMIT"); err != nil {
		_ = t.Rollback()
		return err
	}
	return nil
}

func (t transaction) Rollback() error { return t.conn.execSQL(context.Background(), "ROLLBACK") }

func (c *connection) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if len(args) == 0 {
		if err := c.execSQL(ctx, query); err != nil {
			return nil, err
		}
	} else {
		statement, err := c.bound(ctx, query, args)
		if err != nil {
			return nil, err
		}
		defer C.sqlite3_finalize(statement)
		err = c.run(ctx, func() error {
			for code := C.sqlite3_step(statement); code != C.SQLITE_DONE; code = C.sqlite3_step(statement) {
				if code != C.SQLITE_ROW {
					return c.failure(code)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return execResult{
		lastID:  int64(C.sqlite3_last_insert_rowid(c.database)),
		changes: int64(C.sqlite3_changes64(c.database)),
	}, nil
}

func (c *connection) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	statement, err := c.bound(ctx, query, args)
	if err != nil {
		return nil, err
	}
	columns := make([]string, int(C.sqlite3_column_count(statement)))
	for index := range columns {
		columns[index] = C.GoString(C.sqlite3_column_name(statement, C.int(index)))
	}
	return &rows{conn: c, ctx: ctx, statement: statement, columns: columns}, nil
}

func (c *connection) execSQL(ctx context.Context, query string) error {
	sql := C.CString(query)
	defer C.free(unsafe.Pointer(sql))
	return c.run(ctx, func() error {
		if code := C.sqlite3_exec(c.database, sql, nil, nil, nil); code != C.SQLITE_OK {
			return c.failure(code)
		}
		return nil
	})
}

func (c *connection) prepare(ctx context.Context, query string) (*C.sqlite3_stmt, error) {
	sql := C.CString(query)
	defer C.free(unsafe.Pointer(sql))
	var statement *C.sqlite3_stmt
	var trailing *C.char
	err := c.run(ctx, func() error {
		code := C.sqlite3_prepare_v2(c.database, sql, -1, &statement, &trailing)
		if code != C.SQLITE_OK {
			return c.failure(code)
		}
		if statement == nil || strings.TrimSpace(C.GoString(trailing)) != "" {
			return errors.New("sqlite: expected one statement")
		}
		return nil
	})
	if err != nil {
		C.sqlite3_finalize(statement)
		return nil, err
	}
	return statement, nil
}

func (c *connection) bound(ctx context.Context, query string, args []driver.NamedValue) (*C.sqlite3_stmt, error) {
	statement, err := c.prepare(ctx, query)
	if err != nil {
		return nil, err
	}
	if expected := int(C.sqlite3_bind_parameter_count(statement)); expected != len(args) {
		C.sqlite3_finalize(statement)
		return nil, fmt.Errorf("sqlite: expected %d parameters, got %d", expected, len(args))
	}
	for _, arg := range args {
		if arg.Name != "" {
			C.sqlite3_finalize(statement)
			return nil, errors.New("sqlite: use positional parameters")
		}
		code := bind(statement, C.int(arg.Ordinal), arg.Value)
		if code != C.SQLITE_OK {
			err := c.failure(code)
			C.sqlite3_finalize(statement)
			return nil, err
		}
	}
	return statement, nil
}

func bind(statement *C.sqlite3_stmt, index C.int, value driver.Value) C.int {
	switch value := value.(type) {
	case nil:
		return C.sqlite3_bind_null(statement, index)
	case int64:
		return C.sqlite3_bind_int64(statement, index, C.sqlite3_int64(value))
	case float64:
		return C.sqlite3_bind_double(statement, index, C.double(value))
	case bool:
		integer := C.int(0)
		if value {
			integer = 1
		}
		return C.sqlite3_bind_int(statement, index, integer)
	case string:
		text := C.CString(value)
		defer C.free(unsafe.Pointer(text))
		return C.bind_text_copy(statement, index, text, C.int(len(value)))
	case []byte:
		if len(value) == 0 {
			return C.sqlite3_bind_zeroblob(statement, index, 0)
		}
		blob := C.CBytes(value)
		defer C.free(blob)
		return C.bind_blob_copy(statement, index, blob, C.int(len(value)))
	case time.Time:
		return bind(statement, index, value.UTC().Format(time.RFC3339Nano))
	default:
		return C.SQLITE_MISMATCH
	}
}

func (c *connection) failure(code C.int) error {
	detail := C.GoString(C.sqlite3_errstr(code))
	if c.database != nil && C.sqlite3_errcode(c.database) != C.SQLITE_OK {
		detail = C.GoString(C.sqlite3_errmsg(c.database))
	}
	return fmt.Errorf("sqlite (%d): %s", int(code), detail)
}

func (c *connection) run(ctx context.Context, action func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	finished := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		C.sqlite3_interrupt(c.database)
		close(finished)
	})
	err := action()
	if !stop() {
		<-finished
	}
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

type prepared struct {
	conn   *connection
	query  string
	inputs int
}

func (p *prepared) Close() error  { return nil }
func (p *prepared) NumInput() int { return p.inputs }

func (p *prepared) Exec(values []driver.Value) (driver.Result, error) {
	return p.ExecContext(context.Background(), namedValues(values))
}

func (p *prepared) Query(values []driver.Value) (driver.Rows, error) {
	return p.QueryContext(context.Background(), namedValues(values))
}

func (p *prepared) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	return p.conn.ExecContext(ctx, p.query, args)
}

func (p *prepared) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	return p.conn.QueryContext(ctx, p.query, args)
}

func namedValues(values []driver.Value) []driver.NamedValue {
	named := make([]driver.NamedValue, len(values))
	for index, value := range values {
		named[index] = driver.NamedValue{Ordinal: index + 1, Value: value}
	}
	return named
}

type execResult struct{ lastID, changes int64 }

func (r execResult) LastInsertId() (int64, error) { return r.lastID, nil }
func (r execResult) RowsAffected() (int64, error) { return r.changes, nil }

type rows struct {
	conn      *connection
	ctx       context.Context
	statement *C.sqlite3_stmt
	columns   []string
}

func (r *rows) Columns() []string { return r.columns }

func (r *rows) Close() error {
	if r.statement == nil {
		return nil
	}
	statement := r.statement
	r.statement = nil
	if code := C.sqlite3_finalize(statement); code != C.SQLITE_OK {
		return r.conn.failure(code)
	}
	return nil
}

func (r *rows) Next(dest []driver.Value) error {
	return r.conn.run(r.ctx, func() error {
		switch code := C.sqlite3_step(r.statement); code {
		case C.SQLITE_DONE:
			return io.EOF
		case C.SQLITE_ROW:
			for index := range dest {
				column := C.int(index)
				dest[index] = columnValue(r.statement, column)
			}
			return nil
		default:
			return r.conn.failure(code)
		}
	})
}

func columnValue(statement *C.sqlite3_stmt, column C.int) driver.Value {
	switch C.sqlite3_column_type(statement, column) {
	case C.SQLITE_INTEGER:
		return int64(C.sqlite3_column_int64(statement, column))
	case C.SQLITE_FLOAT:
		return float64(C.sqlite3_column_double(statement, column))
	case C.SQLITE_TEXT:
		bytes := C.sqlite3_column_text(statement, column)
		return C.GoStringN((*C.char)(unsafe.Pointer(bytes)), C.sqlite3_column_bytes(statement, column))
	case C.SQLITE_BLOB:
		bytes := C.sqlite3_column_blob(statement, column)
		return C.GoBytes(bytes, C.sqlite3_column_bytes(statement, column))
	default:
		return nil
	}
}
