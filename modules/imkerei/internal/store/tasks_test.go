package store

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"
)

func flags(names ...string) []Observation {
	yes := true
	out := make([]Observation, 0, len(names))
	for _, n := range names {
		out = append(out, Observation{Type: "reminder_" + n, Flag: &yes})
	}
	return out
}

func openTaskKinds(t *testing.T, s *Store, actor Actor, apiary string) map[string]string {
	t.Helper()
	list, err := s.Tasks(context.Background(), actor, apiary)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, task := range list {
		if _, dup := out[task.Kind]; dup {
			t.Fatalf("two open tasks of kind %s", task.Kind)
		}
		out[task.Kind] = task.DueDate
	}
	return out
}

// TestInspectionTasks: each reminder flag of a completed inspection makes
// a task of its kind, due on the day of the inspection; a second one with
// the same flag adds none; a planned inspection makes none.
func TestInspectionTasks(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		flag, kind string
	}{
		{"needs_super", TaskAddSuper},
		{"honey_bound", TaskAddSuper},
		{"overcrowded", TaskAddSuper},
		{"requires_treatment", TaskTreat},
		{"low_stores", TaskFeed},
		{"queen_issues", TaskCheckQueen},
		{"prepare_for_winter", TaskWinterPrep},
	} {
		t.Run(tc.flag, func(t *testing.T) {
			f := newShareFixture(t)
			s := f.s
			// 23:30 UTC is the next day in Berlin.
			date := time.Date(2026, 10, 24, 23, 30, 0, 0, time.UTC)
			planned := Inspection{HiveID: f.hive.ID, Date: f.now.Add(48 * time.Hour), Status: InspectionScheduled, Observations: flags(tc.flag)}
			if _, err := s.CreateInspection(ctx, f.owner, planned); err != nil {
				t.Fatal(err)
			}
			if got := openTaskKinds(t, s, f.owner, ""); len(got) != 0 {
				t.Fatalf("planned inspection made tasks: %v", got)
			}
			for range 2 {
				if _, err := s.CreateInspection(ctx, f.editor, Inspection{HiveID: f.hive.ID, Date: date, Observations: flags(tc.flag)}); err != nil {
					t.Fatal(err)
				}
			}
			got := openTaskKinds(t, s, f.owner, f.a.ID)
			if len(got) != 1 || got[tc.kind] != "2026-10-25" {
				t.Errorf("tasks = %v, want %s on 2026-10-25", got, tc.kind)
			}
			list, _ := s.Tasks(ctx, f.owner, "")
			if list[0].Source != TaskFromInspection || list[0].SourceID == nil || list[0].HiveName != "Volk" {
				t.Errorf("task = %+v", list[0])
			}
		})
	}
}

