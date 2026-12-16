package api

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/vereinos/vereinos/modules/imkerei/internal/directory"
	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

const codeDirectoryUnavailable = "directory_unavailable"

// maxSubLen bounds a subject sent by a client.
const maxSubLen = 256

// memberJSON is apiaryMemberResponseSchema of Stockkarte without
// userEmail; userId is the pairwise subject (no UUID) and userName comes
// from the directory, null if it is not known right now.
type memberJSON struct {
	ID       string  `json:"id"`
	UserID   string  `json:"userId"`
	UserName *string `json:"userName"`
	Role     string  `json:"role"`
	Status   string  `json:"status"`
	JoinedAt string  `json:"joinedAt"`
}

func memberOut(m store.Member, snap *directory.Snapshot) memberJSON {
	out := memberJSON{ID: m.ID, UserID: m.Sub, Role: string(m.Role), Status: m.Status, JoinedAt: store.FormatTime(m.JoinedAt)}
	if name, ok := snap.Name(m.Sub); ok {
		out.UserName = &name
	}
	return out
}

// memberRole checks the role of a share: EDITOR or VIEWER, never OWNER.
func memberRole(role string) (store.Role, error) {
	switch r := store.Role(role); r {
	case store.RoleEditor, store.RoleViewer:
		return r, nil
	}
	return "", badRequest("role must be EDITOR or VIEWER")
}

func (s *server) listMembers(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	snap, fresh := s.Directory.Current(r.Context())
	list, err := s.Store.Members(r.Context(), actorOf(r, sess, fresh), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]memberJSON, 0, len(list))
	for _, m := range list {
		out = append(out, memberOut(m, snap))
	}
	writeJSON(w, http.StatusOK, out)
}

// addMember is POST /api/apiaries/{id}/members: the owner shares the
// apiary with a member or one of the owner's helpers (Snapshot.Allowed),
// active at once. It replaces the invitations of Stockkarte.
func (s *server) addMember(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		UserID *string `json:"userId"`
		Role   *string `json:"role"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.UserID == nil || *in.UserID == "" || len(*in.UserID) > maxSubLen {
		s.fail(w, r, badRequest("userId is required"))
		return
	}
	if in.Role == nil {
		s.fail(w, r, badRequest("role is required"))
		return
	}
	role, err := memberRole(*in.Role)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	id, sub := r.PathValue("id"), *in.UserID
	actor := s.actor(r, sess)
	// Only the owner learns whether a subject is in the directory.
	own, err := s.Store.Role(r.Context(), actor, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if own != store.RoleOwner {
		s.fail(w, r, &store.ForbiddenError{Role: own})
		return
	}
	if sub == sess.Sub {
		s.fail(w, r, store.ErrSelf)
		return
	}
	// A helper of another keeper gets the same answer as an unknown
	// subject: nothing tells that a guest has other hosts.
	if _, ok, err := s.Directory.FindFor(r.Context(), sess.Sub, sub); err != nil {
		s.fail(w, r, err)
		return
	} else if !ok {
		s.fail(w, r, badRequest("userId is not an active member or one of your helpers"))
		return
	}
	m, err := s.Store.AddMember(r.Context(), actor, id, sub, role)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	snap, _ := s.Directory.Current(r.Context())
	writeJSON(w, http.StatusCreated, memberOut(m, snap))
}

// updateMember changes the role of a share. status may be sent, but only
// as ACTIVE: there is nothing to approve or reject.
func (s *server) updateMember(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Role   *string `json:"role"`
		Status *string `json:"status"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Status != nil && *in.Status != store.StatusMemberActive {
		s.fail(w, r, badRequest("status must be ACTIVE"))
		return
	}
	var role store.Role
	if in.Role != nil {
		var err error
		if role, err = memberRole(*in.Role); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	snap, fresh := s.Directory.Current(r.Context())
	m, err := s.Store.UpdateMember(r.Context(), actorOf(r, sess, fresh), r.PathValue("id"), r.PathValue("memberId"), role)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, memberOut(m, snap))
}

func (s *server) removeMember(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.RemoveMember(r.Context(), s.actor(r, sess), r.PathValue("id"), r.PathValue("memberId")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// leaveApiary is DELETE /api/apiaries/{id}/members/me: a helper leaves.
func (s *server) leaveApiary(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.LeaveApiary(r.Context(), sess.Sub, r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// listDirectory is GET /api/directory: whom the caller may choose as a
// helper. helpers are the caller's own helpers (members and guests),
// members the other members; the caller and pairs of other hosts are
// left out, and no subject shows twice.
func (s *server) listDirectory(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	snap, fresh := s.Directory.Current(r.Context())
	if !fresh {
		s.fail(w, r, directory.ErrUnavailable)
		return
	}
	type helper struct {
		UserID string `json:"userId"`
		Name   string `json:"name"`
		Guest  bool   `json:"guest"`
	}
	type member struct {
		UserID string `json:"userId"`
		Name   string `json:"name"`
	}
	helpers := snap.Helpers(sess.Sub)
	members := snap.Members(sess.Sub)
	out := struct {
		Helpers []helper `json:"helpers"`
		Members []member `json:"members"`
	}{Helpers: make([]helper, 0, len(helpers)), Members: make([]member, 0, len(members))}
	own := make(map[string]bool, len(helpers))
	for _, h := range helpers {
		if h.Sub == sess.Sub {
			continue
		}
		own[h.Sub] = true
		out.Helpers = append(out.Helpers, helper{h.Sub, h.Name, h.Guest})
	}
	for _, m := range members {
		if !own[m.Sub] {
			out.Members = append(out.Members, member{m.Sub, m.Name})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// ReconcileShares returns the reconciliation of the directory client: it
// matches the shares in st with a new directory (members and helper
// pairs) and logs the counts, never a subject.
func ReconcileShares(st *store.Store, log *slog.Logger) func(context.Context, *directory.Snapshot) error {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return func(ctx context.Context, snap *directory.Snapshot) error {
		r, err := st.Reconcile(ctx, snap)
		if err != nil {
			return err
		}
		if r != (store.Reconciled{}) {
			log.InfoContext(ctx, "imkerei: shares reconciled with the directory",
				"missing", r.Missing, "back", r.Back, "deleted", r.Deleted, "unlinked", r.Unlinked)
		}
		return nil
	}
}
