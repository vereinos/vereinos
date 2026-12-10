package vocabulary

import (
	"slices"
	"strings"
	"testing"
)

func TestProblems(t *testing.T) {
	tests := []struct {
		name  string
		lang  string
		texts []Text
		kept  Exceptions
		want  []string
	}{
		{
			name:  "new words",
			lang:  "de",
			texts: []Text{{"a", "Dein Zugang und deine Funktion"}, {"b", "Die Kontrolle bleibt."}},
		},
		{
			name:  "old words",
			lang:  "de",
			texts: []Text{{"a", "dein Konto"}, {"b", "Rolle für Hinweise"}, {"c", "die Rolle admin"}, {"d", "unter Verwaltung → Konten"}},
			want: []string{
				"a: konto (Konto), use Zugang (oder Person)",
				"b: rolle (Rolle), use Funktion",
				"c: rolle (Rolle), use Funktion",
				"c: rolle-admin (Rolle admin), use die Funktion Administration",
				"d: konto (Konten), use Zugang (oder Person)",
				"d: menuepfad (Verwaltung → Konten), use Verwaltung → Funktionen bzw. Verwaltung → Zugänge",
			},
		},
		{
			name:  "exceptions by key and below a key",
			lang:  "de",
			texts: []Text{{"a.kept", "beim Vorstand"}, {"b.x.y", "dein Konto"}, {"bb", "dein Konto"}},
			kept:  Exceptions{"a.kept": "echter Vorstand", "b.*": "Bankkonto"},
			want:  []string{"bb: konto (Konto), use Zugang (oder Person)"},
		},
		{
			name:  "stale exception and one without a reason",
			lang:  "de",
			texts: []Text{{"a", "deine Funktion"}, {"b", "beim Vorstand"}},
			kept:  Exceptions{"a": "Rolle früher", "b": ""},
			want:  []string{"a is kept but no longer used", "b kept without a reason"},
		},
		{
			name:  "english keeps role and account",
			lang:  "en",
			texts: []Text{{"a", "your account and role"}, {"b", "Ask the board or the administrators."}},
			want: []string{
				"b: admin (administrators), use the administration (role)",
				"b: board (board), use a person with administration",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Problems(tt.lang, tt.texts, tt.kept)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}
