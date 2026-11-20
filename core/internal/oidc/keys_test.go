package oidc

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestModuleDataKey(t *testing.T) {
	coreKey := make([]byte, keySize)
	for i := range coreKey {
		coreKey[i] = byte(i)
	}
	// Computed independently: HKDF-SHA256(core.key, no salt,
	// "vereinos module data v1" ‖ 0x00 ‖ "beitraege"), 32 bytes.
	const golden = "cb1483b1129ed60f49a07925dc73b19be61e130ade765102064a4e02bb10c976"
	tests := []struct {
		name    string
		key     []byte
		id      string
		want    string
		wantErr bool
	}{
		{name: "golden", key: coreKey, id: "beitraege", want: golden},
		{name: "short core key", key: coreKey[:31], id: "beitraege", wantErr: true},
		{name: "long core key", key: append(bytes.Clone(coreKey), 0), id: "beitraege", wantErr: true},
		{name: "no core key", id: "beitraege", wantErr: true},
		{name: "invalid id", key: coreKey, id: "Beitraege", wantErr: true},
		{name: "id with nul", key: coreKey, id: "a\x00b", wantErr: true},
		{name: "empty id", key: coreKey, id: "", wantErr: true},
		{name: "reserved id", key: coreKey, id: "core", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ModuleDataKey(tc.key, tc.id)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ModuleDataKey: want an error, got %x", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 32 {
				t.Fatalf("len = %d, want 32", len(got))
			}
			if tc.want != "" && hex.EncodeToString(got) != tc.want {
				t.Fatalf("ModuleDataKey = %x, want %s", got, tc.want)
			}
		})
	}
}

func TestModuleDataKeyDiffers(t *testing.T) {
	coreKey := bytes.Repeat([]byte{7}, keySize)
	a, err := ModuleDataKey(coreKey, "beitraege")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ModuleDataKey(coreKey, "imkerei")
	if err != nil {
		t.Fatal(err)
	}
	again, err := ModuleDataKey(coreKey, "beitraege")
	if err != nil {
		t.Fatal(err)
	}
	other, err := ModuleDataKey(bytes.Repeat([]byte{8}, keySize), "beitraege")
	if err != nil {
		t.Fatal(err)
	}
	pw, err := deriveKey(coreKey, pairwiseInfo)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := deriveKey(coreKey, signingKeyInfo)
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case !bytes.Equal(a, again):
		t.Error("the same core key and ID give different keys")
	case bytes.Equal(a, b):
		t.Error("two modules get the same key")
	case bytes.Equal(a, other):
		t.Error("two core keys give the same module key")
	case bytes.Equal(a, pw), bytes.Equal(a, sig):
		t.Error("the module key equals the pairwise or signing key")
	}
}
