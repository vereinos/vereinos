package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/ai"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
)

// processorContractHint is printed by `ai set` for a provider outside the
// club without --processor-contract.
const processorContractHint = "Note: the provider processes data on behalf of the club. This needs a data processing agreement (Art. 28 GDPR) with it. Once you have one, run `vos-core ai set` again with --processor-contract; the record of processing activities says whether there is one."

// runAI is `vos-core ai set|show|remove|test`: the AI provider the
// assistants of the core may ask (package ai, docs/datenschutz/ki.md). The
// AI is off until `set`. Like external-login it runs on the server as the
// owner of the database, with the actor system/cli; the API key is read
// from stdin only. Exit codes: 0 on success, 1 if the database fails or
// the test call fails, 2 for invalid usage or input, a missing or unusable
// core.key and when run as the wrong user.
func runAI(ctx context.Context, args []string, env recoverEnv) int {
	errf := func(format string, a ...any) { fmt.Fprintf(env.stderr, "vos-core ai: "+format+"\n", a...) }
	usage := func() {
		fmt.Fprintln(env.stderr, "usage: vos-core ai set --base-url <url> --model <name> [--api-key-stdin] --tasks <task,…> --country <CC|local> [--recipient <name>] [--safeguard adequacy|scc] [--processor-contract]")
		fmt.Fprintln(env.stderr, "       vos-core ai show")
		fmt.Fprintln(env.stderr, "       vos-core ai remove")
		fmt.Fprintln(env.stderr, "       vos-core ai test")
		fmt.Fprintf(env.stderr, "Sets up the AI provider the assistants may ask (OpenAI-compatible API). Off until set. Tasks: %s.\n", strings.Join(ai.TaskIDs(), ", "))
	}
	if len(args) == 0 {
		usage()
		return exitConfig
	}
	if isFlagHelp(args[0]) {
		usage()
		return 0
	}
	if args[0] != "set" && len(args) != 1 {
		usage()
		return exitConfig
	}
	switch args[0] {
	case "set":
		return aiSet(ctx, args[1:], env, errf)
	case "show", "remove", "test":
		svc, st, code := openAIService(ctx, env, "ai "+args[0], errf)
		if code != 0 {
			return code
		}
		defer st.Close()
		switch args[0] {
		case "show":
			return aiShow(ctx, svc, env, errf)
		case "remove":
			return aiRemove(ctx, svc, env, errf)
		default:
			return aiTest(ctx, svc, env, errf)
		}
	default:
		usage()
		return exitConfig
	}
}

// openAIService opens the store and the AI service with the core key; warnings of
// the service (an API key that cannot be decrypted) go to stderr.
func openAIService(ctx context.Context, env recoverEnv, cmd string, errf func(string, ...any)) (*ai.Service, *store.Store, int) {
	_, key, st, code := openCoreStore(ctx, env, cmd, true, errf)
	if code != 0 {
		return nil, nil, code
	}
	log, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		st.Close()
		errf("%v", err)
		return nil, nil, exitRuntime
	}
	svc, err := ai.New(st, log, ai.Options{Key: key, Logger: slog.New(slog.NewTextHandler(env.stderr, nil)), Now: env.now})
	if err != nil {
		st.Close()
		errf("%v", err)
		return nil, nil, exitConfig
	}
	return svc, st, 0
}

func aiSet(ctx context.Context, args []string, env recoverEnv, errf func(string, ...any)) int {
	fset := flag.NewFlagSet("vos-core ai set", flag.ContinueOnError)
	fset.SetOutput(env.stderr)
	kind := fset.String("kind", ai.KindOpenAI, "provider type: openai (chat completions API: llama.cpp server, Ollama, vLLM, Mistral and others)")
	baseURL := fset.String("base-url", "", "base URL of the API, e.g. https://api.mistral.ai/v1 or http://127.0.0.1:8080/v1 (plain http only to a loopback or private address)")
	model := fset.String("model", "", "name of the model at the provider")
	keyStdin := fset.Bool("api-key-stdin", false, "read the API key from stdin (never pass it as an argument); without it no key is sent")
	tasks := fset.String("tasks", "", "comma-separated tasks the provider may get: "+strings.Join(ai.TaskIDs(), ", "))
	country := fset.String("country", "", "ISO 3166-1 code of the country where the provider processes (e.g. DE, FR, US), or local for a service in the club's own network")
	recipient := fset.String("recipient", "", "name of the provider for the record of processing activities (default: its host)")
	safeguard := fset.String("safeguard", "", "for a country outside the EU/EEA: adequacy (adequacy decision) or scc (standard contractual clauses)")
	contract := fset.Bool("processor-contract", false, "there is a data processing agreement (Art. 28 GDPR) with the provider")
	if err := fset.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return exitConfig
	}
	if fset.NArg() > 0 || *baseURL == "" || *model == "" || *tasks == "" || *country == "" {
		errf("--base-url, --model, --tasks and --country are required")
		return exitConfig
	}
	var apiKey string
	if *keyStdin {
		var err error
		if apiKey, err = readAPIKey(env); err != nil {
			errf("%v", err)
			return exitConfig
		}
	}
	svc, st, code := openAIService(ctx, env, "ai set", errf)
	if code != 0 {
		return code
	}
	defer st.Close()
	out, err := svc.Set(ctx, cliActor, ai.Input{
		Kind: *kind, BaseURL: *baseURL, Model: *model, APIKey: apiKey, Tasks: strings.Split(*tasks, ","),
		Country: *country, Recipient: *recipient, Safeguard: *safeguard, ProcessorContract: *contract,
	})
	var verr *ai.ValidationError
	switch {
	case errors.As(err, &verr):
		for _, field := range slices.Sorted(maps.Keys(verr.Fields)) {
			errf("%s", setProblem(field, verr.Fields[field], *country))
		}
		return exitConfig
	case err != nil:
		errf("%v", err)
		return exitRuntime
	}
	fmt.Fprintf(env.stderr, "The AI provider is set up (%s, model %s) for: %s.\n", out.Host(), out.Model, strings.Join(out.Tasks, ", "))
	if ai.ThirdCountry(out.Country) {
		fmt.Fprintf(env.stderr, "The record of processing activities lists a transfer to %s (%s).\n", out.Country, out.Safeguard)
	}
	if out.Country != ai.CountryLocal && !out.ProcessorContract {
		fmt.Fprintln(env.stderr, processorContractHint)
	}
	fmt.Fprintln(env.stderr, "Check it with: vos-core ai test")
	return 0
}

