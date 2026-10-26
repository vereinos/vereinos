package supervisor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// The surface of a module (ingress) is reached through its relay: the
// service vos_relay listens on <ingress_dir>/<id>/http.sock and connects
// to <id>:<ingress.port> in the module's own network. The name holds an
// underscore, so it never equals a module ID, and neither does its
// container name (docs/supervisor.md, "Relay").
const (
	relayService = "vos_relay"
	// relayMount is where the relay sees <ingress_dir>/<id>.
	relayMount = "/run/vos-ingress"
	// RelaySocketName is the name of the socket in <ingress_dir>/<id>.
	RelaySocketName = "http.sock"
	relayMemory     = 32 * 1024 * 1024
	relayCPUs       = 0.25
	relayPids       = 32

	// DefaultIngressDir is <ingress_dir> unless --ingress-dir says
	// otherwise; serve takes the directory of its socket instead.
	DefaultIngressDir = "/run/vereinos-supervisor/ingress"
	// ingressDirMode lets the group (vos-core) in; the setgid bit of the
	// parent gives the directory that group.
	ingressDirMode = 0o750
	// moduleIngressMode lets the relay (UID 65532, on the host another
	// user) and vos-core (the group, or another user as well) create
	// their sockets. The sticky bit keeps each from removing or renaming
	// the socket of the other; only the supervisor, the owner, removes
	// both. The parent keeps all other local users out.
	moduleIngressMode = os.ModeSticky | 0o733
	// CoreSocketName is the socket vos-core creates in <ingress_dir>/<id>
	// for the back channel of the module; the relay connects to it.
	CoreSocketName = "core.sock"
	// relayCoreListen is where the relay listens for the module's
	// connections to manifest.CoreURL, under the network alias "core".
	relayCoreListen = ":8080"
	relayCoreAlias  = "core"

	// relayTCPListen is where the relay over TCP (development) listens
	// for the core; Docker publishes it on 127.0.0.1:<h>.
	relayTCPListen = ":8081"
	relayTCPTarget = 8081
	// hostGateway is the name under which the relay over TCP reaches the
	// core on the host; extra_hosts puts it into /etc/hosts of the relay,
	// so it is never asked of a DNS server. Docker Desktop passes it on to
	// the loopback of the host.
	hostGateway = "host.docker.internal"
)

// Names of the client secret file in <dir>/secrets/<id>/ and of the Compose
// secret that carries it.
const oidcSecretName = "oidc_client_secret"

// Ingress is what a module with a surface adds to its Compose file.
type Ingress struct {
	// RelayImage is the image ID (sha256:…) of the relay.
	RelayImage string
	// Dir is <ingress_dir>/<id>, absolute; the relay gets it as relayMount.
	// It is empty when Port is set.
	Dir string
	// Port is h in development over TCP (--dev-relay-ports): instead of
	// the sockets in Dir the relay listens on 127.0.0.1:h of the host and
	// reaches the core at host.docker.internal:h+1. 0 means the sockets.
	Port int
	// SignIn is set when the core set up sign-in for the module.
	SignIn *SignInFiles
}

// SignInFiles is the sign-in of a module as its Compose file carries it.
type SignInFiles struct {
	ModuleURL, Issuer string
	// SecretFile is secrets/<id>/oidc_client_secret, absolute.
	SecretFile string
	// Rev changes with every new secret, so Compose recreates the module
	// and it reads the new one; the bind mount of the old file would keep
	// the old content.
	Rev string
}

// SignIn is what the core hands a module through an install job: where
// it opens, the issuer and its client secret.
type SignIn struct {
	ModuleURL, Issuer, ClientSecret string
}

var (
	clientSecretPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	addressSuffixPattern = regexp.MustCompile(`^[a-z0-9]{8}$`)
)

// maxSignInURL bounds module_url and issuer.
const maxSignInURL = 255

// checkSignIn reports whether s fits module id: issuer is an http(s) base
// URL, module_url has the same scheme and port, the host
// <id>-<8 characters>.<host of the issuer> and nothing else, and the
// secret is 32 bytes in base64url.
func checkSignIn(id string, s SignIn) bool {
	iss, ok := baseURL(s.Issuer)
	if !ok {
		return false
	}
	mod, ok := baseURL(s.ModuleURL)
	if !ok || mod.Scheme != iss.Scheme || mod.Port() != iss.Port() {
		return false
	}
	label, ok := strings.CutSuffix(mod.Hostname(), "."+iss.Hostname())
	if !ok {
		return false
	}
	suffix, ok := strings.CutPrefix(label, id+"-")
	return ok && addressSuffixPattern.MatchString(suffix) && clientSecretPattern.MatchString(s.ClientSecret)
}

