package ai

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/audit"
)

// Audit actions.
const (
	ActionSettingsSet    = "ai.settings.set"
	ActionSettingsRemove = "ai.settings.remove"
	ActionCall           = "ai.call"
)

// KindOpenAI is the provider type of services with the chat completions
// API of OpenAI: llama.cpp server, Ollama, vLLM, Mistral and others.
const KindOpenAI = "openai"

// Kinds are the provider types.
var Kinds = []string{KindOpenAI}

// CountryLocal is the country of a provider on the club's own server or
// network: no recipient outside the club.
const CountryLocal = "local"

// Safeguards of a transfer to a third country.
const (
	SafeguardAdequacy = "adequacy"
	SafeguardSCC      = "scc"
)

// Limits of the fields, as in the migration 0035_ai_settings.sql.
const (
	MaxBaseURLLen   = 512
	MaxModelLen     = 200
	MaxRecipientLen = 200
	MaxAPIKeyLen    = 1024
)

// KeySize is the length of the core key in bytes (auth.KeySize).
const KeySize = 32

const (
	apiKeyInfo = "vereinos ai api key v1"
	apiKeyAAD  = "ai_settings"
)

// Field error codes, returned per field in a ValidationError.
const (
	CodeRequired       = "required"
	CodeTooLong        = "too_long"
	CodeInvalid        = "invalid"
	CodeInvalidChars   = "invalid_chars"
	CodeUnknown        = "unknown"
	CodePlainHTTP      = "plain_http_public"
	CodeNeedSafeguard  = "safeguard_required"
	CodeNoThirdCountry = "not_a_third_country"
	CodeLocalPublic    = "local_public_host"
	// CodeRehost (field api_key) means KeepAPIKey asked to keep the stored
	// key for a base URL with another scheme, host or port.
	CodeRehost = "rehost"
)

// ValidationError lists the invalid fields with a code each. It never
// carries the rejected values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("ai: invalid input in %d field(s)", len(e.Fields))
}

// eea are the member states of the EU and the further states of the EEA
// (ISO 3166-1 alpha-2; Greece is GR there). Transfers to them are no
// transfers to a third country.
var eea = []string{
	"AT", "BE", "BG", "CY", "CZ", "DE", "DK", "EE", "ES", "FI", "FR", "GR", "HR", "HU", "IE", "IT", "LT", "LU", "LV",
	"MT", "NL", "PL", "PT", "RO", "SE", "SI", "SK",
	"IS", "LI", "NO",
}

// EEACountries returns the codes of the countries of the EU and the EEA,
// in a new slice.
func EEACountries() []string { return slices.Clone(eea) }

// ThirdCountry reports whether country (a code of Settings.Country) lies
// outside the EU and the EEA.
func ThirdCountry(country string) bool {
	return country != CountryLocal && !slices.Contains(eea, country)
}

var countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)

// Settings are the stored settings without the API key. APIKeySet is false
// if none is stored; KeyUnreadable is true if one is stored but cannot be
// decrypted (core.key replaced), which switches the AI off.
type Settings struct {
	Kind              string
	BaseURL           string
	Model             string
	APIKeySet         bool
	KeyUnreadable     bool
	Tasks             []string
	Country           string
	Recipient         string
	Safeguard         string
	ProcessorContract bool
	UpdatedAt         time.Time
}

// Input is what Set stores. It replaces the whole setup: an empty APIKey
// stores none, unless KeepAPIKey is set.
type Input struct {
	Kind    string
	BaseURL string
	Model   string
	APIKey  string
	// KeepAPIKey keeps the stored key instead of APIKey, which must be
	// empty. A key goes only to the service it was stored for: if scheme,
	// host or port of BaseURL differ from the stored one, Set refuses with
	// CodeRehost.
	KeepAPIKey        bool
	Tasks             []string
	Country           string
	Recipient         string
	Safeguard         string
	ProcessorContract bool
}

// Host is the host (with port) of the base URL, for the audit log and the
// record of processing activities.
func (s Settings) Host() string {
	u, err := url.Parse(s.BaseURL)
	if err != nil {
		return ""
	}
	return u.Host
}

