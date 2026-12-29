package main

import (
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func newTestStore(t *testing.T, location *time.Location) *store {
	t.Helper()

	return openTestStore(t, filepath.Join(t.TempDir(), "test.db"), location)
}

func openTestStore(t *testing.T, path string, location *time.Location) *store {
	t.Helper()

	s, err := openStore(path, location)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })

	return s
}

func createTestCounter(t *testing.T, s *store, name string, count int64) string {
	t.Helper()

	id, err := s.CreateCounter(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	updateTestCounter(t, s, id, name, count)

	return id
}

func updateTestCounter(t *testing.T, s *store, id, name string, delta int64) {
	t.Helper()

	if err := s.UpdateCounter(t.Context(), id, name, delta); err != nil {
		t.Fatal(err)
	}
}

func assertCounter(t *testing.T, s *store, want Counter) {
	t.Helper()

	got, err := s.GetCounter(t.Context(), want.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("got counter %+v, want %+v", got, want)
	}
}

func assertUpdates(t *testing.T, s *store, id string, want ...CounterUpdate) {
	t.Helper()

	got, err := s.GetCounterUpdates(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got updates %v, want %v", got, want)
	}
}

func day(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func TestCreateCounter(t *testing.T) {
	s := newTestStore(t, time.UTC)

	if exists, err := s.HasCounters(t.Context()); err != nil || exists {
		t.Fatalf("empty store: got HasCounters %v, %v", exists, err)
	}

	id, err := s.CreateCounter(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if exists, err := s.HasCounters(t.Context()); err != nil || !exists {
		t.Errorf("after creating: got HasCounters %v, %v", exists, err)
	}
	assertCounter(t, s, Counter{ID: id})
	assertUpdates(t, s, id)
}

func TestGetCounters(t *testing.T) {
	s := newTestStore(t, time.UTC)

	first := createTestCounter(t, s, "Zebras", 1)
	second := createTestCounter(t, s, "Apples", 20)
	third := createTestCounter(t, s, "Untouched", 0)

	q := "INSERT INTO counter_updates (counter_id, day, delta) VALUES (?, '2020-01-01', 10)"
	if _, err := s.db.ExecContext(t.Context(), q, first); err != nil {
		t.Fatal(err)
	}

	got, err := s.GetCounters(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	want := []Counter{{second, "Apples", 20}, {first, "Zebras", 11}, {third, "Untouched", 0}}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestUpdateCounter(t *testing.T) {
	tests := []struct {
		name   string
		deltas []int64
		want   int64
	}{
		{"increments", []int64{1, 2}, 3},
		{"decrements below zero", []int64{2, -5}, -3},
		{"only renames", []int64{0}, 0},
		{"changes cancel out", []int64{4, -4}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newTestStore(t, time.UTC)
				id := createTestCounter(t, s, "Before", 0)
				other := createTestCounter(t, s, "Other", 7)

				for _, delta := range tt.deltas {
					updateTestCounter(t, s, id, "After", delta)
				}

				assertCounter(t, s, Counter{id, "After", tt.want})
				assertCounter(t, s, Counter{other, "Other", 7})

				if tt.want == 0 {
					assertUpdates(t, s, id)
				} else {
					assertUpdates(t, s, id, CounterUpdate{day(2000, 1, 1), tt.want})
				}
			})
		})
	}
}

func TestUpdateCounterGroupsHistoryByLocalDay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newTestStore(t, time.FixedZone("UTC-5", -5*60*60))
		id := createTestCounter(t, s, "Coffee", 1)

		time.Sleep(4 * time.Hour)
		updateTestCounter(t, s, id, "Coffee", 2)

		time.Sleep(time.Hour)
		updateTestCounter(t, s, id, "Coffee", -1)

		assertCounter(t, s, Counter{id, "Coffee", 2})
		assertUpdates(t, s, id,
			CounterUpdate{day(2000, 1, 1), -1},
			CounterUpdate{day(1999, 12, 31), 3},
		)
	})
}

func TestUpdateCounterConcurrently(t *testing.T) {
	s := newTestStore(t, time.UTC)
	id := createTestCounter(t, s, "Coffee", 0)

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if err := s.UpdateCounter(t.Context(), id, "Coffee", 1); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	assertCounter(t, s, Counter{id, "Coffee", 20})
}

func TestDeleteCounter(t *testing.T) {
	s := newTestStore(t, time.UTC)
	id := createTestCounter(t, s, "Coffee", 3)
	other := createTestCounter(t, s, "Tea", 5)

	if err := s.DeleteCounter(t.Context(), id); err != nil {
		t.Fatal(err)
	}

	if _, err := s.GetCounter(t.Context(), id); !errors.Is(err, errNotFound) {
		t.Errorf("got error %v, want %v", err, errNotFound)
	}
	assertUpdates(t, s, id)
	assertCounter(t, s, Counter{other, "Tea", 5})
}

func TestMissingCounter(t *testing.T) {
	s := newTestStore(t, time.UTC)

	_, getErr := s.GetCounter(t.Context(), "missing")

	for name, err := range map[string]error{
		"get":    getErr,
		"update": s.UpdateCounter(t.Context(), "missing", "Coffee", 1),
		"delete": s.DeleteCounter(t.Context(), "missing"),
	} {
		if !errors.Is(err, errNotFound) {
			t.Errorf("%s: got error %v, want %v", name, err, errNotFound)
		}
	}
}

func TestCountersSurviveReopening(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")

	s := openTestStore(t, path, time.UTC)
	id := createTestCounter(t, s, "Coffee", 3)
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}

	assertCounter(t, openTestStore(t, path, time.UTC), Counter{id, "Coffee", 3})
}

func TestSessions(t *testing.T) {
	s := newTestStore(t, time.UTC)
	now := time.Now().Truncate(time.Second)

	save := func(token string, expiresAt time.Time) {
		t.Helper()
		if err := s.CreateOrUpdateSession(t.Context(), token, expiresAt); err != nil {
			t.Fatal(err)
		}
	}
	assertExpiry := func(token string, want time.Time) {
		t.Helper()
		got, err := s.GetSessionExpiry(t.Context(), token)
		if err != nil || !got.Equal(want) {
			t.Errorf("%s: got %v, %v, want %v", token, got, err, want)
		}
	}
	assertMissing := func(token string) {
		t.Helper()
		if _, err := s.GetSessionExpiry(t.Context(), token); !errors.Is(err, errNotFound) {
			t.Errorf("%s: got error %v, want %v", token, err, errNotFound)
		}
	}

	assertMissing("a")

	save("a", now.Add(time.Hour))
	assertExpiry("a", now.Add(time.Hour))

	save("a", now.Add(2*time.Hour))
	assertExpiry("a", now.Add(2*time.Hour))

	save("expired", now.Add(-time.Hour))
	save("b", now.Add(time.Hour))
	assertMissing("expired")

	if err := s.DeleteSession(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	assertMissing("a")
	assertExpiry("b", now.Add(time.Hour))
}
