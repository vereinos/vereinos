// Command imkerei-places builds the place index of the map search of the
// module Imkerei from the country files of GeoNames (CC BY 4.0):
//
//	go run ./modules/imkerei/cmd/imkerei-places -in <dir> [-countries DE,AT,CH] [-retrieved YYYY-MM-DD]
//
// <dir> holds the files <CC>.zip (or <CC>.txt) of
// https://download.geonames.org/export/dump/. The command writes
// places.tsv.gz and SOURCE into -out (default
// modules/imkerei/internal/places/data). Same input, same bytes: the rows
// are sorted and the gzip header has no time.
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const baseURL = "https://download.geonames.org/export/dump/"

// excluded are the populated places that are none any more or only in
// part: historical, abandoned, destroyed, and parts of cities that were.
var excluded = map[string]bool{"PPLH": true, "PPLQ": true, "PPLW": true, "PPLCH": true}

// districtLevel is the admin level of the Kreis or Bezirk: Germany has the
// Regierungsbezirk at level 2 and the Kreis at level 3, Austria and
// Switzerland the Bezirk at level 2.
var districtLevel = map[string]int{"DE": 3}

// adminKey is a state or canton: ISO country code and admin1 code of
// GeoNames, as in DE/02.
type adminKey struct{ country, admin1 string }

// districtKey is a Kreis or Bezirk: adminKey with the admin2 code, and in
// Germany (districtLevel 3) the admin3 code as well.
type districtKey struct {
	adminKey
	admin2, admin3 string
}

// geonameID is the first column of a GeoNames row.
type geonameID string

// regionNames replace the English names GeoNames gives some German states
// with the German ones the UI shows (de is the source language), by
// country and admin1 code.
var regionNames = map[adminKey]string{
	{"DE", "02"}: "Bayern",
	{"DE", "04"}: "Hamburg",
	{"DE", "06"}: "Niedersachsen",
	{"DE", "12"}: "Mecklenburg-Vorpommern",
	{"DE", "13"}: "Sachsen",
	{"DE", "14"}: "Sachsen-Anhalt",
	{"DE", "15"}: "Thüringen",
	{"DE", "16"}: "Berlin",
}

// localNames replace English exonyms of GeoNames by the local name, by
// geonameid; the exonym stays searchable as an alias.
var localNames = map[geonameID]string{
	"2867714": "München",
	"2861650": "Nürnberg",
	"2761369": "Wien",
	"2660646": "Genève",
}

type config struct {
	in, out   string
	countries []string
	retrieved string
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "imkerei-places:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("imkerei-places", flag.ContinueOnError)
	in := fs.String("in", "", "directory with the GeoNames files <CC>.zip or <CC>.txt")
	out := fs.String("out", filepath.FromSlash("modules/imkerei/internal/places/data"), "output directory")
	countries := fs.String("countries", "DE,AT,CH", "ISO codes of the countries, comma-separated")
	retrieved := fs.String("retrieved", "", "date of the download, YYYY-MM-DD (default: modification date of the newest input)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		return errors.New("-in is required")
	}
	cfg := config{in: *in, out: *out, retrieved: *retrieved}
	for c := range strings.SplitSeq(*countries, ",") {
		if c = strings.ToUpper(strings.TrimSpace(c)); c != "" {
			cfg.countries = append(cfg.countries, c)
		}
	}
	if len(cfg.countries) == 0 {
		return errors.New("no countries")
	}
	n, err := generate(cfg)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%d places written to %s\n", n, cfg.out)
	return nil
}

// input is one country file.
type input struct {
	country, file, url, sha256 string
	data                       []byte
	modTime                    time.Time
}

func readInput(dir, country string) (input, error) {
	zipPath := filepath.Join(dir, country+".zip")
	if raw, err := os.ReadFile(zipPath); err == nil {
		st, err := os.Stat(zipPath)
		if err != nil {
			return input{}, err
		}
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return input{}, fmt.Errorf("%s: %w", zipPath, err)
		}
		f, err := zr.Open(country + ".txt")
		if err != nil {
			return input{}, fmt.Errorf("%s: %w", zipPath, err)
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			return input{}, fmt.Errorf("%s: %w", zipPath, err)
		}
		return input{country: country, file: country + ".zip", url: baseURL + country + ".zip",
			sha256: sum(raw), data: data, modTime: st.ModTime()}, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return input{}, err
	}
	txtPath := filepath.Join(dir, country+".txt")
	data, err := os.ReadFile(txtPath)
	if err != nil {
		return input{}, fmt.Errorf("neither %s.zip nor %s.txt: %w", country, country, err)
	}
	st, err := os.Stat(txtPath)
	if err != nil {
		return input{}, err
	}
	return input{country: country, file: country + ".txt", url: baseURL + country + ".zip",
		sha256: sum(data), data: data, modTime: st.ModTime()}, nil
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// The columns of a GeoNames row (readme.txt of the dump).
const (
	colID = iota
	colName
	colASCII
	colAlternate
	colLat
	colLng
	colClass
	colCode
	colCountry
	colCC2
	colAdmin1
	colAdmin2
	colAdmin3
	colAdmin4
	colPopulation
	colCount
)

