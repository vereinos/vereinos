package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readIndex(t *testing.T, dir string) (rows []string, raw []byte) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "places.tsv.gz"))
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !zr.ModTime.IsZero() || zr.Name != "" {
		t.Errorf("gzip header: time %v, name %q", zr.ModTime, zr.Name)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n"), raw
}

func TestGenerate(t *testing.T) {
	want := []string{
		"Axams\tAT\tTirol\tPolitischer Bezirk Innsbruck Land\t47.2308\t11.28\t5900\t",
		// German name of the state; the Kreis (level 3), not the
		// Regierungsbezirk; Rabenstein is a PPLX and stays.
		"Chemnitz\tDE\tSachsen\tKreisfreie Stadt Chemnitz\t50.8319\t12.9225\t247220\t",
		"Friedberg (Hessen)\tDE\tHessen\tWetteraukreis\t50.3374\t8.7559\t28000\t",
		// Unknown admin codes leave the columns empty; -0.00004 rounds to 0.
		"Irgendwo\tDE\t\t\t0\t7\t12\t",
		// The English exonym stays as an alias.
		"München\tDE\tBayern\t\t48.1374\t11.5755\t1505005\tMunich",
		"Rabenstein\tDE\tSachsen\tKreisfreie Stadt Chemnitz\t50.8333\t12.8333\t0\t",
	}
	var first []byte
	var firstSource []byte
	for run := range 2 {
		out := t.TempDir()
		n, err := generate(config{in: "testdata", out: out, countries: []string{"DE", "AT"}, retrieved: "2026-11-03"})
		if err != nil {
			t.Fatal(err)
		}
		if n != len(want) {
			t.Errorf("run %d: %d places, want %d", run, n, len(want))
		}
		rows, raw := readIndex(t, out)
		if strings.Join(rows, "\n") != strings.Join(want, "\n") {
			t.Fatalf("rows:\n%s\nwant:\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
		}
		source, err := os.ReadFile(filepath.Join(out, "SOURCE"))
		if err != nil {
			t.Fatal(err)
		}
		if run == 0 {
			first, firstSource = raw, source
			continue
		}
		if !bytes.Equal(raw, first) || !bytes.Equal(source, firstSource) {
			t.Fatal("two runs differ")
		}
	}

	de, err := os.ReadFile(filepath.Join("testdata", "DE.txt"))
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(de)
	for _, s := range []string{
		"Abgerufen: 2026-11-03",
		"https://download.geonames.org/export/dump/DE.zip  sha256:" + hex.EncodeToString(h[:]),
		"https://download.geonames.org/export/dump/AT.zip  sha256:",
		"Orte: 6\n",
		"CC BY 4.0",
	} {
		if !strings.Contains(string(firstSource), s) {
			t.Errorf("SOURCE lacks %q:\n%s", s, firstSource)
		}
	}
}

// TestGenerateZip reads the ZIP file as downloaded and hashes the ZIP.
func TestGenerateZip(t *testing.T) {
	in := t.TempDir()
	txt, err := os.ReadFile(filepath.Join("testdata", "AT.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, err := zw.Create("AT.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(txt); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(in, "AT.zip"), b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := run([]string{"-in", in, "-out", out, "-countries", "at", "-retrieved", "2026-11-03"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	rows, _ := readIndex(t, out)
	if len(rows) != 1 || !strings.HasPrefix(rows[0], "Axams\tAT\tTirol\t") {
		t.Fatalf("rows %q", rows)
	}
	source, err := os.ReadFile(filepath.Join(out, "SOURCE"))
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b.Bytes())
	if !strings.Contains(string(source), "AT.zip  sha256:"+hex.EncodeToString(h[:])) {
		t.Fatalf("SOURCE without the hash of the ZIP:\n%s", source)
	}
}

func TestRunErrors(t *testing.T) {
	for name, args := range map[string][]string{
		"no input":       {},
		"missing file":   {"-in", "testdata", "-countries", "FR", "-out", t.TempDir()},
		"no countries":   {"-in", "testdata", "-countries", " , ", "-out", t.TempDir()},
		"bad date":       {"-in", "testdata", "-retrieved", "3.11.2026", "-out", t.TempDir()},
		"unknown option": {"-in", "testdata", "-x"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := run(args, io.Discard); err == nil {
				t.Fatal("no error")
			}
		})
	}
}

func TestCoord(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"50.83194", "50.8319"},
		{"50.83197", "50.832"},
		{"12.9", "12.9"},
		{"-0.00004", "0"},
		{"-12.34567", "-12.3457"},
		{"7", "7"},
	} {
		got, err := coord(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("coord(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, in := range []string{"", "x", "NaN", "200"} {
		if _, err := coord(in); err == nil {
			t.Errorf("coord(%q): no error", in)
		}
	}
}
