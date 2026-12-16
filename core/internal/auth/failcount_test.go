package auth

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
)

// failRecords returns the auth.login_failed records, oldest first.
func failRecords(t *testing.T, e *env) []audit.Record {
	t.Helper()
	recs, err := e.log.List(context.Background(), audit.Filter{Action: actionLoginFailed, Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]audit.Record, 0, len(recs))
	for i := len(recs) - 1; i >= 0; i-- {
		out = append(out, recs[i])
	}
	return out
}

// fail records n failed sign-ins with reason.
func fail(e *env, reason string, n int) {
	for range n {
		if err := e.svc.loginFailed(context.Background(), reason, ErrVerification); !errors.Is(err, ErrVerification) {
			e.t.Fatalf("loginFailed = %v, want ErrVerification", err)
		}
	}
}

func now1(reason string) map[string]string {
	return map[string]string{"reason": reason, "count": "1"}
}

func batch(reason string, n int, minute string) map[string]string {
	return map[string]string{"reason": reason, "count": strconv.Itoa(n), "minute": minute}
}

func TestFailCounter(t *testing.T) {
	const m0, m1 = "2026-10-22T09:00:00Z", "2026-10-22T09:01:00Z"
	flushEnded := func(e *env) { e.svc.flushFailures(context.Background(), failMinute(e.clock.now())) }
	flushAll := func(e *env) { e.svc.FlushFailures(context.Background()) }
	type step struct {
		do   func(e *env)
		want []map[string]string // all login_failed entries so far
	}
	cases := []struct {
		name  string
		steps []step
	}{
		{"50 failures in one minute", []step{
			{func(e *env) { fail(e, reasonCeremony, 50) }, []map[string]string{now1(reasonCeremony)}},
			{func(e *env) { e.clock.advance(time.Minute); flushEnded(e) }, []map[string]string{
				now1(reasonCeremony), batch(reasonCeremony, 49, m0),
			}},
		}},
		{"a flush keeps the current minute", []step{
			{func(e *env) { fail(e, reasonCeremony, 3); e.clock.advance(59 * time.Second); flushEnded(e) }, []map[string]string{
				now1(reasonCeremony),
			}},
		}},
		{"reasons are counted apart", []step{
			{func(e *env) {
				fail(e, reasonCeremony, 3)
				fail(e, reasonMalformed, 2)
				fail(e, reasonCLICode, 1)
			}, []map[string]string{now1(reasonCeremony), now1(reasonMalformed), now1(reasonCLICode)}},
			{flushAll, []map[string]string{
				now1(reasonCeremony), now1(reasonMalformed), now1(reasonCLICode),
				batch(reasonCeremony, 2, m0), batch(reasonMalformed, 1, m0),
			}},
		}},
		{"each minute gets its own first entry", []step{
			{func(e *env) {
				fail(e, reasonCeremony, 2)
				e.clock.advance(time.Minute)
				fail(e, reasonCeremony, 3)
			}, []map[string]string{
				now1(reasonCeremony), batch(reasonCeremony, 1, m0), now1(reasonCeremony),
			}},
			{flushAll, []map[string]string{
				now1(reasonCeremony), batch(reasonCeremony, 1, m0), now1(reasonCeremony), batch(reasonCeremony, 2, m1),
			}},
		}},
		{"FlushFailures empties the counter", []step{
			{func(e *env) { fail(e, reasonCLICode, 4); flushAll(e) }, []map[string]string{
				now1(reasonCLICode), batch(reasonCLICode, 3, m0),
			}},
			{flushAll, []map[string]string{now1(reasonCLICode), batch(reasonCLICode, 3, m0)}},
			{func(e *env) { e.clock.advance(time.Hour); flushEnded(e) }, []map[string]string{
				now1(reasonCLICode), batch(reasonCLICode, 3, m0),
			}},
		}},
		{"a single failure needs no batch", []step{
			{func(e *env) { fail(e, reasonSignCount, 1); flushAll(e) }, []map[string]string{now1(reasonSignCount)}},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			for i, s := range tc.steps {
				s.do(e)
				recs := failRecords(t, e)
				if len(recs) != len(s.want) {
					t.Fatalf("step %d: %d entries %v, want %v", i, len(recs), details(recs), s.want)
				}
				for j, r := range recs {
					if !maps.Equal(r.Details, s.want[j]) {
						t.Fatalf("step %d: entries %v, want %v", i, details(recs), s.want)
					}
				}
			}
			e.svc.FlushFailures(context.Background())
			if n := len(e.svc.fails.counts); n != 0 {
				t.Fatalf("%d keys left after FlushFailures", n)
			}
		})
	}
}

func details(recs []audit.Record) []map[string]string {
	out := make([]map[string]string, len(recs))
	for i, r := range recs {
		out[i] = r.Details
	}
	return out
}

