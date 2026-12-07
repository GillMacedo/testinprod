// Package testutil has helpers for the shop's tests.
package testutil

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Do runs one request against h and returns the trimmed body.
func Do(t testing.TB, h http.Handler, method, target string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return strings.TrimSpace(rec.Body.String())
}
