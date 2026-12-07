package web

import (
	"net/http"
	"testing"

	"example.com/shop/internal/testutil"
)

// get runs one request against h. Only tests call it.
func get(t testing.TB, h http.Handler, target string) string {
	t.Helper()
	return testutil.Do(t, h, "GET", target)
}
