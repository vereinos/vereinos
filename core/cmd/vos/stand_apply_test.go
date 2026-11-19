package main

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/stand"
)

var testPlanID = strings.Repeat("ab", 32)

func planAnswer(refusal string, steps ...map[string]any) map[string]any {
	s := []any{}
	for _, st := range steps {
		s = append(s, st)
	}
	return map[string]any{"plan_id": testPlanID, "applicable": refusal == "", "refusal": refusal, "steps": s,
		"blockers": []any{}, "notes": []any{map[string]string{"code": "config", "path": "config.log_level"}}}
}

func step(kind, module, from, to string) map[string]any {
	return map[string]any{"kind": kind, "module": module, "from": from, "to": to, "role": "", "name": "", "add": []string{}, "remove": []string{}}
}

func configStep(key, from, to string) map[string]any {
	s := step("config_set", "", from, to)
	s["key"] = key
	return s
}

// withNote adds a note to the answer plan.
func withNote(plan map[string]any, code, path string) map[string]any {
	plan["notes"] = append(plan["notes"].([]any), map[string]string{"code": code, "path": path})
	return plan
}

// roleStep is a role step; holders < 0 leaves them out.
func roleStep(kind, role, name string, add, remove []string, holders int) map[string]any {
	s := map[string]any{"kind": kind, "module": "", "from": "", "to": "", "role": role, "name": name, "add": add, "remove": remove}
	if holders >= 0 {
		s["holders"] = holders
	}
	return s
}

// structureStep is a structure step with keys, a name and, when reach is
// at least 0, its reach and confirm key.
func structureStep(kind string, fields map[string]any, reach int, confirm string) map[string]any {
	s := step(kind, "", "", "")
	for k, v := range fields {
		s[k] = v
	}
	if reach >= 0 {
		s["reach"], s["confirm"] = reach, confirm
	}
	return s
}

var structurePlan = withNote(planAnswer("",
	structureStep("department_create", map[string]any{"department": "tennis", "name": "Tennis"}, -1, ""),
	structureStep("fee_type_update", map[string]any{"department": "fussball", "fee_type": "jugend", "name": "Jugend\u202e"}, -1, ""),
	structureStep("group_create", map[string]any{"group": "tennis", "name": "Tennis", "group_kind": "rule",
		"rule": []any{map[string]any{"department": "tennis", "subtree": true, "fee_type": ""}}}, -1, ""),
	structureStep("group_update", map[string]any{"group": "aktive", "name": "", "rule": []any{map[string]any{"department": "fussball", "subtree": false, "fee_type": "jugend"}}}, 2, "group:aktive"),
	structureStep("role_group_bind", map[string]any{"role": "trainer", "group": "tennis"}, 0, "trainer@tennis"),
	step("verify", "", "", "")), "key_missing", "groups.vereinsheim.rule.tennis-jugend")

var rolesPlan = planAnswer("", roleStep("role_create", "jugend", "Jugendwart", []string{"core.members.read"}, []string{}, -1),
	roleStep("role_update", "kasse", "Kasse\u202e", []string{"kasse.bookings.write"}, []string{"kasse.bookings.read"}, 3), step("verify", "", "", ""))

var (
	updatePlan = planAnswer("", step("backup", "", "", ""), step("module_update", "imkerei", "2026.10.0", "2026.11.0"),
		step("module_update", "kasse", "2026.10.1", "2026.11.0"), step("verify", "", "", ""))
	emptyPlan = planAnswer("nothing_to_transport")
)

func transportJobs(state, code string, steps ...[2]string) map[string]any {
	s := []any{}
	mods := []string{"imkerei", "kasse"}
	from := []string{"2026.10.0", "2026.10.1"}
	for i, st := range steps {
		s = append(s, map[string]any{"module": mods[i], "from": from[i], "to": "2026.11.0", "state": st[0], "code": st[1]})
	}
	return map[string]any{"jobs": []any{map[string]any{"id": confirmID, "action": "transport", "module": "", "all": false, "purge": false,
		"state": state, "code": code, "started_at": "2026-11-10T14:31:00Z", "finished_at": nil, "steps": s}}}
}

