package ropa

import (
	"github.com/vereinos/vereinos/core/internal/i18n"
	"github.com/vereinos/vereinos/core/internal/records"
)

// HelpPath is the help page on the register, named at the end of the
// measures.
const HelpPath = "/hilfe/verarbeitungsverzeichnis"

// tomKeys name the measures of the core under ropa.core_toms in the locale
// files, in their order in the register.
var tomKeys = []string{"transport", "signin", "rights", "audit", "backup", "containers", "retention", "help"}

// toms are the technical and organisational measures of the core (Art. 32
// GDPR, Art. 30(1)(g)), one short paragraph each. They describe what the
// core does in every installation; what the club does on top (locks,
// training, contracts) it adds itself.
var toms = coreTOMs()

func coreTOMs() []records.Text {
	vars := map[string]string{"help": HelpPath}
	out := make([]records.Text, len(tomKeys))
	for i, k := range tomKeys {
		key := "ropa.core_toms." + k
		out[i] = records.Text{De: i18n.T("de", key, vars), En: i18n.T("en", key, vars)}
	}
	return out
}
