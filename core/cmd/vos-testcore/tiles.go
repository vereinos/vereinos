package main

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"regexp"
	"strings"
	"sync"
)

// TileHost is the made-up tile server of the browser check: the test
// network has no way out, and the policy of tile.openstreetmap.org forbids
// automated fetches. Its own origin checks the CSP of the module with a
// foreign tile host (IMKEREI_MAP_TILES in scripts/browsercheck).
const TileHost = "tiles-test2345.localhost:8399"

var tilePath = regexp.MustCompile(`^/[0-9]{1,2}/[0-9]{1,7}/[0-9]{1,7}\.png$`)

// grayTile is one gray 256×256 PNG for every tile.
var grayTile = sync.OnceValue(func() []byte {
	img := image.NewGray(image.Rect(0, 0, 256, 256))
	for i := range img.Pix {
		img.Pix[i] = 0xcc
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err) // encoding an image in memory does not fail
	}
	return buf.Bytes()
})

// isTileHost reports a request to TileHost.
func isTileHost(host string) bool {
	return strings.EqualFold(strings.TrimSuffix(host, "."), TileHost)
}

// tiles serves GET /{z}/{x}/{y}.png on TileHost, 404 for anything else.
func tiles(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || !tilePath.MatchString(r.URL.Path) {
		http.NotFound(w, r)
		return
	}
	h.Set("Content-Type", "image/png")
	h.Set("Cache-Control", "no-store")
	_, _ = w.Write(grayTile())
}
