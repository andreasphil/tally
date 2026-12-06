package main

import (
	"slices"
	"sync"
	"time"
)

type Counter struct {
	ID        string
	Name      string
	Count     int
	UpdatedAt time.Time
}

type store struct {
	mu       sync.Mutex
	counters []Counter
}

func newStore(counters ...Counter) *store {
	return &store{counters: counters}
}

func (s *store) List() []Counter {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.counters)
}