func deriveCipher(coreKey []byte) (cipher.AEAD, error) {
	if len(coreKey) != KeySize {
		return nil, fmt.Errorf("ai: core key must be %d bytes", KeySize)
	}
	k, err := hkdf.Key(sha256.New, coreKey, nil, apiKeyInfo, 32)
	if err != nil {
		return nil, fmt.Errorf("ai: derive key: %w", err)
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, fmt.Errorf("ai: key: %w", err)
	}
	return cipher.NewGCM(block)
}

func (s *Service) seal(apiKey string) []byte {
	nonce := make([]byte, s.aead.NonceSize(), s.aead.NonceSize()+len(apiKey)+s.aead.Overhead())
	_, _ = rand.Read(nonce) // never fails; crashes the program if the OS has no randomness
	return s.aead.Seal(nonce, nonce, []byte(apiKey), []byte(apiKeyAAD))
}

func (s *Service) open(sealed []byte) (string, error) {
	n := s.aead.NonceSize()
	if len(sealed) < n+s.aead.Overhead() {
		return "", errors.New("sealed api key too short")
	}
	p, err := s.aead.Open(nil, sealed[:n], sealed[n:], []byte(apiKeyAAD))
	return string(p), err
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// stored is the row with the sealed API key.
type stored struct {
	Settings
	sealed []byte
}

// errNotConfigured means there is no row: the AI is off.
var errNotConfigured = errors.New("ai: not configured")

func load(ctx context.Context, q queryRower) (stored, error) {
	var r stored
	var tasks, updated string
	var contract int
	err := q.QueryRowContext(ctx, `SELECT kind, base_url, model, api_key_enc, tasks, country, recipient, safeguard, processor_contract, updated_at
		FROM ai_settings WHERE id = 1`).Scan(&r.Kind, &r.BaseURL, &r.Model, &r.sealed, &tasks, &r.Country, &r.Recipient, &r.Safeguard, &contract, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return stored{}, errNotConfigured
	}
	if err != nil {
		return stored{}, fmt.Errorf("ai: load: %w", err)
	}
	if err := json.Unmarshal([]byte(tasks), &r.Tasks); err != nil {
		return stored{}, fmt.Errorf("ai: load tasks: %w", err)
	}
	r.ProcessorContract = contract == 1
	r.APIKeySet = r.sealed != nil
	r.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	return r, nil
}

// apiKey decrypts the stored key. ok is false if it cannot be decrypted;
// that is logged without any content.
func (s *Service) apiKey(ctx context.Context, r stored) (key string, ok bool) {
	if r.sealed == nil {
		return "", true
	}
	k, err := s.open(r.sealed)
	if err != nil {
		s.logger.WarnContext(ctx, "ai: the API key of the AI provider cannot be decrypted, so the AI is off; was core.key replaced? Enter the key again under Verwaltung → Verein → KI or with `vos-core ai set`")
		return "", false
	}
	return k, true
}

// Get returns the settings without the API key; ok is false if none are
// set up.
func (s *Service) Get(ctx context.Context) (Settings, bool, error) {
	r, err := load(ctx, s.st.DB())
	if errors.Is(err, errNotConfigured) {
		return Settings{}, false, nil
	}
	if err != nil {
		return Settings{}, false, err
	}
	if r.sealed != nil {
		if _, err := s.open(r.sealed); err != nil {
			r.KeyUnreadable = true
		}
	}
	return r.Settings, true, nil
}

// Set validates in and replaces the setup with it. It writes one audit
// entry ActionSettingsSet with kind, host, model, country, tasks and
// whether a key is set, never the key.
func (s *Service) Set(ctx context.Context, by audit.Actor, in Input) (Settings, error) {
	in, err := s.validate(ctx, in)
	if err != nil {
		return Settings{}, err
	}
	var sealed []byte
	if in.APIKey != "" {
		sealed = s.seal(in.APIKey)
	}
	tasks, err := json.Marshal(in.Tasks)
	if err != nil {
		return Settings{}, fmt.Errorf("ai: tasks: %w", err)
	}
	now := s.now().UTC().Truncate(time.Second)
	out := Settings{Kind: in.Kind, BaseURL: in.BaseURL, Model: in.Model, Tasks: in.Tasks,
		Country: in.Country, Recipient: in.Recipient, Safeguard: in.Safeguard, ProcessorContract: in.ProcessorContract, UpdatedAt: now}
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		if in.KeepAPIKey {
			old, err := load(ctx, tx)
			switch {
			case errors.Is(err, errNotConfigured):
			case err != nil:
				return err
			case old.sealed != nil && (origin(old.BaseURL) == "" || origin(old.BaseURL) != origin(in.BaseURL)):
				return &ValidationError{Fields: map[string]string{"api_key": CodeRehost}}
			case old.sealed != nil:
				sealed = old.sealed
				_, err := s.open(sealed)
				out.KeyUnreadable = err != nil
			}
		}
		out.APIKeySet = sealed != nil
		if _, err := tx.ExecContext(ctx, `INSERT INTO ai_settings
			(id, kind, base_url, model, api_key_enc, tasks, country, recipient, safeguard, processor_contract, updated_at)
			VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, base_url = excluded.base_url, model = excluded.model,
				api_key_enc = excluded.api_key_enc, tasks = excluded.tasks, country = excluded.country, recipient = excluded.recipient,
				safeguard = excluded.safeguard, processor_contract = excluded.processor_contract, updated_at = excluded.updated_at`,
			in.Kind, in.BaseURL, in.Model, sealed, string(tasks), in.Country, in.Recipient, in.Safeguard, boolInt(in.ProcessorContract), now.Format(time.RFC3339)); err != nil {
			return fmt.Errorf("ai: set: %w", err)
		}
		_, err := s.log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionSettingsSet, Target: target, Details: settingsDetails(out)})
		return err
	})
	if err != nil {
		return Settings{}, err
	}
	return out, nil
}