// TestInspectionTasksTwoFlags: needs_super and low_stores make exactly
// one ADD_SUPER and one FEED; completing a planned inspection makes them
// then, and an edit of a completed one closes nothing.
func TestInspectionTasksTwoFlags(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	in, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: f.now.Add(time.Hour), Status: InspectionScheduled})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateInspection(ctx, f.owner, in.ID, func(i *Inspection) error {
		i.Status = InspectionCompleted
		i.Observations = flags("needs_super", "low_stores", "honey_bound")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{TaskAddSuper: "2026-10-26", TaskFeed: "2026-10-26"}
	if got := openTaskKinds(t, s, f.owner, ""); !maps.Equal(got, want) {
		t.Fatalf("tasks = %v, want %v", got, want)
	}
	list, _ := s.Tasks(ctx, f.owner, "")
	for _, task := range list {
		if _, err := s.UpdateTask(ctx, f.owner, task.ID, TaskChange{Status: ptrTo(TaskDone)}); err != nil {
			t.Fatal(err)
		}
	}
	// Notes change, the flags stay: the closed tasks are not made again.
	if _, err := s.UpdateInspection(ctx, f.owner, in.ID, func(i *Inspection) error {
		note := "x"
		i.Notes = &note
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := openTaskKinds(t, s, f.owner, ""); len(got) != 0 {
		t.Errorf("an edit made tasks again: %v", got)
	}
	// A flag added later makes its task.
	if _, err := s.UpdateInspection(ctx, f.owner, in.ID, func(i *Inspection) error {
		i.Observations = append(i.Observations, flags("queen_issues")...)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := openTaskKinds(t, s, f.owner, ""); !maps.Equal(got, map[string]string{TaskCheckQueen: "2026-10-26"}) {
		t.Errorf("tasks after a new flag = %v", got)
	}
}

func ptrTo[T any](v T) *T { return &v }

// TestWithdrawalTasks: a treatment with 30 days of withdrawal makes a
// WITHDRAWAL_END on the first day without it, across the change of
// daylight saving time; a new date moves it, a delete removes it; one
// without a period makes none.
func TestWithdrawalTasks(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	p, err := s.CreateTreatmentProduct(ctx, f.owner, TreatmentProduct{Name: "Mit Wartezeit", PhysicalForm: "LIQUID", WithdrawalPeriodDays: ptrTo(30)})
	if err != nil {
		t.Fatal(err)
	}
	// 2026-10-10 00:30 in Berlin (summer time); 30 days later is winter time.
	at := time.Date(2026, 10, 9, 22, 30, 0, 0, time.UTC)
	a, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, at, Treatment{Product: "x", ProductID: &p.ID}))
	if err != nil {
		t.Fatal(err)
	}
	if got := openTaskKinds(t, s, f.owner, ""); !maps.Equal(got, map[string]string{TaskWithdrawalEnd: "2026-11-09"}) {
		t.Fatalf("tasks = %v", got)
	}
	if _, err := s.UpdateAction(ctx, f.editor, a.ID, func(x *Action) error {
		x.Date = time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := openTaskKinds(t, s, f.owner, ""); !maps.Equal(got, map[string]string{TaskWithdrawalEnd: "2026-11-19"}) {
		t.Fatalf("tasks after the move = %v", got)
	}
	if err := s.DeleteAction(ctx, f.owner, a.ID); err != nil {
		t.Fatal(err)
	}
	if got := openTaskKinds(t, s, f.owner, ""); len(got) != 0 {
		t.Fatalf("tasks after the delete = %v", got)
	}
	if _, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, at, Treatment{Product: "frei", Quantity: ptrTo(3.0), Unit: "ml"})); err != nil {
		t.Fatal(err)
	}
	if got := openTaskKinds(t, s, f.owner, ""); len(got) != 0 {
		t.Fatalf("treatment without a period made %v", got)
	}
	// At an inspection: the treatment goes with the inspection.
	in, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: at,
		Actions: []Action{treatment("", time.Time{}, Treatment{Product: "x", ProductID: &p.ID})}})
	if err != nil {
		t.Fatal(err)
	}
	if got := openTaskKinds(t, s, f.owner, ""); !maps.Equal(got, map[string]string{TaskWithdrawalEnd: "2026-11-09"}) {
		t.Fatalf("tasks of the inspection = %v", got)
	}
	if _, err := s.UpdateInspection(ctx, f.owner, in.ID, func(i *Inspection) error {
		i.Date = at.AddDate(0, 0, 2)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := openTaskKinds(t, s, f.owner, ""); !maps.Equal(got, map[string]string{TaskWithdrawalEnd: "2026-11-11"}) {
		t.Fatalf("tasks after moving the inspection = %v", got)
	}
	if err := s.DeleteInspection(ctx, f.owner, in.ID, DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := openTaskKinds(t, s, f.owner, ""); len(got) != 0 {
		t.Fatalf("tasks after deleting the inspection = %v", got)
	}
}

// TestWithdrawalTaskOffline: a treatment from the offline queue makes its
// WITHDRAWAL_END once; a repeat of the request after the task was done
// makes no new one.
func TestWithdrawalTaskOffline(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	p, err := s.CreateTreatmentProduct(ctx, f.owner, TreatmentProduct{Name: "Mit Wartezeit", PhysicalForm: "LIQUID", WithdrawalPeriodDays: ptrTo(30)})
	if err != nil {
		t.Fatal(err)
	}
	client := "0b7e4c1a-2f3d-4e5a-9b6c-7d8e9f0a1b2c"
	a := treatment(f.hive.ID, time.Date(2026, 10, 9, 22, 30, 0, 0, time.UTC), Treatment{Product: "x", ProductID: &p.ID})
	a.ClientID = &client
	first, created, err := s.CreateActionOnce(ctx, f.editor, a)
	if err != nil || !created {
		t.Fatalf("first: %v, %v", created, err)
	}
	list, err := s.Tasks(ctx, f.owner, "")
	if err != nil || len(list) != 1 || list[0].Kind != TaskWithdrawalEnd || list[0].DueDate != "2026-11-09" {
		t.Fatalf("tasks = %+v, %v", list, err)
	}
	done := TaskDone
	if _, err := s.UpdateTask(ctx, f.owner, list[0].ID, TaskChange{Status: &done}); err != nil {
		t.Fatal(err)
	}
	again, created, err := s.CreateActionOnce(ctx, f.editor, a)
	if err != nil || created || again.ID != first.ID {
		t.Fatalf("repeat: %s, %v, %v", again.ID, created, err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM tasks WHERE source_id = ?`, first.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("tasks of the treatment = %d, %v", n, err)
	}
	if got := openTaskKinds(t, s, f.owner, ""); len(got) != 0 {
		t.Fatalf("open tasks after the repeat = %v", got)
	}
}

// TestTaskAccess: owner and helpers read the tasks of their apiaries,
// strangers get ErrNotFound; viewers may not change them.
func TestTaskAccess(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	if _, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: *f.now, Observations: flags("low_stores")}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []Actor{f.owner, f.editor, f.viewer} {
		list, err := s.Tasks(ctx, a, "")
		if err != nil || len(list) != 1 {
			t.Errorf("%s: %+v, %v", a.Sub, list, err)
		}
	}
	if list, err := s.Tasks(ctx, f.stranger, ""); err != nil || len(list) != 0 {
		t.Errorf("stranger sees %+v, %v", list, err)
	}
	if _, err := s.Tasks(ctx, f.stranger, f.a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("stranger at the apiary: %v", err)
	}
	list, _ := s.Tasks(ctx, f.owner, "")
	id := list[0].ID
	if _, err := s.UpdateTask(ctx, f.viewer, id, TaskChange{Status: ptrTo(TaskDone)}); !errors.Is(err, ErrForbidden) {
		t.Errorf("viewer: %v", err)
	}
	if _, err := s.UpdateTask(ctx, f.stranger, id, TaskChange{Status: ptrTo(TaskDone)}); !errors.Is(err, ErrNotFound) {
		t.Errorf("stranger: %v", err)
	}
	task, err := s.UpdateTask(ctx, f.editor, id, TaskChange{DueDate: ptrTo("2026-10-30")})
	if err != nil || task.DueDate != "2026-10-30" || task.Status != TaskOpen {
		t.Fatalf("moved: %+v, %v", task, err)
	}
	task, err = s.UpdateTask(ctx, f.editor, id, TaskChange{Status: ptrTo(TaskDismissed)})
	if err != nil || task.Status != TaskDismissed || task.ClosedAt == nil {
		t.Fatalf("dismissed: %+v, %v", task, err)
	}
	// Another open FEED meanwhile: the old one cannot open again.
	if _, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: *f.now, Observations: flags("low_stores")}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateTask(ctx, f.owner, id, TaskChange{Status: ptrTo(TaskOpen)}); !errors.Is(err, ErrTaskOpen) {
		t.Errorf("open twice: %v", err)
	}
	list, _ = s.Tasks(ctx, f.owner, "")
	if _, err := s.UpdateTask(ctx, f.owner, list[0].ID, TaskChange{Status: ptrTo(TaskDone)}); err != nil {
		t.Fatal(err)
	}
	task, err = s.UpdateTask(ctx, f.owner, id, TaskChange{Status: ptrTo(TaskOpen)})
	if err != nil || task.Status != TaskOpen || task.ClosedAt != nil {
		t.Errorf("open again: %+v, %v", task, err)
	}
}

// TestHarvestTasks: follow-ups of a completed harvest for its hives only.
func TestHarvestTasks(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	other, err := s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: "Anderes"})
	if err != nil {
		t.Fatal(err)
	}
	h, err := s.CreateHarvest(ctx, f.owner, HarvestInput{ApiaryID: f.a.ID, Date: *f.now, Hives: []HarvestHiveInput{{HiveID: f.hive.ID, FramesTaken: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CreateHarvestTask(ctx, f.owner, f.hive.ID, TaskRemoveSupers, h.ID, "2026-10-26"); !errors.Is(err, ErrHarvestTask) {
		t.Errorf("open harvest: %v", err)
	}
	if _, err := s.SetHarvestWeight(ctx, f.owner, h.ID, 5, "kg"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FinalizeHarvest(ctx, f.owner, h.ID); err != nil {
		t.Fatal(err)
	}
	task, created, err := s.CreateHarvestTask(ctx, f.editor, f.hive.ID, TaskPlanFeeding, h.ID, "2026-10-29")
	if err != nil || !created || task.Kind != TaskPlanFeeding || task.Source != TaskFromHarvest || task.DueDate != "2026-10-29" {
		t.Fatalf("created: %+v, %v, %v", task, created, err)
	}
	again, created, err := s.CreateHarvestTask(ctx, f.editor, f.hive.ID, TaskPlanFeeding, h.ID, "2026-10-30")
	if err != nil || created || again.ID != task.ID {
		t.Errorf("again: %+v, %v, %v", again, created, err)
	}
	for _, tc := range []struct {
		name  string
		actor Actor
		hive  string
		kind  string
		want  error
	}{
		{"hive not in harvest", f.owner, other.ID, TaskRemoveSupers, ErrHarvestTask},
		{"viewer", f.viewer, f.hive.ID, TaskRemoveSupers, ErrForbidden},
		{"stranger", f.stranger, f.hive.ID, TaskRemoveSupers, ErrNotFound},
	} {
		if _, _, err := s.CreateHarvestTask(ctx, tc.actor, tc.hive, tc.kind, h.ID, "2026-10-26"); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	if _, _, err := s.CreateHarvestTask(ctx, f.owner, f.hive.ID, TaskFeed, h.ID, "2026-10-26"); err == nil {
		t.Error("kind FEED accepted")
	}
}

// TestTaskNoticesAndPurge: notices only for keepers who switched them on,
// once per day; closed tasks go 90 days after closing.
func TestTaskNoticesAndPurge(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	if _, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: *f.now, Observations: flags("low_stores", "queen_issues")}); err != nil {
		t.Fatal(err)
	}
	day := s.Day(*f.now)
	if n, err := s.DueTaskNotices(ctx, day); err != nil || len(n) != 0 {
		t.Fatalf("notify off: %+v, %v", n, err)
	}
	if on, err := s.TaskSettings(ctx, "o"); err != nil || on {
		t.Fatalf("default: %v, %v", on, err)
	}
	if err := s.SetTaskSettings(ctx, "o", true); err != nil {
		t.Fatal(err)
	}
	if on, _ := s.TaskSettings(ctx, "o"); !on {
		t.Fatal("setting not stored")
	}
	n, err := s.DueTaskNotices(ctx, day)
	if err != nil || len(n) != 1 || n[0].OwnerSub != "o" || n[0].ApiaryID != f.a.ID || n[0].ApiaryName != "Garten" || len(n[0].TaskIDs) != 2 {
		t.Fatalf("notices: %+v, %v", n, err)
	}
	// A task due today that arrives after the count stays for the next run.
	if _, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: *f.now, Observations: flags("needs_super")}); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkTasksNotified(ctx, n[0].TaskIDs, day); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.DueTaskNotices(ctx, day); len(n) != 1 || len(n[0].TaskIDs) != 1 {
		t.Fatalf("late task: %+v", n)
	}
	late, _ := s.DueTaskNotices(ctx, day)
	if err := s.MarkTasksNotified(ctx, late[0].TaskIDs, day); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.DueTaskNotices(ctx, day); len(n) != 0 {
		t.Errorf("again: %+v", n)
	}
	list, _ := s.Tasks(ctx, f.owner, "")
	if _, err := s.UpdateTask(ctx, f.owner, list[0].ID, TaskChange{Status: ptrTo(TaskDone)}); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(TaskRetention - time.Minute)
	if n, err := s.PurgeTasks(ctx); err != nil || n != 0 {
		t.Errorf("purge too early: %d, %v", n, err)
	}
	*f.now = f.now.Add(2 * time.Minute)
	if n, err := s.PurgeTasks(ctx); err != nil || n != 1 {
		t.Errorf("purge: %d, %v", n, err)
	}
	if got := openTaskKinds(t, s, f.owner, ""); len(got) != 2 {
		t.Errorf("open tasks after the purge: %v", got)
	}
	if err := s.SetTaskSettings(ctx, "o", false); err != nil {
		t.Fatal(err)
	}
	if on, _ := s.TaskSettings(ctx, "o"); on {
		t.Error("still on")
	}
}

// TestTasksExportErase: the export holds tasks and the setting, erase
// removes both.
func TestTasksExportErase(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	if _, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: *f.now, Observations: flags("low_stores")}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTaskSettings(ctx, "o", true); err != nil {
		t.Fatal(err)
	}
	e, err := s.Export(ctx, "o")
	if err != nil || len(e.Tasks) != 1 || e.Tasks[0].Kind != TaskFeed || e.TaskSettings == nil || !e.TaskSettings.Notify {
		t.Fatalf("export: %+v, %+v, %v", e.Tasks, e.TaskSettings, err)
	}
	if e, _ := s.Export(ctx, "ed"); len(e.Tasks) != 0 || e.TaskSettings != nil {
		t.Errorf("helper export: %+v", e.Tasks)
	}
	if err := s.Erase(ctx, "o"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"tasks", "task_settings"} {
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s after erase: %d, %v", table, n, err)
		}
	}
}