var transportRequested = reply(http.StatusAccepted, map[string]any{"confirmation": map[string]any{"id": confirmID, "action": "transport", "module": "", "all": false,
	"plan_id": testPlanID, "expires_at": "2026-11-10T14:32:00Z"}})

// targetFile is the target stand of every test; the fake core answers
// with its own plan anyway.
var targetFile = filepath.Join("testdata", "stand-test.json")

func TestStandApply(t *testing.T) {
	statePath := "GET " + confirmationPath + confirmID
	confirmed := sequence(map[string]any{"id": confirmID, "state": "pending", "expires_at": "2026-11-10T14:32:00Z"},
		map[string]any{"id": confirmID, "state": "confirmed", "job": confirmID, "expires_at": "2026-11-10T14:32:00Z"})
	cases := []struct {
		name    string
		routes  map[string]http.HandlerFunc
		code    int
		stdout  []string
		without []string
		stderr  string
	}{
		{"applied and verified", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  sequence(updatePlan, emptyPlan),
			"POST " + transportApplyPath: transportRequested,
			statePath:                    confirmed,
			"GET " + modulesJobsPath: sequence(transportJobs("running", "", [2]string{"running", ""}, [2]string{"pending", ""}),
				transportJobs("succeeded", "", [2]string{"succeeded", ""}, [2]string{"succeeded", ""})),
		}, 0, []string{"1. backup: the supervisor backs up every module first\n", "2. module_update: imkerei 2026.10.0 -> 2026.11.0\n",
			"note: config.log_level: instance value; not transported\n", "imkerei 2026.10.0 -> 2026.11.0: updated\n", "kasse 2026.10.1 -> 2026.11.0: updated\n",
			"Transport done.\n", "verified: production has the versions, roles and structure of the target\n"}, nil, "Please confirm the plan in the browser"},
		{"started at once in a fresh browser session", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  sequence(updatePlan, emptyPlan),
			"POST " + transportApplyPath: reply(http.StatusAccepted, map[string]any{"job": transportJobs("running", "", [2]string{"pending", ""}, [2]string{"pending", ""})["jobs"].([]any)[0]}),
			"GET " + modulesJobsPath:     sequence(transportJobs("succeeded", "", [2]string{"succeeded", ""}, [2]string{"succeeded", ""})),
		}, 0, []string{"Transport done.\n", "verified: production"}, []string{"Please confirm", "role steps"},
			"Released; the supervisor backs up every module, then updates them one after the other"},
		{"modules and roles", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: sequence(planAnswer("", step("backup", "", "", ""), step("module_update", "imkerei", "2026.10.0", "2026.11.0"),
				roleStep("role_create", "jugend", "Jugendwart", []string{"core.members.read"}, []string{}, -1), step("verify", "", "", "")), emptyPlan),
			"POST " + transportApplyPath: reply(http.StatusAccepted, map[string]any{"roles_applied": true,
				"job": transportJobs("running", "", [2]string{"pending", ""})["jobs"].([]any)[0]}),
			"GET " + modulesJobsPath: sequence(transportJobs("succeeded", "", [2]string{"succeeded", ""})),
		}, 0, []string{"Transport done.\n", "verified: production"}, nil,
			"Released; the role steps are applied, the supervisor backs up every module, then updates them one after the other"},
		{"structure steps need a confirmation vos cannot give", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, structurePlan),
			"POST " + transportApplyPath: reply(http.StatusConflict, map[string]any{"error": "confirmation_required", "reach": map[string]int{"group:aktive": 2, "trainer@tennis": 0}}),
		}, 3, []string{"1. department_create: tennis: name \"Tennis\"; at the top\n",
			"2. fee_type_update: fussball/jugend: name -> \"Jugend\\u202e\"\n",
			"3. group_create: tennis: rule group, name \"Tennis\"; rule tennis (with sub-departments)\n",
			"4. group_update: aktive: rule -> fussball/jugend (affects 2 people; confirm group:aktive)\n",
			"5. role_group_bind: trainer: bound to group tennis (affects nobody yet; confirm trainer@tennis)\n",
			"note: groups.vereinsheim.rule.tennis-jugend: production has no department tennis-jugend; --with-departments brings it",
			"refused: the plan creates or changes departments, fee types or groups, or hands out roles through groups.\n",
			"which the web interface cannot give yet", "What works today: make the structure steps above by hand in Administration → Structure",
			"then run vos stand apply again for the roles and modules; nothing was done\n"}, []string{"\u202e", "affects 0"}, ""},
		{"a structure step without a right", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, structurePlan),
			"POST " + transportApplyPath: reply(http.StatusForbidden, map[string]any{"error": "roles_forbidden", "rights": []string{"core.groups.write", "x\x1b[2J"}}),
		}, 1, nil, []string{"\x1b"}, "the structure steps need the right core.groups.write, which you do not have"},
		{"escalation at release", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, rolesPlan),
			"POST " + transportApplyPath: reply(http.StatusForbidden, map[string]any{"error": "roles_forbidden"}),
		}, 1, nil, nil, "you may not grant rights you do not hold yourself or hand out a role you may not assign"},
		{"a structure step production does not take", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, structurePlan),
			"POST " + transportApplyPath: reply(http.StatusConflict, map[string]any{"error": "structure_invalid"}),
		}, 3, []string{"refused: production does not take a step of the club structure", "the log of the core names the step (journalctl -u vos-core)"}, nil, ""},
		{"structure applied", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  sequence(structurePlan, emptyPlan),
			"POST " + transportApplyPath: reply(http.StatusOK, map[string]any{"roles_applied": true, "verified": true}),
		}, 0, []string{"Role and structure steps applied.\n", "verified: production"}, nil, ""},
		{"a structure step with an invalid key", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, planAnswer("", structureStep("group_create", map[string]any{"group": "Tennis; rm -rf", "name": "T", "group_kind": "manual"}, -1, ""))),
		}, 1, nil, []string{"rm -rf"}, "unexpected answer from the core"},
		{"a reach with an invalid confirm key", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, planAnswer("", structureStep("role_group_bind", map[string]any{"role": "a", "group": "b"}, 1, "\u001b[2J"))),
		}, 1, nil, nil, "unexpected answer from the core"},
		{"nothing to do", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, emptyPlan),
		}, 0, []string{"nothing to transport\n"}, []string{"1. "}, ""},
		{"job failed", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, updatePlan),
			"POST " + transportApplyPath: transportRequested,
			statePath:                    confirmed,
			"GET " + modulesJobsPath:     sequence(transportJobs("failed", "start_timeout", [2]string{"failed", "start_timeout"}, [2]string{"skipped", ""})),
		}, 1, []string{"imkerei 2026.10.0 -> 2026.11.0: failed (start_timeout); the supervisor rolled it back\n", "kasse -> 2026.11.0: skipped\n"},
			[]string{"Transport done.", "verified"}, "failed (start_timeout); updates before it stay"},
		{"not verified", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  sequence(updatePlan, updatePlan),
			"POST " + transportApplyPath: transportRequested,
			statePath:                    confirmed,
			"GET " + modulesJobsPath:     sequence(transportJobs("succeeded", "", [2]string{"succeeded", ""}, [2]string{"succeeded", ""})),
		}, 1, []string{"Transport done.\n"}, []string{"verified:"}, "the plan of the core is not empty yet"},
		{"core update first, declined", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, coreUpdatePlan),
			"GET " + coreUpdatePath:     reply(http.StatusOK, coreState("", "", nil)),
		}, 3, []string{"2. core_update: core 2026.11.1 -> 2026.11.2, first and on its own; back to 2026.11.1 if the new core does not start\n",
			"the core must be updated first", "Update the core from 2026.11.1 to 2026.11.2 now?", "Nothing was done."}, nil, ""},
		{"configuration by hand", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, withNote(planAnswer("config_by_hand", step("backup", "", "", ""),
				configStep("member_retention_years", "3", "2"), step("module_update", "imkerei", "2026.10.0", "2026.11.0"), step("verify", "", "", "")),
				"retention_shorter", "config.member_retention_years")),
		}, 3, []string{"2. config_set: member_retention_years 3 -> 2, by hand; the core reads the file only at start\n" +
			"   sudo -u vereinos vos-core backup create &&\n" +
			"   sudo vos-core config set member_retention_years 2 &&\n   sudo systemctl restart vos-core\n" +
			"   warning: after the restart the core at once erases members whose shorter period has ended\n   warning: back up the core first with sudo -u vereinos vos-core backup create\n3. module_update:",
			"refused: the plan changes settings of the configuration file", "then run vos stand apply again.\n"},
			[]string{"note: config.member_retention_years"}, ""},
		{"zero years", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, withNote(planAnswer("config_by_hand", step("backup", "", "", ""),
				configStep("member_retention_years", "3", "0"), step("verify", "", "", "")),
				"retention_shorter", "config.member_retention_years")),
		}, 3, []string{"   sudo -u vereinos vos-core backup create &&\n   sudo vos-core config set member_retention_years 0 &&\n",
			"   warning: after the restart the core at once erases all members who have left\n   warning: back up the core first with sudo -u vereinos vos-core backup create\n"},
			[]string{"shorter period"}, ""},
		{"longer retention needs no core backup", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, planAnswer("config_by_hand", step("backup", "", "", ""),
				configStep("member_retention_years", "2", "4"), step("verify", "", "", ""))),
		}, 3, []string{"2. config_set: member_retention_years 2 -> 4, by hand; the core reads the file only at start\n   sudo vos-core config set member_retention_years 4 &&\n"},
			[]string{"backup create", "warning"}, ""},
		{"configuration refused at release", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, updatePlan),
			"POST " + transportApplyPath: reply(http.StatusConflict, map[string]string{"error": "config_by_hand"}),
		}, 3, []string{"refused: the plan changes settings of the configuration file"}, nil, ""},
		{"invalid value from the core", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, planAnswer("config_by_hand", configStep("member_retention_years", "3", "2; rm -rf /"))),
		}, 1, nil, []string{"rm -rf", "sudo"}, "unexpected answer from the core"},
		{"other key from the core", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, planAnswer("config_by_hand", configStep("log_level", "1", "2"))),
		}, 1, nil, []string{"log_level", "sudo"}, "unexpected answer from the core"},
		{"install by hand", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, planAnswer("install_by_hand", step("backup", "", "", ""),
				step("module_install", "chat", "", "2026.11.0"), step("verify", "", "", ""))),
		}, 3, []string{"module_install: chat 2026.11.0, by hand", "refused: a module is new"}, nil, ""},
		{"blocked", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, map[string]any{"plan_id": testPlanID, "applicable": false, "refusal": "blocked", "steps": []any{}, "notes": []any{},
				"blockers": []any{map[string]string{"code": "downgrade", "module": "imkerei", "side": "", "from": "2026.11.0", "to": "2026.10.9"}}}),
		}, 3, []string{"blocked: downgrade: module imkerei: the target 2026.10.9 is older than the current 2026.11.0\n", "refused: the plan is blocked"}, nil, ""},
		{"refused at release", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, updatePlan),
			"POST " + transportApplyPath: reply(http.StatusConflict, map[string]string{"error": "install_by_hand"}),
		}, 3, []string{"refused: a module is new"}, nil, ""},
		{"plan changed", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, updatePlan),
			"POST " + transportApplyPath: reply(http.StatusConflict, map[string]string{"error": "plan_changed"}),
		}, 1, nil, nil, "the stand of production changed while the plan was shown"},
		{"plan changed before the confirmation", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, updatePlan),
			"POST " + transportApplyPath: transportRequested,
			statePath:                    sequence(map[string]any{"id": confirmID, "state": "failed", "code": "plan_changed"}),
		}, 1, nil, nil, "changed since the plan was shown; nothing was done"},
		{"outside the web terminal", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, updatePlan),
			"POST " + transportApplyPath: reply(http.StatusForbidden, map[string]string{"error": "reauth_required"}),
		}, 1, nil, nil, "works only in the web terminal"},
		{"without the right", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusForbidden, map[string]any{"error": "forbidden", "rights": []string{"core.transport.apply"}}),
		}, 1, nil, nil, "this needs the right core.transport.apply"},
		{"supervisor down", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusServiceUnavailable, map[string]string{"error": "supervisor_unavailable"}),
		}, 1, nil, nil, "cannot reach the supervisor"},
		{"roles only", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  sequence(rolesPlan, emptyPlan),
			"POST " + transportApplyPath: transportRequested,
			statePath: sequence(map[string]any{"id": confirmID, "state": "pending", "expires_at": "2026-11-10T14:32:00Z"},
				map[string]any{"id": confirmID, "state": "confirmed", "done": true, "expires_at": "2026-11-10T14:32:00Z"}),
		}, 0, []string{`1. role_create: jugend: name "Jugendwart"; rights +core.members.read` + "\n",
			`2. role_update: kasse: name -> "Kasse\u202e"; rights -kasse.bookings.read +kasse.bookings.write (3 accounts hold this role;`,
			"Role steps applied.\n", "verified: production has the versions, roles and structure of the target\n"}, []string{"\u202e", "Transport done."}, "Please confirm"},
		{"roles applied, job not started", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, rolesPlan),
			"POST " + transportApplyPath: transportRequested,
			statePath:                    sequence(map[string]any{"id": confirmID, "state": "failed", "code": "roles_applied_only"}),
		}, 1, nil, nil, "the role steps were applied, but the supervisor is busy"},
		{"unknown right", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, planAnswer("unknown_right",
				roleStep("role_create", "kasse", "Kasse", []string{"kasse.bookings.write"}, []string{}, -1), step("verify", "", "", ""))),
		}, 3, []string{"refused: a role gets a right this installation does not know", "Administration → Modules"}, nil, ""},
		{"missing prerequisite at release", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, rolesPlan),
			"POST " + transportApplyPath: reply(http.StatusConflict, map[string]string{"error": "missing_requirement"}),
		}, 3, []string{"refused: a role of the stand file lacks a right another of its rights needs", "nothing was done"}, []string{"missing_requirement"}, ""},
		{"missing prerequisite after the confirmation", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, rolesPlan),
			"POST " + transportApplyPath: transportRequested,
			statePath:                    sequence(map[string]any{"id": confirmID, "state": "failed", "code": "missing_requirement"}),
		}, 1, nil, nil, "the plan can no longer be applied: refused: a role of the stand file lacks a right"},
		{"escalation", map[string]http.HandlerFunc{
			"POST " + transportPlanPath:  reply(http.StatusOK, rolesPlan),
			"POST " + transportApplyPath: transportRequested,
			statePath:                    sequence(map[string]any{"id": confirmID, "state": "failed", "code": "roles_forbidden"}),
		}, 1, nil, nil, "rights you do not hold yourself"},
		{"invalid right from the core", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, planAnswer("", roleStep("role_create", "kasse", "Kasse", []string{"x;\x1b[2J"}, []string{}, -1))),
		}, 1, nil, []string{"\x1b"}, "unexpected answer from the core"},
		{"control characters from the core", map[string]http.HandlerFunc{
			"POST " + transportPlanPath: reply(http.StatusOK, planAnswer("", step("module_update", "imkerei\x1b[2J", "2026.10.0", "2026.11.0"))),
		}, 1, nil, []string{"\x1b"}, "unexpected answer from the core"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			configDir(t)
			fastPoll(t)
			f := newFakeCore(t, tc.routes)
			r := runCLI(t, signIn(t, f), "", "stand", "apply", targetFile)
			if r.code != tc.code || !strings.Contains(r.stderr, tc.stderr) {
				t.Fatalf("exit %d, want %d\nstdout %q\nstderr %q", r.code, tc.code, r.stdout, r.stderr)
			}
			for _, s := range tc.stdout {
				if !strings.Contains(r.stdout, s) {
					t.Errorf("stdout %q lacks %q", r.stdout, s)
				}
			}
			for _, s := range tc.without {
				if strings.Contains(r.stdout+r.stderr, s) {
					t.Errorf("output has %q", s)
				}
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			// The core gets the target only, and the plan it showed.
			for _, b := range f.bodies["POST "+transportApplyPath] {
				if len(b) != 2 || b["plan_id"] != testPlanID || b["stand"] == nil {
					t.Fatalf("apply body %v", b)
				}
			}
			for _, b := range f.bodies["POST "+transportPlanPath] {
				if b["format"] != stand.Format {
					t.Fatalf("plan body %v", b)
				}
			}
		})
	}
}