// setProblem explains one field error of `ai set`.
func setProblem(field, code, country string) string {
	switch {
	case field == "base_url" && code == ai.CodeInvalidChars:
		return "--base-url: the host must be ASCII; write an international domain name as punycode (xn--…), no spaces or backslashes"
	case field == "base_url" && code == ai.CodePlainHTTP:
		return "--base-url: plain http is only allowed to a loopback or private address (e.g. a llama.cpp server in the own network); use https otherwise"
	case field == "safeguard" && code == ai.CodeNeedSafeguard:
		return fmt.Sprintf("--country %s lies outside the EU/EEA: give --safeguard adequacy (adequacy decision of the EU Commission) or --safeguard scc (standard contractual clauses with the provider)", strings.ToUpper(country))
	case field == "safeguard" && code == ai.CodeNoThirdCountry:
		return "--safeguard is only for a country outside the EU/EEA"
	case field == "tasks" && code == ai.CodeUnknown:
		return fmt.Sprintf("--tasks names an unknown task; known: %s", strings.Join(ai.TaskIDs(), ", "))
	case field == "country" && code == ai.CodeLocalPublic:
		return "--country local is only for a provider at a loopback or private address (own network); give the country where the provider processes the data otherwise"
	case field == "country" && code == ai.CodeInvalid:
		return "--country must be a two-letter ISO 3166-1 code (e.g. DE) or local"
	case field == "kind":
		return fmt.Sprintf("--kind must be one of: %s", strings.Join(ai.Kinds, ", "))
	}
	return fmt.Sprintf("%s is %s", strings.ReplaceAll(field, "_", "-"), strings.ReplaceAll(code, "_", " "))
}

// readAPIKey reads the API key: the first line of stdin.
func readAPIKey(env recoverEnv) (string, error) {
	in := env.stdin
	if in == nil {
		in = os.Stdin
	}
	line, err := bufio.NewReader(io.LimitReader(in, ai.MaxAPIKeyLen+2)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read the API key from stdin: %w", err)
	}
	key := strings.TrimRight(line, "\r\n")
	if key == "" {
		return "", errors.New("no API key on stdin")
	}
	return key, nil
}

func aiShow(ctx context.Context, svc *ai.Service, env recoverEnv, errf func(string, ...any)) int {
	st, ok, err := svc.Get(ctx)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if !ok {
		fmt.Fprintln(env.stdout, "status: off (not set up)")
		return 0
	}
	key := "none"
	switch {
	case st.KeyUnreadable:
		key = "set, but cannot be decrypted (core.key replaced?): the AI is off until `vos-core ai set`"
	case st.APIKeySet:
		key = "set"
	}
	yes := func(b bool) string {
		if b {
			return "yes"
		}
		return "no"
	}
	for _, l := range [][2]string{
		{"kind", st.Kind},
		{"base_url", st.BaseURL},
		{"model", st.Model},
		{"api_key", key},
		{"tasks", strings.Join(st.Tasks, ",")},
		{"country", st.Country},
		{"recipient", st.Recipient},
		{"safeguard", st.Safeguard},
		{"processor_contract", yes(st.ProcessorContract)},
		{"updated_at", st.UpdatedAt.UTC().Format(time.RFC3339)},
	} {
		fmt.Fprintf(env.stdout, "%s: %s\n", l[0], l[1])
	}
	return 0
}

func aiRemove(ctx context.Context, svc *ai.Service, env recoverEnv, errf func(string, ...any)) int {
	ok, err := svc.Remove(ctx, cliActor)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if !ok {
		fmt.Fprintln(env.stderr, "No AI provider is set up; nothing to remove.")
		return 0
	}
	fmt.Fprintln(env.stderr, "The AI provider is removed with its API key; the AI is off.")
	return 0
}

// aiTest sends the fixed test text and reports outcome, duration and
// model. Errors name the outcome only, never what the provider said.
func aiTest(ctx context.Context, svc *ai.Service, env recoverEnv, errf func(string, ...any)) int {
	res, err := svc.Test(ctx, cliActor)
	switch {
	case errors.Is(err, ai.ErrHostNotASCII):
		errf("the AI is off: the host of --base-url is not ASCII; set it up again with the name as punycode (xn--…)")
		return exitRuntime
	case errors.Is(err, ai.ErrDisabled):
		errf("the AI is off: no provider is set up, or its API key cannot be decrypted (`vos-core ai show`)")
		return exitRuntime
	case err != nil:
		errf("the test failed after %d ms: %v", res.Duration.Milliseconds(), err)
		return exitRuntime
	}
	fmt.Fprintf(env.stdout, "ok: model %s answered in %d ms\n", res.Model, res.Duration.Milliseconds())
	return 0
}
