package supervisor

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/vereinos/vereinos/core/internal/manifest"
)

// moduleUser is the unprivileged user every module runs as (the "nonroot"
// user of distroless images).
const moduleUser = "65532:65532"

// The PostgreSQL image of the db service, pinned to its multi-arch index
// digest. A new digest comes only with a code change.
const (
	postgresRepo   = "docker.io/library/postgres"
	postgresDigest = "sha256:898c60cb390d1085bc97bdd6a1ae968757421df394b071848b52b1c09c89d6a5"
	// PostgresImage is the reference the db service starts.
	PostgresImage = postgresRepo + ":18-alpine@" + postgresDigest
	// postgresPullRef is what install pulls and, with --no-pull, inspects.
	postgresPullRef = postgresRepo + "@" + postgresDigest
	// dbUser is the postgres user of the Alpine image; its entrypoint runs
	// without root and without capabilities.
	dbUser = "70:70"
	// dbDataDir is the volume of the image, PGDATA lies below it (18 and later).
	dbDataDir = "/var/lib/postgresql"
	dbMemory  = 256 * 1024 * 1024
	// dbService is the Compose service name of the database; the module
	// reaches it under this host name.
	dbService = "db"
)

// Names of the credential files in <dir>/secrets/<id>/ and of the Compose
// secrets that carry them.
const (
	adminPasswordName = "db_admin_password"
	passwordName      = "db_password"
)

// initScriptTarget is where the db service finds initScript; the image's
// entrypoint runs it once, when the data directory is still empty.
const initScriptTarget = "/docker-entrypoint-initdb.d/vos-init.sql"

// initScript creates the module's role and database. It reads the name
// from VOS_DB_NAME and the password from the secret file, so the password
// never appears in argv or the environment. psql runs it with ON_ERROR_STOP.
const initScript = `\set ON_ERROR_STOP on
\getenv name VOS_DB_NAME
\set pw ` + "`cat /run/secrets/" + passwordName + "`" + `
SELECT :'name' ~ '^[a-z][a-z0-9_]{1,31}$' AND :'name' !~ '^pg_'
  AND :'name' NOT IN ('postgres', 'public', 'none', 'template0', 'template1') AS name_ok \gset
\if :name_ok
\else
DO 'BEGIN RAISE EXCEPTION ''VOS_DB_NAME is not a valid database name''; END';
\endif
SET log_min_error_statement = panic;
CREATE ROLE :"name" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD :'pw';
\unset pw
RESET log_min_error_statement;
CREATE DATABASE :"name" OWNER :"name";
REVOKE CONNECT ON DATABASE :"name" FROM PUBLIC;
REVOKE CONNECT ON DATABASE postgres FROM PUBLIC;
`

var (
	digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	dbNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)
)

// Docker names. Module IDs contain dashes, so no name of one module may
// equal a name of another module with a longer ID (foo and foo-db): each
// kind of object of the database has its own prefix ("vos-db-", modules
// keep "vos-mod-"), and after the ID comes nothing or a fixed suffix that
// no other name of the same kind ends with. Compose names containers
// <project>-<service>-<n>; the db container gets a name of its own that
// does not end in a number. docs/supervisor.md ("Namen") lists them all.

// Project is the Compose project name of a module.
func Project(id string) string { return "vos-" + id }

// Network is the name of the module's own network.
func Network(id string) string { return "vos-mod-" + id }

// DBNetwork is the internal network between a module and its database.
func DBNetwork(id string) string { return "vos-db-" + id }

// RelayNetwork is the network of the relay in development over TCP
// (--dev-relay-ports): Docker publishes no port of a container that is
// only in internal networks, so the relay gets this one besides the
// module's. The module never joins it.
func RelayNetwork(id string) string { return "vos-relay-" + id }

// Volume is the name of the module's data volume (database "sqlite").
func Volume(id string) string { return "vos-mod-" + id + "-data" }

// DBVolume is the name of the volume of the module's PostgreSQL instance.
func DBVolume(id string) string { return "vos-db-" + id }

