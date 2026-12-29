package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"time"
)

type Counter struct {
	ID    string
	Name  string
	Count int64
}

type CounterUpdate struct {
	Day   time.Time
	Delta int64
}

const selectCounters = `
SELECT c.id, c.name, COALESCE(SUM(u.delta), 0) AS total
FROM counters c
LEFT JOIN counter_updates u ON u.counter_id = c.id
`

func (s *store) HasCounters(ctx context.Context) (bool, error) {
	q := "SELECT EXISTS (SELECT 1 FROM counters)"
	var exists bool
	err := s.db.QueryRowContext(ctx, q).Scan(&exists)

	return exists, err
}

func (s *store) GetCounters(ctx context.Context) ([]Counter, error) {
	q := selectCounters + "GROUP BY c.id ORDER BY total DESC, c.created_at, c.rowid"
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var counters []Counter

	for rows.Next() {
		var c Counter
		if err := rows.Scan(&c.ID, &c.Name, &c.Count); err != nil {
			return nil, err
		}

		counters = append(counters, c)
	}

	return counters, rows.Err()
}

func (s *store) CreateCounter(ctx context.Context) (string, error) {
	q := "INSERT INTO counters (id, created_at) VALUES (?, ?)"
	id := rand.Text()
	_, err := s.db.ExecContext(ctx, q, id, time.Now().Unix())

	return id, err
}

func (s *store) GetCounter(ctx context.Context, id string) (Counter, error) {
	q := selectCounters + "WHERE c.id = ? GROUP BY c.id"
	var c Counter

	err := s.db.QueryRowContext(ctx, q, id).Scan(&c.ID, &c.Name, &c.Count)
	if errors.Is(err, sql.ErrNoRows) {
		return c, errNotFound
	}

	return c, err
}

func (s *store) GetCounterUpdates(ctx context.Context, id string) ([]CounterUpdate, error) {
	q := "SELECT day, delta FROM counter_updates WHERE counter_id = ? ORDER BY day DESC"
	rows, err := s.db.QueryContext(ctx, q, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var updates []CounterUpdate

	for rows.Next() {
		var day string
		var u CounterUpdate

		if err := rows.Scan(&day, &u.Delta); err != nil {
			return nil, err
		}
		if u.Day, err = time.Parse(time.DateOnly, day); err != nil {
			return nil, err
		}

		updates = append(updates, u)
	}

	return updates, rows.Err()
}

func (s *store) UpdateCounter(ctx context.Context, id, name string, delta int64) error {
	qUpdate := "UPDATE counters SET name = ? WHERE id = ?"

	qInsert := `
		INSERT INTO counter_updates (counter_id, day, delta) VALUES (?, ?, ?)
		ON CONFLICT (counter_id, day) DO UPDATE SET delta = delta + excluded.delta`

	qCleanupEmpty := "DELETE FROM counter_updates WHERE counter_id = ? AND day = ? AND delta = 0"

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, qUpdate, name, id)
	if err := validateChange(res, err); err != nil {
		return err
	}

	if delta != 0 {
		day := time.Now().In(s.location).Format(time.DateOnly)

		if _, err := tx.ExecContext(ctx, qInsert, id, day, delta); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, qCleanupEmpty, id, day); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *store) DeleteCounter(ctx context.Context, id string) error {
	q := "DELETE FROM counters WHERE id = ?"
	res, err := s.db.ExecContext(ctx, q, id)

	return validateChange(res, err)
}

func validateChange(res sql.Result, err error) error {
	if err != nil {
		return err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if n == 0 {
		return errNotFound
	}

	return nil
}
