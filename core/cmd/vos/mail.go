package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"
)

// broadcastsPath is the club mail API (docs/e-mail.md#rundmail).
const broadcastsPath = "/api/v1/mail/broadcasts"

// maxTextFile is how much of the text file vos reads; the core takes
// 20 000 characters, so more is a mistake.
const maxTextFile = 1 << 20

// maxCandidates is how many targets a message about an unknown or
// ambiguous target lists.
const maxCandidates = 20

// mail runs `vos mail <sub>`.
func (c *cli) mail(sub string, args []string) error {
	switch sub {
	case "broadcast":
		return c.mailBroadcast(args)
	case "broadcasts":
		return c.mailBroadcasts(args)
	case "cancel", "pause", "resume":
		return c.mailRunAction(sub, args)
	}
	return unknownCommand("mail " + sub)
}

type mailTarget struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type mailTargets struct {
	Departments []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"departments"`
	Groups []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"groups"`
	Mailbox string `json:"mailbox"`
}

// mailBroadcast sends a club mail like the wizard in the browser: it
// checks the arguments, resolves the target, shows the numbers of the
// preview on stderr and sends only with --yes, after a fresh confirmation.
// It keeps, caches and logs neither subject nor text.
func (c *cli) mailBroadcast(args []string) error {
	set, flagURL := flags("mail broadcast")
	department := set.String("department", "", "id of a department")
	group := set.String("group", "", "id or exact name of a group")
	club := set.Bool("club", false, "every member (mandatory notice only)")
	subject := set.String("subject", "", "subject")
	textFile := set.String("text-file", "", "file with the text, - for stdin")
	lang := set.String("lang", "de", "language of the footer: de or en")
	mandatory := set.Bool("mandatory", false, "mandatory notice under the statutes")
	basis := set.String("basis", "", "basis of the mandatory notice")
	dryRun := set.Bool("dry-run", false, "stop after the preview")
	yes := set.Bool("yes", false, "send")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	targets := 0
	for _, given := range []bool{*department != "", *group != "", *club} {
		if given {
			targets++
		}
	}
	switch {
	case targets != 1:
		return usagef("mail broadcast: name exactly one target: --department <id>, --group <id|name> or --club")
	case *club && !*mandatory:
		return usagef("mail broadcast: --club needs --mandatory: all members can be written to only with a mandatory notice")
	case *basis != "" && !*mandatory:
		return usagef("mail broadcast: --basis goes with --mandatory only")
	case strings.TrimSpace(*subject) == "":
		return usagef("mail broadcast: --subject is missing")
	case *textFile == "":
		return usagef("mail broadcast: --text-file is missing (a file, or - for stdin)")
	case *lang != "de" && *lang != "en":
		return usagef("mail broadcast: --lang must be de or en")
	}
	text, err := c.readText(*textFile)
	if err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var ts mailTargets
	if err := cl.do(c.ctx, "GET", broadcastsPath+"/targets", nil, &ts); err != nil {
		return mailError(err)
	}
	switch ts.Mailbox {
	case "ready":
	case "not_configured", "password_missing":
		return mailError(&apiError{status: http.StatusConflict, code: ts.Mailbox})
	default:
		return errors.New("the club's mailbox is not ready; check it in the browser under Administration → Club → Email")
	}
	target, err := resolveTarget(ts, *department, *group, *club)
	if err != nil {
		return err
	}
	var n struct {
		Recipients int `json:"recipients"`
		NoAddress  int `json:"no_address"`
		Objected   int `json:"objected"`
	}
	preview := map[string]any{"target": target, "mandatory": *mandatory}
	if err := cl.do(c.ctx, "POST", broadcastsPath+"/preview", preview, &n); err != nil {
		return mailError(err)
	}
	unsubscribed := "they do not get it"
	if *mandatory {
		unsubscribed = "they get it anyway (mandatory notice)"
	}
	fmt.Fprintf(c.stderr, "Recipients: %d\nWithout address: %d\nUnsubscribed: %d – %s\n", n.Recipients, n.NoAddress, n.Objected, unsubscribed)
	if *dryRun {
		return nil
	}
	if !*yes {
		return usagef("mail broadcast: nothing was sent; add --yes to send")
	}
	body := map[string]any{"target": target, "subject": *subject, "text": text, "lang": *lang, "mandatory": *mandatory, "basis": *basis}
	var out struct {
		ID string `json:"id"`
	}
	err = c.withReauth(cl, func() error { return cl.do(c.ctx, "POST", broadcastsPath, body, &out) })
	if errors.Is(err, errNoInput) && *textFile == "-" {
		return errors.New("this command needs a fresh confirmation, but stdin held the text, so vos cannot ask for the code; " +
			"run it with --text-file <file>, or sign in again with vos login and send at once")
	}
	if err != nil {
		return mailError(err)
	}
	fmt.Fprintln(c.stdout, out.ID)
	return nil
}

