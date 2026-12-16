// Package ropa builds the record of processing activities (Art. 30 GDPR,
// docs/datenschutz/verzeichnis.md): the records of the core, the part of
// every installed module from its /vos/records and the technical and
// organisational measures of the core. Only the details of the controller
// are stored (ControllerService); every call asks the modules anew, calls
// at the same time share one round. A module that does not answer, or
// answers outside the contract, is named with its status instead of being
// left out.
package ropa

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/records"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// Status of the part of a module.
const (
	StatusOK          = "ok"
	StatusUnreachable = "unreachable"
	StatusInvalid     = "invalid"
	StatusTooLarge    = "too_large"
)

// Limits of Build.
const (
	// ModuleTimeout is how long one module may take.
	ModuleTimeout = 10 * time.Second
	// TotalTimeout is how long all modules together may take; modules not
	// asked by then are unreachable.
	TotalTimeout = 30 * time.Second
	// Parallel is how many modules are asked at once.
	Parallel = 4
)

// Languages are the languages of the register; the first is the default.
var Languages = []string{"de", "en"}

// Module is an installed module as the module management knows it.
type Module struct {
	ID   string
	Name map[string]string
	// Upstream is where the core reaches it, "" if nowhere.
	Upstream string
}

// Caller calls the endpoints /vos/* of a module (modcall.Client).
type Caller interface {
	Do(ctx context.Context, req modcall.Request) (*modcall.Response, error)
}

// Options configures New.
type Options struct {
	// Modules lists every installed module, also stopped ones.
	Modules func(ctx context.Context) ([]Module, error)
	Caller  Caller
	// ClubName is the name of the club, an organisational datum.
	ClubName func(ctx context.Context) (string, error)
	// Controller returns the other details of the controller
	// (ControllerService.Get).
	Controller func(ctx context.Context) (ControllerSettings, error)
	// AI returns the record of the AI gateway from its setup (ai.Service.
	// Record); ok false or a nil AI keep the record of records.Core.
	AI func(ctx context.Context) (rec records.Record, ok bool, err error)
	// MemberFields returns the optional member fields the club has turned
	// on (members.Service.Fields); their records follow the record
	// "members". Nil shows none.
	MemberFields func(ctx context.Context) ([]string, error)
	// MailModules returns the installed modules with core.mail.send and
	// the names of their kinds of mail; the record of module mail names
	// them. Nil names none.
	MailModules func(ctx context.Context) ([]records.MailModule, error)
	// CatalogSubscriptions reports whether the club subscribed to the
	// module catalog of another publisher; then the register has the
	// record records.CatalogFetch. Nil means none.
	CatalogSubscriptions func(ctx context.Context) (bool, error)
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
	// Logger gets failures with module IDs only; nil discards them.
	Logger *slog.Logger
	// ModuleTimeout and TotalTimeout replace the limits of the same name
	// when set (tests).
	ModuleTimeout, TotalTimeout time.Duration
}

// Builder builds registers.
type Builder struct {
	opts                 Options
	now                  func() time.Time
	log                  *slog.Logger
	moduleTimeout, total time.Duration

	// mu guards inflight: the builds running now, per language.
	mu       sync.Mutex
	inflight map[string]*flight
}

// flight is one running build; done closes when reg and err are set.
type flight struct {
	done chan struct{}
	reg  Register
	err  error
}

// New returns a Builder; Modules, Caller, ClubName and Controller are
// required.
func New(opts Options) (*Builder, error) {
	if opts.Modules == nil || opts.Caller == nil || opts.ClubName == nil || opts.Controller == nil {
		return nil, errors.New("ropa: modules, caller, club name and controller are required")
	}
	b := &Builder{opts: opts, now: opts.Now, log: opts.Logger, moduleTimeout: cmp.Or(opts.ModuleTimeout, ModuleTimeout), total: cmp.Or(opts.TotalTimeout, TotalTimeout), inflight: map[string]*flight{}}
	if b.now == nil {
		b.now = time.Now
	}
	if b.log == nil {
		b.log = slog.New(slog.DiscardHandler)
	}
	return b, nil
}

// Register is the record of processing activities.
type Register struct {
	GeneratedAt time.Time `json:"generated_at"`
	// Lang is the language of the names and of the Markdown.
	Lang       string       `json:"lang"`
	Controller Controller   `json:"controller"`
	Core       *records.Doc `json:"core"`
	// Modules are sorted by name.
	Modules []ModulePart   `json:"modules"`
	TOMs    []records.Text `json:"toms"`
}