// Remove deletes the setup with the key at once: the AI is off. ok is
// false if there was none; then it writes no audit entry.
func (s *Service) Remove(ctx context.Context, by audit.Actor) (ok bool, err error) {
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		old, err := load(ctx, tx)
		if errors.Is(err, errNotConfigured) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM ai_settings WHERE id = 1`); err != nil {
			return fmt.Errorf("ai: remove: %w", err)
		}
		ok = true
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionSettingsRemove, Target: target, Details: settingsDetails(old.Settings)})
		return err
	})
	return ok, err
}

var target = audit.Target{Type: "ai", ID: "ai"}

func settingsDetails(st Settings) map[string]string {
	key := "no"
	if st.APIKeySet {
		key = "yes"
	}
	return map[string]string{
		"kind":    st.Kind,
		"host":    truncate(st.Host(), audit.MaxDetailValue),
		"model":   truncate(st.Model, audit.MaxDetailValue),
		"country": st.Country,
		"tasks":   truncate(strings.Join(st.Tasks, ","), audit.MaxDetailValue),
		"api_key": key,
	}
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func hasControl(s string) bool {
	return !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl)
}

// validate normalizes in and checks every field, the address rule
// included.
func (s *Service) validate(ctx context.Context, in Input) (Input, error) {
	fields := map[string]string{}
	in.Kind = strings.TrimSpace(in.Kind)
	if in.Kind == "" {
		in.Kind = KindOpenAI
	}
	if !slices.Contains(Kinds, in.Kind) {
		fields["kind"] = CodeUnknown
	}
	in.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	// The table only takes a lower-case scheme.
	if scheme, rest, ok := strings.Cut(in.BaseURL, "://"); ok {
		in.BaseURL = asciiLower(scheme) + "://" + rest
	}
	if code := s.baseURLCode(ctx, in.BaseURL); code != "" {
		fields["base_url"] = code
	}
	in.Model = strings.TrimSpace(in.Model)
	switch {
	case in.Model == "":
		fields["model"] = CodeRequired
	case utf8.RuneCountInString(in.Model) > MaxModelLen:
		fields["model"] = CodeTooLong
	case hasControl(in.Model):
		fields["model"] = CodeInvalidChars
	}
	switch {
	case in.KeepAPIKey && in.APIKey != "":
		fields["api_key"] = CodeInvalid
	case len(in.APIKey) > MaxAPIKeyLen:
		fields["api_key"] = CodeTooLong
	case hasControl(in.APIKey):
		fields["api_key"] = CodeInvalidChars
	}
	var tasks []string
	for _, t := range in.Tasks {
		t = strings.TrimSpace(t)
		switch {
		case t == "":
		case taskByID(t) == nil:
			fields["tasks"] = CodeUnknown
		case !slices.Contains(tasks, t):
			tasks = append(tasks, t)
		}
	}
	if len(tasks) == 0 && fields["tasks"] == "" {
		fields["tasks"] = CodeRequired
	}
	in.Tasks = tasks
	in.Country = strings.TrimSpace(in.Country)
	if in.Country != CountryLocal {
		in.Country = strings.ToUpper(in.Country)
	}
	switch {
	case in.Country == "":
		fields["country"] = CodeRequired
	case in.Country != CountryLocal && !countryPattern.MatchString(in.Country):
		fields["country"] = CodeInvalid
	case in.Country == CountryLocal && fields["base_url"] == "":
		// The record lists no third party for local; so the host must be
		// one plain http could reach, loopback or private. baseURLCode
		// has checked it already for http.
		if u, err := url.Parse(in.BaseURL); err != nil || (u.Scheme != "http" && s.checkPlainHost(ctx, u.Hostname()) != nil) {
			fields["country"] = CodeLocalPublic
		}
	}
	in.Recipient = strings.TrimSpace(in.Recipient)
	switch {
	case utf8.RuneCountInString(in.Recipient) > MaxRecipientLen:
		fields["recipient"] = CodeTooLong
	case hasControl(in.Recipient):
		fields["recipient"] = CodeInvalidChars
	}
	switch {
	case in.Safeguard != "" && in.Safeguard != SafeguardAdequacy && in.Safeguard != SafeguardSCC:
		fields["safeguard"] = CodeInvalid
	case fields["country"] != "":
	case ThirdCountry(in.Country) && in.Safeguard == "":
		fields["safeguard"] = CodeNeedSafeguard
	case !ThirdCountry(in.Country) && in.Safeguard != "":
		fields["safeguard"] = CodeNoThirdCountry
	}
	if len(fields) > 0 {
		return Input{}, &ValidationError{Fields: fields}
	}
	return in, nil
}

// origin is scheme, host and port of a base URL that passed baseURLCode,
// with the port of the scheme when it has none, or "" if raw does not
// parse or its host is not ASCII. Only ASCII letters are folded:
// strings.ToLower maps U+0130 to "i", while the transport dials such a
// host as punycode, a different name.
func origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || !isASCII(u.Hostname()) {
		return ""
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	return asciiLower(u.Scheme) + "://" + net.JoinHostPort(asciiLower(u.Hostname()), port)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// hostASCII reports whether the host of a stored base URL is ASCII. A
// setup saved before that rule (by `vos-core ai set`) may have another
// one; it is not used until it is set again.
func hostASCII(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && isASCII(u.Hostname())
}

// baseURLCode checks the base URL: http or https, an ASCII host (an
// international name as punycode xn--…), no user, query or fragment.
// Plain http needs a host whose addresses are all loopback or private.
func (s *Service) baseURLCode(ctx context.Context, raw string) string {
	switch {
	case raw == "":
		return CodeRequired
	case len(raw) > MaxBaseURLLen:
		return CodeTooLong
	case hasControl(raw) || strings.ContainsAny(raw, " \\"):
		return CodeInvalidChars
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return CodeInvalid
	}
	if !isASCII(u.Hostname()) {
		return CodeInvalidChars
	}
	if u.Scheme == "http" {
		if err := s.checkPlainHost(ctx, u.Hostname()); err != nil {
			return CodePlainHTTP
		}
	}
	return ""
}