// baseURL parses an http(s) URL of only scheme, lowercase host and port.
func baseURL(raw string) (*url.URL, bool) {
	if raw == "" || len(raw) > maxSignInURL || strings.ContainsAny(raw, "#?@\\") {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Opaque != "" || u.User != nil ||
		u.Path != "" || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, false
	}
	host := u.Hostname()
	if host == "" || host != strings.ToLower(host) || strings.HasSuffix(host, ".") || strings.Contains(host, ":") {
		return nil, false
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.ParseUint(p, 10, 16); err != nil || n == 0 {
			return nil, false
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return nil, false
	}
	return u, true
}

// addRelay adds the relay of the surface, and the sign-in if there is
// one, to f and the module service svc.
func addRelay(f *composeFile, svc *composeService, m *manifest.Manifest, ing *Ingress) error {
	if !digestPattern.MatchString(ing.RelayImage) {
		return fmt.Errorf("module %s: relay image %q is not an image ID", m.ID, ing.RelayImage)
	}
	switch {
	case ing.Port != 0:
		if ing.Dir != "" || !relayPortOK(ing.Port) {
			return fmt.Errorf("module %s: relay port %d: a port from 1024 to 65534 without a socket directory expected", m.ID, ing.Port)
		}
	case !filepath.IsAbs(ing.Dir):
		return fmt.Errorf("module %s: ingress directory %q is not an absolute path", m.ID, ing.Dir)
	}
	to := m.ID + ":" + strconv.Itoa(m.Ingress.Port)
	rel := composeService{
		Image:        ing.RelayImage,
		User:         moduleUser,
		ReadOnly:     true,
		CapDrop:      []string{"ALL"},
		SecurityOpt:  []string{"no-new-privileges:true"},
		PidsLimit:    relayPids,
		Init:         true,
		MemLimit:     relayMemory,
		MemswapLimit: relayMemory,
		CPUs:         relayCPUs,
		// Only the module's network: the relay reaches the module and
		// nothing else, and publishes no port. There the module reaches
		// the core under the alias "core" (manifest.CoreURL); module IDs
		// never take that name.
		Networks: composeNetworks{Names: []string{Network(m.ID)}, Aliases: map[string][]string{Network(m.ID): {relayCoreAlias}}},
		// The module's name likewise only in its network (see the module
		// service below): while the module is down, a host search domain
		// would send the requests of the surface to <id>.<domain>.
		DNSSearch: []string{"."},
		DNSOpt:    []string{"ndots:1"},
		Volumes:   []composeMount{{Type: "bind", Source: composeLiteral(ing.Dir), Target: relayMount}},
		Restart:   "unless-stopped",
		Logging:   moduleLogging(),
		Labels: map[string]string{
			"org.vereinos.module":  m.ID,
			"org.vereinos.version": m.Version,
			"org.vereinos.role":    "ingress",
		},
		Command: []string{"relay", "--listen", relayMount + "/" + RelaySocketName, "--to", to,
			"--core-listen", relayCoreListen, "--core-to", relayMount + "/" + CoreSocketName},
	}
	if ing.Port != 0 {
		relayOverTCP(f, &rel, m.ID, to, ing.Port)
	}
	f.Services[relayService] = rel
	svc.Environment["VOS_CORE_URL"] = manifest.CoreURL
	// The name "core" must never reach the host's DNS, where a search
	// domain would turn it into core.<domain> and the client secret would
	// go there: no search domains, and with ndots set Docker's resolver
	// answers single-label names itself instead of forwarding them (moby
	// libnetwork). The relay starts first, so the alias is there.
	svc.DNSSearch = []string{"."}
	svc.DNSOpt = []string{"ndots:1"}
	if svc.DependsOn == nil {
		svc.DependsOn = map[string]composeDepends{}
	}
	svc.DependsOn[relayService] = composeDepends{Condition: "service_started"}
	s := ing.SignIn
	if s == nil {
		return nil
	}
	if !filepath.IsAbs(s.SecretFile) {
		return fmt.Errorf("module %s: secret file %q is not an absolute path", m.ID, s.SecretFile)
	}
	if f.Secrets == nil {
		f.Secrets = map[string]composeSource{}
	}
	f.Secrets[oidcSecretName] = composeSource{File: composeLiteral(s.SecretFile)}
	svc.Secrets = append(svc.Secrets, oidcSecretName)
	svc.Environment["VOS_MODULE_URL"] = s.ModuleURL
	svc.Environment["VOS_OIDC_ISSUER"] = s.Issuer
	svc.Environment["VOS_OIDC_CLIENT_ID"] = m.ID
	svc.Environment["VOS_OIDC_CLIENT_SECRET_FILE"] = "/run/secrets/" + oidcSecretName
	svc.Labels["org.vereinos.sign-in"] = s.Rev
	return nil
}

// relayOverTCP turns the relay rel of module id into the one for
// development with Docker Desktop, where unix sockets do not cross into
// the VM: no mount; besides the module's network the network
// RelayNetwork(id), which is not internal, so Docker may publish
// 127.0.0.1:h; host.docker.internal from /etc/hosts; the core at h+1.
// The module service stays as it is.
func relayOverTCP(f *composeFile, rel *composeService, id, to string, h int) {
	rel.Volumes = nil
	rel.Networks.Names = append(rel.Networks.Names, RelayNetwork(id))
	rel.Ports = []composePort{{Target: relayTCPTarget, HostIP: "127.0.0.1", Published: strconv.Itoa(h)}}
	rel.ExtraHosts = []string{hostGateway + ":host-gateway"}
	rel.Command = []string{"relay", "--listen-tcp", relayTCPListen, "--to", to,
		"--core-listen", relayCoreListen, "--core-to-tcp", hostGateway + ":" + strconv.Itoa(h+1)}
	f.Networks[RelayNetwork(id)] = composeNetwork{Name: RelayNetwork(id)}
}

// relayPortOK reports whether h can be the port of a relay over TCP:
// unprivileged, and h+1 is a port as well.
func relayPortOK(h int) bool { return h >= 1024 && h <= 65534 }

// newRev returns 8 random bytes, hex-encoded.
func newRev() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate revision: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// serveIngressDir is <ingress_dir> of serve: next to its socket.
func serveIngressDir(socket string) string { return filepath.Join(filepath.Dir(socket), "ingress") }

func moduleIngressDir(ingressDir, id string) string { return filepath.Join(ingressDir, id) }

// ensureIngressDir creates <ingress_dir> if needed (its parent must
// exist), checks it like the socket directory and creates or fixes
// <ingress_dir>/<id> with mode 01733. It returns <ingress_dir>/<id>.
func ensureIngressDir(ingressDir, id string) (string, error) {
	fi, err := os.Lstat(ingressDir)
	if errors.Is(err, os.ErrNotExist) {
		// The group (vos-core's) comes from the setgid bit of the parent.
		if err := os.Mkdir(ingressDir, ingressDirMode); err != nil {
			return "", usagef("ingress directory %s: %v; its parent must exist (the directory of the socket, or --ingress-dir)", ingressDir, err)
		}
		fi, err = os.Lstat(ingressDir)
	}
	if err != nil {
		return "", fmt.Errorf("ingress directory: %w", err)
	}
	if err := checkIngressDir(ingressDir, fi); err != nil {
		return "", err
	}
	// Mkdir applies the umask (0077 in the unit), and a directory left by
	// an aborted run may be 0700: the group must get in. Without the
	// setgid bit, which RestrictSUIDSGID= of the unit forbids to set.
	if err := os.Chmod(ingressDir, ingressDirMode); err != nil {
		return "", fmt.Errorf("ingress directory: %w", err)
	}
	path := moduleIngressDir(ingressDir, id)
	fi, err = os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := os.Mkdir(path, 0o700); err != nil {
			return "", fmt.Errorf("ingress directory: %w", err)
		}
	case err != nil:
		return "", fmt.Errorf("ingress directory: %w", err)
	default:
		if err := checkModuleIngressDir(path, fi); err != nil {
			return "", err
		}
	}
	if err := os.Chmod(path, moduleIngressMode); err != nil {
		return "", fmt.Errorf("ingress directory: %w", err)
	}
	return path, nil
}

