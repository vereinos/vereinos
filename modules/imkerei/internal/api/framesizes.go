package api

import (
	"net/http"
	"slices"
	"strings"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
)

// frameSizeJSON is frameSizeSchema of Stockkarte.
type frameSizeJSON struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Width           float64 `json:"width"`
	Height          float64 `json:"height"`
	Depth           float64 `json:"depth"`
	IsBuiltIn       bool    `json:"isBuiltIn"`
	Status          string  `json:"status"`
	CreatedByUserID *string `json:"createdByUserId"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

// Times of the Stockkarte migrations that brought the built-in sizes.
const (
	sizesCatalog = "2026-02-13T13:29:40.000Z" // 20260213132940_add_frame_size_catalog
	sizesB       = "2026-02-14T12:00:00.000Z" // 20260214120000_add_b_frame_sizes_and_backfill
	sizesGerman  = "2026-10-21T12:00:00.000Z" // 20261021120000_german_frame_sizes
)

func builtIn(id, name string, width, height, depth float64, at string) frameSizeJSON {
	return frameSizeJSON{
		ID: "f5a1e000-0000-4000-8000-0000000000" + id, Name: name, Width: width, Height: height, Depth: depth,
		IsBuiltIn: true, Status: "APPROVED", CreatedAt: at, UpdatedAt: at,
	}
}

// frameSizes are the built-in frame sizes of Stockkarte with fixed IDs,
// outer width × height × depth in mm, by name as Stockkarte lists them.
// The names map to box variants there, so they must not change.
var frameSizes = sortedByName([]frameSizeJSON{
	builtIn("01", "Langstroth Deep", 482, 232, 35, sizesCatalog),
	builtIn("02", "Langstroth Medium", 482, 159, 35, sizesCatalog),
	builtIn("03", "Langstroth Shallow", 482, 137, 35, sizesCatalog),
	builtIn("04", "Dadant", 482, 286, 35, sizesCatalog),
	builtIn("05", "National Deep", 356, 216, 35, sizesCatalog),
	builtIn("06", "National Shallow", 356, 140, 35, sizesCatalog),
	builtIn("07", "Warré", 300, 200, 24, sizesCatalog),
	builtIn("08", "Top Bar", 483, 244, 32, sizesCatalog),
	builtIn("09", "B Deep", 356, 216, 35, sizesB),
	builtIn("10", "B Shallow", 356, 140, 35, sizesB),
	builtIn("11", "Deutsch Normalmaß", 370, 223, 35, sizesGerman),
	builtIn("12", "Deutsch Normalmaß 1,5", 370, 338, 35, sizesGerman),
	builtIn("13", "Deutsch Normalmaß flach", 370, 159, 35, sizesGerman),
	builtIn("14", "Deutsch Normalmaß halb", 370, 110, 35, sizesGerman),
	builtIn("15", "Zander", 420, 220, 35, sizesGerman),
	builtIn("16", "Zander 1,5", 420, 330, 35, sizesGerman),
	builtIn("17", "Zander flach", 420, 159, 35, sizesGerman),
	builtIn("18", "Zander halb", 420, 110, 35, sizesGerman),
	builtIn("19", "Zander 4/3 Brutraum", 420, 300, 35, sizesGerman),
	builtIn("20", "Zander 4/3 Honigraum", 420, 150, 35, sizesGerman),
	builtIn("21", "ZaDant", 420, 285, 35, sizesGerman),
	builtIn("22", "Dadant Blatt Brutraum", 435, 285, 35, sizesGerman),
	builtIn("23", "Dadant Blatt Honigraum", 435, 159, 35, sizesGerman),
	builtIn("24", "Dadant modifiziert Brutraum", 448, 285, 35, sizesGerman),
	builtIn("25", "Dadant modifiziert Honigraum", 448, 145, 35, sizesGerman),
	builtIn("26", "Langstroth (Europa)", 448, 232, 35, sizesGerman),
	builtIn("27", "Langstroth (Europa) flach 2/3", 448, 159, 35, sizesGerman),
	builtIn("28", "Kuntzsch hoch", 250, 335, 35, sizesGerman),
	builtIn("29", "Kuntzsch breit", 330, 250, 35, sizesGerman),
	builtIn("30", "Gerstung", 260, 410, 35, sizesGerman),
	builtIn("31", "Freudenstein", 338, 200, 35, sizesGerman),
})

func sortedByName(list []frameSizeJSON) []frameSizeJSON {
	slices.SortFunc(list, func(a, b frameSizeJSON) int { return strings.Compare(a.Name, b.Name) })
	return list
}

// frameSize returns the built-in frame size id.
func frameSize(id string) (frameSizeJSON, bool) {
	i := slices.IndexFunc(frameSizes, func(f frameSizeJSON) bool { return f.ID == id })
	if i < 0 {
		return frameSizeJSON{}, false
	}
	return frameSizes[i], true
}

// listFrameSizes is GET /api/frame-sizes: the built-in sizes only. Own
// sizes with approval come later.
func (s *server) listFrameSizes(w http.ResponseWriter, _ *http.Request, _ *session.Session) {
	writeJSON(w, http.StatusOK, frameSizes)
}
