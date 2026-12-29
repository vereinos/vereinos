package store

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// openers are the functions that may open the first database of a process.
var openers = map[string]func(context.Context, string) (*Store, error){
	"Open": Open,
	"OpenMigrations": func(ctx context.Context, path string) (*Store, error) {
		return OpenMigrations(ctx, path, Migrations())
	},
	"OpenExisting": OpenExisting,
	"OpenReadOnly": OpenReadOnly,
}

const tempDirChildEnv = "VOS_TEST_TEMPDIR_CHILD"

// TestTempDirChild is the child process of TestTempDir: it opens
// first/core.db with the given function, then second/core.db, both below
// the working directory, and prints the directory SQLite uses.
func TestTempDirChild(t *testing.T) {
	name := os.Getenv(tempDirChildEnv)
	if name == "" {
		t.Skip("child process of TestTempDir")
	}
	for _, o := range []struct {
		open func(context.Context, string) (*Store, error)
		path string
	}{{openers[name], "first/core.db"}, {Open, "second/core.db"}} {
		s, err := o.open(context.Background(), o.path)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("tempdir=%s.", os.Getenv(tempDirEnv))
}

func TestTempDir(t *testing.T) {
	// The working directory of the child, without symlinks (macOS).
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(context.Background(), filepath.Join(dir, "first", "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	// Without the variable, whatever this process or its caller has set.
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, tempDirEnv+"=") })

	for name := range openers {
		for _, c := range []struct{ name, preset, want string }{
			{"unset", "", filepath.Join(dir, "first")},
			{"preset", filepath.Join(dir, "chosen"), filepath.Join(dir, "chosen")},
		} {
			t.Run(name+"/"+c.name, func(t *testing.T) {
				cmd := exec.Command(os.Args[0], "-test.run=^TestTempDirChild$", "-test.v")
				cmd.Dir = dir
				cmd.Env = append(slices.Clone(env), tempDirChildEnv+"="+name)
				if c.preset != "" {
					cmd.Env = append(cmd.Env, tempDirEnv+"="+c.preset)
				}
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%v\n%s", err, out)
				}
				if !strings.Contains(string(out), "tempdir="+c.want+".") {
					t.Errorf("want %s=%s, got\n%s", tempDirEnv, c.want, out)
				}
			})
		}
	}
}

// TestTempStoreIsFile: temporary data stays out of memory (setTempDir) on
// every connection of the pool.
func TestTempStoreIsFile(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "core.db")
	for _, name := range []string{"Open", "OpenMigrations", "OpenExisting", "OpenReadOnly"} {
		s, err := openers[name](ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		var conns []*sql.Conn
		for range s.DB().Stats().MaxOpenConnections {
			c, err := s.DB().Conn(ctx) // held, so the next one is another
			if err != nil {
				t.Fatal(err)
			}
			conns = append(conns, c)
			var mode int
			if err := c.QueryRowContext(ctx, `PRAGMA temp_store`).Scan(&mode); err != nil {
				t.Fatal(err)
			}
			if mode == 2 {
				t.Errorf("%s: temp_store is MEMORY on connection %d", name, len(conns))
			}
		}
		for _, c := range conns {
			_ = c.Close()
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
