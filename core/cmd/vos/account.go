package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/vereinos/vereinos/core/internal/i18n"
)

const languagePath = "/api/v1/me/language"

// account runs `vos account <sub>`: settings of the signed-in account.
func (c *cli) account(sub string, args []string) error {
	if sub == "language" {
		return c.accountLanguage(args)
	}
	return unknownCommand("account " + sub)
}

// accountLanguage reads, sets or clears the language of the account. It
// is a personal setting like in the browser, so it needs no fresh
// confirmation.
func (c *cli) accountLanguage(args []string) error {
	set, flagURL := flags("account language")
	asJSON := set.Bool("json", false, "print the answer of the core")
	remove := set.Bool("clear", false, "remove the choice")
	pos, err := parseRange(set, args, 0, 1)
	if err != nil {
		return err
	}
	switch {
	case *remove && len(pos) == 1:
		return usagef("account language: give a language or --clear, not both")
	case *asJSON && (*remove || len(pos) == 1):
		return usagef("account language: --json only when reading the language")
	case len(pos) == 1 && !i18n.Valid(pos[0]):
		return usagef("account language: unknown language %q; one of %s", pos[0], strings.Join(i18n.Codes, ", "))
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	switch {
	case *remove:
		if err := cl.do(c.ctx, "PUT", languagePath, map[string]any{"language": nil}, nil); err != nil {
			return err
		}
		fmt.Fprintln(c.stdout, "Account language removed; the browser language applies.")
		return nil
	case len(pos) == 1:
		if err := cl.do(c.ctx, "PUT", languagePath, map[string]string{"language": pos[0]}, nil); err != nil {
			return err
		}
		fmt.Fprintf(c.stdout, "Account language set to %s (%s).\n", i18n.Name(pos[0]), pos[0])
		return nil
	}
	var raw json.RawMessage
	if err := cl.do(c.ctx, "GET", languagePath, nil, &raw); err != nil {
		return err
	}
	if *asJSON {
		return printJSON(c, raw)
	}
	var out struct {
		Language *string `json:"language"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("unexpected answer from the core: %w", err)
	}
	if out.Language == nil {
		fmt.Fprintln(c.stdout, "none")
		return nil
	}
	if name := i18n.Name(*out.Language); name != "" {
		fmt.Fprintf(c.stdout, "%s (%s)\n", *out.Language, name)
		return nil
	}
	fmt.Fprintln(c.stdout, *out.Language)
	return nil
}
