package modcall

import (
	"testing"

	"github.com/vereinos/vereinos/sdk/vosconform"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

func TestSetupLimits(t *testing.T) {
	if SetupPath != conformtest.SetupPath || MaxSetupAnswer != vosconform.MaxSetupAnswer {
		t.Fatalf("SetupPath %q, MaxSetupAnswer %d; the SDK says %q, %d", SetupPath, MaxSetupAnswer, conformtest.SetupPath, vosconform.MaxSetupAnswer)
	}
}
