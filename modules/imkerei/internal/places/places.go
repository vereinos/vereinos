// Package places is the place index of the map search: municipalities and
// places of GeoNames (data/SOURCE), embedded in the binary and loaded on
// the first search. It holds no addresses and asks no one: a search never
// leaves the module.
package places

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

//go:embed data/places.tsv.gz
var embedded []byte

// Attribution is the credit CC BY 4.0 asks for.
const Attribution = "GeoNames (CC BY 4.0)"

// MaxResults bounds the answer of a search.
const MaxResults = 10

// MinQuery and MaxQuery bound the length of a query in characters.
const (
	MinQuery = 2
	MaxQuery = 64
)

// Place is one hit.
type Place struct {
	Name, Country, Region, District string
	Lat, Lng                        float64
	Population                      int
}

// Index searches the places by name. The zero value is not usable; use New
// or Default.
type Index struct {
	gz     []byte
	once   sync.Once
	err    error
	loaded atomic.Bool

	// One block of names with n+1 offsets, columns of fixed width, and the
	// texts of countries, regions and districts once each: no struct and
	// no string per place.
	names     []byte
	nameOff   []uint32
	country   []uint8
	region    []uint16
	district  []uint16
	lat, lng  []int32 // degrees × 10⁴
	pop       []uint32
	countries []string
	texts     []string

	// The search keys in sorted order in one block, with m+1 offsets and
	// the place of each key.
	keys     []byte
	keyOff   []uint32
	keyPlace []uint32
}

// New returns an index of the gzipped TSV data; nothing is read before the
// first search.
func New(gz []byte) *Index { return &Index{gz: gz} }

var defaultIndex = New(embedded)

// Default is the index of the embedded data.
func Default() *Index { return defaultIndex }

// Embedded is the size of the embedded data in bytes.
func Embedded() int { return len(embedded) }

// Loaded reports whether the data has been read.
func (x *Index) Loaded() bool { return x.loaded.Load() }

// Search returns at most MaxResults places whose name starts with q, after
// Fold: an exact name first, then the larger place, then by name. A query
// shorter than MinQuery characters finds nothing.
func (x *Index) Search(q string) ([]Place, error) {
	key := Fold(strings.TrimSpace(q), false)
	if utf8.RuneCountInString(key) < MinQuery {
		return nil, nil
	}
	x.once.Do(func() {
		x.err = x.load()
		x.loaded.Store(true)
	})
	if x.err != nil {
		return nil, x.err
	}

	exact := map[uint32]bool{}
	start := sort.Search(len(x.keyOff)-1, func(i int) bool { return string(x.key(i)) >= key })
	for i := start; i < len(x.keyOff)-1; i++ {
		k := x.key(i)
		if !bytes.HasPrefix(k, []byte(key)) {
			break
		}
		p := x.keyPlace[i]
		exact[p] = exact[p] || len(k) == len(key)
	}
	hits := make([]uint32, 0, len(exact))
	for p := range exact {
		hits = append(hits, p)
	}
	slices.SortFunc(hits, func(a, b uint32) int {
		if exact[a] != exact[b] {
			if exact[a] {
				return -1
			}
			return 1
		}
		if x.pop[a] != x.pop[b] {
			if x.pop[a] > x.pop[b] {
				return -1
			}
			return 1
		}
		if c := bytes.Compare(x.name(a), x.name(b)); c != 0 {
			return c
		}
		return int(a) - int(b)
	})

	var out []Place
	seen := map[[4]string]bool{}
	for _, p := range hits {
		pl := x.place(p)
		// A place GeoNames lists twice (as town and as part of a town)
		// shows once, with the better rank.
		id := [4]string{pl.Name, pl.Country, pl.Region, pl.District}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, pl)
		if len(out) == MaxResults {
			break
		}
	}
	return out, nil
}

func (x *Index) key(i int) []byte { return x.keys[x.keyOff[i]:x.keyOff[i+1]] }

func (x *Index) name(p uint32) []byte { return x.names[x.nameOff[p]:x.nameOff[p+1]] }

func (x *Index) place(p uint32) Place {
	return Place{
		Name:       string(x.name(p)),
		Country:    x.countries[x.country[p]],
		Region:     x.texts[x.region[p]],
		District:   x.texts[x.district[p]],
		Lat:        float64(x.lat[p]) / 1e4,
		Lng:        float64(x.lng[p]) / 1e4,
		Population: int(x.pop[p]),
	}
}

