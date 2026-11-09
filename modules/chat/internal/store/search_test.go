package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// indexed counts the rows of the index that match q, without the join to
// messages: what is left in the index itself.
func indexed(t *testing.T, s *Store, q string) int {
	t.Helper()
	match, err := MatchQuery(q)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.r.QueryRowContext(context.Background(), `SELECT count(*) FROM messages_fts WHERE messages_fts MATCH ?`, match).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// integrity runs the FTS5 check against the content table.
func integrity(t *testing.T, s *Store) {
	t.Helper()
	if _, err := s.w.ExecContext(context.Background(), `INSERT INTO messages_fts (messages_fts, rank) VALUES ('integrity-check', 0)`); err != nil {
		t.Fatalf("integrity-check: %v", err)
	}
}

func hitIDs(hits []Hit) []int64 {
	out := []int64{}
	for _, h := range hits {
		out = append(out, h.MessageID)
	}
	return out
}

func search(t *testing.T, s *Store, subject, q string) []int64 {
	t.Helper()
	hits, err := s.Search(context.Background(), subject, q, 0, 50)
	if err != nil {
		t.Fatalf("search %q: %v", q, err)
	}
	return hitIDs(hits)
}

// TestSearchBackfill: messages written before 0004 are found after it;
// emptied ones are not in the index, and later changes keep it whole.
func TestSearchBackfill(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), FileName)
	old := fstest.MapFS{}
	for _, name := range []string{"0001_init.sql", "0002_files.sql", "0003_notify.sql"} {
		data, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: data}
	}
	s, err := open(ctx, path, old)
	if err != nil {
		t.Fatal(err)
	}
	signIn(t, s, "ada", t0)
	signIn(t, s, "bob", t0)
	g, err := s.CreateGroup(ctx, "ada", "Vorstand", "", []string{"bob"}, t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	kept, _, _ := s.PostMessage(ctx, "bob", g.ID, "Wann ist der Arbeitseinsatz am Bienenstand?", 0, t0)
	gone, _, _ := s.PostMessage(ctx, "ada", g.ID, "Arbeitseinsatz fällt aus", 0, t0)
	if _, _, _, err := s.DeleteMessage(ctx, "ada", gone.ID, t0); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()

	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := search(t, s, "ada", "arbeitseinsatz"); !slices.Equal(got, []int64{kept.ID}) {
		t.Fatalf("after migration: %v", got)
	}
	integrity(t, s)
	// The emptied message was never indexed: removing it leaves nothing behind.
	if _, err := s.w.ExecContext(ctx, `DELETE FROM messages WHERE id = ?`, gone.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.EditMessage(ctx, "bob", kept.ID, "Arbeitseinsatz am Samstag", t0); err != nil {
		t.Fatal(err)
	}
	integrity(t, s)
	if got := search(t, s, "bob", "samstag"); !slices.Equal(got, []int64{kept.ID}) {
		t.Fatalf("after edit: %v", got)
	}
}

// TestSearchMembers: only conversations subject is a member of now.
func TestSearchMembers(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	for _, sub := range []string{"ada", "bob", "cem"} {
		signIn(t, s, sub, t0)
	}
	g, _ := s.CreateGroup(ctx, "ada", "Vorstand", "", []string{"bob", "cem"}, t0, KnownOnly)
	d, _, _, _ := s.CreateDirect(ctx, "ada", "bob", t0, KnownOnly)
	inGroup, _, _ := s.PostMessage(ctx, "ada", g.ID, "Kassenbericht kommt Freitag", 0, t0)
	inDirect, _, _ := s.PostMessage(ctx, "bob", d.ID, "Kassenbericht unter uns", 0, t0)

	for sub, want := range map[string][]int64{
		"ada":    {inDirect.ID, inGroup.ID},
		"bob":    {inDirect.ID, inGroup.ID},
		"cem":    {inGroup.ID},
		"nobody": {},
	} {
		if got := search(t, s, sub, "kassenbericht"); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", sub, got, want)
		}
	}
	if _, err := s.RemoveMember(ctx, "ada", g.ID, "cem"); err != nil {
		t.Fatal(err)
	}
	if got := search(t, s, "cem", "kassenbericht"); len(got) != 0 {
		t.Fatalf("after removal: %v", got)
	}
	// History stays whole for members: what was written before joining counts too.
	if _, _, err := s.AddMember(ctx, "ada", g.ID, "cem", t0.Add(time.Hour), KnownOnly); err != nil {
		t.Fatal(err)
	}
	if got := search(t, s, "cem", "kassenbericht"); !slices.Equal(got, []int64{inGroup.ID}) {
		t.Fatalf("after joining again: %v", got)
	}
}

