// Package store keeps the shop's stock in memory.
package store

import "sync"

type Store struct {
	mu    sync.Mutex
	items map[string]int
}

func New() *Store { return &Store{items: map[string]int{}} }

func (s *Store) Add(name string, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[name] += n
}

func (s *Store) Count(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.items[name]
}

// Restock adds one of every item that ran out and returns how many it added.
func (s *Store) Restock() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for name, c := range s.items {
		if c == 0 {
			s.items[name] = 1
			n++
		}
	}
	return n
}