// DBContainer is the container name of the module's db service.
func DBContainer(id string) string { return "vos-db-" + id + "-postgres" }

// dbName is the name of the module's PostgreSQL role and database. Module
// IDs make safe identifiers; names PostgreSQL reserves or already uses
// are refused anyway.
func dbName(id string) (string, error) {
	name := strings.ReplaceAll(id, "-", "_")
	switch {
	case !dbNamePattern.MatchString(name), strings.HasPrefix(name, "pg_"):
	case name == "postgres", name == "public", name == "none", name == "template0", name == "template1":
	default:
		return name, nil
	}
	return "", usagef("module %s: %q cannot be the name of a PostgreSQL role and database; choose another module ID", id, name)
}

// DBFiles are the host files the db service of a "postgres" module
// mounts, all absolute paths.
type DBFiles struct {
	AdminPassword string // superuser password, only for the db service
	Password      string // password of the module's role, for both services
	InitScript    string // a copy of initScript
}

type composeFile struct {
	Name     string                    `json:"name"`
	Services map[string]composeService `json:"services"`
	Networks map[string]composeNetwork `json:"networks"`
	Volumes  map[string]composeVolume  `json:"volumes,omitempty"`
	Secrets  map[string]composeSource  `json:"secrets,omitempty"`
	Configs  map[string]composeSource  `json:"configs,omitempty"`
}

type composeService struct {
	Image string `json:"image"`
	// ContainerName is set only for the db service (DBContainer).
	ContainerName string            `json:"container_name,omitempty"`
	User          string            `json:"user"`
	ReadOnly      bool              `json:"read_only"`
	CapDrop       []string          `json:"cap_drop"`
	SecurityOpt   []string          `json:"security_opt"`
	PidsLimit     int               `json:"pids_limit"`
	Init          bool              `json:"init"`
	MemLimit      int64             `json:"mem_limit"`
	MemswapLimit  int64             `json:"memswap_limit"`
	CPUs          float64           `json:"cpus"`
	Tmpfs         []string          `json:"tmpfs,omitempty"`
	Networks      composeNetworks   `json:"networks"`
	Volumes       []composeMount    `json:"volumes,omitempty"`
	Restart       string            `json:"restart"`
	Logging       composeLogging    `json:"logging"`
	Labels        map[string]string `json:"labels"`
	Environment   map[string]string `json:"environment,omitempty"`
	// Only for "postgres" modules; empty fields are left out, so the
	// Compose file of other modules stays as it was.
	Command     []string                  `json:"command,omitempty"`
	Secrets     []string                  `json:"secrets,omitempty"`
	Configs     []composeConfigRef        `json:"configs,omitempty"`
	Healthcheck *composeHealthcheck       `json:"healthcheck,omitempty"`
	DependsOn   map[string]composeDepends `json:"depends_on,omitempty"`
	// Only for modules with ingress (addRelay).
	DNSSearch []string `json:"dns_search,omitempty"`
	DNSOpt    []string `json:"dns_opt,omitempty"`
	// Only for the relay over TCP (development, Ingress.Port).
	Ports      []composePort `json:"ports,omitempty"`
	ExtraHosts []string      `json:"extra_hosts,omitempty"`
}

// composePort publishes target of the service on host_ip:published.
type composePort struct {
	Target    int    `json:"target"`
	HostIP    string `json:"host_ip"`
	Published string `json:"published"`
}

// composeNetworks are the networks of a service. Compose takes a list of
// names or a map with options per network; the map is written only when
// a network has aliases, so the file of a service without stays as it was.
type composeNetworks struct {
	Names []string
	// Aliases are further host names of the service, by network.
	Aliases map[string][]string
}

func networks(names ...string) composeNetworks { return composeNetworks{Names: names} }

type composeNetworkOptions struct {
	Aliases []string `json:"aliases,omitempty"`
}

