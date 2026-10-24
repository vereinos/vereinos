package certs

// Hints are short plain-language texts for the reason codes: what is wrong
// and what to do. `vos-core tls status` prints them under the table; the
// setup step "Domain" of the web UI has the same codes with the same
// meaning in its i18n texts (domain.reasons.<code>; a test compares the
// lists), so a code means the same everywhere. docs/tls.md#fehlersuche
// has the long form.
var Hints = map[string]string{
	ReasonDNSMissing:        "The host has no A or AAAA record. Create it at your DNS provider (module hosts need the wildcard record *.<domain of public_url>); check with: dig +short <host> A and AAAA.",
	ReasonDNSOtherHost:      "An address of the host leads to another server, or the server there answers with something else (e.g. a parking page of the provider). Often an old AAAA record: every address from dig +short must belong to this server.",
	ReasonPort80Unreachable: "Nothing answers on port 80. Open port 80 (TCP) in the firewall, also in the panel of your hosting provider; ss -ltnp 'sport = :80' shows which program listens.",
	ReasonTimeout:           "DNS or port 80 did not answer in time. Does a firewall drop packets? Some providers do not let a server reach its own public address (hairpin NAT); then only the self-test fails.",
	ReasonStagingFailed:     "Let's Encrypt (trial at staging) could not reach port 80 from outside: firewall of the provider, IPv6 without route, or a CAA record that does not allow letsencrypt.org.",
	ReasonACMEFailed:        "Let's Encrypt refused the order although the self-test passed. Common causes: a CAA record (DNS record naming who may issue certificates) without letsencrypt.org, a rate limit of Let's Encrypt, a wrong server clock, or port 80 blocked from outside only.",
	ReasonStoreFailed:       "The certificate or account could not be stored in core.db. Check free disk space and the rights of the data directory.",
	ReasonNotPublic:         "The host resolves to an address that cannot be reached from the internet (private, loopback, link-local or carrier-grade NAT), so nothing was probed. Fix the A/AAAA record at your DNS provider; if the address is 127.0.1.1 or another local one, look for the name in /etc/hosts of this server.",
	ReasonBudget:            "Many orders in a short time; this protects the limits of Let's Encrypt. Nothing to do: the core tries again by itself when the time in NEXT ATTEMPT has come.",
}

// HintPaused is the hint for a paused host, after the hint of its reason.
const HintPaused = "Paused: no automatic attempt any more. Fix the cause first, then run: sudo -u vereinos vos-core tls retry <host>"

// HintFirstAttempt is the hint for a pending host without reason yet.
const HintFirstAttempt = "Waiting for the first attempt of the running core (within a minute)."
