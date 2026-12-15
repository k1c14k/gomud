package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompileFile(t *testing.T) {
	dir := t.TempDir()

	validFile := filepath.Join(dir, "valid.gms")
	if err := os.WriteFile(validFile, []byte("func Hello() string {\n\treturn \"hi\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	invalidFile := filepath.Join(dir, "invalid.gms")
	if err := os.WriteFile(invalidFile, []byte("func Broken( {\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	out, err := compileFile(validFile)
	if err != nil {
		t.Fatalf("expected valid file to compile, got error: %v", err)
	}
	if !strings.Contains(out, "Hello") {
		t.Errorf("expected compiled output to mention Hello, got:\n%s", out)
	}

	if _, err := compileFile(invalidFile); err == nil {
		t.Fatal("expected invalid file to return error, got nil")
	}

	if _, err := compileFile(filepath.Join(dir, "missing.gms")); err == nil {
		t.Fatal("expected missing file to return error, got nil")
	}
}

func TestCompilerCLIExitCodes(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "compiler")

	buildCmd := exec.Command("go", "build", "-o", bin, ".")
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to build compiler binary: %v\n%s", err, output)
	}

	validFile := filepath.Join(dir, "valid.gms")
	if err := os.WriteFile(validFile, []byte("func Ok() string {\n\treturn \"ok\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	invalidFile := filepath.Join(dir, "invalid.gms")
	if err := os.WriteFile(invalidFile, []byte("func Broken() { x := \"unterminated"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("valid file exits 0", func(t *testing.T) {
		cmd := exec.Command(bin, "--source", validFile)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("expected exit 0 for valid file, got %v\n%s", err, output)
		}
		if !strings.Contains(string(output), "Ok") {
			t.Errorf("expected assembly output for Ok, got:\n%s", output)
		}
	})

	t.Run("invalid file exits nonzero without panicking", func(t *testing.T) {
		cmd := exec.Command(bin, "--source", invalidFile)
		output, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected nonzero exit code for invalid file, got 0\n%s", output)
		}
		exitErr, ok := err.(*exec.ExitError)
		if !ok || exitErr.ExitCode() == 0 {
			t.Fatalf("expected nonzero ExitError, got %T (%v)", err, err)
		}
		if strings.Contains(string(output), "panic:") || strings.Contains(string(output), "level=panic") {
			t.Errorf("compiler panicked on invalid input:\n%s", output)
		}
	})

	t.Run("missing file exits nonzero without panicking", func(t *testing.T) {
		cmd := exec.Command(bin, "--source", filepath.Join(dir, "nope.gms"))
		output, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected nonzero exit code for missing file, got 0\n%s", output)
		}
		if strings.Contains(string(output), "panic:") || strings.Contains(string(output), "level=panic") {
			t.Errorf("compiler panicked on missing file:\n%s", output)
		}
	})
}