// removeIngressDir deletes <ingress_dir>/<id> with the sockets in it; a
// directory that is not there is no error, so <ingress_dir> is checked
// only when it holds one for the module.
func removeIngressDir(ingressDir, id string) error {
	path := moduleIngressDir(ingressDir, id)
	mfi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("ingress directory: %w", err)
	}
	fi, err := os.Lstat(ingressDir)
	if err != nil {
		return fmt.Errorf("ingress directory: %w", err)
	}
	if err := checkIngressDir(ingressDir, fi); err != nil {
		return err
	}
	if err := checkModuleIngressDir(path, mfi); err != nil {
		return err
	}
	// As the owner of the directory the supervisor may remove the socket
	// of the core despite the sticky bit.
	return removeOwnDir(path, []string{RelaySocketName, CoreSocketName})
}

// checkModuleIngressDir requires a real directory of the own user.
func checkModuleIngressDir(path string, fi os.FileInfo) error {
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return usagef("ingress directory %s must be a directory, not a symlink or file", path)
	}
	return checkOwnerOnly(path, fi)
}

// removeSignInSecret deletes secrets/<id>/oidc_client_secret and then
// secrets/<id> if nothing else is left in it.
func removeSignInSecret(dir, id string) error {
	exists, err := existingSecretsDir(dir, id)
	if err != nil || !exists {
		return err
	}
	sdir := moduleSecretsDir(dir, id)
	if err := removeFile(filepath.Join(sdir, oidcSecretName)); err != nil {
		return err
	}
	entries, err := os.ReadDir(sdir)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return os.Remove(sdir)
	}
	return nil
}

