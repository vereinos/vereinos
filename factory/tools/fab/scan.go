package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Placeholder replaces every finding on --redact. It matches no pattern,
// and findings inside it are ignored, so a second run changes nothing.
const Placeholder = "[geschwärzt]"

// Kinds of findings; the names are used in factory/scan-allow.txt.
const (
	kindPrivateKey = "private-key"
	kindAgeKey     = "age-key"
	kindToken      = "token"
	kindAssignment = "secret-assignment"
	kindEmail      = "email"
	kindPrivateIP  = "private-ip"
	kindHomePath   = "home-path"
	kindTmpClaude  = "tmp-claude"
	kindClaudeProj = "claude-projects"
	kindPrivate    = "private-term"
	// kindEmailDomain exists only in the allow list: all addresses of a domain.
	kindEmailDomain = "email-domain"
)

var allowKinds = []string{kindPrivateKey, kindAgeKey, kindToken, kindAssignment, kindEmail, kindEmailDomain,
	kindPrivateIP, kindHomePath, kindTmpClaude, kindClaudeProj, kindPrivate}

type pattern struct {
	kind  string
	re    *regexp.Regexp
	group int // submatch that is the value and gets redacted; 0 = whole match
	keep  func(content []byte, start, end int, value string) bool
	// find replaces re for matches a regular expression cannot describe;
	// it returns [start, end) pairs.
	find func(content []byte) [][2]int
}

const bech32 = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"

// secretWord is a key name that holds a secret, also as the end of a longer
// name: GITEA_TOKEN, access_token, ANTHROPIC_API_KEY, db-password.
const secretWord = `(?:password|passwort|token|secret|api_?key)`

var patterns = []pattern{
	{kind: kindPrivateKey, find: findPrivateKeys},
	{kind: kindAgeKey, re: regexp.MustCompile(`AGE-SECRET-KEY-(?:PQ-)?1[` + strings.ToUpper(bech32) + `]{50,}`)},
	{kind: kindToken, re: regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|glpat-[A-Za-z0-9_-]{20,}|sk-ant-[A-Za-z0-9_-]{20,}|sk-[A-Za-z0-9_-]{20,}|xox[abp]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16}\b)`)},
	{kind: kindAssignment, group: 1, keep: keepAssignment, re: regexp.MustCompile("(?i)" + secretWord + "[\"']?\\s*[:=]\\s*[\"']?([^\\s\"'`,;]{12,})")},
	// Header lines: "Authorization: token <hex>", "Authorization: Bearer <jwt>",
	// and a bearer token in running text.
	{kind: kindAssignment, group: 1, keep: keepAssignment, re: regexp.MustCompile("(?i)\\bauthorization\"?\\s*[:=]\\s*\"?(?:bearer|token|basic)\\s+([^\\s\"'`,;]{8,})")},
	{kind: kindAssignment, group: 1, keep: keepBearer, re: regexp.MustCompile(`(?i)\bbearer\s+([A-Za-z0-9._~+/=-]{20,})`)},
	{kind: kindEmail, re: regexp.MustCompile(`[\p{L}\p{N}._%+-]+@[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)*\.\p{L}{2,}`), keep: keepEmail},
	{kind: kindPrivateIP, re: regexp.MustCompile(`\b(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})\b`), keep: keepPrivateIP},
	// The whole user name up to the next path separator, with umlauts and,
	// on Windows, spaces. The bracketed letters keep these paths out of
	// factory/tools as plain text, so a grep for session paths there stays
	// empty.
	{kind: kindHomePath, group: 1, re: regexp.MustCompile("(?:/hom[e]/|/User[s]/)([^/\\\\\\s`'\"()<>\\[\\]{}|,;]+)")},
	{kind: kindHomePath, group: 1, re: regexp.MustCompile("[A-Za-z]:(?:\\\\{1,2}|/)User[s](?:\\\\{1,2}|/)([^/\\\\\\r\\n\\t`'\"<>\\[\\]{}|,;]+)")},
	{kind: kindTmpClaude, re: regexp.MustCompile("/tm[p]/claude-[^\\s`'\")\\]]*")},
	{kind: kindClaudeProj, re: regexp.MustCompile("\\.claude/projects/[^\\s`'\")\\]]*")},
}

