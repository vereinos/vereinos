package modcall

import (
	"testing"

	"codeberg.org/oerm/vereinos/sdk/vosconform"
	"codeberg.org/oerm/vereinos/sdk/vosconform/conformtest"
)

func TestSetupLimits(t *testing.T) {
	if SetupPath != conformtest.SetupPath || MaxSetupAnswer != vosconform.MaxSetupAnswer {
		t.Fatalf("SetupPath %q, MaxSetupAnswer %d; the SDK says %q, %d", SetupPath, MaxSetupAnswer, conformtest.SetupPath, vosconform.MaxSetupAnswer)
	}
}
