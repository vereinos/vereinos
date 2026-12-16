package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/vereinos/vereinos/modules/chat/internal/store"
)

// search answers GET /api/v1/search?q=…&before=<message id>&limit=<n>
// with the messages of the person's conversations that hold the words of
// q, newest first, and next_before for the next page (null on the last).
// The search text is neither stored nor logged.
func (a *API) search(w http.ResponseWriter, r *http.Request, subject string) {
	q := r.URL.Query()
	limit := DefaultSearchPage
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "invalid_query")
			return
		}
		limit = min(n, MaxSearchPage)
	}
	var before int64
	if v := q.Get("before"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "invalid_query")
			return
		}
		before = n
	}
	ctx, cancel := context.WithTimeout(r.Context(), a.opts.SearchTimeout)
	defer cancel()
	// One more than asked tells whether there is a next page.
	hits, err := a.store.Search(ctx, subject, q.Get("q"), before, limit+1)
	switch {
	case errors.Is(err, store.ErrBadQuery):
		writeError(w, http.StatusBadRequest, "bad_query")
		return
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusServiceUnavailable, "search_timeout")
		return
	case err != nil:
		// The driver's error may quote the query, so only the kind is logged.
		slog.ErrorContext(r.Context(), "api: search failed", "canceled", errors.Is(err, context.Canceled))
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	var next *int64
	if len(hits) > limit {
		hits = hits[:limit]
		next = &hits[limit-1].MessageID
	}
	writeJSON(w, http.StatusOK, map[string]any{"hits": hits, "next_before": next})
}