var (
	pemBegin = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
	pemEnd   = regexp.MustCompile(`-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
)

// findPrivateKeys covers a key from BEGIN to END. Without an END line
// (output cut short) the body still goes: up to the first empty line after
// the body, or to the end of the file. Armor headers ("Version: …") and the
// empty line after them (PGP) are not the end of the body.
func findPrivateKeys(content []byte) [][2]int {
	var out [][2]int
	for off := 0; off < len(content); {
		loc := pemBegin.FindIndex(content[off:])
		if loc == nil {
			break
		}
		start, after := off+loc[0], off+loc[1]
		end := len(content)
		if e := pemEnd.FindIndex(content[after:]); e != nil {
			end = after + e[1]
			if next := pemBegin.FindIndex(content[after:]); next != nil && next[0] < e[0] {
				end = -1
			}
		}
		if end < 0 || end == len(content) {
			end = endOfBody(content, after)
		}
		out = append(out, [2]int{start, end})
		off = end
	}
	return out
}

func endOfBody(content []byte, from int) int {
	body := false
	pos := from
	for pos < len(content) {
		nl := bytes.IndexByte(content[pos:], '\n')
		lineEnd := len(content)
		if nl >= 0 {
			lineEnd = pos + nl
		}
		line := strings.TrimSpace(string(content[pos:lineEnd]))
		switch {
		case pos == from:
			// rest of the BEGIN line
		case line == "" && body:
			return pos
		case line == "":
		case pemBegin.MatchString(line):
			return pos
		case !body && strings.Contains(line, ": "):
			// armor header
		default:
			body = true
		}
		if nl < 0 {
			return len(content)
		}
		pos = lineEnd + 1
	}
	return len(content)
}

// keepAssignment leaves out placeholders and references to other values:
// ${TOKEN}, <token>, %TOKEN%, {{ .Token }}.
func keepAssignment(_ []byte, _, _ int, value string) bool {
	r, _ := utf8.DecodeRuneInString(value)
	return !strings.ContainsRune("$<%{[(*…", r)
}

// keepBearer needs a digit, so prose like "Bearer Authentifizierungsschema"
// is no finding.
func keepBearer(content []byte, start, end int, value string) bool {
	return keepAssignment(content, start, end, value) && strings.ContainsAny(value, "0123456789")
}

func keepEmail(_ []byte, _, _ int, value string) bool {
	_, domain, _ := strings.Cut(strings.ToLower(value), "@")
	for _, d := range []string{"example.org", "example.com", "example.net"} {
		if domain == d || strings.HasSuffix(domain, "."+d) {
			return false
		}
	}
	for _, tld := range []string{".example", ".test", ".invalid", ".localhost"} {
		if strings.HasSuffix(domain, tld) {
			return false
		}
	}
	return true
}

var versionBefore = regexp.MustCompile(`(?i)(?:\bv|version|release|go|node|tag)[\s:=]*$`)

// keepPrivateIP accepts exactly four octets ≤ 255 in a private or shared
// range: no dates (10.12.2025), no versions (10.0, v10.1.2.3, Version
// 10.1.2.3), no longer dotted runs and no network written as CIDR
// (10.0.0.0/8).
func keepPrivateIP(content []byte, start, end int, value string) bool {
	if start >= 2 && content[start-1] == '.' && isDigit(content[start-2]) {
		return false
	}
	if end+1 < len(content) && content[end] == '.' && isDigit(content[end+1]) {
		return false
	}
	if end+1 < len(content) && content[end] == '/' && isDigit(content[end+1]) {
		return false
	}
	lineStart := bytes.LastIndexByte(content[:start], '\n') + 1
	before := content[max(lineStart, start-16):start]
	if versionBefore.Match(before) {
		return false
	}
	var o [4]int
	for i, p := range strings.Split(value, ".") {
		n, err := strconv.Atoi(p)
		if err != nil || n > 255 {
			return false
		}
		o[i] = n
	}
	switch {
	case o[0] == 10:
	case o[0] == 172 && o[1] >= 16 && o[1] <= 31:
	case o[0] == 192 && o[1] == 168:
	case o[0] == 100 && o[1] >= 64 && o[1] <= 127:
	default:
		return false
	}
	return true
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

type allowEntry struct{ kind, value string }

// Scanner holds the allow list and the private terms.
type Scanner struct {
	allow   []allowEntry
	private *regexp.Regexp
	// privateOnly checks nothing but the private terms: for code and other
	// files outside factory/, whose test data would trip the general patterns.
	privateOnly bool
}

// ParseAllow reads lines "<kind> <value> # <reason>". A line without a
// reason or with an unknown kind is an error.
func ParseAllow(r io.Reader) ([]allowEntry, error) {
	var out []allowEntry
	sc := bufio.NewScanner(r)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		entry, reason, ok := strings.Cut(line, " # ")
		kind, value, _ := strings.Cut(strings.TrimSpace(entry), " ")
		value = strings.TrimSpace(value)
		switch {
		case !ok || strings.TrimSpace(reason) == "":
			return nil, fmt.Errorf("Zeile %d: Ausnahme ohne Grund (Form: <Art> <Wert> # Grund)", n)
		case !oneOf(kind, allowKinds):
			return nil, fmt.Errorf("Zeile %d: unbekannte Art %q (erlaubt: %s)", n, kind, strings.Join(allowKinds, ", "))
		case value == "":
			return nil, fmt.Errorf("Zeile %d: Ausnahme ohne Wert", n)
		}
		out = append(out, allowEntry{kind, value})
	}
	return out, sc.Err()
}

// ParsePrivate reads one term per line; empty lines and lines starting
// with # are skipped. Terms are matched literally, ignoring case. An empty
// list gives nil.
func ParsePrivate(r io.Reader) (*regexp.Regexp, error) {
	terms, err := parseTerms(r)
	if err != nil {
		return nil, err
	}
	return compileTerms(terms)
}

func parseTerms(r io.Reader) ([]string, error) {
	var terms []string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		t := strings.TrimSpace(sc.Text())
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		terms = append(terms, t)
	}
	return terms, sc.Err()
}

func compileTerms(terms []string) (*regexp.Regexp, error) {
	if len(terms) == 0 {
		return nil, nil
	}
	// Longest first, so a term that contains another is found whole.
	sorted := append([]string(nil), terms...)
	sort.Slice(sorted, func(i, j int) bool { return len(sorted[i]) > len(sorted[j]) })
	for i, t := range sorted {
		sorted[i] = regexp.QuoteMeta(t)
	}
	return regexp.Compile(`(?i)(?:` + strings.Join(sorted, "|") + `)`)
}

// Finding is one hit; Start and End are byte offsets of the value.
type Finding struct {
	Line, Col  int
	Kind       string
	Start, End int
	Value      string
}

// Short is the value cut to at most three characters, so output never
// repeats what was found.
func (f Finding) Short() string {
	r := []rune(f.Value)
	return string(r[:max(0, min(3, len(r)-1))]) + "…"
}

func (s *Scanner) allowed(kind, value string) bool {
	for _, a := range s.allow {
		switch {
		case a.kind == kind && a.value == value:
			return true
		case a.kind == kindEmailDomain && kind == kindEmail:
			_, d, _ := strings.Cut(strings.ToLower(value), "@")
			v := strings.ToLower(a.value)
			if d == v || strings.HasSuffix(d, "."+v) {
				return true
			}
		}
	}
	return false
}

// Scan returns the findings in content, ordered by position.
func (s *Scanner) Scan(content []byte) []Finding {
	var held [][2]int
	for off := 0; ; {
		i := bytes.Index(content[off:], []byte(Placeholder))
		if i < 0 {
			break
		}
		held = append(held, [2]int{off + i, off + i + len(Placeholder)})
		off += i + len(Placeholder)
	}
	inPlaceholder := func(start, end int) bool {
		for _, h := range held {
			if start < h[1] && end > h[0] {
				return true
			}
		}
		return false
	}

	ps := patterns
	if s.privateOnly {
		ps = nil
	}
	if s.private != nil {
		ps = append(ps[:len(ps):len(ps)], pattern{kind: kindPrivate, re: s.private})
	}
	var out []Finding
	for _, p := range ps {
		var spans [][2]int
		if p.find != nil {
			spans = p.find(content)
		} else {
			for _, m := range p.re.FindAllSubmatchIndex(content, -1) {
				spans = append(spans, [2]int{m[2*p.group], m[2*p.group+1]})
			}
		}
		for _, sp := range spans {
			start, end := sp[0], sp[1]
			value := string(content[start:end])
			if p.keep != nil && !p.keep(content, start, end, value) {
				continue
			}
			if inPlaceholder(start, end) || s.allowed(p.kind, value) {
				continue
			}
			out = append(out, Finding{Kind: p.kind, Start: start, End: end, Value: value})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		return out[i].End > out[j].End
	})
	// A finding inside a bigger one of the same kind (the PEM header in its
	// block) is reported once.
	kept := out[:0]
	for _, f := range out {
		dup := false
		for _, k := range kept {
			if k.Kind == f.Kind && f.Start >= k.Start && f.End <= k.End {
				dup = true
				break
			}
		}
		if !dup {
			kept = append(kept, f)
		}
	}
	for i := range kept {
		kept[i].Line, kept[i].Col = position(content, kept[i].Start)
	}
	return kept
}

func position(content []byte, off int) (line, col int) {
	before := content[:off]
	line = bytes.Count(before, []byte{'\n'}) + 1
	lineStart := bytes.LastIndexByte(before, '\n') + 1
	return line, utf8.RuneCount(before[lineStart:]) + 1
}

// Redact replaces each finding by the placeholder; overlapping findings
// become one placeholder.
func Redact(content []byte, found []Finding) []byte {
	var spans [][2]int
	for _, f := range found {
		if n := len(spans); n > 0 && f.Start < spans[n-1][1] {
			spans[n-1][1] = max(spans[n-1][1], f.End)
			continue
		}
		spans = append(spans, [2]int{f.Start, f.End})
	}
	var b bytes.Buffer
	last := 0
	for _, s := range spans {
		b.Write(content[last:s[0]])
		b.WriteString(Placeholder)
		last = s[1]
	}
	b.Write(content[last:])
	return b.Bytes()
}

// defaultScanPaths is what scripts/check scans: board.json, every *.md
// under factory/ outside factory/jobs/, and in factory/jobs/ the archive
// selection.
func defaultScanPaths() ([]string, error) {
	sel, err := Select(os.DirFS("."), true, nil)
	if err != nil {
		return nil, err
	}
	var out []string
	if _, err := os.Stat(boardPath); err == nil {
		out = append(out, boardPath)
	}
	err = filepath.WalkDir("factory", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && filepath.ToSlash(p) == jobsDir {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(p, ".md") {
			out = append(out, filepath.ToSlash(p))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return append(out, sel[1:]...), nil
}

// expand turns directories into their *.md files.
func expand(paths []string) ([]string, error) {
	var out []string
	for _, p := range paths {
		fi, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !fi.IsDir() {
			out = append(out, p)
			continue
		}
		err = filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(q, ".md") {
				out = append(out, q)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// privateListPath finds the private list: $VOS_SCAN_PRIVATE, else
// factory/scan-private.txt here, else the one of the main checkout (a
// worktree has none, the file is ignored). "" if there is none.
func privateListPath() string {
	if p := os.Getenv("VOS_SCAN_PRIVATE"); p != "" {
		return p
	}
	if _, err := os.Stat(privatePath); err == nil {
		return privatePath
	}
	out, err := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return ""
	}
	p := filepath.Join(filepath.Dir(strings.TrimSpace(string(out))), filepath.FromSlash(privatePath))
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

// errNoPrivate means the private list is missing, empty or still the
// unchanged example; archive and merge-job refuse to go on then.
var errNoPrivate = errors.New("keine wirksame private Liste")

func loadScanner(stderr io.Writer, requirePrivate bool) (*Scanner, error) {
	s := &Scanner{}
	if f, err := os.Open(allowPath); err == nil {
		s.allow, err = ParseAllow(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", allowPath, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	p := privateListPath()
	var terms []string
	if p != "" {
		var err error
		if terms, err = readTerms(p); err != nil {
			return nil, err
		}
	}
	problem := ""
	switch {
	case p == "":
		problem = privatePath + " fehlt"
	case len(terms) == 0:
		problem = p + " ist leer"
	case onlyExampleTerms(terms):
		problem = p + " enthält nur die Beispielwerte aus " + exampleName
	}
	if problem != "" {
		if requirePrivate {
			return nil, fmt.Errorf("%w: %s (Vorlage: %s)", errNoPrivate, problem, exampleName)
		}
		fmt.Fprintf(stderr, "fab scan: Hinweis: %s, nur allgemeine Muster\n", problem)
		if p == "" || len(terms) == 0 {
			return s, nil
		}
	}
	var err error
	if s.private, err = compileTerms(terms); err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	return s, nil
}

const exampleName = "factory/scan-private.example"

func readTerms(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseTerms(f)
}

// onlyExampleTerms reports whether every term also stands in the example
// file, i.e. the list was copied and never filled in.
func onlyExampleTerms(terms []string) bool {
	example, err := readTerms(exampleName)
	if err != nil || len(example) == 0 {
		return false
	}
	known := map[string]bool{}
	for _, t := range example {
		known[strings.ToLower(t)] = true
	}
	for _, t := range terms {
		if !known[strings.ToLower(t)] {
			return false
		}
	}
	return true
}

// cmdScan returns 0 when clean (or everything was redacted), 1 with
// findings, 2 on errors.
func cmdScan(args []string, stdout, stderr io.Writer) int {
	redact, requirePrivate, privateOnly := false, false, false
	var paths []string
	for _, a := range args {
		switch {
		case a == "--redact":
			redact = true
		case a == "--require-private":
			requirePrivate = true
		case a == "--private-only":
			requirePrivate, privateOnly = true, true
		case strings.HasPrefix(a, "-"):
			fmt.Fprintln(stderr, "fab scan: unbekannte Option", a)
			fmt.Fprint(stderr, usage)
			return 2
		default:
			paths = append(paths, a)
		}
	}
	fail := func(err error) int {
		fmt.Fprintln(stderr, "fab scan:", err)
		return 2
	}
	s, err := loadScanner(stderr, requirePrivate)
	if err != nil {
		return fail(err)
	}
	s.privateOnly = privateOnly
	if len(paths) == 0 {
		paths, err = defaultScanPaths()
	} else {
		paths, err = expand(paths)
	}
	if err != nil {
		return fail(err)
	}
	hits, files := 0, 0
	for _, p := range paths {
		content, err := os.ReadFile(p)
		if err != nil {
			return fail(err)
		}
		found := s.Scan(content)
		if len(found) == 0 {
			continue
		}
		hits += len(found)
		files++
		for _, f := range found {
			fmt.Fprintf(stdout, "%s:%d:%d %s %s\n", filepath.ToSlash(p), f.Line, f.Col, f.Kind, f.Short())
		}
		if redact {
			if err := writeAtomic(p, Redact(content, found)); err != nil {
				return fail(err)
			}
		}
	}
	switch {
	case hits == 0:
		fmt.Fprintf(stderr, "fab scan: %d Dateien geprüft, keine Treffer\n", len(paths))
		return 0
	case redact:
		fmt.Fprintf(stderr, "fab scan: %d Dateien geprüft, %d Treffer in %d Dateien geschwärzt\n", len(paths), hits, files)
		return 0
	default:
		fmt.Fprintf(stderr, "fab scan: %d Dateien geprüft, %d Treffer in %d Dateien\n", len(paths), hits, files)
		return 1
	}
}
