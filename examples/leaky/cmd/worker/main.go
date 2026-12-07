// Command worker restocks items in the background.
package main

import (
	"log"
	"time"

	"example.com/shop/internal/store"
)

func main() {
	s := store.New()
	for range time.Tick(time.Minute) {
		log.Printf("restocked %d items", s.Restock())
	}
}
