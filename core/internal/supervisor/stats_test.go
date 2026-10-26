package supervisor

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestParseSizeAndPercent(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int64 // -1: nil
	}{
		{"1.5MiB", 1572864},
		{"0B", 0},
		{"512B", 512},
		{"2KiB", 2048},
		{"1GiB", 1 << 30},
		{" 256MiB ", 256 << 20},
		{"1.2kB", 1200},
		{"3MB", 3000000},
		{"1.5GB", 1500000000},
		{"--", -1},
		{"", -1},
		{"MiB", -1},
		{"-1MiB", -1},
		{"NaNMiB", -1},
		{"1e300GiB", -1},
		{"12XB", -1},
	} {
		got := parseSize(tc.in)
		switch {
		case tc.want < 0 && got != nil:
			t.Errorf("parseSize(%q) = %d, want nil", tc.in, *got)
		case tc.want >= 0 && (got == nil || *got != tc.want):
			t.Errorf("parseSize(%q) = %v, want %d", tc.in, got, tc.want)
		}
	}
	for _, tc := range []struct {
		in   string
		want float64 // -1: nil
	}{
		{"0.00%", 0},
		{"3.25%", 3.25},
		{"250.5%", 250.5},
		{" 1% ", 1},
		{"--", -1},
		{"", -1},
		{"3.25", -1},
		{"-2%", -1},
		{"NaN%", -1},
		{"Inf%", -1},
		{"x%", -1},
	} {
		got := parsePercent(tc.in)
		switch {
		case tc.want < 0 && got != nil:
			t.Errorf("parsePercent(%q) = %g, want nil", tc.in, *got)
		case tc.want >= 0 && (got == nil || *got != tc.want):
			t.Errorf("parsePercent(%q) = %v, want %g", tc.in, got, tc.want)
		}
	}
}

func TestParseStats(t *testing.T) {
	out := []byte(`{"Name":"a","MemUsage":"1.5MiB / 256MiB","CPUPerc":"0.00%"}
not json at all
{"Name":"b","MemUsage":"-- / --","CPUPerc":"--"}
{"Container":"c","MemUsage":"2GiB / 4GiB","CPUPerc":"12.5%"}
{"MemUsage":"1MiB / 2MiB","CPUPerc":"1%"}
{"Name":"d","MemUsage":"broken","CPUPerc":"7%"}
["a list"]
{"Name":"e"

`)
	got := parseStats(out)
	type want struct {
		mem int64
		cpu float64
	}
	expect := map[string]want{
		"a": {1572864, 0},
		"b": {-1, -1},
		"c": {2 << 30, 12.5},
		"d": {-1, 7},
	}
	if len(got) != len(expect) {
		t.Fatalf("got %d containers: %v", len(got), got)
	}
	for name, w := range expect {
		u, ok := got[name]
		if !ok {
			t.Fatalf("%s missing", name)
		}
		if (w.mem < 0) != (u.MemoryBytes == nil) || u.MemoryBytes != nil && *u.MemoryBytes != w.mem {
			t.Errorf("%s memory = %v, want %d", name, u.MemoryBytes, w.mem)
		}
		if (w.cpu < 0) != (u.CPUPercent == nil) || u.CPUPercent != nil && *u.CPUPercent != w.cpu {
			t.Errorf("%s cpu = %v, want %g", name, u.CPUPercent, w.cpu)
		}
	}
	if len(parseStats(nil)) != 0 {
		t.Error("empty output gives containers")
	}
}

func TestCLIStats(t *testing.T) {
	ctx := context.Background()
	c := fakeCLI(t, "echo")
	got, err := c.Stats(ctx, []string{"vos-a-a-1", "vos-db-a-postgres"})
	if err != nil {
		t.Fatal(err)
	}
	if u := got["vos-a-a-1"]; u.MemoryBytes == nil || *u.MemoryBytes != 1572864 || u.CPUPercent == nil || *u.CPUPercent != 0.25 {
		t.Fatalf("module: %+v", u)
	}
	if u, ok := got["vos-db-a-postgres"]; !ok || u.MemoryBytes != nil || u.CPUPercent != nil {
		t.Fatalf("db: %+v %v", u, ok)
	}
	// Without containers docker is not called at all.
	fail := fakeCLI(t, "fail")
	if got, err := fail.Stats(ctx, nil); err != nil || len(got) != 0 {
		t.Fatalf("no names: %v %v", got, err)
	}
	if _, err := fail.Stats(ctx, []string{"x"}); err == nil {
		t.Fatal("a failing docker stats is no error")
	}
	hang := fakeCLI(t, "hang")
	hang.StatsTimeout = 200 * time.Millisecond
	if _, err := hang.Stats(ctx, []string{"x"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("hang: %v", err)
	}
}
