package web

import (
	"testing"

	"example.com/shop/internal/store/storetest"
)

func TestCount(t *testing.T) {
	h := Handler(storetest.New(t))
	if got := get(t, h, "/count?item=apple"); got != "3" {
		t.Fatalf("count = %q, want 3", got)
	}
}
