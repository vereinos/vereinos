package transport

import (
	"fmt"
	"net/http"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/roles"
)

// A role step that adds a sensitive right to a role bound to a rule group
// is refused: only the role editor can confirm its reach (part 3).
func TestRolesRefusal(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("kasse: %w", &roles.ValidationError{Fields: map[string]string{"rights": roles.CodeConfirmationRequired}}), http.StatusConflict, RefusalConfirmationRequired},
		{&roles.ValidationError{Fields: map[string]string{"rights": roles.CodeMissingRequirement}}, http.StatusConflict, RefusalMissingRequirement},
		{access.ErrForbidden, http.StatusForbidden, "roles_forbidden"},
		{&roles.ValidationError{Fields: map[string]string{"name": roles.CodeRequired}}, http.StatusBadRequest, "invalid_stand"},
	} {
		if status, code := rolesRefusal(tc.err); status != tc.status || code != tc.code {
			t.Errorf("rolesRefusal(%v) = %d %s, want %d %s", tc.err, status, code, tc.status, tc.code)
		}
	}
}
