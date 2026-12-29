package clubimport

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/modcall"
	"vereinos.org/vereinos/core/internal/xlsx"
	"vereinos.org/vereinos/sdk/vostable"
)

const (
	// maxListMapping bounds the mapping of a list: a header each for at
	// most 50 columns, headers of any script.
	maxListMapping = 32 << 10
	// listAnswerTime is how long the answer may take from the end of the
	// upload on. The server gives a request 30 seconds, less than a module
	// (modcall.ImportTimeout) and before it the supervisor may need.
	listAnswerTime = modcall.ImportTimeout + 40*time.Second
	// listUploadTime is what the server gives a request, again from the
	// moment the supervisor has answered.
	listUploadTime = 30 * time.Second
	// maxListRuns is how many previews and saves run at a time: each holds
	// its file and rows in memory while the module answers.
	maxListRuns = 4
)

var (
	listFields     = []string{"mapping", "sep", "sheet"}
	listSaveFields = []string{"mapping", "sep", "sheet", "digest", "state"}
	statePattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
)

func (h *Handler) listRoutes() {
	const list = Prefix + "/lists/{module}/{kind}"
	h.mux.HandleFunc("GET "+Prefix+"/access", h.identified(h.listsAccess))
	h.mux.HandleFunc("GET "+Prefix+"/lists", h.identified(h.listLists))
	h.mux.HandleFunc("GET "+list+"/template", h.list(false, false, h.listTemplate))
	h.mux.HandleFunc("POST "+list+"/preview", h.list(true, false, h.previewList))
	h.mux.HandleFunc("POST "+list, h.list(true, true, h.saveList))
	h.mux.HandleFunc("GET "+list+"/wizard", h.list(false, false, h.listWizard))
	h.mux.HandleFunc("PUT "+list+"/wizard", h.list(false, false, h.saveListWizard))
	h.mux.HandleFunc("DELETE "+list+"/wizard", h.list(false, false, h.deleteListWizard))
}

// identified runs next for a signed-in account that is no guest; the
// rights depend on the list and are checked behind it.
func (h *Handler) identified(next action) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := h.s.lists.Identifier.Identify(r)
		if err == nil && p.Guest {
			err = access.ErrUnauthenticated
		}
		if err != nil {
			h.fail(w, r, err)
			return
		}
		next(w, r, p)
	}
}

type listAction func(w http.ResponseWriter, r *http.Request, p access.Principal, a listAccess)

// list runs next for an account that may use the list of the path
// (openList), before anything of the body is read; with fresh only in a
// freshly confirmed session, withData at most maxListRuns at a time.
func (h *Handler) list(withData, fresh bool, next listAction) http.HandlerFunc {
	return h.identified(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		ctx := r.Context()
		module, kind := r.PathValue("module"), r.PathValue("kind")
		var from importgate.Source
		if withData {
			from = h.s.source(ctx, module, kind)
		}
		var a listAccess
		err := h.s.st.ReadTx(ctx, func(tx *sql.Tx) error {
			var err error
			a, err = h.s.openList(ctx, tx, p.ID, module, kind, from, withData)
			return err
		})
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if fresh && !p.Fresh {
			writeError(w, http.StatusForbidden, "reauth_required", nil)
			return
		}
		if withData {
			select {
			case h.listRuns <- struct{}{}:
				defer func() { <-h.listRuns }()
			default:
				h.fail(w, r, importgate.ErrBusy)
				return
			}
			giveTime(w, listUploadTime)
		}
		next(w, r, p, a)
	})
}

func (h *Handler) listLists(w http.ResponseWriter, r *http.Request, p access.Principal) {
	lists, err := h.s.Lists(r.Context(), p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Lists []ListInfo `json:"lists"`
	}{lists})
}

// listsAccess tells whether the account has the right of a list, so the UI
// knows whether to offer the import. Unlike listLists it never asks the
// supervisor and answers at once.
func (h *Handler) listsAccess(w http.ResponseWriter, r *http.Request, p access.Principal) {
	allowed, err := h.s.allowedLists(r.Context(), p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Lists bool `json:"lists"`
	}{len(allowed) > 0})
}

