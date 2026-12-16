package api

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/places"
	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
)

// placeZoomCity is the zoom of the map on a hit of 100 000 people or more;
// smaller places get placeZoomTown.
const (
	placeZoomCity = 11
	placeZoomTown = 13
)

type placeOut struct {
	Name     string  `json:"name"`
	Country  string  `json:"country"`
	Region   string  `json:"region"`
	District string  `json:"district"`
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	Zoom     int     `json:"zoom"`
}

// searchPlaces is GET /api/places?q=: the place index of the module, never
// a service of others. The query may hint at where an apiary is, so it is
// neither stored nor logged, not even on an error.
func (s *server) searchPlaces(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if n := utf8.RuneCountInString(q); n < places.MinQuery || n > places.MaxQuery || !utf8.ValidString(q) {
		writeError(w, http.StatusBadRequest, "q must be 2 to 64 characters")
		return
	}
	idx := s.Places
	if idx == nil {
		idx = places.Default()
	}
	hits, err := idx.Search(q)
	if err != nil {
		s.log.ErrorContext(r.Context(), "place index", "err", err)
		writeError(w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	out := make([]placeOut, 0, len(hits))
	for _, p := range hits {
		zoom := placeZoomTown
		if p.Population >= 100_000 {
			zoom = placeZoomCity
		}
		out = append(out, placeOut{p.Name, p.Country, p.Region, p.District, p.Lat, p.Lng, zoom})
	}
	writeJSON(w, http.StatusOK, struct {
		Places      []placeOut `json:"places"`
		Attribution string     `json:"attribution"`
	}{out, places.Attribution})
}
