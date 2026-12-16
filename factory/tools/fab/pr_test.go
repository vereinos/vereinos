package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRequiredChecks(t *testing.T) {
	tests := []struct {
		name, data string
		want       []string
		err        bool
	}{
		{"no rules", `[]`, nil, false},
		{"rule without checks", `[{"type":"pull_request","parameters":{"required_approving_review_count":0}}]`, nil, false},
		{"one check", `[{"type":"deletion"},{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"check","integration_id":15368}],"strict_required_status_checks_policy":false}}]`, []string{"check"}, false},
		{"several rulesets, each name once", `[
			{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"check"},{"context":"Go / vet"}]}},
			{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"check"}]}}]`, []string{"check", "Go / vet"}, false},
		{"not JSON", `<html>`, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RequiredChecks([]byte(tt.data))
			if (err != nil) != tt.err {
				t.Fatalf("err = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPickPR(t *testing.T) {
	own := func(n int, state, head string) string {
		return fmt.Sprintf(`{"number":%d,"state":%q,"headRefOid":%q,"isCrossRepository":false,"headRepositoryOwner":{"login":"Vereinos"}}`, n, state, head)
	}
	fork := `{"number":99,"state":"OPEN","headRefOid":"evil","isCrossRepository":true,"headRepositoryOwner":{"login":"fremd"}}`
	other := `{"number":98,"state":"OPEN","headRefOid":"evil","isCrossRepository":false,"headRepositoryOwner":{"login":"fremd"}}`
	list := func(p ...string) string { return "[" + strings.Join(p, ",") + "]" }
	tests := []struct {
		name, data string
		want       PR
		ok         bool
	}{
		{"none", `[]`, PR{}, false},
		{"open wins over merged and closed", list(own(3, "CLOSED", "h"), own(5, "OPEN", "h"), own(4, "MERGED", "h")), PR{5, "OPEN", "h"}, true},
		{"open with another head is still reported", list(own(5, "OPEN", "old")), PR{5, "OPEN", "old"}, true},
		{"merged before closed", list(own(9, "CLOSED", "h"), own(4, "MERGED", "h")), PR{4, "MERGED", "h"}, true},
		{"newest closed", list(own(2, "CLOSED", "h"), own(7, "CLOSED", "h")), PR{7, "CLOSED", "h"}, true},
		{"merged with another head: the branch name is used again", list(own(4, "MERGED", "old")), PR{}, false},
		{"closed with another head", list(own(4, "CLOSED", "old")), PR{}, false},
		{"fork with the same branch name and a higher number", list(own(5, "OPEN", "h"), fork), PR{5, "OPEN", "h"}, true},
		{"only a fork", list(fork), PR{}, false},
		{"another owner", list(other), PR{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := PickPR([]byte(tt.data), "vereinos", "h")
			if err != nil || got != tt.want || ok != tt.ok {
				t.Errorf("got %v %v %v", got, ok, err)
			}
		})
	}
	if _, _, err := PickPR([]byte(`{`), "vereinos", "h"); err == nil {
		t.Error("broken JSON accepted")
	}
}

func TestCheckState(t *testing.T) {
	run := func(id, name, status, conclusion string) string {
		c := `null`
		if conclusion != "" {
			c = `"` + conclusion + `"`
		}
		return `{"id":` + id + `,"name":"` + name + `","status":"` + status + `","conclusion":` + c + `}`
	}
	runs := func(r ...string) string { return `{"total_count":1,"check_runs":[` + strings.Join(r, ",") + `]}` }
	tests := []struct {
		name, runs, statuses, want string
	}{
		{"nothing yet", runs(), `[]`, checkPending},
		{"success", runs(run("1", "check", "completed", "success")), `[]`, checkGreen},
		{"running", runs(run("1", "check", "in_progress", "")), `[]`, checkPending},
		{"queued", runs(run("1", "check", "queued", "")), `[]`, checkPending},
		{"failure", runs(run("1", "check", "completed", "failure")), `[]`, checkRed},
		{"cancelled", runs(run("1", "check", "completed", "cancelled")), `[]`, checkRed},
		{"timed out", runs(run("1", "check", "completed", "timed_out")), `[]`, checkRed},
		{"action required", runs(run("1", "check", "completed", "action_required")), `[]`, checkRed},
		{"neutral", runs(run("1", "check", "completed", "neutral")), `[]`, checkRed},
		{"skipped", runs(run("1", "check", "completed", "skipped")), `[]`, checkRed},
		{"newest run decides: red after green", runs(run("1", "check", "completed", "success"), run("2", "check", "completed", "failure")), `[]`, checkRed},
		{"newest run decides: green after red", runs(run("7", "check", "completed", "success"), run("3", "check", "completed", "failure")), `[]`, checkGreen},
		{"other check names do not count", runs(run("1", "lint", "completed", "success")), `[]`, checkPending},
		{"status success", runs(), `[{"id":2,"context":"check","state":"success"},{"id":1,"context":"check","state":"failure"}]`, checkGreen},
		{"newest status decides", runs(), `[{"id":1,"context":"check","state":"success"},{"id":2,"context":"check","state":"error"}]`, checkRed},
		{"status pending", runs(), `[{"id":1,"context":"check","state":"pending"}]`, checkPending},
		{"status of another context", runs(), `[{"id":1,"context":"lint","state":"success"}]`, checkPending},
		{"a run wins over a status", runs(run("1", "check", "in_progress", "")), `[{"id":5,"context":"check","state":"success"}]`, checkPending},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CheckState("check", []byte(tt.runs), []byte(tt.statuses))
			if err != nil || got != tt.want {
				t.Errorf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
	if _, err := CheckState("check", []byte(`{`), []byte(`[]`)); err == nil {
		t.Error("broken check runs accepted")
	}
	if _, err := CheckState("check", []byte(`{}`), []byte(`{`)); err == nil {
		t.Error("broken statuses accepted")
	}
}

func TestCmdPR(t *testing.T) {
	dir := t.TempDir()
	file := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	rules := file("rules.json", `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"check"},{"context":"vet"}]}}]`)
	prs := file("prs.json", `[{"number":12,"state":"OPEN","headRefOid":"abc","isCrossRepository":false,"headRepositoryOwner":{"login":"o"}}]`)
	none := file("none.json", `[]`)
	runs := file("runs.json", `{"check_runs":[{"id":1,"name":"check","status":"completed","conclusion":"success"}]}`)
	statuses := file("statuses.json", `[]`)
	tests := []struct {
		args []string
		code int
		out  string
	}{
		{[]string{"pr", "rules", rules}, 0, "check\nvet\n"},
		{[]string{"pr", "list", prs, "o", "abc"}, 0, "12 OPEN abc\n"},
		{[]string{"pr", "list", none, "o", "abc"}, 0, ""},
		{[]string{"pr", "list", prs}, 2, ""},
		{[]string{"pr", "check", "check", runs, statuses}, 0, "green\n"},
		{[]string{"pr", "check", "vet", runs, statuses}, 0, "pending\n"},
		{[]string{"pr", "check", "check", runs}, 2, ""},
		{[]string{"pr", "rules", filepath.Join(dir, "missing")}, 2, ""},
		{[]string{"pr"}, 2, ""},
	}
	for _, tt := range tests {
		var out, errOut bytes.Buffer
		if code := run(tt.args, &out, &errOut); code != tt.code || out.String() != tt.out {
			t.Errorf("%v: exit %d, out %q; want %d, %q (%s)", tt.args[1:], code, out.String(), tt.code, tt.out, errOut.String())
		}
	}
}

func TestDoneOptions(t *testing.T) {
	tests := []struct {
		args           []string
		review, commit string
		err            bool
	}{
		{nil, "", "", false},
		{[]string{"--review", "Zugang"}, "Zugang", "", false},
		{[]string{"--commit", "abc1234", "--review", "Zugang"}, "Zugang", "abc1234", false},
		{[]string{"--review"}, "", "", true},
		{[]string{"--review", ""}, "", "", true},
		{[]string{"--other", "x"}, "", "", true},
	}
	for _, tt := range tests {
		review, commit, err := doneOptions(tt.args)
		if (err != nil) != tt.err || review != tt.review || commit != tt.commit {
			t.Errorf("%q: %q %q %v", tt.args, review, commit, err)
		}
	}
}
