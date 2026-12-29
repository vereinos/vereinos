package supervisor

import (
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/modules"
	"vereinos.org/vereinos/core/internal/store/storetest"
)

// freshAdmin lets every request through as a freshly confirmed admin.
type freshAdmin struct{}

func (freshAdmin) Authorize(*http.Request, access.Right) (access.Principal, error) {
	return access.Principal{ID: "a", Fresh: true}, nil
}

type auditList struct{ entries []audit.Entry }

func (a *auditList) Append(_ context.Context, e audit.Entry) (int64, error) {
	a.entries = append(a.entries, e)
	return int64(len(a.entries)), nil
}

func (a *auditList) AppendTx(ctx context.Context, _ *sql.Tx, e audit.Entry) (int64, error) {
	return a.Append(ctx, e)
}

func (a *auditList) List(context.Context, audit.Filter) ([]audit.Record, error) { return nil, nil }

func coreDo(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

// Acceptance 8: the core against a real serve in a test directory adds a
// publisher, fetches its catalog over https, offers its module and
// installs it through the existing API.
func TestPublisherEndToEnd(t *testing.T) {
	vk := newCatalogKey(t)
	etc := newPublisherKeys(t)
	pkg := catalogDir(t, imkerei(t))
	dir := privateDir(t)
	d := newFake()
	d.mu.Lock()
	d.image.RepoDigests = []string{fooRepo + "@" + testDigest}
	d.mu.Unlock()
	srv := startServe(t, d, dir, time.Now, "--catalog", pkg, "--signers", vk.signers, "--publisher-signers", etc.signers)

	priv, line := newSigningKey(t)
	content := publisherCatalogJSON(t, "neu", time.Now().UTC().Add(-time.Hour).Format(time.RFC3339), signedModule(t, withID(t, "foo"), testDigest))
	sig := signSSHSig(t, priv, publisherNamespace("neu"), "sha512", content)
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/neu/catalog.json":
			_, _ = w.Write(content)
		case "/neu/catalog.json.sig":
			_, _ = w.Write(sig)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	roots := x509.NewCertPool()
	roots.AddCert(ts.Certificate())

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	client := modules.NewClient(srv.socket, log)
	h, err := modules.NewHandler(modules.Options{
		Supervisor: client, Publishers: client, Audit: &auditList{}, Store: storetest.New(t), Logger: log,
		Registered:   func(context.Context) ([]modules.Registered, error) { return nil, nil },
		CatalogRoots: roots, CatalogAllowLoopback: true,
	}, freshAdmin{})
	if err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(map[string]string{"publisher": "neu", "url": ts.URL + "/neu/catalog.json", "key": keyOf(line) + " neu@example"})
	rec := coreDo(t, h, http.MethodPost, modules.PublishersPath, string(body))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"first_fetch":"ok"`) {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	rec = coreDo(t, h, http.MethodGet, modules.PublishersPath, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"source":"browser"`) || !strings.Contains(rec.Body.String(), `"last_fetch_result":"ok"`) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}

	rec = coreDo(t, h, http.MethodGet, modules.CatalogPath, "")
	var cat struct {
		Modules []struct {
			ID             string `json:"id"`
			Version        string `json:"version"`
			Publisher      string `json:"publisher"`
			ManifestSHA256 string `json:"manifest_sha256"`
		} `json:"modules"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &cat) != nil {
		t.Fatalf("catalog: %d %s", rec.Code, rec.Body)
	}
	var foo *struct {
		ID             string `json:"id"`
		Version        string `json:"version"`
		Publisher      string `json:"publisher"`
		ManifestSHA256 string `json:"manifest_sha256"`
	}
	for i := range cat.Modules {
		if cat.Modules[i].ID == "foo" {
			foo = &cat.Modules[i]
		}
	}
	if foo == nil || foo.Publisher != "neu" {
		t.Fatalf("catalog without foo of neu: %s", rec.Body)
	}

	install, _ := json.Marshal(map[string]string{"version": foo.Version, "manifest_sha256": foo.ManifestSHA256, "publisher": "neu"})
	if rec := coreDo(t, h, http.MethodPost, modules.Prefix+"/foo/install", string(install)); rec.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", rec.Code, rec.Body)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		jobs, err := client.Jobs(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(jobs) > 0 && jobs[0].State == modules.JobSucceeded {
			break
		}
		if len(jobs) > 0 && jobs[0].State == modules.JobFailed {
			t.Fatalf("install failed: %+v", jobs[0])
		}
		if time.Now().After(deadline) {
			t.Fatalf("install did not end: %+v", jobs)
		}
		time.Sleep(20 * time.Millisecond)
	}
	st, err := readState(moduleDir(dir, "foo"))
	if err != nil || st == nil || st.Publisher != "neu" {
		t.Fatalf("state %+v %v", st, err)
	}
}
