package config

import (
	"errors"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/vereinos/vereinos/core/internal/stand"
)

// The keys a transport carries (stand.TransportableConfig) have their
// bounds as constants in stand, which does not import config; this test
// keeps them equal to the validation here.
func TestTransportableConfigBounds(t *testing.T) {
	if stand.MaxRetentionYears != maxRetentionYears || stand.MaxInboxQuotaMB != maxInboxQuotaMB {
		t.Fatalf("stand: %d, %d; config: %d, %d", stand.MaxRetentionYears, stand.MaxInboxQuotaMB, maxRetentionYears, maxInboxQuotaMB)
	}
	for _, r := range stand.TransportableConfig() {
		t.Run(r.Key, func(t *testing.T) {
			if k, ok := editKeys[r.Key]; !ok || k.kind != kindInt {
				t.Fatalf("%s is no whole-number key of the configuration file", r.Key)
			}
			for v, valid := range map[int]bool{r.Min - 1: false, r.Min: true, r.Max: true, r.Max + 1: false} {
				path := filepath.Join(t.TempDir(), "core.json")
				_, err := Set(path, r.Key, strconv.Itoa(v))
				var invalid *InvalidError
				if valid && err != nil || !valid && !errors.As(err, &invalid) {
					t.Errorf("Set %s %d: %v", r.Key, v, err)
				}
			}
		})
	}
}
