// Package events delivers changes to open browser tabs as Server-Sent
// Events. Every event goes only to the subjects named when it is
// published, the members of the conversation at that moment.
//
// Event IDs are <boot>.<seq>. The last events stay in a buffer, so a
// client that reconnects with Last-Event-ID gets what it missed; if the
// ID is from another boot or older than the buffer, it gets "reset" and
// loads anew (after the event queue of Zulip). The buffer is bounded by
// count and by bytes, and Forget empties it when something was deleted,
// so a replay never hands out a deleted text.
//
// The ingress of the core cuts a stream after 60 seconds without a byte
// or after 30 minutes in all, and lets a module have at most 256 at once
// (sdk/ingress.md recommends ending them before 25 minutes and sending a
// sign of life at least every 30 seconds). So every stream ends by itself
// after 90 to 100 % of Options.StreamDuration, drawn per stream so that
// tabs do not all reconnect together after a restart, and writes the
// comment line ":" every Options.Heartbeat. At every heartbeat the stream
// also asks whether its session still holds (alive in Serve). Every write
// has its own deadline (Options.WriteTimeout), but it only fires once the
// send buffers are full: heartbeats are small and the core's proxy counts
// every write as progress, so neither the deadline nor the core's idle
// cut notice a client that vanished without closing TCP. Such a stream
// stays open until TCP gives up retransmitting (about 15 minutes on
// Linux) or until it ends by itself.
//
// The hub also knows who is present (Present): a subject whose device
// gave a sign of life (Seen, also when a stream opens) at most
// Options.Presence ago. An open stream alone does not count: a phone that
// lost its network keeps its stream open for minutes (see above), and
// heartbeats prove only that the server can still write. The hub keeps
// only subject → time of the last sign of life, in memory, and forgets it
// after Options.Presence, at Disconnect or Close.
package events

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	mrand "math/rand/v2"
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
	Muted               = "muted"
	Reset               = "reset"
)

// Options of a Hub; zero values take the defaults.
type Options struct {
	Buffer         int           // events kept for Last-Event-ID, default 1024
	BufferBytes    int           // their size at most (data and recipients), default 8 MiB
	StreamDuration time.Duration // a stream lasts 90 to 100 % of it, default 20 min
	Heartbeat      time.Duration // between two comment lines, default 20 s
	WriteTimeout   time.Duration // deadline of one write to the client, default 30 s
	PerSubject     int           // open streams per subject, default 8
	Total          int           // open streams overall, default 256
	Retry          time.Duration // reconnect delay for the browser, default 1 s
	Presence       time.Duration // present after the last sign of life, default 60 s
	Now            func() time.Time
}

const queue = 64 // events waiting for one slow stream before it is reset

type event struct {
	seq  uint64
	typ  string
	data []byte
	to   []string
	size int
}

// eventOverhead approximates the bytes of an event beyond data and
// recipients: the struct, its slice and string headers.
const eventOverhead = 128

func (ev *event) measure() {
	ev.size = eventOverhead + len(ev.typ) + len(ev.data)
	for _, s := range ev.to {
		ev.size += 16 + len(s) // string header and bytes
	}
}

type stream struct {
	subject string
	ch      chan *event
	done    chan struct{} // closed when the hub ends the stream
	reset   bool          // the stream fell behind: send reset, then end
	// duration is drawn at open: 90 to 100 % of opts.StreamDuration.
	duration time.Duration
}

// Hub fans events out to streams.
type Hub struct {
	opts Options
	boot string

	// order serializes InOrder: commit and publish of one write.
	order sync.Mutex

	mu      sync.Mutex
	seq     uint64
	buf     []*event // the kept events, seq h.seq-len(buf)+1 … h.seq
	bytes   int      // sum of their sizes
	streams map[string]map[*stream]struct{}
	total   int
	closed  bool

	// seen holds the last sign of life of a subject; sweep removes what
	// is older than opts.Presence.
	seen map[string]time.Time
	// gone holds when a subject was disconnected: a sign of life checked
	// before and noted after Disconnect must not make it present again.
	// Kept for opts.Presence, longer than any request takes.
	gone  map[string]time.Time
	sweep *time.Timer
}

