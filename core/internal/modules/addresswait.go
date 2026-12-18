package modules

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/certs"
)

// TLS modes of the core as Options.TLS names them (config.TLSACME and
// config.TLSOff).
const (
	TLSACME = "acme"
	TLSOff  = "off"
)

// States of the address of a module (GET Prefix/{id}/address).
const (
	// AddressReady: the page of the module can be opened.
	AddressReady = "ready"
	// AddressWaiting: the core has not got the certificate of its host yet.
	AddressWaiting = "waiting"
	// AddressPaused: ordering the certificate is paused (docs/tls.md).
	AddressPaused = "paused"
)

type addressJSON struct {
	TLS   string `json:"tls"`
	State string `json:"state"`
}

// addressWait reports whether a new module address has to wait for its
// certificate: only with tls "acme".
func (h *Handler) addressWait() bool { return h.opts.TLS == TLSACME }

// moduleAddress answers GET Prefix/{id}/address: whether the page of a
// registered module can be opened yet. It names neither host nor reason
// nor times; the domain page shows them for core.system.read.
func (h *Handler) moduleAddress(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	id := r.PathValue("id")
	registered, err := h.opts.Registered(r.Context())
	if err != nil {
		h.log.ErrorContext(r.Context(), "modules api: listing the registered modules failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if !slices.ContainsFunc(registered, func(m Registered) bool { return m.ID == id }) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	tls := TLSOff
	if h.addressWait() {
		tls = TLSACME
	}
	state, err := h.moduleAddressState(r.Context(), id)
	if err != nil {
		h.log.ErrorContext(r.Context(), "modules api: reading the certificate of a module address failed", "module", id, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, addressJSON{TLS: tls, State: state})
}

// moduleAddressState is the state of the address of module id.
func (h *Handler) moduleAddressState(ctx context.Context, id string) (string, error) {
	if !h.addressWait() || h.opts.CertState == nil {
		return AddressReady, nil
	}
	base, ok := h.opts.URLs()[id]
	if !ok || base == "" {
		return AddressReady, nil
	}
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" {
		// The ingress made the address; one it cannot parse has no
		// certificate to wait for.
		return AddressReady, nil
	}
	// tls_hosts keeps host names lowercased without trailing dot.
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	s, known, err := h.opts.CertState(ctx, host)
	switch {
	case err != nil:
		return "", err
	case known && h.opts.Now().Before(s.NotAfter):
		// A paused host still serves its certificate.
		return AddressReady, nil
	case known && s.State == certs.StatePaused:
		return AddressPaused, nil
	}
	return AddressWaiting, nil
}