// Controller is the head of the register (Art. 30(1)(a) GDPR): the name
// of the club and the details kept by ControllerService. An empty text is
// not given; DPOAppointed is null until someone says whether the club has
// a data protection officer.
type Controller struct {
	ClubName       string `json:"club_name"`
	Address        string `json:"address"`
	Representation string `json:"representation"`
	Contact        string `json:"contact"`
	DPOAppointed   *bool  `json:"dpo_appointed"`
	DPOContact     string `json:"dpo_contact"`
	// Missing names what is not given yet, in this order: club_name,
	// address, representation, contact, dpo.
	Missing []string `json:"missing"`
}

// ModulePart is the part of one module.
type ModulePart struct {
	ID string `json:"id"`
	// Name is the name in the language of the register, else the ID.
	Name   string `json:"name"`
	Status string `json:"status"`
	// Contract is the contract of the answer, vos-records.v1 or v2; empty
	// unless Status is StatusOK.
	Contract string `json:"contract,omitempty"`
	// TOMs are the measures of the module on top of the core's; empty
	// unless Status is StatusOK and Contract v2.
	TOMs []records.Text `json:"toms"`
	// Records is empty unless Status is StatusOK.
	Records []records.Record `json:"records"`
}

// Lang returns lang if the register exists in it, else "".
func Lang(lang string) string {
	if slices.Contains(Languages, lang) {
		return lang
	}
	return ""
}

// Build asks every module for its records, within the limits, and returns
// the register in lang (German for an unknown one). Only failing to list
// the modules or to read the club name or the controller is an error.
//
// Calls for the same language while a build runs share it, so many open
// pages ask every module once, not once each. The shared build does not
// end with the first caller's request, only with TotalTimeout; a caller
// whose ctx ends stops waiting with ctx.Err(). The register is shared
// too and must not be changed.
func (b *Builder) Build(ctx context.Context, lang string) (Register, error) {
	lang = cmp.Or(Lang(lang), Languages[0])
	b.mu.Lock()
	f, ok := b.inflight[lang]
	if !ok {
		f = &flight{done: make(chan struct{})}
		b.inflight[lang] = f
		go func() {
			f.reg, f.err = b.build(context.WithoutCancel(ctx), lang)
			b.mu.Lock()
			delete(b.inflight, lang)
			b.mu.Unlock()
			close(f.done)
		}()
	}
	b.mu.Unlock()
	select {
	case <-f.done:
		return f.reg, f.err
	case <-ctx.Done():
		return Register{}, ctx.Err()
	}
}

// build builds the register in lang for Build.
func (b *Builder) build(ctx context.Context, lang string) (Register, error) {
	// Started from the first caller's request but not ended by it, so the
	// limit covers the lookups too.
	ctx, cancel := context.WithTimeout(ctx, b.total)
	defer cancel()
	club, err := b.opts.ClubName(ctx)
	if err != nil {
		return Register{}, fmt.Errorf("ropa: club: %w", err)
	}
	ctrl, err := b.opts.Controller(ctx)
	if err != nil {
		return Register{}, fmt.Errorf("ropa: controller: %w", err)
	}
	core, err := b.core(ctx)
	if err != nil {
		return Register{}, err
	}
	mods, err := b.opts.Modules(ctx)
	if err != nil {
		return Register{}, fmt.Errorf("ropa: modules: %w", err)
	}
	parts := make([]ModulePart, len(mods))
	slots := make(chan struct{}, Parallel)
	var wg sync.WaitGroup
	for i, m := range mods {
		wg.Go(func() {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
			}
			parts[i] = b.module(ctx, m, lang)
		})
	}
	wg.Wait()
	slices.SortFunc(parts, func(a, b ModulePart) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	head := Controller{ClubName: club, Address: ctrl.Address, Representation: ctrl.Representation, Contact: ctrl.Contact,
		DPOAppointed: ctrl.DPOAppointed, DPOContact: ctrl.DPOContact, Missing: missingKeys(club, ctrl)}
	return Register{GeneratedAt: b.now().UTC(), Lang: lang, Controller: head, Core: core, Modules: parts, TOMs: toms}, nil
}