// NewHub returns a hub with a fresh boot ID.
func NewHub(opts Options) *Hub {
	if opts.Buffer <= 0 {
		opts.Buffer = 1024
	}
	if opts.BufferBytes <= 0 {
		opts.BufferBytes = 8 << 20
	}
	if opts.StreamDuration <= 0 {
		opts.StreamDuration = 20 * time.Minute
	}
	if opts.Heartbeat <= 0 {
		opts.Heartbeat = 20 * time.Second
	}
	if opts.WriteTimeout <= 0 {
		opts.WriteTimeout = 30 * time.Second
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
	if opts.Presence <= 0 {
		opts.Presence = time.Minute
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return &Hub{
		opts: opts, boot: hex.EncodeToString(b), streams: map[string]map[*stream]struct{}{},
		seen: map[string]time.Time{}, gone: map[string]time.Time{},
	}
}

// Present reports whether subject gave a sign of life at most
// Options.Presence ago.
func (h *Hub) Present(subject string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	at, ok := h.seen[subject]
	return ok && h.opts.Now().Sub(at) <= h.opts.Presence
}

// Seen notes a sign of life of subject's device: opening a stream, a
// presence report, reading or writing. Heartbeats of a stream are none.
func (h *Hub) Seen(subject string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.see(subject)
}

// see is Seen; h.mu must be held.
func (h *Hub) see(subject string) {
	if h.closed {
		return
	}
	now := h.opts.Now()
	if at, ok := h.gone[subject]; ok && now.Sub(at) <= h.opts.Presence {
		return
	}
	h.seen[subject] = now
	h.schedule()
}

// schedule starts the sweep if none is due; h.mu must be held.
func (h *Hub) schedule() {
	if h.sweep == nil && !h.closed {
		h.sweep = time.AfterFunc(h.opts.Presence+time.Millisecond, h.sweepSeen)
	}
}

// sweepSeen forgets the signs of life and disconnects older than
// opts.Presence and runs again for the next one due.
func (h *Hub) sweepSeen() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sweep = nil
	now := h.opts.Now()
	var next time.Duration
	for _, m := range []map[string]time.Time{h.seen, h.gone} {
		for sub, at := range m {
			rest := h.opts.Presence - now.Sub(at)
			if rest < 0 {
				delete(m, sub)
				continue
			}
			if next == 0 || rest < next {
				next = rest
			}
		}
	}
	if len(h.seen)+len(h.gone) > 0 && !h.closed {
		h.sweep = time.AfterFunc(next+time.Millisecond, h.sweepSeen)
	}
}

// InOrder runs fn while no other InOrder runs. A write that commits to
// the database and then publishes does both inside, so the order of the
// event IDs is the order of the commits. Nothing slow belongs inside, in
// particular no writing to a client: every other write waits for it.
func (h *Hub) InOrder(fn func() error) error {
	h.order.Lock()
	defer h.order.Unlock()
	return fn()
}

// Forget empties the buffer: a reconnect with an older Last-Event-ID gets
// reset. Call it inside InOrder after deleting or changing something whose
// old content may still be in published events (erasure, deleted or edited
// message, retention), and before publishing the change itself.
func (h *Hub) Forget() {
	h.mu.Lock()
	defer h.mu.Unlock()
	clear(h.buf)
	h.buf = nil
	h.bytes = 0
}

// keep adds ev to the buffer and drops the oldest events beyond the
// limits; h.mu must be held.
func (h *Hub) keep(ev *event) {
	h.buf = append(h.buf, ev)
	h.bytes += ev.size
	drop := 0
	for drop < len(h.buf) && (len(h.buf)-drop > h.opts.Buffer || h.bytes > h.opts.BufferBytes) {
		h.bytes -= h.buf[drop].size
		h.buf[drop] = nil
		drop++
	}
	h.buf = h.buf[drop:]
}

// BufferedBytes returns the size of the kept events.
func (h *Hub) BufferedBytes() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.bytes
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
	ev.measure()
	h.keep(ev)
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
	// Free the queued events now, not when the stream's goroutine gets
	// round to it: a stuck stream must not keep up to 64 events alive.
	for {
		select {
		case <-st.ch:
		default:
			return
		}
	}
}

