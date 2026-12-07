// Package web has the shop's HTTP handlers.
package web

import (
	"fmt"
	"net/http"

	"example.com/shop/internal/store"
)

func Handler(s *store.Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/count", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, s.Count(r.URL.Query().Get("item")))
	})
	return mux
}
