package api

import (
	"context"
	"net/http"
	"slices"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/session"
	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
)

// activeFilter reads ?active=all: without it only active rows; any other
// value is 400.
func activeFilter(r *http.Request) (all, ok bool) {
	values, set := r.URL.Query()["active"]
	if !set {
		return false, true
	}
	return true, len(values) == 1 && values[0] == "all"
}

func (s *server) listCategories(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	all, ok := activeFilter(r)
	if !ok {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	list, err := s.Store.Categories(r.Context(), all)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *server) createCategory(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in store.CategoryInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	c, err := s.Store.CreateCategory(r.Context(), in, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

// patchCategory changes the fields of store.CategoryPatch; key, direction
// and any other field are unknown to the decoder and answer 400 invalid.
func (s *server) patchCategory(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var p store.CategoryPatch
	if err := decode(r, &p); err != nil {
		s.fail(w, r, err)
		return
	}
	c, err := s.Store.PatchCategory(r.Context(), r.PathValue("id"), p, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *server) applyTemplate(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in struct {
		Template string `json:"template"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	res, err := s.Store.ApplyTemplate(r.Context(), in.Template, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) listCostCenters(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	all, ok := activeFilter(r)
	if !ok {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	list, err := s.Store.CostCenters(r.Context(), all)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// createCostCenter creates a cost centre. A department must be one of the
// club (422 unknown_department); the core is asked only then.
func (s *server) createCostCenter(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in store.CostCenterInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	in, err := in.Validate()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if in.DepartmentID != nil {
		if err := s.checkDepartment(r.Context(), *in.DepartmentID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	c, err := s.Store.CreateCostCenter(r.Context(), in, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

// patchCostCenter changes name, department_id or active. The core is
// asked only for a department the cost centre does not have yet.
func (s *server) patchCostCenter(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var p store.CostCenterPatch
	if err := decode(r, &p); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := p.Validate(); err != nil {
		s.fail(w, r, err)
		return
	}
	id := r.PathValue("id")
	if p.DepartmentID.Set && p.DepartmentID.Value != nil {
		have, err := s.Store.CostCenter(r.Context(), id)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if have.DepartmentID == nil || *have.DepartmentID != *p.DepartmentID.Value {
			if err := s.checkDepartment(r.Context(), *p.DepartmentID.Value); err != nil {
				s.fail(w, r, err)
				return
			}
		}
	}
	c, err := s.Store.PatchCostCenter(r.Context(), id, p, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// listDepartments hands the UI the departments of the core with ID and
// name, to pick the department of a cost centre. Nothing is kept or
// logged; without the core 503 core_unavailable.
func (s *server) listDepartments(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	if s.Directory == nil {
		s.fail(w, r, errCoreUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), coreCheckLimit)
	defer cancel()
	deps, err := s.Directory.Departments(ctx)
	if err != nil {
		s.fail(w, r, errCoreUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"departments": deps})
}

func (s *server) checkDepartment(ctx context.Context, id string) error {
	if s.Directory == nil {
		return errCoreUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, coreCheckLimit)
	defer cancel()
	ids, err := s.Directory.DepartmentIDs(ctx)
	switch {
	case err != nil:
		return errCoreUnavailable
	case !slices.Contains(ids, id):
		return errUnknownDepartment
	}
	return nil
}
