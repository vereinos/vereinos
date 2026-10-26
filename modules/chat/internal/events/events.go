// Package events delivers changes to open browser tabs as Server-Sent
// Events. Every event goes only to the subjects named when it is
// published, the members of the conversation at that moment.
//
// Event IDs are <boot>.<seq>. The last events stay in a ring buffer, so a
// client that reconnects with Last-Event-ID gets what it missed; if the
// ID is from another boot or older than the buffer, it gets "reset" and
// loads anew (after the event queue of Zulip). Every stream ends by itself
// after Options.StreamDuration: the ingress of the core cuts requests
// after 30 seconds and counts cut ones against the module.
package events

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Event types.
const (
	MessageCreated      = "message.created"
	MessageUpdated      = "message.updated"
	MessageDeleted      = "message.deleted"
	ConversationUpdated = "conversation.updated"
	ConversationRemoved = "conversation.removed"
	Read                = "read"
	Reset               = "reset"
)

// Options of a Hub; zero values take the defaults.
type Options struct {
	Buffer         int           // events kept for Last-Event-ID, default 1024
	StreamDuration time.Duration // default 25 s
	PerSubject     int           // open streams per subject, default 8
	Total          int           // open streams overall, default 256
	Retry          time.Duration // reconnect delay for the browser, default 1 s
}

const queue = 64 // events waiting for one slow stream before it is reset

type event struct {
	seq  uint64
	typ  string
	data []byte
	to   []string
}

type stream struct {
	subject string
	ch      chan *event
	done    chan struct{} // closed when the hub ends the stream
	reset   bool          // the stream fell behind: send reset, then end
}

// Hub fans events out to streams.
type Hub struct {
	opts Options
	boot string

	mu      sync.Mutex
	seq     uint64
	ring    []*event // ring[i%len] holds seq i+1 … ; only the last len(ring)
	streams map[string]map[*stream]struct{}
	total   int
	closed  bool
}

// NewHub returns a hub with a fresh boot ID.
func NewHub(opts Options) *Hub {
	if opts.Buffer <= 0 {
		opts.Buffer = 1024
	}
	if opts.StreamDuration <= 0 {
		opts.StreamDuration = 25 * time.Second
	}
	if opts.PerSubject <= 0 {
		opts.PerSubject = 8
	}
	if opts.Total <= 0 {
		opts.Total = 256
	}
	if opts.Retry <= 0 {
		opts.Retry = time.Second
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return &Hub{opts: opts, boot: hex.EncodeToString(b), ring: make([]*event, opts.Buffer), streams: map[string]map[*stream]struct{}{}}
}

func (h *Hub) id(seq uint64) string { return h.boot + "." + strconv.FormatUint(seq, 10) }

// Publish sends an event of type typ with data as JSON to the open streams
// of the subjects in to, and keeps it for reconnects.
func (h *Hub) Publish(typ string, data any, to []string) {
	raw, err := json.Marshal(data)
	if err != nil {
		slog.Error("events: encode", "type", typ, "err", err)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.seq++
	ev := &event{seq: h.seq, typ: typ, data: raw, to: append([]string(nil), to...)}
	h.ring[(h.seq-1)%uint64(len(h.ring))] = ev
	for _, sub := range ev.to {
		for st := range h.streams[sub] {
			select {
			case st.ch <- ev:
			default:
				st.reset = true
				h.drop(st)
			}
		}
	}
}

// drop ends st; h.mu must be held.
func (h *Hub) drop(st *stream) {
	set := h.streams[st.subject]
	if _, ok := set[st]; !ok {
		return
	}
	delete(set, st)
	if len(set) == 0 {
		delete(h.streams, st.subject)
	}
	h.total--
	close(st.done)
}

// Disconnect ends all streams of subject, e.g. after its erasure.
func (h *Hub) Disconnect(subject string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for st := range h.streams[subject] {
		h.drop(st)
	}
}

// Close ends all streams and refuses new ones, for shutdown.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for _, set := range h.streams {
		for st := range set {
			h.drop(st)
		}
	}
}

