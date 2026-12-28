package main

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS counters (
	id         TEXT PRIMARY KEY,
	name       TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE IF NOT EXISTS counter_updates (
	counter_id TEXT NOT NULL REFERENCES counters (id) ON DELETE CASCADE,
	day        TEXT NOT NULL,
	delta      INTEGER NOT NULL,
	PRIMARY KEY (counter_id, day)
) STRICT;

CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	expires_at INTEGER NOT NULL
) STRICT;
`

var errNotFound = errors.New("not found")

type store struct {
	db       *sql.DB
	location *time.Location
}

func openStore(path string, location *time.Location) (*store, error) {
	source := "file:" + path +
		"?_txlock=immediate" +
		"&_pragma=busy_timeout(5000)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=foreign_keys(1)"

	db, err := sql.Open("sqlite", source)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)

	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to initialize database %q: %w", path, err)
	}

	return &store{db: db, location: location}, nil
}
