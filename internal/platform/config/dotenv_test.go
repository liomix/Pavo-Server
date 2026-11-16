package config

import (
	"os"
	"path/filepath"
	"testing"
)

// writeEnvFile writes a dotenv file and points the loader at it.
func writeEnvFile(t *testing.T, content string) {
	t.Helper()

	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}
	t.Setenv("ENV_FILE", path)
}

func TestLoadDotEnvSetsMissingVariables(t *testing.T) {
	writeEnvFile(t, "# a comment\n\nAMAP_KEY=dotenv-key\nAMAP_SECRET=\"quoted secret\"\n")

	// The variable must not already be in the environment for this case to mean
	// anything; t.Setenv with an empty value marks it present, which would make
	// the loader skip it on purpose. Unset it instead.
	t.Setenv("AMAP_KEY", "")
	if err := os.Unsetenv("AMAP_KEY"); err != nil {
		t.Fatalf("unset: %v", err)
	}
	if err := os.Unsetenv("AMAP_SECRET"); err != nil {
		t.Fatalf("unset: %v", err)
	}

	if errs := loadDotEnv(); len(errs) > 0 {
		t.Fatalf("loadDotEnv() errors = %v", errs)
	}
	if got := os.Getenv("AMAP_KEY"); got != "dotenv-key" {
		t.Fatalf("AMAP_KEY = %q, want dotenv-key", got)
	}
	// Quotes are stripped: a value read from a file should be the value, not the
	// punctuation around it.
	if got := os.Getenv("AMAP_SECRET"); got != "quoted secret" {
		t.Fatalf("AMAP_SECRET = %q, want the unquoted value", got)
	}
}

func TestLoadDotEnvNeverOverridesTheProcessEnvironment(t *testing.T) {
	writeEnvFile(t, "AMAP_KEY=from-file\n")
	t.Setenv("AMAP_KEY", "from-environment")

	if errs := loadDotEnv(); len(errs) > 0 {
		t.Fatalf("loadDotEnv() errors = %v", errs)
	}
	if got := os.Getenv("AMAP_KEY"); got != "from-environment" {
		t.Fatalf("AMAP_KEY = %q, want the process environment to win", got)
	}
}

func TestLoadDotEnvReportsUnparsableLines(t *testing.T) {
	writeEnvFile(t, "AMAP_KEY=ok\nthis line has no equals sign\n")

	errs := loadDotEnv()
	if len(errs) != 1 {
		t.Fatalf("loadDotEnv() errors = %v, want exactly one", errs)
	}
}
