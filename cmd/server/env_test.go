package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	content := `
# full line comment
AUTH_USERNAME=ops
AUTH_PASSWORD=pass#with#hash
export QUOTED_DOUBLE="hello \"world\"\nline2"
QUOTED_SINGLE='raw # value'
PRESET_VAR=from_file
`
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	keys := []string{"AUTH_USERNAME", "AUTH_PASSWORD", "QUOTED_DOUBLE", "QUOTED_SINGLE", "PRESET_VAR"}
	for _, k := range keys {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Setenv("PRESET_VAR", "from_env")

	if err := loadDotEnv(envPath); err != nil {
		t.Fatalf("loadDotEnv: %v", err)
	}

	if got := os.Getenv("AUTH_USERNAME"); got != "ops" {
		t.Fatalf("AUTH_USERNAME = %q, want %q", got, "ops")
	}
	if got := os.Getenv("AUTH_PASSWORD"); got != "pass#with#hash" {
		t.Fatalf("AUTH_PASSWORD = %q, want %q", got, "pass#with#hash")
	}
	if got := os.Getenv("QUOTED_DOUBLE"); got != "hello \"world\"\nline2" {
		t.Fatalf("QUOTED_DOUBLE = %q", got)
	}
	if got := os.Getenv("QUOTED_SINGLE"); got != "raw # value" {
		t.Fatalf("QUOTED_SINGLE = %q", got)
	}
	if got := os.Getenv("PRESET_VAR"); got != "from_env" {
		t.Fatalf("PRESET_VAR = %q, want existing env preserved", got)
	}
}

func TestLoadDotEnvMissingFileIsNoOp(t *testing.T) {
	if err := loadDotEnv(filepath.Join(t.TempDir(), "does-not-exist.env")); err != nil {
		t.Fatalf("expected nil for missing .env, got %v", err)
	}
}
