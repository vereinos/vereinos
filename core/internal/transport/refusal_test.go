package transport

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/roles"
)

func TestApplyRefusal(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("kasse: %w", &roles.ValidationError{Fields: map[string]string{"rights": roles.CodeConfirmationRequired}}), http.StatusConflict, RefusalConfirmationRequired},
		{&roles.ValidationError{Fields: map[string]string{"rights": roles.CodeMissingRequirement}}, http.StatusConflict, RefusalMissingRequirement},
		{access.ErrForbidden, http.StatusForbidden, "roles_forbidden"},
		{&roles.ValidationError{Fields: map[string]string{"name": roles.CodeRequired}}, http.StatusBadRequest, "invalid_stand"},
		{fmt.Errorf("group guard: %w", access.ErrForbidden), http.StatusForbidden, "roles_forbidden"},
		{roles.ErrAdminNotAllowed, http.StatusForbidden, "roles_forbidden"},
		{&roles.ConfirmationError{Reach: 3}, http.StatusConflict, "plan_changed"},
		{errPlanChanged, http.StatusConflict, "plan_changed"},
		{fmt.Errorf("x: %w", roles.ErrNotFound), http.StatusConflict, "plan_changed"},
		{fmt.Errorf("x: %w", groups.ErrNotFound), http.StatusConflict, "plan_changed"},
		{&departments.ConflictError{Fields: map[string]string{"name": "exists"}}, http.StatusConflict, CodeStructureConflict},
		{&groups.ConflictError{Fields: map[string]string{"name": "exists"}}, http.StatusConflict, CodeStructureConflict},
		{&departments.ValidationError{Fields: map[string]string{"name": "too_long"}}, http.StatusConflict, CodeStructureInvalid},
		{&groups.ValidationError{Fields: map[string]string{"groups": "too_many"}}, http.StatusConflict, CodeStructureInvalid},
		{errors.New("database locked"), http.StatusInternalServerError, "internal"},
	} {
		if status, code := applyRefusal(tc.err); status != tc.status || code != tc.code {
			t.Errorf("applyRefusal(%v) = %d %s, want %d %s", tc.err, status, code, tc.status, tc.code)
		}
	}
}