func (n composeNetworks) MarshalJSON() ([]byte, error) {
	if len(n.Aliases) == 0 {
		if n.Names == nil {
			return []byte("[]"), nil
		}
		return json.Marshal(n.Names)
	}
	m := make(map[string]composeNetworkOptions, len(n.Names))
	for _, name := range n.Names {
		m[name] = composeNetworkOptions{Aliases: n.Aliases[name]}
	}
	for name := range n.Aliases {
		if _, ok := m[name]; !ok {
			return nil, fmt.Errorf("aliases for network %s the service is not in", name)
		}
	}
	return json.Marshal(m)
}

func (n *composeNetworks) UnmarshalJSON(b []byte) error {
	*n = composeNetworks{}
	if err := json.Unmarshal(b, &n.Names); err == nil {
		return nil
	}
	var m map[string]composeNetworkOptions
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	n.Names = slices.Sorted(maps.Keys(m))
	for name, o := range m {
		if len(o.Aliases) > 0 {
			if n.Aliases == nil {
				n.Aliases = map[string][]string{}
			}
			n.Aliases[name] = o.Aliases
		}
	}
	return nil
}

type composeMount struct {
	Type   string `json:"type"`
	Source string `json:"source"`
	Target string `json:"target"`
}

type composeLogging struct {
	Driver  string            `json:"driver"`
	Options map[string]string `json:"options"`
}

type composeNetwork struct {
	Name     string `json:"name"`
	Internal bool   `json:"internal"`
}

type composeVolume struct {
	Name string `json:"name"`
}

// composeSource is a top-level secret or config read from a host file.
// Compose bind-mounts it read-only (the only kind a read-only service
// accepts).
type composeSource struct {
	File string `json:"file"`
}

type composeConfigRef struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

type composeHealthcheck struct {
	Test        []string `json:"test"`
	Interval    string   `json:"interval"`
	Timeout     string   `json:"timeout"`
	Retries     int      `json:"retries"`
	StartPeriod string   `json:"start_period"`
}

type composeDepends struct {
	Condition string `json:"condition"`
}

