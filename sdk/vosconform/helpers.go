package vosconform

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// Helpers is the contract of the helper directory a module reads from the
// core (GET /api/v1/module/helpers, sdk/kern-erreichen.md).
const Helpers = "vos-helpers.v1"

// ValidateHelpers checks an answer of the helper directory against
// Helpers, and that every pair host – sub appears once and in order
// (host, then sub). A module tests with it that it reads the directory as
// the core writes it, for example from a recorded answer. Like Validate,
// the error never holds a value of body.
func ValidateHelpers(body []byte) error {
	if err := Validate(Helpers, body); err != nil {
		return err
	}
	var d struct {
		Helpers []struct{ Host, Sub string }
	}
	if err := json.Unmarshal(body, &d); err != nil {
		return fmt.Errorf("%s: %w", Helpers, err)
	}
	for i := 1; i < len(d.Helpers); i++ {
		a, b := d.Helpers[i-1], d.Helpers[i]
		switch {
		case a.Host == b.Host && a.Sub == b.Sub:
			return fmt.Errorf("%s: $.helpers[%d]: the pair appears twice", Helpers, i)
		case a.Host > b.Host || a.Host == b.Host && a.Sub > b.Sub:
			return fmt.Errorf("%s: $.helpers[%d]: not sorted by host, then sub", Helpers, i)
		}
	}
	return nil
}

// CheckGuestRights checks provides.guest_rights of a module manifest
// (sdk/pflicht-endpunkte.md, "Gast-Rechte"): every guest right is in
// provides.rights, each once, at most 8, and at least one right of
// provides.rights stays outside. A manifest without guest rights passes.
// vos module validate checks the same; this lets a module test it
// without the core.
func CheckGuestRights(manifest []byte) error {
	var m struct {
		Provides struct {
			Rights      []string  `json:"rights"`
			GuestRights *[]string `json:"guest_rights"`
		} `json:"provides"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		return fmt.Errorf("guest_rights: manifest: %w", err)
	}
	if m.Provides.GuestRights == nil {
		return nil
	}
	g := *m.Provides.GuestRights
	var errs []error
	if len(g) == 0 || len(g) > 8 {
		errs = append(errs, fmt.Errorf("provides.guest_rights: 1–8 rights, got %d", len(g)))
	}
	seen := map[string]bool{}
	for _, r := range g {
		switch {
		case !slices.Contains(m.Provides.Rights, r):
			errs = append(errs, fmt.Errorf("provides.guest_rights: %q is not in provides.rights", r))
		case seen[r]:
			errs = append(errs, fmt.Errorf("provides.guest_rights: %q is listed twice", r))
		}
		seen[r] = true
	}
	if len(g) > 0 && !slices.ContainsFunc(m.Provides.Rights, func(r string) bool { return !seen[r] }) {
		errs = append(errs, errors.New("provides.guest_rights: at least one right of provides.rights must stay outside"))
	}
	return errors.Join(errs...)
}
