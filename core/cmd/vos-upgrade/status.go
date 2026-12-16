package main

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"

	"github.com/vereinos/vereinos/core/internal/updateproto"
)

// status prints the running update, if any, and the result of the last
// one with the path of its log, for root.
func (s *system) status(w io.Writer) int {
	if st, err := s.readState(); err == nil {
		fmt.Fprintf(w, "running: %s %s -> %s, phase %s\n", st.ID, st.From, st.To, printable(st.Phase))
	}
	data, err := readBelow(updateproto.MaxRequest, s.stateDir, updateproto.ResultFile)
	if err != nil {
		fmt.Fprintln(w, "no update has ended yet")
		return 0
	}
	var r updateproto.Result
	if err := json.Unmarshal(data, &r); err != nil || !updateproto.ValidID(r.ID) {
		fmt.Fprintf(w, "%s is unreadable\n", s.statePath(updateproto.ResultFile))
		return 1
	}
	fmt.Fprintf(w, "last update: %s %s -> %s\n", r.ID, printable(r.From), printable(r.To))
	fmt.Fprintf(w, "result:      %s\n", printable(r.Outcome))
	if r.Code != "" {
		fmt.Fprintf(w, "code:        %s (step %s)\n", printable(r.Code), printable(r.Step))
	}
	if r.Replays >= 0 {
		fmt.Fprintf(w, "erasures queued again: %d\n", r.Replays)
	}
	fmt.Fprintf(w, "finished:    %s\n", printable(r.FinishedAt))
	fmt.Fprintf(w, "log:         %s\n", filepath.Join(s.stateDir, updateproto.LogDir, r.ID+".log"))
	return 0
}
