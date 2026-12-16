package main

import (
	"errors"
	"regexp"
	"strings"
	"testing"
)

const backlogSample = `# Backlog

## Nachträglich prüfen

Erklärender Absatz.

- [ ] Älterer Job – 1111111 – Zugang

## Stapel 1

- [x] Erledigt (job old-0001)
- [ ] Mitglieder exportieren als CSV
- [ ] Mitglieder exportieren als PDF
- [~] Sammeljob Teil A (job sammel-ab12)
- [~] Sammeljob Teil B (job sammel-ab12)
`

func TestBacklogStart(t *testing.T) {
	tests := []struct {
		name, match, want string
		err               bool
	}{
		{"first open line", "Mitglieder exportieren", "- [~] Mitglieder exportieren als CSV (job new-1a2b)", false},
		{"more specific", "als PDF", "- [~] Mitglieder exportieren als PDF (job new-1a2b)", false},
		{"done lines are not taken", "Erledigt", "", true},
		{"no match", "gibt es nicht", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, line, err := BacklogStart(backlogSample, "new-1a2b", tt.match)
			if tt.err {
				if !errors.Is(err, errNoLine) {
					t.Fatalf("err = %v, want errNoLine", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if line != tt.want || !strings.Contains(out, "\n"+tt.want+"\n") {
				t.Errorf("line = %q", line)
			}
			if strings.Count(out, "(job new-1a2b)") != 1 {
				t.Error("more than one line marked")
			}
		})
	}
}

func TestBacklogDone(t *testing.T) {
	started, _, err := BacklogStart(backlogSample, "csv-9f9f", "als CSV")
	if err != nil {
		t.Fatal(err)
	}
	// The title was edited after the start: done still finds the line by its tag.
	started = strings.Replace(started, "Mitglieder exportieren als CSV", "Mitgliederliste als CSV herunterladen", 1)

	tests := []struct {
		name, text, id, review string
		found                  bool
		wantLines              []string
	}{
		{"by job tag after title change", started, "csv-9f9f", "", true, []string{"- [x] Mitgliederliste als CSV herunterladen (job csv-9f9f)"}},
		{"all lines of a collective job", backlogSample, "sammel-ab12", "", true, []string{"- [x] Sammeljob Teil A (job sammel-ab12)", "- [x] Sammeljob Teil B (job sammel-ab12)"}},
		{"no line", backlogSample, "none-0000", "", false, nil},
		{"review line under the heading", started, "csv-9f9f", "Nutzerdaten", true, []string{"- [ ] CSV-Export – abc1234 – Nutzerdaten"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, found, err := BacklogDone(tt.text, tt.id, "CSV-Export", "abc1234", tt.review)
			if err != nil {
				t.Fatal(err)
			}
			if found != tt.found {
				t.Errorf("found = %v", found)
			}
			for _, l := range tt.wantLines {
				if !strings.Contains(out, "\n"+l+"\n") {
					t.Errorf("missing %q in\n%s", l, out)
				}
			}
			if tt.review != "" {
				section := regexp.MustCompile(`(?s)## Nachträglich prüfen\n\nErklärender Absatz\.\n\n- \[ \] CSV-Export – abc1234 – Nutzerdaten\n- \[ \] Älterer Job`)
				if !section.MatchString(out) {
					t.Errorf("review line not first under the heading:\n%s", out)
				}
			}
		})
	}
	if _, _, err := BacklogDone("# ohne Abschnitt\n", "x-0000", "T", "c", "Zugang"); err == nil {
		t.Error("missing heading accepted")
	}
	out, _, err := BacklogDone("## Nachträglich prüfen\n\nNoch leer.\n\n## Weiter\n", "x-0000", "T", "c", "Zugang")
	if err != nil {
		t.Fatal(err)
	}
	if out != "## Nachträglich prüfen\n\nNoch leer.\n\n- [ ] T – c – Zugang\n\n## Weiter\n" {
		t.Errorf("empty section: %q", out)
	}
}

func TestBacklogReset(t *testing.T) {
	started, _, err := BacklogStart(backlogSample, "csv-9f9f", "als CSV")
	if err != nil {
		t.Fatal(err)
	}
	if got := BacklogReset(started, "csv-9f9f"); got != backlogSample {
		t.Errorf("reset:\n%s", got)
	}
	if got := BacklogReset(backlogSample, "sammel-ab12"); !strings.Contains(got, "- [ ] Sammeljob Teil A\n- [ ] Sammeljob Teil B\n") {
		t.Errorf("collective job:\n%s", got)
	}
}

// TestBacklogDoneTwice: a repeated merge-job run adds no second review line.
func TestBacklogDoneTwice(t *testing.T) {
	once, _, err := BacklogDone(backlogSample, "sammel-ab12", "Sammeljob", "abc1234", "Zugang")
	if err != nil {
		t.Fatal(err)
	}
	twice, found, err := BacklogDone(once, "sammel-ab12", "Sammeljob", "abc1234", "Zugang")
	if err != nil {
		t.Fatal(err)
	}
	if found || twice != once {
		t.Errorf("second run changed the backlog (found %v):\n%s", found, twice)
	}
}

// TestBacklogDoneNewCommit: a later run names a newer commit; the review
// line is replaced, not added twice, and keeps its mark.
func TestBacklogDoneNewCommit(t *testing.T) {
	once, _, err := BacklogDone(backlogSample, "sammel-ab12", "Sammeljob", "abc1234", "Zugang")
	if err != nil {
		t.Fatal(err)
	}
	checked := strings.Replace(once, "- [ ] Sammeljob – abc1234 – Zugang", "- [x] Sammeljob – abc1234 – Zugang", 1)
	for _, tt := range []struct{ text, want string }{
		{once, "- [ ] Sammeljob – def5678 – Zugang"},
		{checked, "- [x] Sammeljob – def5678 – Zugang"},
	} {
		got, _, err := BacklogDone(tt.text, "sammel-ab12", "Sammeljob", "def5678", "Zugang")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(got, "Sammeljob – ") != 1 || !strings.Contains(got, "\n"+tt.want+"\n") {
			t.Errorf("want one line %q:\n%s", tt.want, got)
		}
	}
}
