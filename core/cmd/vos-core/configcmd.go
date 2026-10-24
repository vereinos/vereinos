package main

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"codeberg.org/oerm/vereinos/core/internal/config"
)

// configRestartHint is printed after a change: the core reads its configuration
// only at start. The unit name comes with the Debian package.
const configRestartHint = `Restart VereinOS so that the change takes effect:
  sudo systemctl restart vereinos
(If the service has another name on this server, use that name.)
`

// runConfig is `vos-core config set|unset|get`: it changes one key of the
// configuration file (VOS_CONFIG, else /etc/vereinos/core.json) without a
// text editor. set and unset validate the result like a start does and
// write atomically with the old mode and owner; a missing file is created.
// Exit codes: 0 on success (also when nothing changed), 2 for every error,
// so nothing is written then.
func runConfig(args []string, env recoverEnv) int {
	errf := func(format string, a ...any) { fmt.Fprintf(env.stderr, "vos-core config: "+format+"\n", a...) }
	usage := func() { fmt.Fprintf(env.stderr, configUsage, strings.Join(config.Keys(), ", ")) }
	if len(args) == 0 {
		usage()
		return exitConfig
	}
	want := map[string]int{"set": 3, "unset": 2, "get": 2}
	switch args[0] {
	case "-h", "--help", "help":
		usage()
		return 0
	}
	n, ok := want[args[0]]
	if !ok || len(args) != n {
		usage()
		return exitConfig
	}
	path := config.FilePath(env.environ)
	key := args[1]

	var (
		changed bool
		err     error
	)
	switch args[0] {
	case "get":
		value, inFile, err := config.Get(path, key)
		if err != nil {
			return configFailed(env, errf, path, key, err)
		}
		fmt.Fprintln(env.stdout, value)
		if !inFile {
			errf("%s is not set in %s; this is the default", key, path)
		}
		warnEnv(env, errf, key)
		return 0
	case "set":
		changed, err = config.Set(path, key, args[2])
	case "unset":
		changed, err = config.Unset(path, key)
	}
	if err != nil {
		return configFailed(env, errf, path, key, err)
	}
	switch {
	case !changed && args[0] == "set":
		fmt.Fprintf(env.stdout, "%s is already %q in %s; nothing changed.\n", key, args[2], path)
	case !changed:
		fmt.Fprintf(env.stdout, "%s is not set in %s; nothing changed.\n", key, path)
	case args[0] == "set":
		fmt.Fprintf(env.stdout, "%s is now %q in %s.\n", key, args[2], path)
	default:
		fmt.Fprintf(env.stdout, "%s removed from %s; the default applies.\n", key, path)
	}
	warnEnv(env, errf, key)
	if changed {
		fmt.Fprint(env.stdout, configRestartHint)
	}
	return 0
}

const configUsage = `usage: vos-core config set <key> <value>
       vos-core config unset <key>
       vos-core config get <key>
Changes the configuration file of vos-core (VOS_CONFIG, else
/etc/vereinos/core.json) without a text editor. set checks the new value
like a start would, keeps all other keys and creates the file if it is
missing. Lists (trusted_proxies) are separated by commas. Restart vos-core
afterwards.
Keys: %s
Examples:
  sudo vos-core config set public_url https://verein.example
  sudo vos-core config set tls acme
Details: docs/konfiguration.md
`

// warnEnv says when an environment variable overrides the key: the value in
// the file would then have no effect.
func warnEnv(env recoverEnv, errf func(string, ...any), key string) {
	if name := config.EnvOverride(env.environ, key); name != "" {
		errf("WARNING: %s is set in the environment and takes precedence over the file; "+
			"the value in the file has no effect while it is set. Remove %s (also from Environment= in the systemd unit).", name, name)
	}
}

func configFailed(env recoverEnv, errf func(string, ...any), path, key string, err error) int {
	var invalid *config.InvalidError
	switch {
	case errors.Is(err, config.ErrUnknownKey):
		errf("unknown key %q; keys: %s", key, strings.Join(config.Keys(), ", "))
	case errors.As(err, &invalid):
		errf("not changed, the result would not be valid:")
		for _, e := range flatten(invalid.Err) {
			fmt.Fprintf(env.stderr, "  - %v\n", e)
		}
		if strings.Contains(invalid.Error(), "addr: ") && strings.Contains(invalid.Error(), `with tls "acme"`) {
			errf("remove addr first: sudo vos-core config unset addr")
		}
	case errors.Is(err, fs.ErrPermission):
		errf("%v", err)
		errf("not allowed to change %s; run the command with sudo, e.g. sudo vos-core config …", path)
	default:
		errf("%v", err)
	}
	return exitConfig
}