// TestSearchIndexFollows: whatever empties or removes a message removes
// it from the index too, through the triggers. The cascades from
// conversations (ON DELETE CASCADE) are checked on their own: SQLite runs
// the triggers of messages for them too.
func TestSearchIndexFollows(t *testing.T) {
	const year = 365 * 24 * time.Hour
	old := t0.Add(-year - time.Hour)
	for _, tc := range []struct {
		name string
		// at is when the message is written.
		at time.Time
		// change removes the text of message m in conversation c.
		change func(t *testing.T, s *Store, c Conversation, m Message)
	}{
		{"edit", t0, func(t *testing.T, s *Store, _ Conversation, m Message) {
			if _, _, err := s.EditMessage(context.Background(), "ada", m.ID, "ganz anders", t0); err != nil {
				t.Fatal(err)
			}
		}},
		{"delete by the person", t0, func(t *testing.T, s *Store, _ Conversation, m Message) {
			if _, _, _, err := s.DeleteMessage(context.Background(), "ada", m.ID, t0); err != nil {
				t.Fatal(err)
			}
		}},
		{"erase", t0, func(t *testing.T, s *Store, _ Conversation, _ Message) {
			if _, err := s.Erase(context.Background(), "ada", t0); err != nil {
				t.Fatal(err)
			}
		}},
		{"purge of the message", old, func(t *testing.T, s *Store, _ Conversation, _ Message) {
			if c, err := s.Purge(context.Background(), t0, year); err != nil || c.Messages != 1 {
				t.Fatalf("%+v %v", c, err)
			}
		}},
		{"purge of the conversation (cascade)", t0, func(t *testing.T, s *Store, c Conversation, _ Message) {
			// A conversation without members goes with the retention, its
			// young messages by ON DELETE CASCADE.
			if _, err := s.w.ExecContext(context.Background(), `DELETE FROM members WHERE conversation_id = ?`, c.ID); err != nil {
				t.Fatal(err)
			}
			if p, err := s.Purge(context.Background(), t0, year); err != nil || p.Conversations != 1 || p.Messages != 0 {
				t.Fatalf("%+v %v", p, err)
			}
		}},
		{"last member leaves (cascade)", t0, func(t *testing.T, s *Store, c Conversation, _ Message) {
			for _, sub := range []string{"bob", "ada"} {
				if _, err := s.RemoveMember(context.Background(), sub, c.ID, sub); err != nil {
					t.Fatal(err)
				}
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s, _ := openTest(t)
			signIn(t, s, "ada", tc.at)
			signIn(t, s, "bob", tc.at)
			g, err := s.CreateGroup(ctx, "ada", "Vorstand", "", []string{"bob"}, tc.at, KnownOnly)
			if err != nil {
				t.Fatal(err)
			}
			m, _, err := s.PostMessage(ctx, "ada", g.ID, "Schlüssel liegt unter der Blumenvase", 0, tc.at)
			if err != nil {
				t.Fatal(err)
			}
			if got := search(t, s, "bob", "blumenvase"); !slices.Equal(got, []int64{m.ID}) || indexed(t, s, "blumenvase") != 1 {
				t.Fatalf("before: %v", got)
			}
			tc.change(t, s, g, m)
			if got := search(t, s, "bob", "blumenvase"); len(got) != 0 {
				t.Fatalf("still found: %v", got)
			}
			if n := indexed(t, s, "blumenvase"); n != 0 {
				t.Fatalf("index holds %d rows", n)
			}
			integrity(t, s)
		})
	}
}

// TestSearchEraseLeavesNoTokens: after an erasure the words of the person
// are gone from database file and WAL, index pages included (secure-delete
// of FTS5 and secure_delete of the database).
func TestSearchEraseLeavesNoTokens(t *testing.T) {
	ctx := context.Background()
	s, path := openTest(t)
	signIn(t, s, "ada", t0)
	signIn(t, s, "bob", t0)
	g, _ := s.CreateGroup(ctx, "ada", "Vorstand", "", []string{"bob"}, t0, KnownOnly)
	if _, _, err := s.PostMessage(ctx, "ada", g.ID, "Das Kennwort ist quaxelbrumm", 0, t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.PostMessage(ctx, "bob", g.ID, "Danke für schnurpselwerk", 0, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.Checkpoint(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Erase(ctx, "ada", t0); err != nil {
		t.Fatal(err)
	}
	var all []byte
	for _, suffix := range []string{"", "-wal"} {
		raw, err := os.ReadFile(path + suffix)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		all = append(all, raw...)
	}
	if bytes.Contains(all, []byte("quaxelbrumm")) {
		t.Fatal("the erased word is still in the database files")
	}
	if !bytes.Contains(all, []byte("schnurpselwerk")) {
		t.Fatal("the words of others are gone")
	}
}

func TestMatchQuery(t *testing.T) {
	for _, tc := range []struct {
		in, want string
	}{
		{"arbeit", `"arbeit"*`},
		{"  Wann  Arbeitseinsatz? ", `"Wann"* "Arbeitseinsatz"*`},
		{`"quote`, `"quote"*`},
		{"a*", `"a"*`},
		{"x NEAR y", `"x"* "NEAR"* "y"*`},
		{"a OR b", `"a"* "OR"* "b"*`},
		{"body:geheim", `"body"* "geheim"*`},
		{"(a AND b) NOT c", `"a"* "AND"* "b"* "NOT"* "c"*`},
		{"-minus +plus ^start", `"minus"* "plus"* "start"*`},
		{"Müller 2026", `"Müller"* "2026"*`},
		{"Müller", "\"Müller\"*"},
		{"eins zwei drei vier fünf sechs sieben acht neun", `"eins"* "zwei"* "drei"* "vier"* "fünf"* "sechs"* "sieben"* "acht"*`},
		{"ab", `"ab"*`},
		{strings.Repeat("ä", MaxQuery), `"` + strings.Repeat("ä", MaxQuery) + `"*`},
	} {
		got, err := MatchQuery(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("MatchQuery(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "a", " ", "!!", `""`, "* *", strings.Repeat("a", MaxQuery+1), "\xff\xfe"} {
		if got, err := MatchQuery(bad); !errors.Is(err, ErrBadQuery) {
			t.Errorf("MatchQuery(%q) = %q, %v; want ErrBadQuery", bad, got, err)
		}
	}
}

// TestSearchWords: FTS5 syntax is searched as words and never fails;
// prefixes and letters without accents find the full words.
func TestSearchWords(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	signIn(t, s, "ada", t0)
	g, _ := s.CreateGroup(ctx, "ada", "Vorstand", "", nil, t0, KnownOnly)
	post := func(body string) int64 {
		m, _, err := s.PostMessage(ctx, "ada", g.ID, body, 0, t0)
		if err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	einsatz := post("Wann war nochmal der Arbeitseinsatz?")
	mueller := post("Frau Müller bringt den Smoker mit")
	syntax := post(`Fragen: "NEAR" OR body: (x) -y * z`)
	for _, tc := range []struct {
		q    string
		want []int64
	}{
		{"arbeit", []int64{einsatz}},
		{"Muller", []int64{mueller}},
		{"MÜLLER smok", []int64{mueller}},
		{"muller arbeit", []int64{}},
		{`"NEAR"`, []int64{syntax}},
		{"near or", []int64{syntax}},
		{"body:", []int64{syntax}},
		{"(x)", []int64{syntax}},
		{"-y", []int64{syntax}},
		{`* z "`, []int64{syntax}},
		{"NEAR(a b)", []int64{}},
		{"a NOT b", []int64{}},
		{"body: OR -", []int64{syntax}},
	} {
		hits, err := s.Search(ctx, "ada", tc.q, 0, 50)
		if err != nil {
			t.Errorf("%q: %v", tc.q, err)
			continue
		}
		if got := hitIDs(hits); !slices.Equal(got, tc.want) {
			t.Errorf("%q: %v, want %v", tc.q, got, tc.want)
		}
	}
	// The excerpt marks the matched words and holds nothing else.
	hits, err := s.Search(ctx, "ada", "arbeit", 0, 50)
	if err != nil || len(hits) != 1 {
		t.Fatalf("%+v %v", hits, err)
	}
	if want := "Wann war nochmal der " + MarkStart + "Arbeitseinsatz" + MarkEnd + "?"; hits[0].Snippet != want {
		t.Fatalf("snippet %q, want %q", hits[0].Snippet, want)
	}
	if h := hits[0]; h.ConversationID != g.ID || h.Author == nil || *h.Author != "ada" || !h.CreatedAt.Equal(t0) {
		t.Fatalf("hit %+v", h)
	}
}

// TestSearchPages: pages by before never overlap and miss nothing.
func TestSearchPages(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	signIn(t, s, "ada", t0)
	g, _ := s.CreateGroup(ctx, "ada", "Vorstand", "", nil, t0, KnownOnly)
	var want []int64
	for i := range 23 {
		m, _, err := s.PostMessage(ctx, "ada", g.ID, fmt.Sprintf("Termin Nummer %d", i), 0, t0)
		if err != nil {
			t.Fatal(err)
		}
		_, _, _ = s.PostMessage(ctx, "ada", g.ID, "etwas anderes", 0, t0)
		want = append([]int64{m.ID}, want...)
	}
	var got []int64
	before := int64(0)
	for range 10 {
		hits, err := s.Search(ctx, "ada", "termin", before, 5)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, hitIDs(hits)...)
		if len(hits) < 5 {
			break
		}
		before = hits[len(hits)-1].MessageID
	}
	if !slices.Equal(got, want) {
		t.Fatalf("pages %v, want %v", got, want)
	}
}

func TestSearchContext(t *testing.T) {
	s, _ := openTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Search(ctx, "ada", "termin", 0, 20); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	if _, err := s.Search(context.Background(), "ada", "x", 0, 20); !errors.Is(err, ErrBadQuery) {
		t.Fatalf("err %v", err)
	}
}

// words for the messages of TestSearchResources: common words of a club
// chat, so the index sees the mix of repeated and rarer words it meets.
var words = strings.Fields(`der die das und ist nicht ich du wir ihr sie es ein eine am im zum zur mit für auf von bei nach
	wann wo wer was wie morgen heute gestern Samstag Sonntag Montag Uhr Treffen Termin Arbeitseinsatz Bienenstand
	Honig Schleudern Völker Königin Varroa Behandlung Futter Zucker Waben Rähmchen Smoker Schutzanzug Kasse Beitrag
	Vorstand Versammlung Protokoll Einladung Tagesordnung Kuchen Kaffee Grill Fest Sommerfest Ausflug Bus Abfahrt
	Parkplatz Schlüssel Halle Garten Wiese Werkzeug Schubkarre Rasenmäher Bitte Danke gerne klar okay super prima
	leider später früher bringe hole kann muss soll will komme gehe fahre schreibe melde frage sage weiß glaube`)

// rareWords are 5 000 made-up words of 5 to 10 letters: names, places and
// typos that make the vocabulary of a real chat much larger than the
// common words.
var rareWords = func() []string {
	rng := rand.New(rand.NewPCG(3, 4))
	out := make([]string, 5000)
	for i := range out {
		b := make([]byte, 5+rng.IntN(6))
		for j := range b {
			b[j] = byte('a' + rng.IntN(26))
		}
		out[i] = string(b)
	}
	return out
}()

// fill writes n messages into conv conversations of three to fifteen
// words each, one in five a rare one, deterministic.
func fill(t *testing.T, s *Store, convs, n int) {
	ctx := context.Background()
	signIn(t, s, "ada", t0)
	var ids []int64
	for i := range convs {
		g, err := s.CreateGroup(ctx, "ada", fmt.Sprintf("Gruppe %d", i), "", nil, t0, KnownOnly)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, g.ID)
	}
	rng := rand.New(rand.NewPCG(1, 2))
	// One transaction per message as with PostMessage, so the index grows
	// in many small segments that FTS5 merges as it goes.
	stmt, err := s.w.PrepareContext(ctx, `INSERT INTO messages (conversation_id, author_subject, body, created_at) VALUES (?, 'ada', ?, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()
	for i := range n {
		w := make([]string, 3+rng.IntN(13))
		for j := range w {
			w[j] = words[rng.IntN(len(words))]
			if rng.IntN(5) == 0 {
				w[j] = rareWords[rng.IntN(len(rareWords))]
			}
		}
		if _, err := stmt.ExecContext(ctx, ids[i%convs], strings.Join(w, " "), FormatTime(t0)); err != nil {
			t.Fatal(err)
		}
	}
}

// vacuumedSize is the size of the database file after VACUUM.
func vacuumedSize(t *testing.T, s *Store, path string) int64 {
	t.Helper()
	ctx := context.Background()
	if _, err := s.w.ExecContext(ctx, `VACUUM`); err != nil {
		t.Fatal(err)
	}
	if err := s.Checkpoint(ctx); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

// TestSearchResources: 20 000 messages in 50 conversations. A query with
// 20 hits stays below 50 ms, and the index adds at most 60 % of the text
// size to the database (README, section Suche). The same database without
// migration 0004 is the measure.
func TestSearchResources(t *testing.T) {
	if testing.Short() {
		t.Skip("fills 20 000 messages")
	}
	const convs, n = 50, 20000
	ctx := context.Background()
	dir := t.TempDir()
	without := fstest.MapFS{}
	for _, name := range []string{"0001_init.sql", "0002_files.sql", "0003_notify.sql"} {
		data, _ := migrationFiles.ReadFile("migrations/" + name)
		without[name] = &fstest.MapFile{Data: data}
	}
	plainPath := filepath.Join(dir, "plain.db")
	plain, err := open(ctx, plainPath, without)
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Close()
	fill(t, plain, convs, n)
	indexedPath := filepath.Join(dir, "indexed.db")
	s, err := Open(ctx, indexedPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	fill(t, s, convs, n)

	var text int64
	if err := s.r.QueryRowContext(ctx, `SELECT SUM(length(CAST(body AS BLOB))) FROM messages`).Scan(&text); err != nil {
		t.Fatal(err)
	}
	growth := vacuumedSize(t, s, indexedPath) - vacuumedSize(t, plain, plainPath)
	share := float64(growth) / float64(text)
	t.Logf("text %d bytes, index %d bytes (%.0f %% of the text)", text, growth, share*100)
	if share > 0.6 {
		t.Errorf("index grows the database by %.0f %% of the text, want at most 60 %%", share*100)
	}

	for _, q := range []string{"arbeitseinsatz", "schlüssel halle", "der", "sa"} {
		var times []time.Duration
		for range 7 {
			start := time.Now()
			hits, err := s.Search(ctx, "ada", q, 0, 20)
			times = append(times, time.Since(start))
			if err != nil || len(hits) != 20 {
				t.Fatalf("%q: %d hits, %v", q, len(hits), err)
			}
		}
		slices.Sort(times)
		median := times[len(times)/2]
		t.Logf("query %q: median %v, slowest %v", q, median, times[len(times)-1])
		if median > 50*time.Millisecond && !raceEnabled {
			t.Errorf("query %q takes %v, want below 50 ms", q, median)
		}
	}
}
