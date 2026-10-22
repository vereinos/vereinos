// serve shows the factory dashboard on all platforms: run `go run ./factory/serve` from the repository root.
package main

import (
	"fmt"
	"log"
	"net/http"
	"time"
)

func main() {
	const addr = "127.0.0.1:8765"
	srv := &http.Server{
		Addr:              addr,
		Handler:           http.FileServer(http.Dir("factory")),
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Printf("Dashboard: http://%s/dashboard.html (Ctrl+C beendet)\n", addr)
	log.Fatal(srv.ListenAndServe())
}
