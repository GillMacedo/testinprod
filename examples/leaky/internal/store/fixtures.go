package store

import "testing"

// NewTestStore returns a store with sample stock. Tests in several packages
// use it, which is why it isn't in a _test.go file.
func NewTestStore(t testing.TB) *Store {
	t.Helper()
	s := New()
	s.Add("apple", 3)
	s.Add("pear", 0)
	return s
}
