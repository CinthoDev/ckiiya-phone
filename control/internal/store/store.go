// Package store keeps all ckiiya-phone state in a single SQLite file:
// settings, users, the PBX objects (extensions, ring groups, queues, IVR
// menus, prompts, trunks and routes) and call records.
package store

import (
	"database/sql"
	"errors"
	"fmt"

	_ "modernc.org/sqlite"
)

type Store struct {
	DB *sql.DB
}

var ErrNotFound = errors.New("not found")

func Open(path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite writes are serialized anyway; avoids SQLITE_BUSY.
	s := &Store{DB: db}
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

// PBX objects share one table. `number` is the internal number people dial
// (extensions, ring groups, queues, IVR menus); one UNIQUE index keeps the
// dial plan free of clashes across all kinds. Kind-specific fields live in
// the JSON `data` column.
var migrations = []string{
	`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
	CREATE TABLE users (
		id INTEGER PRIMARY KEY, username TEXT UNIQUE NOT NULL, password_hash TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'admin', created_at INTEGER NOT NULL);
	CREATE TABLE sessions (token TEXT PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		expires_at INTEGER NOT NULL);
	CREATE TABLE objects (
		id INTEGER PRIMARY KEY, kind TEXT NOT NULL, name TEXT NOT NULL, number TEXT,
		data TEXT NOT NULL DEFAULT '{}', created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
	CREATE UNIQUE INDEX objects_number ON objects(number) WHERE number IS NOT NULL;
	CREATE UNIQUE INDEX objects_name ON objects(kind, name);
	CREATE TABLE cdrs (
		id INTEGER PRIMARY KEY, uniqueid TEXT NOT NULL, linkedid TEXT NOT NULL DEFAULT '',
		start_ts INTEGER NOT NULL, answer_ts INTEGER NOT NULL DEFAULT 0, end_ts INTEGER NOT NULL DEFAULT 0,
		duration INTEGER NOT NULL DEFAULT 0, billsec INTEGER NOT NULL DEFAULT 0,
		src TEXT NOT NULL DEFAULT '', dst TEXT NOT NULL DEFAULT '', clid TEXT NOT NULL DEFAULT '',
		dcontext TEXT NOT NULL DEFAULT '', channel TEXT NOT NULL DEFAULT '', dstchannel TEXT NOT NULL DEFAULT '',
		lastapp TEXT NOT NULL DEFAULT '', disposition TEXT NOT NULL DEFAULT '', direction TEXT NOT NULL DEFAULT 'internal',
		recording TEXT NOT NULL DEFAULT '');
	CREATE INDEX cdrs_start ON cdrs(start_ts);
	CREATE INDEX cdrs_linked ON cdrs(linkedid);`,
}

func (s *Store) migrate() error {
	if _, err := s.DB.Exec(`CREATE TABLE IF NOT EXISTS schema_version (v INTEGER NOT NULL)`); err != nil {
		return err
	}
	var v int
	if err := s.DB.QueryRow(`SELECT COALESCE(MAX(v),0) FROM schema_version`).Scan(&v); err != nil {
		return err
	}
	for i := v; i < len(migrations); i++ {
		tx, err := s.DB.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_version(v) VALUES (?)`, i+1); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// ---- settings ----

func (s *Store) GetSettingsRaw() (map[string]string, error) {
	rows, err := s.DB.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

func (s *Store) PutSettingsRaw(m map[string]string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	for k, v := range m {
		if _, err := tx.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// Secret returns a stored internal secret (e.g. the AMI password), creating
// it with gen on first use.
func (s *Store) Secret(key string, gen func() string) (string, error) {
	var v string
	err := s.DB.QueryRow(`SELECT value FROM settings WHERE key=?`, "secret:"+key).Scan(&v)
	if err == nil {
		return v, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	v = gen()
	_, err = s.DB.Exec(`INSERT INTO settings(key,value) VALUES(?,?)`, "secret:"+key, v)
	return v, err
}
