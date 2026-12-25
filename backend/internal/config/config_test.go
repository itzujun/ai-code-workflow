package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := "# 注释\nWORKFLOW_TEST_A=1\nexport WORKFLOW_TEST_B='two'\nWORKFLOW_TEST_C=\"three\"\nWORKFLOW_TEST_A=ignored\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"WORKFLOW_TEST_A", "WORKFLOW_TEST_B", "WORKFLOW_TEST_C"} {
		os.Unsetenv(k)
		t.Cleanup(func() { os.Unsetenv(k) })
	}
	t.Setenv("WORKFLOW_TEST_B", "existing")
	LoadDotEnv(filepath.Join(dir, "missing.env"), path)
	if got := os.Getenv("WORKFLOW_TEST_A"); got != "1" {
		t.Errorf("A = %q", got)
	}
	if got := os.Getenv("WORKFLOW_TEST_B"); got != "existing" {
		t.Errorf("B should keep existing value, got %q", got)
	}
	if got := os.Getenv("WORKFLOW_TEST_C"); got != "three" {
		t.Errorf("C = %q", got)
	}
}
