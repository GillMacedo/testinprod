// Command api serves the shop's HTTP API.
package main

import (
	"log"
	"net/http"

	"example.com/shop/internal/store"
	"example.com/shop/internal/web"
)

func main() {
	s := store.New()
	log.Fatal(http.ListenAndServe(":8080", web.Handler(s)))
}
