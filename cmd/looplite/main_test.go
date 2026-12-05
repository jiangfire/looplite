package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResolveDSNPrefersTheFlagOverTheEnvironment(t *testing.T) {
	t.Setenv("LOOPLITE_DB_DSN", "env.db")
	t.Setenv("LOOPLITE_MYSQL_DSN", "mysql-env")
	if got := resolveDSN(" flag.db "); got != "flag.db" {
		t.Fatalf("resolveDSN with a flag = %q, want %q", got, "flag.db")
	}
	if got := resolveDSN(""); got != "env.db" {
		t.Fatalf("resolveDSN without a flag = %q, want %q", got, "env.db")
	}
	t.Setenv("LOOPLITE_DB_DSN", "")
	if got := resolveDSN(""); got != "mysql-env" {
		t.Fatalf("resolveDSN without a SQLite DSN = %q, want %q", got, "mysql-env")
	}
	t.Setenv("LOOPLITE_MYSQL_DSN", "")
	if got := resolveDSN(""); got != "" {
		t.Fatalf("resolveDSN without any DSN = %q, want an empty result", got)
	}
}

func TestResolveDrainTimeout(t *testing.T) {
	t.Setenv("LOOPLITE_DRAIN_TIMEOUT", "")
	if got := resolveDrainTimeout(); got != 120*time.Minute {
		t.Fatalf("default drain timeout = %s, want 120m", got)
	}
	t.Setenv("LOOPLITE_DRAIN_TIMEOUT", "90s")
	if got := resolveDrainTimeout(); got != 90*time.Second {
		t.Fatalf("configured drain timeout = %s, want 90s", got)
	}
	for _, raw := range []string{"bogus", "0", "-1m"} {
		t.Setenv("LOOPLITE_DRAIN_TIMEOUT", raw)
		if got := resolveDrainTimeout(); got != 120*time.Minute {
			t.Fatalf("drain timeout for %q = %s, want the default", raw, got)
		}
	}
}

func TestLoadDotEnvKeepsTheEnvironment(t *testing.T) {
	dir := t.TempDir()
	content := "LOOPLITE_TEST_FROM_FILE=file\nLOOPLITE_TEST_ALREADY_SET=file\nexport LOOPLITE_TEST_EXPORTED=exported\n# comment\n\nnot a pair\n"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOOPLITE_TEST_ALREADY_SET", "environment")
	t.Setenv("LOOPLITE_TEST_FROM_FILE", "")
	t.Setenv("LOOPLITE_TEST_EXPORTED", "")
	t.Chdir(dir)

	loadDotEnv()

	if got := os.Getenv("LOOPLITE_TEST_FROM_FILE"); got != "file" {
		t.Fatalf("value from the file = %q, want %q", got, "file")
	}
	if got := os.Getenv("LOOPLITE_TEST_ALREADY_SET"); got != "environment" {
		t.Fatalf("existing environment value = %q, want it untouched", got)
	}
	if got := os.Getenv("LOOPLITE_TEST_EXPORTED"); got != "exported" {
		t.Fatalf("exported value = %q, want %q", got, "exported")
	}
}