func TestStandApplyUsage(t *testing.T) {
	dir := t.TempDir()
	invalid := filepath.Join(dir, "x.json")
	if err := os.WriteFile(invalid, []byte(`{"format":"other"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args   []string
		stderr string
	}{
		{nil, "want 1 argument(s), got 0"},
		{[]string{"a.json", "b.json"}, "want 1 argument(s), got 2"},
		{[]string{filepath.Join(dir, "none.json")}, "stand apply: "},
		{[]string{invalid}, "not a vereinos-stand/2 file"},
	} {
		r := runCLI(t, nil, "", append([]string{"stand", "apply"}, tc.args...)...)
		if r.code != 2 || !strings.Contains(r.stderr, tc.stderr) || r.stdout != "" {
			t.Fatalf("%v: %+v", tc.args, r)
		}
	}
}

// Ctrl-C after the release only stops the waiting: exit 130, the
// transport continues.
func TestStandApplyInterrupted(t *testing.T) {
	configDir(t)
	fastPoll(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var once sync.Once
	f := newFakeCore(t, map[string]http.HandlerFunc{
		"POST " + transportPlanPath:              reply(http.StatusOK, updatePlan),
		"POST " + transportApplyPath:             transportRequested,
		"GET " + confirmationPath + confirmID:    reply(http.StatusOK, map[string]any{"id": confirmID, "state": "confirmed", "job": confirmID}),
		"DELETE " + confirmationPath + confirmID: reply(http.StatusConflict, map[string]string{"error": "confirmation_closed"}),
		"GET " + modulesJobsPath: func(w http.ResponseWriter, _ *http.Request) {
			once.Do(cancel)
			writeJSONResponse(w, http.StatusOK, transportJobs("running", "", [2]string{"running", ""}, [2]string{"pending", ""}))
		},
	})
	env := signIn(t, f)
	var out, errOut bytes.Buffer
	code := runContext(ctx, []string{"stand", "apply", targetFile}, strings.NewReader(""), &out, &errOut, func(k string) string { return env[k] })
	if code != 130 || !strings.Contains(errOut.String(), "the transport continues on the server") {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
}

func TestTransportFailedBackupKey(t *testing.T) {
	for code, want := range map[string]string{
		"no_recipients":         "vos-core backup keygen",
		"recipients_unreadable": "sudo chmod 644 /etc/vereinos/backup-recipients.txt",
	} {
		if got := transportFailed(code); !strings.Contains(got, want) || !strings.Contains(got, "nothing was updated") {
			t.Errorf("%s: %q", code, got)
		}
	}
}
