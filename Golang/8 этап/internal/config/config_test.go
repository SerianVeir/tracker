package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvFile(t *testing.T) {
	key := "TRACKER_CONFIG_TEST_VALUE"
	oldValue, existed := os.LookupEnv(key)
	_ = os.Unsetenv(key)
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(key, oldValue)
		} else {
			_ = os.Unsetenv(key)
		}
	})

	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(key+"=test-value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := LoadEnvFile(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(key); got != "test-value" {
		t.Fatalf("получено %q, ожидалось %q", got, "test-value")
	}
}

func TestLoadEnvFileDoesNotOverrideEnvironment(t *testing.T) {
	key := "TRACKER_CONFIG_TEST_OVERRIDE"
	oldValue, existed := os.LookupEnv(key)
	_ = os.Setenv(key, "system-value")
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(key, oldValue)
		} else {
			_ = os.Unsetenv(key)
		}
	})

	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(key+"=file-value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := LoadEnvFile(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(key); got != "system-value" {
		t.Fatalf("получено %q, ожидалось %q", got, "system-value")
	}
}