// relayDirOf returns <ingress_dir>/<id> as the stored compose.json of
// module id mounts it into the relay, "" if it has no relay or one over
// TCP (development).
func relayDirOf(dir, id string) (string, error) {
	raw, err := os.ReadFile(composePath(dir, id))
	if err != nil {
		return "", err
	}
	var f composeFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return "", fmt.Errorf("%s: %w", composePath(dir, id), err)
	}
	rel, ok := f.Services[relayService]
	if !ok {
		return "", nil
	}
	if len(rel.Volumes) == 0 && len(rel.Ports) == 1 {
		// The relay over TCP (development) has no directory.
		return "", nil
	}
	if len(rel.Volumes) != 1 || rel.Volumes[0].Target != relayMount {
		return "", fmt.Errorf("%s: the relay has no socket directory", composePath(dir, id))
	}
	return strings.ReplaceAll(rel.Volumes[0].Source, "$$", "$"), nil
}

// ensureRelayDir makes the socket directory of the relay of module id
// again, at the path its compose.json names: /run is a tmpfs, so after a
// reboot it is gone, and the relay cannot start without it.
func ensureRelayDir(dir, id string) error {
	path, err := relayDirOf(dir, id)
	if err != nil || path == "" {
		return err
	}
	if filepath.Base(path) != id || !filepath.IsAbs(path) {
		return fmt.Errorf("%s: unexpected socket directory of the relay %q", composePath(dir, id), path)
	}
	_, err = ensureIngressDir(filepath.Dir(path), id)
	return err
}

// restoreRelays runs when serve starts: after a reboot the socket
// directories of the relays are gone and Docker could not start the
// relays. For every installed module with a relay it makes the directory
// again and starts the relay if the module runs and its relay does not.
// A module someone stopped stays stopped. Failures are logged; serve
// answers anyway.
func restoreRelays(ctx context.Context, env Env, dir string, log *slog.Logger) {
	entries, err := os.ReadDir(modulesDir(dir))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Error("restoring the relays failed", "err", err)
		}
		return
	}
	var mods []*State
	for _, e := range entries {
		st, err := readState(filepath.Join(modulesDir(dir), e.Name()))
		if err == nil && st != nil && st.Ingress && manifest.ValidID(st.ID) {
			mods = append(mods, st)
		}
	}
	if len(mods) == 0 {
		return
	}
	unlock, err := lock(dir)
	if err != nil {
		log.Warn("restoring the relays skipped; vos-supervisor start <id> restores one", "err", err)
		return
	}
	defer func() {
		if err := unlock(); err != nil {
			log.Error("remove lock", "err", err)
		}
	}()
	for _, st := range mods {
		if err := ensureRelayDir(dir, st.ID); err != nil {
			log.Error("restoring the socket directory of a relay failed", "module", st.ID, "err", err)
			continue
		}
		project, file := Project(st.ID), composePath(dir, st.ID)
		cs, err := env.Docker.ComposePS(ctx, project, file)
		if err != nil {
			log.Error("restoring a relay failed: container state unknown", "module", st.ID, "err", err)
			continue
		}
		if serviceState(cs, st.ID).State != "running" || serviceState(cs, relayService).State == "running" {
			continue
		}
		if err := env.Docker.ComposeUpService(ctx, project, file, relayService); err != nil {
			log.Error("starting a relay again failed", "module", st.ID, "err", err)
			continue
		}
		log.Info("relay started again", "module", st.ID)
	}
}
