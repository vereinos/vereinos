package stand

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
)

// Ranges of the keys of TransportableConfig, as the configuration of the
// core checks them at start (docs/konfiguration.md). A test in package
// config keeps them equal to the bounds there.
const (
	MinRetentionYears = 0
	MaxRetentionYears = 10
	MinInboxQuotaMB   = 1
	MaxInboxQuotaMB   = 1 << 20
)

const (
	keyRetention = "member_retention_years"
	keyQuota     = "inbox_quota_mb"
)

// ConfigRange is a key of TransportableConfig with the whole numbers it
// takes.
type ConfigRange struct {
	Key      string
	Min, Max int
}

// transportable are the keys a transport carries as config_set; every
// other key is an instance value and only a note.
var transportable = map[string]ConfigRange{
	keyRetention: {keyRetention, MinRetentionYears, MaxRetentionYears},
	keyQuota:     {keyQuota, MinInboxQuotaMB, MaxInboxQuotaMB},
}

// TransportableConfig returns the configuration keys a transport carries
// as a step config_set, sorted by key: neither secret nor bound to the
// instance (decision of 2026-11-11, docs/stand.md).
func TransportableConfig() []ConfigRange {
	out := make([]ConfigRange, 0, len(transportable))
	for _, r := range transportable {
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b ConfigRange) int { return cmp.Compare(a.Key, b.Key) })
	return out
}

// decimalPattern is a whole number without sign and leading zeros, at
// most 9 digits, so Atoi cannot fail; a value that matches is safe in a
// command line.
var decimalPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})$`)

// ConfigValue parses v as the value of key: ok only for a key of
// TransportableConfig and a whole number in its range, written without
// sign, leading zeros or other characters.
func ConfigValue(key, v string) (n int, ok bool) {
	r, known := transportable[key]
	if !known || !decimalPattern.MatchString(v) {
		return 0, false
	}
	n, _ = strconv.Atoi(v)
	if n < r.Min || n > r.Max {
		return 0, false
	}
	return n, true
}
