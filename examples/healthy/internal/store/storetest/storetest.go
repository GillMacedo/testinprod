// Package storetest has store fixtures for tests in other packages.
package storetest

import (
	"testing"

	"example.com/shop/internal/store"
)

// New returns a store with sample stock.
func New(t testing.TB) *store.Store {
	t.Helper()
	s := store.New()
	s.Add("apple", 3)
	s.Add("pear", 0)
	return s
}