// open registers a stream for subject and returns what it must send first:
// the missed events after lastID, or reset.
func (h *Hub) open(subject, lastID string) (st *stream, backlog []*event, reset bool, head uint64, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.total >= h.opts.Total || len(h.streams[subject]) >= h.opts.PerSubject {
		return nil, nil, false, 0, false
	}
	head = h.seq
	if lastID != "" {
		var known bool
		backlog, known = h.since(subject, lastID)
		reset = !known
	}
	st = &stream{subject: subject, ch: make(chan *event, queue), done: make(chan struct{})}
	if h.streams[subject] == nil {
		h.streams[subject] = map[*stream]struct{}{}
	}
	h.streams[subject][st] = struct{}{}
	h.total++
	return st, backlog, reset, head, true
}

// since returns the events for subject after lastID; known is false if
// lastID is from another boot or no longer in the buffer.
func (h *Hub) since(subject, lastID string) (out []*event, known bool) {
	boot, seqText, found := strings.Cut(lastID, ".")
	if !found || boot != h.boot {
		return nil, false
	}
	seq, err := strconv.ParseUint(seqText, 10, 64)
	if err != nil || seq > h.seq {
		return nil, false
	}
	oldest := uint64(1)
	if n := uint64(len(h.ring)); h.seq > n {
		oldest = h.seq - n + 1
	}
	if seq+1 < oldest {
		return nil, false
	}
	for s := seq + 1; s <= h.seq; s++ {
		ev := h.ring[(s-1)%uint64(len(h.ring))]
		for _, to := range ev.to {
			if to == subject {
				out = append(out, ev)
				break
			}
		}
	}
	return out, true
}

func (h *Hub) close(st *stream) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.drop(st)
}

// Streams returns the number of open streams.
func (h *Hub) Streams() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.total
}

func (h *Hub) head() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.seq
}

// Serve streams the events of subject to w until the stream duration is
// over, the client leaves or the hub ends the stream. Too many open
// streams give 503.
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request, subject string) {
	st, backlog, reset, head, ok := h.open(subject, r.Header.Get("Last-Event-ID"))
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"error":"too_many_streams"}`+"\n")
		return
	}
	defer h.close(st)

	rc := http.NewResponseController(w)
	// The server's WriteTimeout would cut the stream; it gets its own.
	_ = rc.SetWriteDeadline(time.Now().Add(h.opts.StreamDuration + 5*time.Second))
	hd := w.Header()
	hd.Set("Content-Type", "text/event-stream")
	hd.Set("Cache-Control", "no-store")
	hd.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	var b strings.Builder
	b.WriteString("retry: " + strconv.FormatInt(h.opts.Retry.Milliseconds(), 10) + "\n")
	switch {
	case reset:
		writeEvent(&b, h.id(head), Reset, []byte("{}"))
	case len(backlog) > 0:
		b.WriteString("\n")
		for _, ev := range backlog {
			writeEvent(&b, h.id(ev.seq), ev.typ, ev.data)
		}
	default:
		// An ID without data moves the browser's Last-Event-ID to now, so
		// the next reconnect misses nothing published in between.
		b.WriteString("id: " + h.id(head) + "\n\n")
	}
	if !h.send(w, rc, b.String()) {
		return
	}

	timer := time.NewTimer(h.opts.StreamDuration)
	defer timer.Stop()
	for {
		select {
		case ev := <-st.ch:
			var b strings.Builder
			writeEvent(&b, h.id(ev.seq), ev.typ, ev.data)
			if !h.send(w, rc, b.String()) {
				return
			}
		case <-st.done:
			if st.reset {
				var b strings.Builder
				writeEvent(&b, h.id(h.head()), Reset, []byte("{}"))
				h.send(w, rc, b.String())
			}
			return
		case <-timer.C:
			return
		case <-r.Context().Done():
			return
		}
	}
}

func (h *Hub) send(w io.Writer, rc *http.ResponseController, s string) bool {
	if _, err := io.WriteString(w, s); err != nil {
		return false
	}
	return rc.Flush() == nil
}

func writeEvent(b *strings.Builder, id, typ string, data []byte) {
	b.WriteString("id: " + id + "\nevent: " + typ + "\ndata: ")
	b.Write(data) // compact JSON has no line breaks
	b.WriteString("\n\n")
}