// readText reads the text from path, or from stdin for "-", at most
// maxTextFile bytes; it must not be empty.
func (c *cli) readText(path string) (string, error) {
	var r io.Reader = c.in
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return "", usagef("mail broadcast: cannot read the text file: %v", errors.Unwrap(err))
		}
		defer f.Close()
		r = f
	}
	data, err := io.ReadAll(io.LimitReader(r, maxTextFile+1))
	switch {
	case err != nil:
		return "", usagef("mail broadcast: cannot read the text: %v", err)
	case len(data) > maxTextFile:
		return "", usagef("mail broadcast: the text is larger than 1 MiB")
	case !utf8.Valid(data):
		return "", usagef("mail broadcast: the text is not UTF-8")
	case strings.TrimSpace(string(data)) == "":
		return "", usagef("mail broadcast: the text is empty")
	}
	return string(data), nil
}

// resolveTarget finds the target among those the core offers: a
// department by its id, a group by its id or exact name. It never repeats
// what was typed, which may be a name.
func resolveTarget(ts mailTargets, department, group string, club bool) (mailTarget, error) {
	switch {
	case club:
		return mailTarget{Kind: "club", ID: ""}, nil
	case department != "":
		var all []string
		for _, d := range ts.Departments {
			if d.ID == department {
				return mailTarget{Kind: "department", ID: d.ID}, nil
			}
			all = append(all, d.ID+"  "+printable(d.Name))
		}
		return mailTarget{}, candidates("no department you may write to has this id", all)
	}
	var byName, all []string
	id := ""
	for _, g := range ts.Groups {
		if g.ID == group {
			return mailTarget{Kind: "group", ID: g.ID}, nil
		}
		if g.Name == group {
			byName, id = append(byName, g.ID+"  "+printable(g.Name)), g.ID
		}
		all = append(all, g.ID+"  "+printable(g.Name))
	}
	switch len(byName) {
	case 1:
		return mailTarget{Kind: "group", ID: id}, nil
	case 0:
		if len(ts.Groups) == 0 {
			return mailTarget{}, usagef("mail broadcast: you may not write to groups (that needs core.mail.broadcast for the whole club)")
		}
		return mailTarget{}, candidates("no group you may write to has this id or name", all)
	}
	return mailTarget{}, candidates("several groups have this name; name one by its id", byName)
}

func candidates(msg string, list []string) error {
	if len(list) == 0 {
		return usagef("mail broadcast: %s, and there is none", msg)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "mail broadcast: %s. Candidates:", msg)
	for _, l := range list[:min(len(list), maxCandidates)] {
		b.WriteString("\n  " + l)
	}
	if len(list) > maxCandidates {
		fmt.Fprintf(&b, "\n  … and %d more", len(list)-maxCandidates)
	}
	return usagef("%s", b.String())
}

// mailError explains the answers of the club mail API; others go to
// describe. No message repeats subject, text or basis.
func mailError(err error) error {
	var ae *apiError
	if !errors.As(err, &ae) {
		return err
	}
	switch {
	case ae.status == http.StatusConflict && ae.code == "not_configured":
		return errors.New("the club's mailbox is not set up; set it up in the browser under Administration → Club → Email")
	case ae.status == http.StatusConflict && ae.code == "password_missing":
		return errors.New("the password of the club's mailbox is missing (after a restore or a new key); enter it again under Administration → Club → Email")
	case ae.status == http.StatusConflict && ae.code == "no_recipients":
		return errors.New("no member of this target can get the mail (no address, or unsubscribed); nothing was sent")
	case ae.status == http.StatusConflict && ae.code == "finished":
		return errors.New("the run has ended already; nothing was changed")
	case ae.status == http.StatusTooManyRequests && ae.code == "rate_limited":
		return rateLimited(ae.fields["limit"], ae.fields["max"])
	case ae.status == http.StatusForbidden && ae.code == "forbidden" && len(ae.rights) == 1 && ae.rights[0] == "core.mail.mandatory":
		return errors.New("not allowed: a mandatory notice to this target needs core.mail.mandatory for it, or core.mail.broadcast for the whole club; ask an administrator")
	case ae.status == http.StatusBadRequest:
		if msg := fieldMessage(ae.fields); msg != "" {
			return errors.New(msg)
		}
	}
	return err
}

