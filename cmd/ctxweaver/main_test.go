package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	t.Run("config load failure", func(t *testing.T) {
		err := mainRunArgs("--config", "nonexistent.yaml", "--silent")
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

		err := mainRunArgs("--config", configPath, "--silent")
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

		err := mainRunArgs("--config", configPath, "--silent")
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
		config := `template: "defer trace({{.CtxParam}})"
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

		err := mainRunArgs("--config", configPath, "--silent")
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
		config := `template: "defer trace({{.CtxParam}})"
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

		err := mainRunArgs("--config", configPath, "--silent")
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
		config := `template: "defer trace({{.CtxParam}})"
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

		err := mainRunArgs("--config", configPath, "--silent")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("successful run with dry-run and verbose", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.CtxParam}})"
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

		err := mainRunArgs("--config", configPath, "--dry-run", "--verbose", "./...")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("successful run with remove mode", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.CtxParam}})"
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

		err := mainRunArgs("remove", "--config", configPath, "--silent", "./...")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("with post hooks", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.CtxParam}})"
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

		err := mainRunArgs("--config", configPath, "--silent", "./...")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("with pre hooks (no-hooks flag)", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.CtxParam}})"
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

		err := mainRunArgs("--config", configPath, "--no-hooks", "--silent", "./...")
		if err != nil {
			t.Errorf("unexpected error (no-hooks should skip failing hook): %v", err)
		}
	})

	t.Run("pre hook failure", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.CtxParam}})"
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

		err := mainRunArgs("--config", configPath, "--silent", "./...")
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
		config := `template: "defer trace({{.CtxParam}})"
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

		err := mainRunArgs("--config", configPath, "--silent", "./...")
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
		config := `template: "defer trace({{.CtxParam}})"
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

		err := mainRunArgs("--config", configPath, "--test", "--silent", "./...")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("with custom carriers", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.CtxParam}})"
imports: []
packages:
  patterns:
    - ./...
carriers:
  - package: "net/http"
    type: "Request"
    template: "defer trace({{.CtxParam}}.Context())"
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

		err := mainRunArgs("--config", configPath, "--silent", "./...")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("no patterns error", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		// Config without packages.patterns - should error
		config := `template: "defer trace({{.CtxParam}})"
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

		err := mainRunArgs("--config", configPath, "--silent")
		if err == nil {
			t.Error("expected error for empty patterns")
		}
	})

	t.Run("non-silent output", func(t *testing.T) {
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
		config := `template: "defer trace({{.CtxParam}})"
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
		err := mainRunArgs("--config", configPath, "./...")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
}

func TestRun_PackageWithSyntaxError(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
	config := `template: "defer trace({{.CtxParam}})"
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

	err := mainRunArgs("--config", configPath, "--silent", "./...")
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
	config := `template: "defer trace({{.CtxParam}})"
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

	err := mainRunArgs("--config", configPath, "--silent", "./...")
	if err == nil {
		t.Fatal("expected error for package with type error")
	}
	if !strings.Contains(err.Error(), "error") {
		t.Errorf("unexpected error message: %v", err)
	}
}

// mainRunArgs runs the command line with args after the program name.
//
//declscope:shared // init_test.go runs init through it
func mainRunArgs(args ...string) error {
	return mainRun(context.Background(), append([]string{"ctxweaver"}, args...))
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
				"ctxweaver.yaml": fmt.Sprintf("template: \"defer trace({{.CtxParam}})\"\ntest: %v\npackages:\n  patterns:\n    - ./...\n", tt.test),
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
				if err := mainRunArgs("--silent", "--test"); err != nil {
					t.Fatalf("apply before remove failed: %v", err)
				}
			}

			if err := mainRunArgs(append([]string{"--silent"}, tt.args...)...); err != nil {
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