// Disconnect ends all streams of subject, e.g. after its erasure, and
// forgets that it was present. Signs of life within the next
// opts.Presence are ignored: they come from requests that checked the
// session before it was deleted.
func (h *Hub) Disconnect(subject string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for st := range h.streams[subject] {
		h.drop(st)
	}
	delete(h.seen, subject)
	if !h.closed {
		h.gone[subject] = h.opts.Now()
		h.schedule()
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
	clear(h.seen)
	clear(h.gone)
	if h.sweep != nil {
		h.sweep.Stop()
		h.sweep = nil
	}
}

// remembered returns how many signs of life the hub keeps (tests).
func (h *Hub) remembered() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.seen)
}

// disconnected returns how many recent disconnects the hub keeps (tests).
func (h *Hub) disconnected() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.gone)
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
	st = &stream{subject: subject, ch: make(chan *event, queue), done: make(chan struct{}), duration: h.duration()}
	if h.streams[subject] == nil {
		h.streams[subject] = map[*stream]struct{}{}
	}
	h.streams[subject][st] = struct{}{}
	h.see(subject)
	h.total++
	return st, backlog, reset, head, true
}

// since returns the events for subject after lastID; known is false if
// lastID is from another boot or events after it are no longer in the
// buffer (dropped or forgotten).
func (h *Hub) since(subject, lastID string) (out []*event, known bool) {
	boot, seqText, found := strings.Cut(lastID, ".")
	if !found || boot != h.boot {
		return nil, false
	}
	seq, err := strconv.ParseUint(seqText, 10, 64)
	if err != nil || seq > h.seq {
		return nil, false
	}
	oldest := h.seq + 1 - uint64(len(h.buf))
	if seq+1 < oldest {
		return nil, false
	}
	for _, ev := range h.buf[seq+1-oldest:] {
		for _, to := range ev.to {
			if to == subject {
				out = append(out, ev)
				break
			}
		}
	}
	return out, true
}

// duration draws the length of a stream from 90 to 100 % of
// opts.StreamDuration.
func (h *Hub) duration() time.Duration {
	d := h.opts.StreamDuration
	return d - time.Duration(mrand.Int64N(int64(d/10)+1))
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

// Serve streams the events of subject to w until the stream's duration is
// over, the client leaves, alive reports false at a heartbeat or the hub
// ends the stream. alive nil is not asked. Too many open streams give 503.
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request, subject string, alive func() bool) {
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
	hd := w.Header()
	hd.Set("Content-Type", "text/event-stream")
	hd.Set("Cache-Control", "no-store")
	hd.Set("X-Accel-Buffering", "no")
	// The server's WriteTimeout would cut the stream, so every write gets
	// its own deadline (send). This one covers WriteHeader and the first
	// send right after it, which sets the next; keep nothing in between.
	_ = rc.SetWriteDeadline(time.Now().Add(h.opts.WriteTimeout))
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

	timer := time.NewTimer(st.duration)
	defer timer.Stop()
	beat := time.NewTicker(h.opts.Heartbeat)
	defer beat.Stop()
	for {
		select {
		case ev := <-st.ch:
			var b strings.Builder
			writeEvent(&b, h.id(ev.seq), ev.typ, ev.data)
			if !h.send(w, rc, b.String()) {
				return
			}
		case <-beat.C:
			if alive != nil && !alive() {
				return
			}
			// A comment: no ID, no data, nothing the browser dispatches.
			if !h.send(w, rc, ":\n") {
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

// send writes s and flushes it within opts.WriteTimeout.
func (h *Hub) send(w io.Writer, rc *http.ResponseController, s string) bool {
	_ = rc.SetWriteDeadline(time.Now().Add(h.opts.WriteTimeout))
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
