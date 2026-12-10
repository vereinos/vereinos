package config

import "testing"

// restore_upload_max_mb bounds the upload of a core backup for the restore
// in the browser: 4096 MiB by default and at most, from file or
// environment.
func TestRestoreUploadMaxMB(t *testing.T) {
	if Defaults().RestoreUploadMaxMB != 4096 {
		t.Fatalf("default %d, want 4096", Defaults().RestoreUploadMaxMB)
	}
	noDefaultFile(t)
	path := writeFile(t, `{"restore_upload_max_mb": 512}`)
	cfg, err := Load([]string{"VOS_CONFIG=" + path})
	if err != nil || cfg.RestoreUploadMaxMB != 512 {
		t.Fatalf("from file: %d, %v", cfg.RestoreUploadMaxMB, err)
	}
	if cfg, err = Load([]string{"VOS_CONFIG=" + path, "VOS_RESTORE_UPLOAD_MAX_MB=1024"}); err != nil || cfg.RestoreUploadMaxMB != 1024 || len(cfg.UnknownEnv) != 0 {
		t.Fatalf("env over file: %d, %v", cfg.RestoreUploadMaxMB, err)
	}
	_, err = Load([]string{"VOS_CONFIG=" + path, "VOS_RESTORE_UPLOAD_MAX_MB=abc"})
	wantErrContaining(t, err, `restore_upload_max_mb: "abc" is not a whole number`, "(from VOS_RESTORE_UPLOAD_MAX_MB)")
	for _, tc := range []struct {
		value int
		ok    bool
	}{{1, true}, {4096, true}, {0, false}, {4097, false}, {-1, false}} {
		c := Defaults()
		c.RestoreUploadMaxMB = tc.value
		if err := c.Validate(); (err == nil) != tc.ok {
			t.Errorf("%d: %v, want ok %v", tc.value, err, tc.ok)
		}
	}
	if v, err := Defaults().Value("restore_upload_max_mb"); err != nil || v != "4096" {
		t.Errorf("Value = %q, %v", v, err)
	}
}
