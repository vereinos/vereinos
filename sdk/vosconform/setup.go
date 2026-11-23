package vosconform

import (
	"encoding/json"
	"fmt"
)

// Setup is the contract of the answer of the optional endpoint
// GET /vos/setup of a module with provides.setup.
const Setup = "vos-setup.v1"

// Limits of vos-setup.v1.
const (
	// MaxSetupAnswer is the most bytes of an answer.
	MaxSetupAnswer = 4 << 10
	// MaxSetupSteps is the most steps a wizard may report.
	MaxSetupSteps = 20
)

// The states of a setup wizard in vos-setup.v1.
const (
	SetupOpen      = "open"
	SetupLater     = "later"
	SetupDismissed = "dismissed"
	SetupDone      = "done"
)

// ValidateSetup checks an answer of GET /vos/setup: at most
// MaxSetupAnswer bytes, the schema of Setup, module as asked for and
// steps.done at most steps.total. Like Validate, its errors name the
// place and the rule, never a value of body.
func ValidateSetup(body []byte, module string) error {
	if len(body) > MaxSetupAnswer {
		return fmt.Errorf("%s: more than %d bytes", Setup, MaxSetupAnswer)
	}
	if err := Validate(Setup, body); err != nil {
		return err
	}
	var a struct {
		Module string `json:"module"`
		Steps  *struct {
			Done  int `json:"done"`
			Total int `json:"total"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(body, &a); err != nil {
		return fmt.Errorf("%s: %w", Setup, err)
	}
	if a.Module != module {
		return fmt.Errorf("%s: $.module: not the module asked", Setup)
	}
	if a.Steps != nil && a.Steps.Done > a.Steps.Total {
		return fmt.Errorf("%s: $.steps.done: more than $.steps.total", Setup)
	}
	return nil
}
