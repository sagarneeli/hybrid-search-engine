// Command testsite serves the test website on port 8000.
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/test/site"
)

func main() {
	server := &http.Server{Addr: ":8000", Handler: site.New(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}
