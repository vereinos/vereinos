package config

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// Acceptance 1 (core): dev_relay_ports needs supervisor_socket, a base in
// range and an addr outside the range; 0 is off.
func TestDevRelayPorts(t *testing.T) {
	if Defaults().DevRelayPorts != 0 {
		t.Fatal("the relays must not use TCP by default")
	}
	sock := filepath.Join(t.TempDir(), "s.sock")
	noDefaultFile(t)
	quoted, _ := json.Marshal(sock)
	path := writeFile(t, `{"supervisor_socket": `+string(quoted)+`, "dev_relay_ports": 18400}`)
	cfg, err := Load([]string{"VOS_CONFIG=" + path})
	if err != nil || cfg.DevRelayPorts != 18400 {
		t.Fatalf("from file: %d, %v", cfg.DevRelayPorts, err)
	}
	if cfg, err = Load([]string{"VOS_CONFIG=" + path, "VOS_DEV_RELAY_PORTS=20000"}); err != nil || cfg.DevRelayPorts != 20000 || len(cfg.UnknownEnv) != 0 {
		t.Fatalf("env over file: %+v, %v", cfg, err)
	}
	_, err = Load([]string{"VOS_CONFIG=" + path, "VOS_DEV_RELAY_PORTS=abc"})
	wantErrContaining(t, err, `dev_relay_ports: "abc" is not a whole number`, "(from VOS_DEV_RELAY_PORTS)")

	for _, tc := range []struct {
		name   string
		change func(*Config)
		want   string
	}{
		{"off", func(c *Config) { c.DevRelayPorts, c.SupervisorSocket = 0, "" }, ""},
		{"valid", func(*Config) {}, ""},
		{"lowest base", func(c *Config) { c.DevRelayPorts = 1024 }, ""},
		{"highest base", func(c *Config) { c.DevRelayPorts = 65336 }, ""},
		{"without supervisor", func(c *Config) { c.SupervisorSocket = "" }, "needs supervisor_socket"},
		{"base too small", func(c *Config) { c.DevRelayPorts = 1023 }, "is not a whole number from 1024 to 65336"},
		{"base too large", func(c *Config) { c.DevRelayPorts = 65337 }, "is not a whole number from 1024 to 65336"},
		{"negative", func(c *Config) { c.DevRelayPorts = -1 }, "is not a whole number"},
		{"addr is the base", func(c *Config) { c.Addr = "127.0.0.1:18400" }, `addr "127.0.0.1:18400" is one of them`},
		{"addr is the last port", func(c *Config) { c.Addr = "127.0.0.1:18599" }, "is one of them"},
		{"addr above the range", func(c *Config) { c.Addr = "127.0.0.1:18600" }, ""},
		{"addr below the range", func(c *Config) { c.Addr = "127.0.0.1:18399" }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Defaults()
			c.SupervisorSocket, c.DevRelayPorts = sock, 18400
			tc.change(&c)
			err := c.Validate()
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			wantErrContaining(t, err, "dev_relay_ports: ", tc.want)
		})
	}
}