func generate(cfg config) (int, error) {
	var inputs []input
	for _, c := range cfg.countries {
		in, err := readInput(cfg.in, c)
		if err != nil {
			return 0, err
		}
		inputs = append(inputs, in)
	}
	retrieved := cfg.retrieved
	if retrieved == "" {
		var newest time.Time
		for _, in := range inputs {
			if in.modTime.After(newest) {
				newest = in.modTime
			}
		}
		retrieved = newest.UTC().Format(time.DateOnly)
	}
	if _, err := time.Parse(time.DateOnly, retrieved); err != nil {
		return 0, fmt.Errorf("-retrieved: %w", err)
	}

	var rows []string
	for _, in := range inputs {
		r, err := places(in)
		if err != nil {
			return 0, err
		}
		rows = append(rows, r...)
	}
	slices.Sort(rows)
	rows = slices.Compact(rows)

	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		if _, err := io.WriteString(zw, r+"\n"); err != nil {
			return 0, err
		}
	}
	if err := zw.Close(); err != nil {
		return 0, err
	}
	if err := os.MkdirAll(cfg.out, 0o755); err != nil {
		return 0, err
	}
	if err := os.WriteFile(filepath.Join(cfg.out, "places.tsv.gz"), buf.Bytes(), 0o644); err != nil {
		return 0, err
	}

	var src strings.Builder
	src.WriteString("Ortsindex der Kartensuche (places.tsv.gz), erzeugt mit\n")
	src.WriteString("go run ./modules/imkerei/cmd/imkerei-places\n\n")
	src.WriteString("Quelle: GeoNames (https://www.geonames.org/), Lizenz CC BY 4.0\n")
	src.WriteString("(https://creativecommons.org/licenses/by/4.0/). Verändert: gefiltert\n")
	src.WriteString("(Merkmalsklasse P ohne PPLH, PPLQ, PPLW, PPLCH), Koordinaten auf 4 Stellen\n")
	src.WriteString("gerundet, Namen der Länder und Kreise aus den ADM-Zeilen derselben Datei,\n")
	src.WriteString("einige deutsche Namen statt englischer (siehe cmd/imkerei-places).\n\n")
	fmt.Fprintf(&src, "Abgerufen: %s\n", retrieved)
	src.WriteString("Eingaben:\n")
	for _, in := range inputs {
		fmt.Fprintf(&src, "  %s  sha256:%s\n", in.url, in.sha256)
	}
	fmt.Fprintf(&src, "Orte: %d\n", len(rows))
	src.WriteString("Spalten: Name, Land, Bundesland/Kanton, Kreis/Bezirk, Breite, Länge, Einwohner, Name bei GeoNames (nur wo ersetzt)\n")
	if err := os.WriteFile(filepath.Join(cfg.out, "SOURCE"), []byte(src.String()), 0o644); err != nil {
		return 0, err
	}
	return len(rows), nil
}

// places returns the rows of the index for one country file: name,
// country, region, district, latitude, longitude, population, aliases.
func places(in input) ([]string, error) {
	var records [][]string
	region := map[adminKey]string{}
	district := map[districtKey]string{}
	level := districtLevel[in.country]
	if level == 0 {
		level = 2
	}
	sc := bufio.NewScanner(bytes.NewReader(in.data))
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for line := 1; sc.Scan(); line++ {
		f := strings.Split(sc.Text(), "\t")
		if len(f) < colCount {
			return nil, fmt.Errorf("%s line %d: %d columns", in.file, line, len(f))
		}
		cc := f[colCountry]
		if cc != in.country {
			continue
		}
		switch {
		case f[colClass] == "A" && f[colCode] == "ADM1":
			region[adminOf(f)] = f[colName]
		case f[colClass] == "A" && f[colCode] == fmt.Sprintf("ADM%d", level):
			district[districtOf(f, level)] = f[colName]
		case f[colClass] == "P" && !excluded[f[colCode]] && f[colName] != "":
			records = append(records, f)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", in.file, err)
	}
	rows := make([]string, 0, len(records))
	for _, f := range records {
		lat, err := coord(f[colLat])
		if err != nil {
			return nil, fmt.Errorf("%s %s: latitude: %w", in.file, f[colID], err)
		}
		lng, err := coord(f[colLng])
		if err != nil {
			return nil, fmt.Errorf("%s %s: longitude: %w", in.file, f[colID], err)
		}
		pop := 0
		if f[colPopulation] != "" {
			if pop, err = strconv.Atoi(f[colPopulation]); err != nil || pop < 0 {
				return nil, fmt.Errorf("%s %s: population %q", in.file, f[colID], f[colPopulation])
			}
		}
		name, alias := clean(f[colName]), ""
		if local, ok := localNames[geonameID(f[colID])]; ok {
			name, alias = local, name
		}
		r := regionNames[adminOf(f)]
		if r == "" {
			r = region[adminOf(f)]
		}
		d := district[districtOf(f, level)]
		rows = append(rows, strings.Join([]string{
			name, f[colCountry], clean(r), clean(d), lat, lng, strconv.Itoa(pop), alias,
		}, "\t"))
	}
	return rows, nil
}

func adminOf(f []string) adminKey {
	return adminKey{f[colCountry], f[colAdmin1]}
}

func districtOf(f []string, level int) districtKey {
	k := districtKey{adminKey: adminOf(f), admin2: f[colAdmin2]}
	if level >= 3 {
		k.admin3 = f[colAdmin3]
	}
	return k
}

// clean keeps tabs and line breaks out of a column.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, strings.TrimSpace(s))
}

// coord rounds to 4 decimal places (about 10 m) and drops trailing zeros.
func coord(s string) (string, error) {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < -180 || v > 180 {
		return "", fmt.Errorf("%q", s)
	}
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		r = 0 // -0 == 0 holds; this turns -0 into +0, FormatFloat would write "-0"
	}
	return strconv.FormatFloat(r, 'f', -1, 64), nil
}