// A flush only appends: earlier entries keep their sequence numbers and
// details, and no entry carries more than reason, count and minute.
func TestFailCounterOnlyAppends(t *testing.T) {
	e := newEnv(t)
	e.setup()
	fail(e, reasonCeremony, 5)
	fail(e, reasonUnknownCredential, 2)
	all := func() []audit.Record {
		recs, err := e.log.List(context.Background(), audit.Filter{Limit: audit.MaxLimit})
		if err != nil {
			t.Fatal(err)
		}
		return recs
	}
	before := all()
	e.clock.advance(time.Minute)
	fail(e, reasonCeremony, 1) // flushes the ended minute first
	e.svc.FlushFailures(context.Background())
	after := all()
	if len(after) != len(before)+3 {
		t.Fatalf("%d entries after flush, want %d", len(after), len(before)+3)
	}
	// List returns newest first.
	for i, b := range before {
		a := after[len(after)-len(before)+i]
		if a.Seq != b.Seq || a.Action != b.Action || !maps.Equal(a.Details, b.Details) {
			t.Fatalf("entry %d changed: %+v, was %+v", b.Seq, a, b)
		}
	}
	allowed := map[string]bool{"reason": true, "count": true, "minute": true}
	for _, r := range failRecords(t, e) {
		if r.Actor != (audit.Actor{Type: audit.ActorSystem, ID: systemActorID}) || r.Target != (audit.Target{}) {
			t.Fatalf("entry %d: actor %v target %v", r.Seq, r.Actor, r.Target)
		}
		for k := range r.Details {
			if !allowed[k] {
				t.Fatalf("entry %d has detail %q", r.Seq, k)
			}
		}
	}
	if got := e.failures(); got[reasonCeremony] != 6 || got[reasonUnknownCredential] != 2 {
		t.Fatalf("counts = %v, want ceremony 6, unknown_credential 2", got)
	}
}

// Parallel failures across minutes with flushes in between lose and double
// count nothing (run with -race).
func TestFailCounterConcurrent(t *testing.T) {
	e := newEnv(t)
	reasons := []string{reasonCeremony, reasonMalformed, reasonCLICode}
	const workers, each = 6, 30
	var wg sync.WaitGroup
	stop := make(chan struct{})
	var flusher sync.WaitGroup
	flusher.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				e.clock.advance(20 * time.Second)
				e.svc.flushFailures(context.Background(), failMinute(e.clock.now()))
				e.svc.FlushFailures(context.Background())
			}
		}
	})
	for w := range workers {
		wg.Go(func() { fail(e, reasons[w%len(reasons)], each) })
	}
	wg.Wait()
	close(stop)
	flusher.Wait()
	got := e.failures()
	for _, r := range reasons {
		if got[r] != workers/len(reasons)*each {
			t.Fatalf("counts = %v, want %d per reason", got, workers/len(reasons)*each)
		}
	}
}

func TestRunFailCounter(t *testing.T) {
	old := failFlushInterval
	failFlushInterval = 5 * time.Millisecond
	t.Cleanup(func() { failFlushInterval = old })
	e := newEnv(t)
	fail(e, reasonCeremony, 4)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); e.svc.RunFailCounter(ctx) }()
	e.clock.advance(time.Minute)
	deadline := time.Now().Add(5 * time.Second)
	for len(failRecords(t, e)) < 2 {
		if time.Now().After(deadline) {
			t.Fatal("RunFailCounter did not write the ended minute")
		}
		time.Sleep(5 * time.Millisecond)
	}
	fail(e, reasonCeremony, 2) // current minute: stays in the counter
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("RunFailCounter did not return after cancel")
	}
	want := []map[string]string{now1(reasonCeremony), batch(reasonCeremony, 3, "2026-10-22T09:00:00Z"), now1(reasonCeremony)}
	if recs := failRecords(t, e); fmt.Sprint(details(recs)) != fmt.Sprint(want) {
		t.Fatalf("entries %v, want %v", details(recs), want)
	}
	if got := e.failures(); got[reasonCeremony] != 6 {
		t.Fatalf("counts = %v, want ceremony 6", got)
	}
}

// A request whose context is already cancelled (the client hung up) still
// writes the batch of the ended minute and its own first entry.
func TestLoginFailedCancelledRequest(t *testing.T) {
	e := newEnv(t)
	fail(e, reasonCLICode, 59)
	e.clock.advance(time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := e.svc.loginFailed(ctx, reasonCLICode, ErrVerification); !errors.Is(err, ErrVerification) {
		t.Fatalf("loginFailed = %v, want ErrVerification", err)
	}
	want := []map[string]string{now1(reasonCLICode), batch(reasonCLICode, 58, "2026-10-22T09:00:00Z"), now1(reasonCLICode)}
	if recs := failRecords(t, e); fmt.Sprint(details(recs)) != fmt.Sprint(want) {
		t.Fatalf("entries %v, want %v", details(recs), want)
	}
	if got := e.failures(); got[reasonCLICode] != 60 {
		t.Fatalf("counts = %v, want cli_code 60", got)
	}
}