// lines calls fn with the columns of every row of the data.
func (x *Index) lines(fn func(f [][]byte) error) error {
	zr, err := gzip.NewReader(bytes.NewReader(x.gz))
	if err != nil {
		return fmt.Errorf("places: %w", err)
	}
	sc := bufio.NewScanner(zr)
	f := make([][]byte, 0, 8)
	for line := 1; sc.Scan(); line++ {
		f = f[:0]
		for c := range bytes.SplitSeq(sc.Bytes(), []byte{'\t'}) {
			f = append(f, c)
		}
		if len(f) != 8 || len(f[0]) == 0 {
			return fmt.Errorf("places: line %d: %d columns", line, len(f))
		}
		if err := fn(f); err != nil {
			return fmt.Errorf("places: line %d: %w", line, err)
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("places: %w", err)
	}
	return zr.Close()
}

func (x *Index) load() error {
	// The first pass counts, so every column is allocated once, exactly.
	n, size := 0, 0
	if err := x.lines(func(f [][]byte) error {
		n++
		size += len(f[0])
		return nil
	}); err != nil {
		return err
	}
	names := make([]byte, 0, size)
	nameOff := make([]uint32, 1, n+1)
	country := make([]uint8, 0, n)
	region := make([]uint16, 0, n)
	district := make([]uint16, 0, n)
	lat := make([]int32, 0, n)
	lng := make([]int32, 0, n)
	pop := make([]uint32, 0, n)
	aliases := map[uint32]string{}
	var countries, texts []string
	countryID, textID := map[string]int{}, map[string]int{}
	intern := func(list *[]string, ids map[string]int, b []byte, max int) (int, error) {
		if id, ok := ids[string(b)]; ok {
			return id, nil
		}
		if len(*list) > max {
			return 0, fmt.Errorf("more than %d distinct texts", max+1)
		}
		ids[string(b)] = len(*list)
		*list = append(*list, string(b))
		return len(*list) - 1, nil
	}
	if err := x.lines(func(f [][]byte) error {
		c, err := intern(&countries, countryID, f[1], 255)
		if err != nil {
			return err
		}
		r, err := intern(&texts, textID, f[2], 65535)
		if err != nil {
			return err
		}
		d, err := intern(&texts, textID, f[3], 65535)
		if err != nil {
			return err
		}
		la, err := fixed(f[4])
		if err != nil {
			return fmt.Errorf("latitude: %w", err)
		}
		ln, err := fixed(f[5])
		if err != nil {
			return fmt.Errorf("longitude: %w", err)
		}
		po, err := strconv.ParseUint(string(f[6]), 10, 32)
		if err != nil {
			return fmt.Errorf("population: %w", err)
		}
		if len(f[7]) > 0 {
			aliases[uint32(len(country))] = string(f[7])
		}
		names = append(names, f[0]...)
		nameOff = append(nameOff, uint32(len(names)))
		country = append(country, uint8(c))
		region = append(region, uint16(r))
		district = append(district, uint16(d))
		lat = append(lat, la)
		lng = append(lng, ln)
		pop = append(pop, uint32(po))
		return nil
	}); err != nil {
		return err
	}
	if len(country) != n {
		return fmt.Errorf("places: %d rows, then %d", n, len(country))
	}

	// Keys: the folded name, with ae/oe/ue for ä/ö/ü as a second key, and
	// the same for an alias.
	var tmp []byte
	var tmpOff, tmpPlace []uint32
	add := func(p uint32, s string) {
		k1 := Fold(s, false)
		tmpOff = append(tmpOff, uint32(len(tmp)))
		tmp = append(tmp, k1...)
		tmpPlace = append(tmpPlace, p)
		if k2 := Fold(s, true); k2 != k1 {
			tmpOff = append(tmpOff, uint32(len(tmp)))
			tmp = append(tmp, k2...)
			tmpPlace = append(tmpPlace, p)
		}
	}
	for p := range uint32(n) {
		add(p, string(names[nameOff[p]:nameOff[p+1]]))
		if a, ok := aliases[p]; ok {
			add(p, a)
		}
	}
	m := len(tmpOff)
	tmpOff = append(tmpOff, uint32(len(tmp)))
	order := make([]uint32, m)
	for i := range order {
		order[i] = uint32(i)
	}
	tmpKey := func(i uint32) []byte { return tmp[tmpOff[i]:tmpOff[i+1]] }
	slices.SortFunc(order, func(a, b uint32) int {
		if c := bytes.Compare(tmpKey(a), tmpKey(b)); c != 0 {
			return c
		}
		return int(a) - int(b)
	})
	keys := make([]byte, 0, len(tmp))
	keyOff := make([]uint32, 1, m+1)
	keyPlace := make([]uint32, 0, m)
	for _, i := range order {
		keys = append(keys, tmpKey(i)...)
		keyOff = append(keyOff, uint32(len(keys)))
		keyPlace = append(keyPlace, tmpPlace[i])
	}

	x.names, x.nameOff, x.country, x.region, x.district = names, nameOff, country, region, district
	x.lat, x.lng, x.pop, x.countries, x.texts = lat, lng, pop, countries, texts
	x.keys, x.keyOff, x.keyPlace = keys, keyOff, keyPlace
	x.gz = nil
	return nil
}

// fixed parses a coordinate with at most 4 decimal places into degrees ×
// 10⁴.
func fixed(b []byte) (int32, error) {
	s := string(b)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > 4 {
		return 0, fmt.Errorf("%q has more than 4 decimal places", b)
	}
	frac += strings.Repeat("0", 4-len(frac))
	w, err := strconv.ParseUint(whole, 10, 16)
	if err != nil || w > 180 {
		return 0, fmt.Errorf("%q", b)
	}
	f, err := strconv.ParseUint(frac, 10, 16)
	if err != nil {
		return 0, fmt.Errorf("%q", b)
	}
	v := int32(w)*1e4 + int32(f)
	if neg {
		v = -v
	}
	return v, nil
}

// fold maps the letters with diacritics of the languages of Europe in
// Latin script to their base letters.
var fold = map[rune]string{
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'ä': "a", 'å': "a", 'ā': "a", 'ă': "a", 'ą': "a",
	'æ': "ae", 'ç': "c", 'ć': "c", 'č': "c", 'ĉ': "c", 'ċ': "c", 'ď': "d", 'đ': "d",
	'è': "e", 'é': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ĕ': "e", 'ė': "e", 'ę': "e", 'ě': "e",
	'ĝ': "g", 'ğ': "g", 'ġ': "g", 'ģ': "g", 'ĥ': "h", 'ħ': "h",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i", 'ĩ': "i", 'ī': "i", 'ĭ': "i", 'į': "i", 'ı': "i",
	'ĵ': "j", 'ķ': "k", 'ĺ': "l", 'ļ': "l", 'ľ': "l", 'ŀ': "l", 'ł': "l",
	'ñ': "n", 'ń': "n", 'ņ': "n", 'ň': "n",
	'ò': "o", 'ó': "o", 'ô': "o", 'õ': "o", 'ö': "o", 'ø': "o", 'ō': "o", 'ŏ': "o", 'ő': "o",
	'œ': "oe", 'ŕ': "r", 'ŗ': "r", 'ř': "r", 'ś': "s", 'ŝ': "s", 'ş': "s", 'š': "s", 'ș': "s", 'ß': "ss",
	'ţ': "t", 'ť': "t", 'ŧ': "t", 'ț': "t",
	'ù': "u", 'ú': "u", 'û': "u", 'ü': "u", 'ũ': "u", 'ū': "u", 'ŭ': "u", 'ů': "u", 'ű': "u", 'ų': "u",
	'ŵ': "w", 'ý': "y", 'ÿ': "y", 'ŷ': "y", 'ź': "z", 'ż': "z", 'ž': "z",
}

// Fold is the form of names and queries the index compares: lower case,
// ß as ss, no diacritics. With umlautE, ä, ö and ü become ae, oe and ue,
// the German spelling without umlauts.
func Fold(s string, umlautE bool) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		r = unicode.ToLower(r)
		if umlautE {
			switch r {
			case 'ä':
				b.WriteString("ae")
				continue
			case 'ö':
				b.WriteString("oe")
				continue
			case 'ü':
				b.WriteString("ue")
				continue
			}
		}
		if f, ok := fold[r]; ok {
			b.WriteString(f)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