// listTemplate answers with the empty table of a list. The file name holds
// module and list only, both ASCII.
func (h *Handler) listTemplate(w http.ResponseWriter, r *http.Request, _ access.Principal, a listAccess) {
	lang := r.URL.Query().Get("lang")
	name, ok := map[string]string{"de": "vorlage", "en": "template"}[lang]
	if !ok {
		h.fail(w, r, &ValidationError{Fields: map[string]string{"lang": CodeUnknown}})
		return
	}
	raw, err := h.s.listTemplate(r.Context(), a.Kind, lang)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	hd := w.Header()
	hd.Set("Content-Type", xlsx.ContentType)
	hd.Set("Content-Disposition", `attachment; filename="`+name+`-`+a.Module+`-`+a.Kind.Kind+`.xlsx"`)
	hd.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(raw)
}

// readList reads the upload and then gives the answer the time a module
// may need.
func readList(w http.ResponseWriter, r *http.Request, allowed []string) (upload, *vostable.Table, error) {
	up, t, err := readTable(w, r, allowed, maxListMapping)
	if err == nil {
		giveTime(w, listAnswerTime)
	}
	return up, t, err
}

// giveTime moves both deadlines of the request to d from now: when the one
// for reading passes, the server takes the browser for gone and cancels the
// request.
func giveTime(w http.ResponseWriter, d time.Duration) {
	until := time.Now().Add(d)
	rc := http.NewResponseController(w)
	// Without deadlines (tests with a recorder) there is nothing to move.
	_ = rc.SetReadDeadline(until)
	_ = rc.SetWriteDeadline(until)
}

func (h *Handler) previewList(w http.ResponseWriter, r *http.Request, p access.Principal, a listAccess) {
	up, t, err := readList(w, r, listFields)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	res, err := h.s.PreviewList(r.Context(), p.ID, a, up.file, t, up.mapping)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) saveList(w http.ResponseWriter, r *http.Request, p access.Principal, a listAccess) {
	up, t, err := readList(w, r, listSaveFields)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	missing := map[string]string{}
	for name, empty := range map[string]bool{"mapping": up.mapping == nil, "digest": up.digest == "", "state": up.state == ""} {
		if empty {
			missing[name] = CodeRequired
		}
	}
	if len(missing) > 0 {
		h.fail(w, r, &ValidationError{Fields: missing})
		return
	}
	// A closed browser stops nothing from here on: the result still has to
	// be recorded and the lock to end.
	created, existing, err := h.s.SaveList(context.WithoutCancel(r.Context()), p.ID, a, up.file, t, up.mapping, up.state, up.digest)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Created  int `json:"created"`
		Existing int `json:"existing"`
	}{created, existing})
}

// listWizard answers 200 with null without a state, like wizard.
func (h *Handler) listWizard(w http.ResponseWriter, r *http.Request, p access.Principal, a listAccess) {
	st, err := h.s.ListWizard(r.Context(), p.ID, a.Module, a.Kind)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *Handler) saveListWizard(w http.ResponseWriter, r *http.Request, p access.Principal, a listAccess) {
	in, ok := h.readWizard(w, r, MaxListWizardState)
	if !ok {
		return
	}
	st, err := h.s.SaveListWizard(r.Context(), p.ID, a.Module, a.Kind, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *Handler) deleteListWizard(w http.ResponseWriter, r *http.Request, p access.Principal, a listAccess) {
	if err := h.s.DeleteListWizard(r.Context(), p.ID, a.Module, a.Kind.Kind); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// failList answers the errors about lists; false for any other.
func failList(w http.ResponseWriter, err error) bool {
	for _, e := range []struct {
		err    error
		status int
		code   string
	}{
		{errListUnknown, http.StatusNotFound, "not_found"},
		{errConsentMissing, http.StatusConflict, "consent_missing"},
		{errListChanged, http.StatusConflict, "changed"},
		{importgate.ErrBusy, http.StatusConflict, "busy"},
		{errTooLargeForModule, http.StatusUnprocessableEntity, "too_large_for_module"},
		{errModuleUnavailable, http.StatusBadGateway, "module_unavailable"},
		{errUnclear, http.StatusGatewayTimeout, "unclear"},
	} {
		if errors.Is(err, e.err) {
			writeError(w, e.status, e.code, nil)
			return true
		}
	}
	return false
}