// rateLimited names the limit the core reports, with its number.
func rateLimited(limit, maxN string) error {
	if _, err := strconv.Atoi(maxN); err != nil {
		maxN = "a few"
	}
	switch limit {
	case "recipients":
		return fmt.Errorf("too many recipients: a run may reach at most %s members; choose a smaller target", maxN)
	case "per_day":
		return fmt.Errorf("too many runs: at most %s per account in 24 hours; try again later", maxN)
	case "queued":
		return fmt.Errorf("too many runs waiting: at most %s at a time; wait until one is done", maxN)
	}
	return errors.New("too many runs; try again later")
}

// fieldMessages explain 400 invalid by field and code.
var fieldMessages = map[string]map[string]string{
	"subject": {
		"required":      "--subject is empty",
		"too_long":      "--subject is too long: at most 200 characters",
		"invalid_chars": "--subject must be one line without control characters",
	},
	"text": {
		"required":      "the text is empty",
		"too_long":      "the text is too long: at most 20 000 characters",
		"invalid_chars": "the text holds control characters other than line breaks and tabs",
	},
	"basis": {
		"required":      "--basis is needed: a mandatory notice to a department names its basis, such as § 9 of the department's rules",
		"too_long":      "--basis is too long: at most 120 characters",
		"invalid_chars": "--basis must be one line without control characters",
	},
}

// fieldMessage joins the messages of the fields it knows, "" if none.
func fieldMessage(fields map[string]string) string {
	var msgs []string
	for _, f := range []string{"subject", "text", "basis"} {
		if m := fieldMessages[f][fields[f]]; m != "" {
			msgs = append(msgs, m)
		}
	}
	return strings.Join(msgs, "; ")
}

type mailRun struct {
	ID         string     `json:"id"`
	Target     mailTarget `json:"target"`
	TargetName string     `json:"target_name"`
	Mandatory  bool       `json:"mandatory"`
	Status     string     `json:"status"`
	Recipients int        `json:"recipients"`
	Sent       int        `json:"sent"`
	Failed     int        `json:"failed"`
	CreatedAt  time.Time  `json:"created_at"`
	PausedAt   *time.Time `json:"paused_at"`
}

// mailBroadcasts lists the runs as the API does: never subject or text.
func (c *cli) mailBroadcasts(args []string) error {
	set, flagURL := flags("mail broadcasts")
	asJSON := set.Bool("json", false, "print the answer of the core")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if err := cl.do(c.ctx, "GET", broadcastsPath, nil, &raw); err != nil {
		return mailError(err)
	}
	if *asJSON {
		_, err := fmt.Fprintf(c.stdout, "%s\n", raw)
		return err
	}
	var out struct {
		Runs []mailRun `json:"runs"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("unexpected answer from the core: %w", err)
	}
	tw := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSTARTED\tTARGET\tSTATUS\tSENT/FAILED/RECIPIENTS\tFLAGS")
	for _, r := range out.Runs {
		target := printable(r.TargetName)
		if r.Target.Kind == "club" {
			target = "all members"
		}
		var marks []string
		if r.Mandatory {
			marks = append(marks, "mandatory")
		}
		if r.PausedAt != nil {
			marks = append(marks, "paused")
		}
		flagsCol := strings.Join(marks, ",")
		if flagsCol == "" {
			flagsCol = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d/%d/%d\t%s\n", printable(r.ID), r.CreatedAt.Local().Format("2006-01-02 15:04"), target,
			printable(r.Status), r.Sent, r.Failed, r.Recipients, flagsCol)
	}
	return tw.Flush()
}

// mailRunAction cancels, pauses or resumes a run.
func (c *cli) mailRunAction(action string, args []string) error {
	set, flagURL := flags("mail " + action)
	pos, err := parse(set, args, 1)
	if err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	if err := cl.do(c.ctx, "POST", broadcastsPath+"/"+url.PathEscape(pos[0])+"/"+action, nil, nil); err != nil {
		return mailError(err)
	}
	fmt.Fprintln(c.stdout, map[string]string{"cancel": "cancelled", "pause": "paused", "resume": "resumed"}[action])
	return nil
}
