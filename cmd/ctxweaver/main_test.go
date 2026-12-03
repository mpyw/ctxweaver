package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mpyw/ctxweaver/examples"
	"github.com/mpyw/ctxweaver/pkg/config"
	"github.com/mpyw/ctxweaver/pkg/processor"
)

func TestRunHooks(t *testing.T) {
	tests := map[string]struct {
		commands []string
		silent   bool
		wantErr  bool
	}{
		"single successful command": {
			commands: []string{"echo hello"},
			silent:   true,
			wantErr:  false,
		},
		"multiple successful commands": {
			commands: []string{"echo one", "echo two", "echo three"},
			silent:   true,
			wantErr:  false,
		},
		"failing command": {
			commands: []string{"exit 1"},
			silent:   true,
			wantErr:  true,
		},
		"fail on second command": {
			commands: []string{"echo ok", "exit 1", "echo never"},
			silent:   true,
			wantErr:  true,
		},
		"empty commands": {
			commands: []string{},
			silent:   true,
			wantErr:  false,
		},
		"with output (not silent)": {
			commands: []string{"echo visible"},
			silent:   false,
			wantErr:  false,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := runHooks("test", tt.commands, tt.silent)
			if (err != nil) != tt.wantErr {
				t.Errorf("runHooks() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestRunHooks_ErrorMessage(t *testing.T) {
	err := runHooks("pre", []string{"exit 42"}, true)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "pre hook failed") {
		t.Errorf("error should mention 'pre hook failed', got: %v", err)
	}
	if !strings.Contains(err.Error(), "exit 42") {
		t.Errorf("error should mention the command, got: %v", err)
	}
}

// TestCLI_Integration runs integration tests for the CLI binary.
// These tests actually build and run the binary.
func TestCLI_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Build the binary
	tmpDir := t.TempDir()
	binPath := filepath.Join(tmpDir, "ctxweaver")
	buildCmd := exec.Command("go", "build", "-o", binPath, ".")
	buildCmd.Dir = "."
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to build: %v\n%s", err, out)
	}

	t.Run("missing config file", func(t *testing.T) {
		cmd := exec.Command(binPath, "--config", "nonexistent.yaml")
		cmd.Dir = tmpDir
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Error("expected error for missing config")
		}
		if !strings.Contains(string(out), "failed to load config") {
			t.Errorf("unexpected output: %s", out)
		}
	})

	t.Run("help flag", func(t *testing.T) {
		cmd := exec.Command(binPath, "--help")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("--help failed: %v\n%s", err, out)
		}
		for _, want := range []string{"apply", "remove", "init", "--config", "--silent", "--verbose", "--no-hooks", "--dry-run", "--[no-]test"} {
			if !strings.Contains(string(out), want) {
				t.Errorf("help should mention %s:\n%s", want, out)
			}
		}
	})

	t.Run("with valid config", func(t *testing.T) {
		// Create a minimal config
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		// Create an empty Go file to process
		goFile := filepath.Join(tmpDir, "test.go")
		goCode := `package test

import "context"

func trace(context.Context) {}

func Foo(ctx context.Context) {
}
`
		if err := os.WriteFile(goFile, []byte(goCode), 0o644); err != nil {
			t.Fatalf("failed to write go file: %v", err)
		}

		// Create go.mod
		goMod := filepath.Join(tmpDir, "go.mod")
		if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		cmd := exec.Command(binPath, "--config", configPath, "--silent", "./...")
		cmd.Dir = tmpDir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("unexpected error: %v\n%s", err, out)
		}
	})

	t.Run("dry-run mode", func(t *testing.T) {
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		cmd := exec.Command(binPath, "--config", configPath, "--dry-run", "./...")
		cmd.Dir = tmpDir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("unexpected error: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), "Files processed") {
			t.Errorf("dry-run should show files processed: %s", out)
		}
	})

	t.Run("malformed directive warns without failing", func(t *testing.T) {
		dir := t.TempDir()
		configPath := filepath.Join(dir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
`
		files := map[string]string{
			"ctxweaver.yaml": config,
			"go.mod":         "module test\n\ngo 1.21\n",
			"test.go": `package test

import "context"

func trace(context.Context) {}

// ctxweaver:skip
func Foo(ctx context.Context) {
}
`,
		}
		for name, content := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
				t.Fatalf("failed to write %s: %v", name, err)
			}
		}

		cmd := exec.Command(binPath, "--config", configPath, "--silent", "./...")
		cmd.Dir = dir
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("a malformed directive should not fail the run: %v\n%s", err, stderr.String())
		}
		if !strings.Contains(stderr.String(), "warning: ") ||
			!strings.Contains(stderr.String(), "test.go:7: malformed ctxweaver directive: write it as //ctxweaver:name") {
			t.Errorf("stderr should carry the warning with its position: %q", stderr.String())
		}
		content, _ := os.ReadFile(filepath.Join(dir, "test.go"))
		if string(content) != files["test.go"] {
			t.Errorf("a file with a malformed directive should be left as it is:\n%s", content)
		}
	})

	t.Run("pre hook failure", func(t *testing.T) {
		configPath := filepath.Join(tmpDir, "hook_fail.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
hooks:
  pre:
    - "exit 1"
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		cmd := exec.Command(binPath, "--config", configPath, "--silent", "./...")
		cmd.Dir = tmpDir
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Error("expected error for pre hook failure")
		}
		if !strings.Contains(string(out), "pre hook failed") {
			t.Errorf("should mention pre hook failed: %s", out)
		}
	})
}

// TestReportResults checks the summary, which counts the files left as they
// are because of a directive warning only when there are any.
func TestReportResults(t *testing.T) {
	tests := map[string]struct {
		held    int
		verbose bool
		want    string
	}{
		"none":         {held: 0, want: "  ✓ 3 files processed, 1 modified\n"},
		"held":         {held: 2, want: "  ✓ 3 files processed, 1 modified, 2 not rewritten due to directive warnings\n"},
		"none verbose": {held: 0, verbose: true, want: "  Files processed: 3\n  Files modified: 1\n"},
		"held verbose": {held: 2, verbose: true, want: "  Files processed: 3\n  Files modified: 1\n  Files not rewritten due to directive warnings: 2\n"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			stdout := os.Stdout
			os.Stdout = w
			err = reportResults(&processor.ProcessResult{FilesProcessed: 3, FilesModified: 1, FilesHeld: tt.held}, tt.verbose, false, false)
			os.Stdout = stdout
			_ = w.Close()
			out, _ := io.ReadAll(r)
			if err != nil {
				t.Errorf("reportResults() error = %v", err)
			}
			if string(out) != tt.want {
				t.Errorf("stdout =\n%s\nwant\n%s", out, tt.want)
			}
		})
	}
}

func TestRun(t *testing.T) {
	t.Run("config load failure", func(t *testing.T) {
		err := runArgs("--config", "nonexistent.yaml", "--silent")
		if err == nil {
			t.Fatal("expected error for missing config")
		}
		if !strings.Contains(err.Error(), "failed to load config") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("missing template in config", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `imports: []
packages:
  patterns:
    - ./...
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		err := runArgs("--config", configPath, "--silent")
		if err == nil {
			t.Fatal("expected error for missing template")
		}
		// Schema validation will catch this
		if !strings.Contains(err.Error(), "failed to load config") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("invalid template", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Invalid"
imports: []
packages:
  patterns:
    - ./...
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		err := runArgs("--config", configPath, "--silent")
		if err == nil {
			t.Fatal("expected error for invalid template")
		}
		if !strings.Contains(err.Error(), "failed to parse template") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("invalid carrier template", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
carriers:
  - package: net/http
    type: Request
    template: "defer trace({{.Invalid"
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		err := runArgs("--config", configPath, "--silent")
		if err == nil {
			t.Fatal("expected error for invalid carrier template")
		}
		if !strings.Contains(err.Error(), "failed to load carriers") || !strings.Contains(err.Error(), "net/http.Request") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("invalid package file template", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
packages:
  patterns:
    - ./...
package_files:
  - filename: tracer.go
    template: "var tracer = {{.Invalid"
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		err := runArgs("--config", configPath, "--silent")
		if err == nil {
			t.Fatal("expected error for invalid package file template")
		}
		if !strings.Contains(err.Error(), "failed to load package files") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("successful run with patterns from config", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		goMod := filepath.Join(tmpDir, "go.mod")
		if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		goFile := filepath.Join(tmpDir, "test.go")
		goCode := `package test

import "context"

func trace(context.Context) {}

func Foo(ctx context.Context) {
}
`
		if err := os.WriteFile(goFile, []byte(goCode), 0o644); err != nil {
			t.Fatalf("failed to write go file: %v", err)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		err := runArgs("--config", configPath, "--silent")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("successful run with dry-run and verbose", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		goMod := filepath.Join(tmpDir, "go.mod")
		if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		goFile := filepath.Join(tmpDir, "test.go")
		goCode := `package test

import "context"

func Foo(ctx context.Context) {
}
`
		if err := os.WriteFile(goFile, []byte(goCode), 0o644); err != nil {
			t.Fatalf("failed to write go file: %v", err)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		err := runArgs("--config", configPath, "--dry-run", "--verbose", "./...")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("successful run with remove mode", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		goMod := filepath.Join(tmpDir, "go.mod")
		if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		goFile := filepath.Join(tmpDir, "test.go")
		goCode := `package test

import "context"

func trace(context.Context) {}

func Foo(ctx context.Context) {
	defer trace(ctx)
}
`
		if err := os.WriteFile(goFile, []byte(goCode), 0o644); err != nil {
			t.Fatalf("failed to write go file: %v", err)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		err := runArgs("remove", "--config", configPath, "--silent", "./...")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("with post hooks", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
hooks:
  post:
    - "echo done"
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		goMod := filepath.Join(tmpDir, "go.mod")
		if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		err := runArgs("--config", configPath, "--silent", "./...")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("with pre hooks (no-hooks flag)", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
hooks:
  pre:
    - "exit 1"
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		goMod := filepath.Join(tmpDir, "go.mod")
		if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		err := runArgs("--config", configPath, "--no-hooks", "--silent", "./...")
		if err != nil {
			t.Errorf("unexpected error (no-hooks should skip failing hook): %v", err)
		}
	})

	t.Run("pre hook failure", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
hooks:
  pre:
    - "exit 1"
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		goMod := filepath.Join(tmpDir, "go.mod")
		if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		err := runArgs("--config", configPath, "--silent", "./...")
		if err == nil {
			t.Fatal("expected error for pre hook failure")
		}
		if !strings.Contains(err.Error(), "pre hook failed") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("post hook failure", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
hooks:
  post:
    - "exit 1"
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		goMod := filepath.Join(tmpDir, "go.mod")
		if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		err := runArgs("--config", configPath, "--silent", "./...")
		if err == nil {
			t.Fatal("expected error for post hook failure")
		}
		if !strings.Contains(err.Error(), "post hook failed") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("test flag override", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
test: false
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		goMod := filepath.Join(tmpDir, "go.mod")
		if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		err := runArgs("--config", configPath, "--test", "--silent", "./...")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("with custom carriers", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
carriers:
  - package: "net/http"
    type: "Request"
    accessor: ".Context()"
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		goMod := filepath.Join(tmpDir, "go.mod")
		if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		goFile := filepath.Join(tmpDir, "test.go")
		goCode := `package test

import "net/http"

func trace(interface{}) {}

func Handler(r *http.Request) {
}
`
		if err := os.WriteFile(goFile, []byte(goCode), 0o644); err != nil {
			t.Fatalf("failed to write go file: %v", err)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		err := runArgs("--config", configPath, "--silent", "./...")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("no patterns error", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		// Config without packages.patterns - should error
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns: []
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		goMod := filepath.Join(tmpDir, "go.mod")
		if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		err := runArgs("--config", configPath, "--silent")
		if err == nil {
			t.Error("expected error for empty patterns")
		}
	})

	t.Run("non-silent output", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
`
		if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		goMod := filepath.Join(tmpDir, "go.mod")
		if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		goFile := filepath.Join(tmpDir, "test.go")
		goCode := `package test

import "context"

func trace(context.Context) {}

func Foo(ctx context.Context) {
}
`
		if err := os.WriteFile(goFile, []byte(goCode), 0o644); err != nil {
			t.Fatalf("failed to write go file: %v", err)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		// Without -silent, output will be printed
		err := runArgs("--config", configPath, "./...")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
}

func TestCLI_ConfigOverride(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tmpDir := t.TempDir()
	binPath := filepath.Join(tmpDir, "ctxweaver")
	buildCmd := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to build: %v\n%s", err, out)
	}

	// Create config with test: true
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
	config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
test: true
`
	if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	// Create go.mod
	goMod := filepath.Join(tmpDir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatalf("failed to write go.mod: %v", err)
	}

	t.Run("--test=false flag is accepted", func(t *testing.T) {
		// Just verify the flag is parsed without error
		cmd := exec.Command(binPath, "--config", configPath, "--silent", "--no-test", "./...")
		cmd.Dir = tmpDir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("--test=false should be accepted: %v\n%s", err, out)
		}
	})

	t.Run("--test=true flag is accepted", func(t *testing.T) {
		cmd := exec.Command(binPath, "--config", configPath, "--silent", "--test", "./...")
		cmd.Dir = tmpDir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("--test=true should be accepted: %v\n%s", err, out)
		}
	})
}

func TestRun_PackageWithSyntaxError(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
	config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
`
	if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	goMod := filepath.Join(tmpDir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatalf("failed to write go.mod: %v", err)
	}

	// Create Go file with syntax error
	goFile := filepath.Join(tmpDir, "broken.go")
	goCode := `package test

import "context"

func Foo(ctx context.Context) {
	// missing closing brace
`
	if err := os.WriteFile(goFile, []byte(goCode), 0o644); err != nil {
		t.Fatalf("failed to write go file: %v", err)
	}

	oldWd, _ := os.Getwd()
	_ = os.Chdir(tmpDir)
	defer func() { _ = os.Chdir(oldWd) }()

	err := runArgs("--config", configPath, "--silent", "./...")
	if err == nil {
		t.Fatal("expected error for package with syntax error")
	}
	if !strings.Contains(err.Error(), "error") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestRun_PackageWithTypeError(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
	config := `template: "defer trace({{.Ctx}})"
imports: []
packages:
  patterns:
    - ./...
`
	if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	goMod := filepath.Join(tmpDir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module test\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatalf("failed to write go.mod: %v", err)
	}

	// Create Go file with type error (undefined variable)
	goFile := filepath.Join(tmpDir, "typeerror.go")
	goCode := `package test

import "context"

func Foo(ctx context.Context) {
	_ = undefinedVariable
}
`
	if err := os.WriteFile(goFile, []byte(goCode), 0o644); err != nil {
		t.Fatalf("failed to write go file: %v", err)
	}

	oldWd, _ := os.Getwd()
	_ = os.Chdir(tmpDir)
	defer func() { _ = os.Chdir(oldWd) }()

	err := runArgs("--config", configPath, "--silent", "./...")
	if err == nil {
		t.Fatal("expected error for package with type error")
	}
	if !strings.Contains(err.Error(), "error") {
		t.Errorf("unexpected error message: %v", err)
	}
}

// TestCLI_LineDirectives runs the built binary on modules with //line
// directives. A directive must not change which file is read, filtered or
// written, and a directive in a rewritten file must stay a directive.
func TestCLI_LineDirectives(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	binPath := filepath.Join(t.TempDir(), "ctxweaver")
	buildCmd := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to build: %v\n%s", err, out)
	}

	const config = "template: |\n  _ = {{.Ctx}}\npackages:\n  patterns:\n    - ./...\n"
	const goMod = "module example.com/repro\n\ngo 1.22\n"
	// The modules have no dependencies, so go needs no network.
	env := append(os.Environ(), "GOTOOLCHAIN=local", "GOPROXY=off", "GOFLAGS=")

	// setup writes the files into a new module and returns its real path.
	// macOS temp dirs are symlinks, and the tool prints resolved paths.
	setup := func(t *testing.T, files map[string]string) string {
		t.Helper()
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		files["go.mod"] = goMod
		files["ctxweaver.yaml"] = config
		for name, content := range files {
			path := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}

	// weave runs the binary and returns its stdout.
	weave := func(t *testing.T, dir string) string {
		t.Helper()
		cmd := exec.Command(binPath, "--verbose", "--no-hooks")
		cmd.Dir = dir
		cmd.Env = env
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("ctxweaver failed: %v\n%s%s", err, stdout.String(), stderr.String())
		}
		if stderr.Len() > 0 {
			t.Errorf("unexpected stderr: %s", stderr.String())
		}
		return stdout.String()
	}

	// files returns every file in dir with its content, keyed by slash path.
	files := func(t *testing.T, dir string) map[string]string {
		t.Helper()
		got := map[string]string{}
		err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(dir, path)
			got[filepath.ToSlash(rel)] = string(content)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	checkFiles := func(t *testing.T, dir string, want map[string]string) {
		t.Helper()
		want["go.mod"] = goMod
		want["ctxweaver.yaml"] = config
		got := files(t, dir)
		for name, content := range got {
			if w, ok := want[name]; !ok {
				t.Errorf("unexpected file %s:\n%s", name, content)
			} else if content != w {
				t.Errorf("%s =\n%s\nwant\n%s", name, content, w)
			}
		}
		for name := range want {
			if _, ok := got[name]; !ok {
				t.Errorf("missing file %s", name)
			}
		}
	}

	// summary is the stdout of a run that processed the given number of
	// files and modified only p/a.go.
	summary := func(dir string, processed int) string {
		return "▶ ctxweaver weaving ./...\n" +
			"modified: " + filepath.Join(dir, "p", "a.go") + "\n" +
			fmt.Sprintf("  Files processed: %d\n", processed) +
			"  Files modified: 1\n"
	}

	// goRun runs the module's main package and returns its output.
	goRun := func(t *testing.T, dir string) string {
		t.Helper()
		cmd := exec.Command("go", "run", ".")
		cmd.Dir = dir
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go run failed: %v\n%s", err, out)
		}
		return string(out)
	}

	t.Run("directive before package clause", func(t *testing.T) {
		const body = `package p

import "context"

func F(ctx context.Context) {
	println("x")
}
`
		const woven = `package p

import "context"

func F(ctx context.Context) {
	_ = ctx

	println("x")
}
`
		tests := map[string]string{
			"control":                         "",
			"file name in directive":          "//line fake.tmpl:1\n",
			"test file name in directive":     "//line gen_test.go:1\n",
			"testdata file name in directive": "//line /src/testdata/gen.go:1\n",
		}
		for name, directive := range tests {
			t.Run(name, func(t *testing.T) {
				dir := setup(t, map[string]string{"p/a.go": directive + body})

				if got, want := weave(t, dir), summary(dir, 1); got != want {
					t.Errorf("stdout =\n%s\nwant\n%s", got, want)
				}
				checkFiles(t, dir, map[string]string{"p/a.go": directive + woven})
			})
		}
	})

	t.Run("directive in function body", func(t *testing.T) {
		const mainGo = `package main

import "example.com/repro/p"

func main() { println(p.H()) }
`
		source := func(directive string) string {
			return `package p

import (
	"context"
	"runtime"
)

func F(ctx context.Context) {` + weaveMark + `
	println("x")
}

func H() int {
` + directive + `	_, _, line, _ := runtime.Caller(0)
	return line
}
`
		}
		tests := map[string]struct {
			directive string
			before    string // go run output of the original program
			after     string // go run output of the rewritten program
		}{
			"control":   {directive: "", before: "13\n", after: "15\n"},
			"directive": {directive: "//line fake.tmpl:100\n", before: "100\n", after: "100\n"},
		}
		for name, tt := range tests {
			t.Run(name, func(t *testing.T) {
				original := strings.Replace(source(tt.directive), weaveMark, "", 1)
				dir := setup(t, map[string]string{"main.go": mainGo, "p/a.go": original})
				if got := goRun(t, dir); got != tt.before {
					t.Fatalf("original program printed %q, want %q", got, tt.before)
				}

				// main.go is processed too, and has nothing to weave.
				if got, want := weave(t, dir), summary(dir, 2); got != want {
					t.Errorf("stdout =\n%s\nwant\n%s", got, want)
				}
				woven := strings.Replace(source(tt.directive), weaveMark, "\n\t_ = ctx\n", 1)
				checkFiles(t, dir, map[string]string{"main.go": mainGo, "p/a.go": woven})
				if got := goRun(t, dir); got != tt.after {
					t.Errorf("rewritten program printed %q, want %q", got, tt.after)
				}
			})
		}
	})
}

// weaveMark marks where a test source gets the woven statement.
const weaveMark = "<weave>"

// TestCLI_DirectiveForms runs the built binary, weaving and removing, on each
// way of writing a directive, above a function and after a statement. A form
// ctxweaver does not read must leave its file byte for byte as it was.
func TestCLI_DirectiveForms(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	binPath := filepath.Join(t.TempDir(), "ctxweaver")
	buildCmd := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to build: %v\n%s", err, out)
	}

	const config = "template: |\n  defer trace({{.Ctx}}, {{.FuncName | quote}})()\npackages:\n  patterns:\n    - ./...\n"
	const goMod = "module example.com/repro\n\ngo 1.22\n"
	const traceGo = "package p\n\nfunc trace(_ any, name string) func() { return func() {} }\n"
	// The module has no dependencies, so go needs no network.
	env := append(os.Environ(), "GOTOOLCHAIN=local", "GOPROXY=off", "GOFLAGS=")

	// Each source has a stale statement, which weaving updates and removing
	// deletes, unless a directive keeps it.
	funcLevel := func(comment string) string {
		return "package p\n\nimport \"context\"\n\n" + comment + "\nfunc F(ctx context.Context) {\n\tdefer trace(ctx, \"old\")()\n}\n"
	}
	stmtLevel := func(comment string) string {
		return "package p\n\nimport \"context\"\n\nfunc F(ctx context.Context) {\n\tdefer trace(ctx, \"old\")() " + comment + "\n}\n"
	}
	const (
		funcLine = 5 // the line of the comment in funcLevel
		stmtLine = 6 // the line of the comment in stmtLevel
	)

	const (
		skip      = ""
		free      = "ctxweaver:skip takes no argument; write a reason after //"
		hidden    = "ctxweaver directive after another comment: write it as its own //ctxweaver:name comment"
		malformed = "malformed ctxweaver directive: write it as //ctxweaver:name"
	)
	tests := map[string]struct {
		comment string
		warning string // skip for a directive that is read
		control bool   // no directive: the statement is updated or removed
	}{
		"canonical":                       {comment: "//ctxweaver:skip", warning: skip},
		"reason after //":                 {comment: "//ctxweaver:skip // reason", warning: skip},
		"reason after // without a space": {comment: "//ctxweaver:skip //reason", warning: skip},
		"reason glued to the name":        {comment: "//ctxweaver:skip//reason", warning: skip},
		"reason after a dash":             {comment: "//ctxweaver:skip - reason", warning: skip},
		"free text":                       {comment: "//ctxweaver:skip legacy code", warning: free},
		"misspelled":                      {comment: "//ctxweaver:skp", warning: "unknown ctxweaver directive: ctxweaver:skp"},
		"hyphenated name":                 {comment: "//ctxweaver:skip-legacy", warning: "unknown ctxweaver directive: ctxweaver:skip-legacy"},
		"after another directive":         {comment: "//nolint:foo //ctxweaver:skip", warning: hidden},
		"space after //":                  {comment: "// ctxweaver:skip", warning: malformed},
		"block comment":                   {comment: "/*ctxweaver:skip*/", warning: malformed},
		"control":                         {comment: "// nothing", control: true},
	}

	levels := map[string]struct {
		source  func(string) string
		line    int
		woven   func(string) string // the control, woven
		removed func(string) string // the control, removed
	}{
		"function": {
			source: funcLevel,
			line:   funcLine,
			woven: func(comment string) string {
				return strings.Replace(funcLevel(comment), `"old"`, `"p.F"`, 1)
			},
			removed: func(comment string) string {
				return "package p\n\nimport \"context\"\n\n" + comment + "\nfunc F(ctx context.Context) {}\n"
			},
		},
		"statement": {
			source: stmtLevel,
			line:   stmtLine,
			woven: func(comment string) string {
				// The updated statement keeps the trailing comment.
				return strings.Replace(stmtLevel(comment), `"old"`, `"p.F"`, 1)
			},
			removed: func(string) string {
				return "package p\n\nimport \"context\"\n\nfunc F(ctx context.Context) {}\n"
			},
		},
	}

	for levelName, level := range levels {
		for name, tt := range tests {
			for _, remove := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/remove=%v", levelName, name, remove), func(t *testing.T) {
					t.Parallel()
					dir, err := filepath.EvalSymlinks(t.TempDir())
					if err != nil {
						t.Fatal(err)
					}
					src := level.source(tt.comment)
					input := map[string]string{
						"go.mod":         goMod,
						"ctxweaver.yaml": config,
						"p/trace.go":     traceGo,
						"p/a.go":         src,
					}
					for name, content := range input {
						path := filepath.Join(dir, filepath.FromSlash(name))
						if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
							t.Fatal(err)
						}
					}

					args := []string{"--no-hooks"}
					action := "weaving"
					if remove {
						args = append([]string{"remove"}, args...)
						action = "removing"
					}
					cmd := exec.Command(binPath, append(args, "./...")...)
					cmd.Dir = dir
					cmd.Env = env
					var stdout, stderr bytes.Buffer
					cmd.Stdout = &stdout
					cmd.Stderr = &stderr
					if err := cmd.Run(); err != nil {
						t.Fatalf("ctxweaver failed: %v\n%s%s", err, stdout.String(), stderr.String())
					}

					wantA := src
					summary := "2 files processed, 0 modified"
					wantStderr := ""
					switch {
					case tt.control && remove:
						wantA = level.removed(tt.comment)
						summary = "2 files processed, 1 modified"
					case tt.control:
						wantA = level.woven(tt.comment)
						summary = "2 files processed, 1 modified"
					case tt.warning != skip:
						summary += ", 1 not rewritten due to directive warnings"
						wantStderr = fmt.Sprintf("warning: %s:%d: %s\n", filepath.Join(dir, "p", "a.go"), level.line, tt.warning)
					}
					wantStdout := "▶ ctxweaver " + action + " ./...\n  ✓ " + summary + "\n"
					if got := stdout.String(); got != wantStdout {
						t.Errorf("stdout =\n%s\nwant\n%s", got, wantStdout)
					}
					if got := stderr.String(); got != wantStderr {
						t.Errorf("stderr =\n%s\nwant\n%s", got, wantStderr)
					}

					want := maps.Clone(input)
					want["p/a.go"] = wantA
					got := map[string]string{}
					err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
						if err != nil || d.IsDir() {
							return err
						}
						content, err := os.ReadFile(path)
						rel, _ := filepath.Rel(dir, path)
						got[filepath.ToSlash(rel)] = string(content)
						return err
					})
					if err != nil {
						t.Fatal(err)
					}
					if !maps.Equal(got, want) {
						for name := range want {
							if got[name] != want[name] {
								t.Errorf("%s =\n%s\nwant\n%s", name, got[name], want[name])
							}
						}
						for name := range got {
							if _, ok := want[name]; !ok {
								t.Errorf("unexpected file %s", name)
							}
						}
					}
				})
			}
		}
	}
}

// runArgs runs the command line with args after the program name.
func runArgs(args ...string) error {
	return run(context.Background(), append([]string{"ctxweaver"}, args...))
}

func TestInit(t *testing.T) {
	otel, ok := examples.Config("otel")
	if !ok {
		t.Fatal("no otel example")
	}
	tests := []struct {
		name string
		// existing is written to ctxweaver.yaml before the run, when set.
		existing string
		args     []string
		// path is where the config is expected, relative to the directory.
		path    string
		want    string
		wantErr string
	}{
		{name: "writes ctxweaver.yaml", args: []string{"init", "otel"}, path: "ctxweaver.yaml", want: string(otel)},
		{name: "writes where --config says", args: []string{"--config", "conf/tracing.yaml", "init", "otel"}, path: "conf/tracing.yaml", want: string(otel)},
		{name: "takes --config after the command", args: []string{"init", "--config", "other.yaml", "otel"}, path: "other.yaml", want: string(otel)},
		{name: "never overwrites a file", existing: "# mine\n", args: []string{"init", "otel"}, path: "ctxweaver.yaml", want: "# mine\n", wantErr: "ctxweaver.yaml already exists"},
		{name: "rejects an unknown provider", args: []string{"init", "zipkin"}, path: "ctxweaver.yaml", wantErr: `unknown provider "zipkin": choose one of datadog, newrelic, otel, otel-laravel`},
		{name: "needs a provider", args: []string{"init"}, path: "ctxweaver.yaml", wantErr: "init takes one provider"},
		{name: "fails in a directory that does not exist", args: []string{"--config", "missing/ctxweaver.yaml", "init", "otel"}, path: "missing/ctxweaver.yaml", wantErr: "missing/ctxweaver.yaml: no such file or directory"},
		{name: "takes one provider", args: []string{"init", "otel", "datadog"}, path: "ctxweaver.yaml", wantErr: "init takes one provider"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, "conf"), 0o755); err != nil {
				t.Fatal(err)
			}
			if tt.existing != "" {
				if err := os.WriteFile(filepath.Join(dir, "ctxweaver.yaml"), []byte(tt.existing), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(dir)

			err := runArgs(append([]string{"--silent"}, tt.args...)...)
			if tt.wantErr == "" && err != nil {
				t.Fatalf("init failed: %v", err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("error = %v, want one containing %q", err, tt.wantErr)
			}
			got, readErr := os.ReadFile(filepath.Join(dir, tt.path))
			if tt.want == "" {
				if readErr == nil {
					t.Errorf("%s was written:\n%s", tt.path, got)
				}
				return
			}
			if string(got) != tt.want {
				t.Errorf("%s =\n%s\nwant:\n%s", tt.path, got, tt.want)
			}
		})
	}
}

// TestInit_Message checks that init says what it wrote, unless --silent.
func TestInit_Message(t *testing.T) {
	t.Chdir(t.TempDir())
	stdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	runErr := runArgs("init", "datadog")
	os.Stdout = stdout
	_ = w.Close()
	out, _ := io.ReadAll(r)
	if runErr != nil {
		t.Fatalf("init failed: %v", runErr)
	}
	if !strings.Contains(string(out), "wrote ctxweaver.yaml from the datadog example") {
		t.Errorf("output = %q", out)
	}
}

// TestMainExit checks the exit code, and that an error goes to stderr.
func TestMainExit(t *testing.T) {
	t.Chdir(t.TempDir())
	var stderr bytes.Buffer
	if code := mainExit([]string{"ctxweaver", "--silent", "init", "otel"}, &stderr); code != 0 {
		t.Errorf("mainExit() = %d, want 0. stderr: %s", code, stderr.String())
	}
	if code := mainExit([]string{"ctxweaver", "--silent", "init", "otel"}, &stderr); code != 1 {
		t.Errorf("mainExit() = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "ctxweaver: ctxweaver.yaml already exists") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

// TestInit_ExamplesLoad checks that every config init writes loads.
func TestInit_ExamplesLoad(t *testing.T) {
	for _, provider := range examples.Providers() {
		t.Run(provider, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "ctxweaver.yaml")
			if err := runArgs("--silent", "--config", path, "init", provider); err != nil {
				t.Fatalf("init failed: %v", err)
			}
			if _, err := config.LoadConfig(path); err != nil {
				t.Errorf("the %s example does not load: %v", provider, err)
			}
		})
	}
}

// TestCommands checks that apply and remove take their options, and the
// global ones before or after the command.
func TestCommands(t *testing.T) {
	const src = `package test

import "context"

func trace(context.Context) {}

func Foo(ctx context.Context) {
}
`
	const testSrc = `package test

import "context"

func helper(ctx context.Context) {
}
`
	tests := []struct {
		name string
		// test is the config's test.
		test bool
		args []string
		// wantWoven tells which files hold the statement after the run.
		wantWoven map[string]bool
	}{
		{name: "apply", args: []string{"apply", "./..."}, wantWoven: map[string]bool{"test.go": true, "test_test.go": false}},
		{name: "global options after the command", args: []string{"apply", "--silent", "--config", "ctxweaver.yaml", "./..."}, wantWoven: map[string]bool{"test.go": true}},
		{name: "--dry-run writes nothing", args: []string{"apply", "--dry-run", "./..."}, wantWoven: map[string]bool{"test.go": false}},
		{name: "-n is --dry-run", args: []string{"apply", "-n", "./..."}, wantWoven: map[string]bool{"test.go": false}},
		{name: "--test overrides the config", args: []string{"apply", "--test", "./..."}, wantWoven: map[string]bool{"test_test.go": true}},
		{name: "--no-test overrides the config", test: true, args: []string{"apply", "--no-test", "./..."}, wantWoven: map[string]bool{"test.go": true, "test_test.go": false}},
		{name: "the config's test without either", test: true, args: []string{"./..."}, wantWoven: map[string]bool{"test_test.go": true}},
		{name: "remove after apply", args: []string{"remove", "./..."}, wantWoven: map[string]bool{"test.go": false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{
				"go.mod":         "module test\n\ngo 1.21\n",
				"ctxweaver.yaml": fmt.Sprintf("template: \"defer trace({{.Ctx}})\"\ntest: %v\npackages:\n  patterns:\n    - ./...\n", tt.test),
				"test.go":        src,
				"test_test.go":   testSrc,
			}
			for name, content := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(dir)
			if tt.args[0] == "remove" {
				if err := runArgs("--silent", "--test"); err != nil {
					t.Fatalf("apply before remove failed: %v", err)
				}
			}

			if err := runArgs(append([]string{"--silent"}, tt.args...)...); err != nil {
				t.Fatalf("run failed: %v", err)
			}
			for name, want := range tt.wantWoven {
				got, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				if woven := strings.Contains(string(got), "defer trace(ctx)"); woven != want {
					t.Errorf("%s woven = %v, want %v:\n%s", name, woven, want, got)
				}
			}
		})
	}
}