// Compose returns the hardened Compose file (JSON) for a module whose image
// is pinned to image, a reference with a digest ("repo@sha256:…") or an
// image ID ("sha256:…"). A "postgres" module gets a second service db with
// its own PostgreSQL instance, using the files in db; other modules ignore
// db. A module with a surface (ingress) gets the relay service vos_relay
// described by ing, which it requires; a module without one must get nil.
// So does a module with "data_key": true need keys, its data key and
// restore mark, and a module without must get nil. It refuses an image
// reference without a digest.
func Compose(m *manifest.Manifest, image string, db DBFiles, ing *Ingress, keys *DataKeyFiles) ([]byte, error) {
	if err := checkDatabase(m); err != nil {
		return nil, err
	}
	if !pinned(image) {
		return nil, fmt.Errorf("image %q is not pinned to a digest", image)
	}
	if (m.Ingress != nil) != (ing != nil) {
		return nil, fmt.Errorf("module %s: the relay of the surface (ingress) must be given exactly for a module with ingress", m.ID)
	}
	if m.DataKey != (keys != nil) {
		return nil, fmt.Errorf("module %s: the files of the data key must be given exactly for a module with data_key", m.ID)
	}
	mem := int64(m.Resources.MemoryMB) * 1024 * 1024
	svc := composeService{
		Image:        image,
		User:         moduleUser,
		ReadOnly:     true,
		CapDrop:      []string{"ALL"},
		SecurityOpt:  []string{"no-new-privileges:true"},
		PidsLimit:    256,
		Init:         true,
		MemLimit:     mem,
		MemswapLimit: mem,
		CPUs:         m.Resources.CPU,
		Tmpfs:        []string{"/tmp:size=16m,noexec,nosuid,nodev"},
		Networks:     networks(Network(m.ID)),
		Restart:      "unless-stopped",
		Logging:      moduleLogging(),
		Labels: map[string]string{
			"org.vereinos.module":  m.ID,
			"org.vereinos.version": m.Version,
		},
		Environment: map[string]string{
			"VOS_MODULE_ID":      m.ID,
			"VOS_MODULE_VERSION": m.Version,
		},
	}
	f := composeFile{
		Name:     Project(m.ID),
		Services: map[string]composeService{},
		Networks: map[string]composeNetwork{
			Network(m.ID): {Name: Network(m.ID), Internal: !m.Egress},
		},
	}
	switch m.Database {
	case "sqlite":
		svc.Volumes = []composeMount{{Type: "volume", Source: "data", Target: "/data"}}
		f.Volumes = map[string]composeVolume{"data": {Name: Volume(m.ID)}}
	case "postgres":
		if err := addPostgres(&f, &svc, m, db); err != nil {
			return nil, err
		}
	}
	if ing != nil {
		if err := addRelay(&f, &svc, m, ing); err != nil {
			return nil, err
		}
	}
	if keys != nil {
		if err := addDataKey(&f, &svc, m.ID, keys); err != nil {
			return nil, err
		}
	}
	f.Services[m.ID] = svc
	out, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

func moduleLogging() composeLogging {
	return composeLogging{
		Driver:  "json-file",
		Options: map[string]string{"max-size": "10m", "max-file": "3"},
	}
}

// addPostgres adds the db service, its network, volume, secrets and init
// script to f and connects the module service svc to it.
func addPostgres(f *composeFile, svc *composeService, m *manifest.Manifest, db DBFiles) error {
	name, err := dbName(m.ID)
	if err != nil {
		return err
	}
	for _, p := range []string{db.AdminPassword, db.Password, db.InitScript} {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("module %s: database file %q is not an absolute path", m.ID, p)
		}
	}
	net := DBNetwork(m.ID)
	f.Services[dbService] = composeService{
		Image:         PostgresImage,
		ContainerName: DBContainer(m.ID),
		User:          dbUser,
		ReadOnly:      true,
		CapDrop:       []string{"ALL"},
		SecurityOpt:   []string{"no-new-privileges:true"},
		PidsLimit:     128,
		Init:          true,
		MemLimit:      dbMemory,
		MemswapLimit:  dbMemory,
		CPUs:          0.5,
		Tmpfs: []string{
			"/tmp:size=16m,noexec,nosuid,nodev",
			"/var/run/postgresql:size=1m,noexec,nosuid,nodev",
		},
		// Only the database network: neither the ingress nor the internet
		// (egress) reaches the database.
		Networks: networks(net),
		Volumes:  []composeMount{{Type: "volume", Source: "pg", Target: dbDataDir}},
		Restart:  "unless-stopped",
		Logging:  moduleLogging(),
		Labels: map[string]string{
			"org.vereinos.module":  m.ID,
			"org.vereinos.version": m.Version,
			"org.vereinos.role":    "db",
		},
		Environment: map[string]string{
			"POSTGRES_PASSWORD_FILE":    "/run/secrets/" + adminPasswordName,
			"POSTGRES_HOST_AUTH_METHOD": "scram-sha-256",
			// The socket inside the container accepts only the OS user of
			// the same name (the entrypoint and pg_isready); TCP needs a password.
			"POSTGRES_INITDB_ARGS": "--auth-local=peer --auth-host=scram-sha-256",
			"VOS_DB_NAME":          name,
		},
		Command: []string{"postgres", "-c", "shared_buffers=32MB", "-c", "max_connections=20"},
		Secrets: []string{adminPasswordName, passwordName},
		Configs: []composeConfigRef{{Source: "initdb", Target: initScriptTarget}},
		// Over TCP: while the entrypoint initialises the database, its
		// temporary server listens only on the socket, so the module waits
		// until role and database exist.
		Healthcheck: &composeHealthcheck{
			Test:        []string{"CMD", "pg_isready", "-q", "-h", "127.0.0.1", "-p", "5432", "-U", "postgres", "-d", "postgres"},
			Interval:    "2s",
			Timeout:     "5s",
			Retries:     5,
			StartPeriod: "120s",
		},
	}
	f.Networks[net] = composeNetwork{Name: net, Internal: true}
	f.Volumes = map[string]composeVolume{"pg": {Name: DBVolume(m.ID)}}
	f.Secrets = map[string]composeSource{
		adminPasswordName: {File: composeLiteral(db.AdminPassword)},
		passwordName:      {File: composeLiteral(db.Password)},
	}
	f.Configs = map[string]composeSource{"initdb": {File: composeLiteral(db.InitScript)}}

	svc.Networks.Names = append(svc.Networks.Names, net)
	svc.Secrets = []string{passwordName}
	svc.DependsOn = map[string]composeDepends{dbService: {Condition: "service_healthy"}}
	svc.Environment["VOS_DB_HOST"] = dbService
	svc.Environment["VOS_DB_PORT"] = "5432"
	svc.Environment["VOS_DB_NAME"] = name
	svc.Environment["VOS_DB_USER"] = name
	svc.Environment["VOS_DB_PASSWORD_FILE"] = "/run/secrets/" + passwordName
	return nil
}

