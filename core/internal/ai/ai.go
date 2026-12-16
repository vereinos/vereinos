// Package ai is the one place where the core calls AI models
// (docs/datenschutz/ki.md). Callers ask for a task, never for a model:
// the tasks are fixed in code, build their input from types, pseudonymize
// it and check the answer strictly. The provider behind them is set up by
// the administration on the server (`vos-core ai set`) or in the UI with
// access.AIManage (http.go); without a setup,
// or for a task it does not allow, nothing leaves the server. Every call
// writes one audit entry with numbers only, never prompt, answer or
// values. Inputs and outputs are not stored. Modules do not see this
// package.
package ai

import (
	"cmp"
	"context"
	"crypto/cipher"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/ai/pseudo"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Limits of a call; Options replaces them in tests.
const (
	// CallTimeout is how long one call may take; a small model under
	// llama.cpp on a CPU is slow.
	CallTimeout = 60 * time.Second
	// MaxRequest is the most bytes of a request body.
	MaxRequest = 32 << 10
	// MaxResponse is the most bytes of a response body.
	MaxResponse = 64 << 10
	// MaxParallel is how many calls may run at once; one more gets ErrBusy
	// at once.
	MaxParallel = 2
)

var (
	// ErrDisabled means no provider is set up, the task is not allowed,
	// or the API key cannot be decrypted. Nothing was sent.
	ErrDisabled = errors.New("ai: disabled")
	// ErrProvider means the provider could not be reached or answered with
	// an error status. Its message is not passed on.
	ErrProvider = errors.New("ai: provider error")
	// ErrTimeout means the provider did not answer within the time limit.
	ErrTimeout = errors.New("ai: timeout")
	// ErrInvalidAnswer means the answer did not pass the check of the task.
	ErrInvalidAnswer = errors.New("ai: invalid answer")
	// ErrTooLarge means request or answer exceed their limit.
	ErrTooLarge = errors.New("ai: too large")
	// ErrBusy means MaxParallel calls are running. Nothing was sent.
	ErrBusy = errors.New("ai: busy")
	// ErrHostNotASCII means the stored base URL has a host that is not
	// ASCII; it wraps ErrDisabled. Nothing was sent.
	ErrHostNotASCII = fmt.Errorf("%w: the host of the base URL is not ASCII", ErrDisabled)
	// ErrInvalidInput means the caller gave an input the task cannot take.
	// Nothing was sent.
	ErrInvalidInput = errors.New("ai: invalid input")
)

// Outcomes in the audit entry ActionCall.
const (
	OutcomeOK            = "ok"
	OutcomeTimeout       = "timeout"
	OutcomeProviderError = "provider_error"
	OutcomeInvalid       = "invalid"
	OutcomeTooLarge      = "too_large"
	OutcomeBusy          = "busy"
)

// Options configures a Service.
type Options struct {
	// Key is the core key (KeySize bytes, core.key). Required.
	Key []byte
	// Logger receives warnings without any content; nil means
	// slog.Default().
	Logger *slog.Logger
	// Now is the clock of the settings; nil means time.Now.
	Now func() time.Time
	// Timeout, MaxRequest, MaxResponse and MaxParallel replace the limits
	// of the same name when set (tests).
	Timeout                              time.Duration
	MaxRequest, MaxResponse, MaxParallel int
}

// Service runs the tasks and keeps the setup. It is safe for concurrent
// use.
type Service struct {
	st     *store.Store
	log    *audit.Log
	aead   cipher.AEAD
	logger *slog.Logger
	now    func() time.Time

	timeout                 time.Duration
	maxRequest, maxResponse int
	slots                   chan struct{}

	// lookup resolves the host of a plain http URL when it is set.
	lookup func(ctx context.Context, network, host string) ([]netip.Addr, error)
	// dialHook sees every connection before it is made (tests).
	dialHook func(network, addr string)
}

// New returns a Service on st that records setups and calls in log.
func New(st *store.Store, log *audit.Log, opts Options) (*Service, error) {
	if st == nil || log == nil {
		return nil, errors.New("ai: service needs a store and an audit log")
	}
	aead, err := deriveCipher(opts.Key)
	if err != nil {
		return nil, err
	}
	s := &Service{st: st, log: log, aead: aead, logger: opts.Logger, now: opts.Now,
		timeout:     cmp.Or(opts.Timeout, CallTimeout),
		maxRequest:  cmp.Or(opts.MaxRequest, MaxRequest),
		maxResponse: cmp.Or(opts.MaxResponse, MaxResponse),
		slots:       make(chan struct{}, cmp.Or(opts.MaxParallel, MaxParallel)),
		lookup:      net.DefaultResolver.LookupNetIP,
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	if s.now == nil {
		s.now = time.Now
	}
	return s, nil
}

// Run runs the task with the input the task takes (for TaskImportMapping
// a MappingInput) and returns its checked output (a clubimport.Mapping).
// The output is a suggestion only; nothing is stored.
func (s *Service) Run(ctx context.Context, by audit.Actor, taskID string, input any) (any, error) {
	t := taskByID(taskID)
	if t == nil {
		return nil, ErrDisabled
	}
	r, key, err := s.ready(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(r.Tasks, taskID) {
		return nil, ErrDisabled
	}
	out, _, err := s.call(ctx, by, t, r, key, input)
	return out, err
}

// Allowed reports whether a call of the task would go out: a provider is
// set up, its API key can be decrypted and it allows the task. It sends
// nothing and audits nothing.
func (s *Service) Allowed(ctx context.Context, taskID string) bool {
	if taskByID(taskID) == nil {
		return false
	}
	r, _, err := s.ready(ctx)
	return err == nil && slices.Contains(r.Tasks, taskID)
}

// TestResult is the outcome of Test.
type TestResult struct {
	// Model is the model that answered, as the provider names it, else
	// the model set up.
	Model    string
	Duration time.Duration
}

// Test sends a fixed text without personal data to the provider set up,
// whatever tasks it allows, and checks that it answers with JSON. It is
// audited like any call, with the task "test".
func (s *Service) Test(ctx context.Context, by audit.Actor) (TestResult, error) {
	r, key, err := s.ready(ctx)
	if err != nil {
		return TestResult{}, err
	}
	start := time.Now()
	_, ans, err := s.call(ctx, by, testTask, r, key, nil)
	res := TestResult{Model: cmp.Or(ans.model, r.Model), Duration: time.Since(start)}
	return res, err
}

// ready loads the setup and decrypts the API key; ErrDisabled without a
// setup or with a key that cannot be decrypted, ErrHostNotASCII for a
// host that is not ASCII.
func (s *Service) ready(ctx context.Context) (stored, string, error) {
	r, err := load(ctx, s.st.DB())
	if errors.Is(err, errNotConfigured) {
		return stored{}, "", ErrDisabled
	}
	if err != nil {
		return stored{}, "", err
	}
	if !hostASCII(r.BaseURL) {
		s.logger.WarnContext(ctx, "ai: the base URL of the AI provider has a host that is not ASCII, so the AI is off; set it again with the name as punycode (xn--…) under Verwaltung → Verein → KI or with `vos-core ai set`")
		return stored{}, "", ErrHostNotASCII
	}
	key, ok := s.apiKey(ctx, r)
	if !ok {
		return stored{}, "", ErrDisabled
	}
	return r, key, nil
}

// call runs one task against the provider of r and writes its audit entry.
func (s *Service) call(ctx context.Context, by audit.Actor, t *task, r stored, key string, input any) (any, answer, error) {
	var known []string
	if t.known != nil {
		known = t.known(input)
	}
	ps := pseudo.New(known...)
	p, err := t.prompt(input, ps)
	if err != nil {
		return nil, answer{}, err
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		if aerr := s.audit(ctx, by, t.id, r.Kind, OutcomeBusy, 0, traffic{}, ps.Count()); aerr != nil {
			return nil, answer{}, aerr
		}
		return nil, answer{}, ErrBusy
	}
	start := time.Now()
	cctx, cancel := context.WithTimeout(ctx, s.timeout)
	ans, tr, err := s.provider(r, key).complete(cctx, p)
	cancel()
	var out any
	if err == nil {
		out, err = t.parse(ans.content, input, ps)
	}
	if aerr := s.audit(ctx, by, t.id, r.Kind, outcome(err), time.Since(start), tr, ps.Count()); aerr != nil {
		return nil, answer{}, aerr
	}
	if err != nil {
		return nil, ans, err
	}
	return out, ans, nil
}

func (s *Service) provider(r stored, key string) provider {
	return &openAI{
		baseURL: r.BaseURL, model: r.Model, apiKey: key,
		client:     s.newClient(privateOnly(r)),
		maxRequest: s.maxRequest, maxResponse: s.maxResponse,
	}
}

// privateOnly reports whether a call may only connect to loopback or
// private addresses: anything but https, and country local, whose record
// names no third party, also over https.
func privateOnly(r stored) bool {
	return r.Country == CountryLocal || !strings.HasPrefix(strings.ToLower(r.BaseURL), "https://")
}

func outcome(err error) string {
	switch {
	case err == nil:
		return OutcomeOK
	case errors.Is(err, ErrTimeout):
		return OutcomeTimeout
	case errors.Is(err, ErrTooLarge):
		return OutcomeTooLarge
	case errors.Is(err, ErrInvalidAnswer):
		return OutcomeInvalid
	case errors.Is(err, ErrBusy):
		return OutcomeBusy
	}
	return OutcomeProviderError
}

// audit writes the entry ActionCall: numbers and codes only. The call has
// happened by then; if the entry cannot be written, the result is
// withheld.
func (s *Service) audit(ctx context.Context, by audit.Actor, taskID, kind, outcome string, d time.Duration, tr traffic, pseudonyms int) error {
	_, err := s.log.Append(context.WithoutCancel(ctx), audit.Entry{
		Actor:  by,
		Action: ActionCall,
		Target: audit.Target{Type: "ai_task", ID: taskID},
		Details: map[string]string{
			"task":        taskID,
			"kind":        kind,
			"outcome":     outcome,
			"duration_ms": strconv.FormatInt(d.Milliseconds(), 10),
			"bytes_out":   strconv.Itoa(tr.out),
			"bytes_in":    strconv.Itoa(tr.in),
			"pseudonyms":  strconv.Itoa(pseudonyms),
		},
	})
	if err != nil {
		return fmt.Errorf("ai: audit: %w", err)
	}
	return nil
}