// core returns records.Core with the records of the turned-on member
// fields, the kinds of module mail and, with the setup of the AI gateway,
// its record replaced; records.Core itself is shared and stays.
func (b *Builder) core(ctx context.Context) (*records.Doc, error) {
	doc, err := b.coreAI(ctx)
	if err != nil {
		return nil, err
	}
	if b.opts.MailModules != nil {
		mods, err := b.opts.MailModules(ctx)
		if err != nil {
			return nil, fmt.Errorf("ropa: mail kinds: %w", err)
		}
		doc = records.WithMailKinds(doc, mods)
	}
	if b.opts.CatalogSubscriptions != nil {
		subscribed, err := b.opts.CatalogSubscriptions(ctx)
		if err != nil {
			return nil, fmt.Errorf("ropa: catalog subscriptions: %w", err)
		}
		if subscribed {
			doc = records.WithRecord(doc, records.CatalogFetch)
		}
	}
	if b.opts.MemberFields == nil {
		return doc, nil
	}
	fields, err := b.opts.MemberFields(ctx)
	if err != nil {
		return nil, fmt.Errorf("ropa: member fields: %w", err)
	}
	return records.WithMemberFields(doc, records.MemberFields(fields)), nil
}

// coreAI returns records.Core, or with the setup of the AI gateway a copy
// with its record replaced.
func (b *Builder) coreAI(ctx context.Context) (*records.Doc, error) {
	if b.opts.AI == nil {
		return records.Core, nil
	}
	rec, ok, err := b.opts.AI(ctx)
	if err != nil {
		return nil, fmt.Errorf("ropa: ai: %w", err)
	}
	if !ok {
		return records.Core, nil
	}
	doc := *records.Core
	doc.Records = slices.Clone(records.Core.Records)
	for i := range doc.Records {
		if doc.Records[i].ID == rec.ID {
			doc.Records[i] = rec
		}
	}
	return &doc, nil
}

// module asks one module for its records. Failures go to the log with the
// module ID and the status only, never with the answer.
func (b *Builder) module(ctx context.Context, m Module, lang string) ModulePart {
	p := ModulePart{ID: m.ID, Name: name(m, lang), TOMs: []records.Text{}, Records: []records.Record{}}
	if !manifest.ValidID(m.ID) {
		p.Status = StatusInvalid
		return p
	}
	if m.Upstream == "" || ctx.Err() != nil {
		p.Status = StatusUnreachable
		return p
	}
	ctx, cancel := context.WithTimeout(ctx, b.moduleTimeout)
	defer cancel()
	res, err := b.opts.Caller.Do(ctx, modcall.Request{Module: m.ID, Upstream: m.Upstream, Method: http.MethodGet, Target: modcall.RecordsPath, MaxBody: modcall.MaxRecordsBody})
	switch {
	case errors.Is(err, modcall.ErrTooLarge):
		p.Status = StatusTooLarge
	case err != nil:
		p.Status = StatusUnreachable
	default:
		doc, ok := decode(m.ID, res)
		if !ok {
			p.Status = StatusInvalid
			break
		}
		p.Status, p.Contract = StatusOK, doc.Contract
		if doc.Records != nil {
			p.Records = doc.Records
		}
		if doc.TOMs != nil {
			p.TOMs = doc.TOMs
		}
		return p
	}
	b.log.WarnContext(ctx, "ropa: module part missing", "module", m.ID, "status", p.Status)
	return p
}

// decode checks an answer of /vos/records against the contract it names,
// vos-records.v1 or v2, and the module ID.
func decode(moduleID string, res *modcall.Response) (records.Doc, bool) {
	var doc records.Doc
	if res.Status != http.StatusOK {
		return doc, false
	}
	contract, err := vosconform.RecordsContract(res.Body)
	if err != nil || vosconform.Validate(contract, res.Body) != nil {
		return doc, false
	}
	if json.Unmarshal(res.Body, &doc) != nil || doc.Module != moduleID {
		return doc, false
	}
	return doc, true
}

// name is the name of m in lang, else in the default language, else any,
// else the ID.
func name(m Module, lang string) string {
	if n := strings.TrimSpace(m.Name[lang]); n != "" {
		return n
	}
	if n := strings.TrimSpace(m.Name[Languages[0]]); n != "" {
		return n
	}
	for _, k := range slices.Sorted(maps.Keys(m.Name)) {
		if n := strings.TrimSpace(m.Name[k]); n != "" {
			return n
		}
	}
	return m.ID
}
