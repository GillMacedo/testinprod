package web

import (
	"testing"

	"example.com/shop/internal/store"
)

func TestCount(t *testing.T) {
	h := Handler(store.NewTestStore(t))
	if got := get(t, h, "/count?item=apple"); got != "3" {
		t.Fatalf("count = %q, want 3", got)
	}
}
