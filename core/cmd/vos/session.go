package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// savedSession is what `vos login` keeps between commands. The token is
// as good as the session itself, so the file is readable by its owner
// only and lasts no longer than the session (at most 12 hours).
type savedSession struct {
	URL       string    `json:"url"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func sessionPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("no config directory for the session: %w", err)
	}
	return filepath.Join(dir, "vereinos", "session.json"), nil
}

func loadSession() (savedSession, error) {
	path, err := sessionPath()
	if err != nil {
		return savedSession{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return savedSession{}, err
	}
	var s savedSession
	if err := json.Unmarshal(data, &s); err != nil || s.Token == "" || s.URL == "" {
		return savedSession{}, fmt.Errorf("the session file %s is damaged; run vos logout and vos login", path)
	}
	return s, nil
}

// saveSession writes the session file atomically with mode 0600 in a
// directory with mode 0700.
func saveSession(s savedSession) error {
	path, err := sessionPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("save session: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("save session: %w", err)
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".session-*") // mode 0600
	if err != nil {
		return fmt.Errorf("save session: %w", err)
	}
	tmp := f.Name()
	_, werr := f.Write(data)
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("save session: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("save session: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("save session: %w", err)
	}
	return nil
}

func removeSession() error {
	path, err := sessionPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// signedIn returns a client for the saved session. An address given with
// --url or VOS_URL must be the one the session belongs to, so the token
// never goes to another server.
func (c *cli) signedIn(flagURL string) (*client, error) {
	base, explicit, err := c.address(flagURL)
	if err != nil {
		return nil, err
	}
	s, err := loadSession()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("not signed in, run vos login")
	}
	if err != nil {
		return nil, err
	}
	if explicit && base != s.URL {
		return nil, fmt.Errorf("signed in to %s, not %s; run vos login --url %s", s.URL, base, base)
	}
	if !time.Now().Before(s.ExpiresAt) {
		return nil, errors.New("the session has expired, run vos login")
	}
	return newClient(s.URL, s.Token), nil
}

func (c *cli) login(args []string) error {
	set, flagURL := flags("login")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	base, _, err := c.address(*flagURL)
	if err != nil {
		return err
	}
	// From stdin, not as an argument, so the code stays out of the shell
	// history and the process list.
	fmt.Fprint(c.stderr, "Create a sign-in code in the browser under Security → Command line.\nSign-in code: ")
	code, err := c.readLine()
	fmt.Fprintln(c.stderr)
	if err != nil {
		return err
	}
	if code == "" {
		return errors.New("no sign-in code entered")
	}
	var out struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
		Account   struct {
			DisplayName string `json:"display_name"`
		} `json:"account"`
	}
	if err := newClient(base, "").do(c.ctx, "POST", "/api/v1/auth/cli/login", map[string]string{"code": code}, &out); err != nil {
		return err
	}
	if out.Token == "" {
		return errors.New("unexpected answer from the core: no session token")
	}
	if err := saveSession(savedSession{URL: base, Token: out.Token, ExpiresAt: out.ExpiresAt}); err != nil {
		return err
	}
	fmt.Fprintf(c.stdout, "Signed in to %s as %s until %s.\n", base, out.Account.DisplayName, out.ExpiresAt.Local().Format("2006-01-02 15:04"))
	return nil
}

// logout ends the session in the core and deletes the file, the file also
// when the core cannot be reached.
func (c *cli) logout(args []string) error {
	set, flagURL := flags("logout")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	if _, _, err := c.address(*flagURL); err != nil {
		return err
	}
	s, err := loadSession()
	switch {
	case errors.Is(err, fs.ErrNotExist):
		fmt.Fprintln(c.stdout, "Not signed in.")
		return nil
	case err == nil:
		err = newClient(s.URL, s.Token).do(c.ctx, "POST", "/api/v1/auth/logout", struct{}{}, nil)
		if err != nil && !isAPIError(err, 401, "") {
			fmt.Fprintf(c.stderr, "vos: %s\nThe session ends by itself at %s at the latest.\n", describe(err), s.ExpiresAt.Local().Format("2006-01-02 15:04"))
		}
	}
	// A damaged file goes as well.
	if err := removeSession(); err != nil {
		return err
	}
	fmt.Fprintln(c.stdout, "Signed out.")
	return nil
}