// addDataKey gives the module service svc its data key and restore mark
// as Compose secrets (sdk/datenschluessel.md). It goes after addPostgres
// and addRelay, which set f.Secrets.
func addDataKey(f *composeFile, svc *composeService, id string, keys *DataKeyFiles) error {
	if !filepath.IsAbs(keys.DataKey) || !filepath.IsAbs(keys.RestoredAt) {
		return fmt.Errorf("module %s: a file of the data key is not an absolute path", id)
	}
	if f.Secrets == nil {
		f.Secrets = map[string]composeSource{}
	}
	f.Secrets[dataKeyName] = composeSource{File: composeLiteral(keys.DataKey)}
	f.Secrets[restoredAtName] = composeSource{File: composeLiteral(keys.RestoredAt)}
	for _, name := range []string{dataKeyName, restoredAtName} {
		if !slices.Contains(svc.Secrets, name) {
			svc.Secrets = append(svc.Secrets, name)
		}
	}
	if svc.Environment == nil {
		svc.Environment = map[string]string{}
	}
	svc.Environment["VOS_DATA_KEY_FILE"] = "/run/secrets/" + dataKeyName
	svc.Environment["VOS_RESTORED_AT_FILE"] = "/run/secrets/" + restoredAtName
	return nil
}

// composeLiteral escapes s against Compose's variable interpolation, so a
// "$" in a path stays a "$".
func composeLiteral(s string) string { return strings.ReplaceAll(s, "$", "$$") }

// pinned reports whether ref names an image by digest or by image ID.
func pinned(ref string) bool {
	if digestPattern.MatchString(ref) {
		return true
	}
	i := strings.LastIndex(ref, "@")
	return i > 0 && digestPattern.MatchString(ref[i+1:])
}

// checkDatabase refuses a database the supervisor cannot set up: for
// "postgres" the module ID must give a usable role and database name.
func checkDatabase(m *manifest.Manifest) error {
	if m.Database != "postgres" {
		return nil
	}
	// The module's service is named after its ID; "db" would replace the
	// database service.
	if m.ID == dbService {
		return usagef("module %s: a module with database \"postgres\" cannot have the ID %q, its database service has that name; choose another module ID", m.ID, dbService)
	}
	_, err := dbName(m.ID)
	return err
}

// downStub returns the Compose file (JSON) remove passes with -f when the
// module's compose.json is gone. Compose then never looks for a compose
// file or .env elsewhere: `down --remove-orphans` finds the containers by
// the project label and removes the module networks. Compose removes only
// networks a service uses, hence the service; it has scale 0 and is never
// created, its image is never pulled. The relay network is there in case
// the module ran its relay over TCP (development).
func downStub(id string) ([]byte, error) {
	out, err := json.MarshalIndent(map[string]any{
		"name": Project(id),
		"services": map[string]any{
			"down": map[string]any{"image": "vos-supervisor-down", "scale": 0, "networks": []string{Network(id), DBNetwork(id), RelayNetwork(id)}},
		},
		"networks": map[string]any{
			Network(id):      map[string]any{"name": Network(id)},
			DBNetwork(id):    map[string]any{"name": DBNetwork(id), "internal": true},
			RelayNetwork(id): map[string]any{"name": RelayNetwork(id)},
		},
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}
