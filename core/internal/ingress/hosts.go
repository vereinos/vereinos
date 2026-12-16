package ingress

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/store"
)

// ValidLabel reports whether id is a module ID that can be the leftmost
// label of a host name: a valid module ID that does not end with a dash.
func ValidLabel(id string) bool {
	return manifest.ValidID(id) && !strings.HasSuffix(id, "-")
}

// coreAddr is the part of public_url the ingress needs.
type coreAddr struct {
	scheme string
	// host is the lowercased host name without port and trailing dot.
	host string
	// port is the effective port: given or the default of the scheme.
	port string
	// defaultPort is the port of the scheme, meant by a Host without port.
	defaultPort string
	ip          bool
	// home is the start page of the core: <scheme>://<host>[:port]/.
	home string
}

func parsePublicURL(raw string) (coreAddr, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return coreAddr{}, fmt.Errorf("ingress: public URL %q is not an absolute http(s) URL", raw)
	}
	a := coreAddr{scheme: u.Scheme, host: strings.TrimSuffix(strings.ToLower(u.Hostname()), "."), port: u.Port(), defaultPort: "443", home: u.Scheme + "://" + u.Host + "/"}
	if u.Scheme == "http" {
		a.defaultPort = "80"
	}
	if a.port == "" {
		a.port = a.defaultPort
	}
	a.ip = net.ParseIP(a.host) != nil
	return a, nil
}

// PublicIP reports whether the host of publicURL is an IP address, which
// has no subdomains for module surfaces.
func PublicIP(publicURL string) (bool, error) {
	a, err := parsePublicURL(publicURL)
	return a.ip, err
}

// ModuleURL is where the surface of the module with address label opens
// in the browser: <scheme>://<label>.<host>[:port]/ with scheme and port
// of publicURL.
func ModuleURL(publicURL, label string) (string, error) {
	u, err := url.Parse(publicURL)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("ingress: public URL %q is not an absolute http(s) URL", publicURL)
	}
	host := label + "." + strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if p := u.Port(); p != "" {
		host = net.JoinHostPort(host, p)
	}
	return u.Scheme + "://" + host + "/", nil
}

// Hosts returns the host names the core answers for: its own host and
// <label>.<host> of every ingress entry with an address, lowercased, without port, sorted.
// It reads the current entries from the database, so it sees changes
// before the next restart (for the TLS certificates of the hosts). If the
// host of the core is an IP address, it is the only one.
func Hosts(ctx context.Context, st *store.Store, publicURL string) ([]string, error) {
	a, err := parsePublicURL(publicURL)
	if err != nil {
		return nil, err
	}
	hosts := []string{a.host}
	if a.ip {
		return hosts, nil
	}
	rows, err := st.DB().QueryContext(ctx, `SELECT i.module_id, a.label FROM module_ingress i JOIN module_addresses a ON a.module_id = i.module_id`)
	if err != nil {
		return nil, fmt.Errorf("ingress: hosts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, label string
		if err := rows.Scan(&id, &label); err != nil {
			return nil, fmt.Errorf("ingress: hosts: %w", err)
		}
		if ValidAddress(id, label) {
			hosts = append(hosts, label+"."+a.host)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ingress: hosts: %w", err)
	}
	slices.Sort(hosts)
	return hosts, nil
}

// HostAllowed reports whether host is one of Hosts, without regard to
// case and a trailing dot. It fits as host policy for ACME (HTTP-01).
func HostAllowed(ctx context.Context, st *store.Store, publicURL, host string) (bool, error) {
	hosts, err := Hosts(ctx, st, publicURL)
	if err != nil {
		return false, err
	}
	_, found := slices.BinarySearch(hosts, strings.TrimSuffix(strings.ToLower(host), "."))
	return found, nil
}
