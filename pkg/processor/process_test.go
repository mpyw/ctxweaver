package processor_test

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mpyw/ctxweaver/internal/directive"
	"github.com/mpyw/ctxweaver/pkg/config"
	"github.com/mpyw/ctxweaver/pkg/processor"
	"github.com/mpyw/ctxweaver/pkg/template"
)

// setupTestModule creates a temporary Go module for testing Process.
//
//declscope:shared // package_file_test.go builds its modules with it too
func setupTestModule(t *testing.T, files map[string]string) string {
	t.Helper()
	tmpDir := t.TempDir()

	// Create go.mod
	goMod := "module testmod\n\ngo 1.21\n"
	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatalf("failed to write go.mod: %v", err)
	}

	// Create test files
	for name, content := range files {
		path := filepath.Join(tmpDir, name)
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("failed to create dir %s: %v", dir, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("failed to write %s: %v", name, err)
		}
	}

	return tmpDir
}

// TestProcess_Options tests processor options that cannot be tested via testdata.
// Transformation tests (before -> after) are in processor_insertion_test.go using testdata.
func TestProcess_Options(t *testing.T) {
	tmpl, _ := template.Parse(`defer trace({{.CtxParam}})`)
	registry := config.NewCarrierRegistry()

	t.Run("dry-run mode does not modify files", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}
`,
		})

		proc := processor.New(registry, tmpl, nil, processor.WithDryRun(true))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesModified != 1 {
			t.Errorf("FilesModified = %d, want 1", result.FilesModified)
		}

		// Verify file was NOT modified (dry-run)
		content, _ := os.ReadFile(filepath.Join(tmpDir, "main.go"))
		if strings.Contains(string(content), "defer trace(ctx)") {
			t.Errorf("file should not be modified in dry-run mode")
		}
	})

	t.Run("verbose mode prints modified files", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}
`,
		})

		proc := processor.New(registry, tmpl, nil, processor.WithVerbose(true))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesModified != 1 {
			t.Errorf("FilesModified = %d, want 1", result.FilesModified)
		}
	})

	t.Run("remove mode with nothing to remove", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
	println("hello")
}
`,
		})

		proc := processor.New(registry, tmpl, nil, processor.WithRemove(true))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesModified != 0 {
			t.Errorf("FilesModified = %d, want 0 (nothing to remove)", result.FilesModified)
		}
	})
}

// TestProcess_TestFiles tests the behavior of processing test files.
func TestProcess_TestFiles(t *testing.T) {
	tmpl, _ := template.Parse(`defer trace({{.CtxParam}})`)
	registry := config.NewCarrierRegistry()

	t.Run("skip test files by default", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}
`,
			"main_test.go": `package main

import "context"

func TestBar(ctx context.Context) {
}
`,
		})

		proc := processor.New(registry, tmpl, nil)

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesProcessed != 1 {
			t.Errorf("FilesProcessed = %d, want 1", result.FilesProcessed)
		}
	})

	t.Run("process test files when enabled", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}
`,
			"main_test.go": `package main

import "context"

func TestBar(ctx context.Context) {
}
`,
		})

		proc := processor.New(registry, tmpl, nil, processor.WithTest(true))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesProcessed < 2 {
			t.Errorf("FilesProcessed = %d, want >= 2", result.FilesProcessed)
		}
	})
}

// TestProcess_SkipTestdataDirectory tests that testdata directories are skipped.
func TestProcess_SkipTestdataDirectory(t *testing.T) {
	tmpl, _ := template.Parse(`defer trace({{.CtxParam}})`)
	registry := config.NewCarrierRegistry()

	tmpDir := setupTestModule(t, map[string]string{
		"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}
`,
		"testdata/fixture.go": `package testdata

import "context"

func Fixture(ctx context.Context) {
}
`,
	})

	proc := processor.New(registry, tmpl, nil)

	oldWd, _ := os.Getwd()
	_ = os.Chdir(tmpDir)
	defer func() { _ = os.Chdir(oldWd) }()

	result, err := proc.Process([]string{"./..."})
	if err != nil {
		t.Fatalf("Process failed: %v", err)
	}

	if result.FilesProcessed != 1 {
		t.Errorf("FilesProcessed = %d, want 1 (testdata should be skipped)", result.FilesProcessed)
	}
}

// TestProcess_ExcludeRegexps tests package exclusion by regex patterns.
func TestProcess_ExcludeRegexps(t *testing.T) {
	tmpl, _ := template.Parse(`defer trace({{.CtxParam}})`)
	registry := config.NewCarrierRegistry()

	t.Run("exclude packages matching regex", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}
`,
			"internal/repo/repo.go": `package repo

import "context"

func Get(ctx context.Context) {
}
`,
			"handler/handler.go": `package handler

import "context"

func Handle(ctx context.Context) {
}
`,
		})

		// Exclude packages containing "internal"
		proc := processor.New(registry, tmpl, nil, processor.WithPackageRegexps(config.Regexps{Omit: []string{"/internal/"}}))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		// Should process main.go and handler/handler.go, but not internal/repo/repo.go
		if result.FilesProcessed != 2 {
			t.Errorf("FilesProcessed = %d, want 2", result.FilesProcessed)
		}
		if result.FilesModified != 2 {
			t.Errorf("FilesModified = %d, want 2", result.FilesModified)
		}

		// Verify internal/repo/repo.go was NOT modified
		content, _ := os.ReadFile(filepath.Join(tmpDir, "internal/repo/repo.go"))
		if strings.Contains(string(content), "defer trace(ctx)") {
			t.Errorf("internal/repo/repo.go should not be modified (excluded)")
		}

		// Verify handler/handler.go WAS modified
		content, _ = os.ReadFile(filepath.Join(tmpDir, "handler/handler.go"))
		if !strings.Contains(string(content), "defer trace(ctx)") {
			t.Errorf("handler/handler.go should be modified")
		}
	})

	t.Run("multiple exclude patterns", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}
`,
			"mock/mock.go": `package mock

import "context"

func Mock(ctx context.Context) {
}
`,
			"internal/repo/repo.go": `package repo

import "context"

func Get(ctx context.Context) {
}
`,
		})

		// Exclude packages containing "internal" or "mock"
		proc := processor.New(registry, tmpl, nil, processor.WithPackageRegexps(config.Regexps{Omit: []string{"/internal/", "/mock$"}}))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		// Should only process main.go
		if result.FilesProcessed != 1 {
			t.Errorf("FilesProcessed = %d, want 1", result.FilesProcessed)
		}
	})

	t.Run("no exclusions when patterns empty", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}
`,
			"internal/repo/repo.go": `package repo

import "context"

func Get(ctx context.Context) {
}
`,
		})

		// Empty exclude patterns
		proc := processor.New(registry, tmpl, nil, processor.WithPackageRegexps(config.Regexps{}))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		// Should process all files
		if result.FilesProcessed != 2 {
			t.Errorf("FilesProcessed = %d, want 2", result.FilesProcessed)
		}
	})

	t.Run("invalid regex pattern warns and skips", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}
`,
		})

		// Capture stderr
		oldStderr := os.Stderr
		r, w, _ := os.Pipe()
		os.Stderr = w

		// Invalid regex pattern: unclosed bracket
		proc := processor.New(registry, tmpl, nil, processor.WithPackageRegexps(config.Regexps{Omit: []string{"[invalid"}}))

		// Restore stderr and read captured output
		_ = w.Close()
		os.Stderr = oldStderr
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(r)
		captured := buf.String()

		// Verify warning was printed
		if !strings.Contains(captured, "warning:") || !strings.Contains(captured, "[invalid") {
			t.Errorf("expected warning for invalid pattern, got: %q", captured)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		// Should still process files (invalid pattern is skipped)
		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesProcessed != 1 {
			t.Errorf("FilesProcessed = %d, want 1", result.FilesProcessed)
		}
	})

	t.Run("only patterns filter packages", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}
`,
			"handler/handler.go": `package handler

import "context"

func Handle(ctx context.Context) {
}
`,
			"service/service.go": `package service

import "context"

func Serve(ctx context.Context) {
}
`,
		})

		// Only process packages containing "handler"
		proc := processor.New(registry, tmpl, nil, processor.WithPackageRegexps(config.Regexps{Only: []string{"/handler$"}}))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		// Should only process handler/handler.go
		if result.FilesProcessed != 1 {
			t.Errorf("FilesProcessed = %d, want 1", result.FilesProcessed)
		}

		// Verify handler/handler.go WAS modified
		content, _ := os.ReadFile(filepath.Join(tmpDir, "handler/handler.go"))
		if !strings.Contains(string(content), "defer trace(ctx)") {
			t.Errorf("handler/handler.go should be modified")
		}

		// Verify main.go was NOT modified
		content, _ = os.ReadFile(filepath.Join(tmpDir, "main.go"))
		if strings.Contains(string(content), "defer trace(ctx)") {
			t.Errorf("main.go should not be modified (not in only list)")
		}
	})

	t.Run("only and omit patterns combined", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"handler/public.go": `package handler

import "context"

func Public(ctx context.Context) {
}
`,
			"handler/internal.go": `package handler

import "context"

func Internal(ctx context.Context) {
}
`,
			"service/service.go": `package service

import "context"

func Serve(ctx context.Context) {
}
`,
		})

		// Only process handler packages, but omit internal files
		// Note: omit is checked after only, so internal.go will still be processed
		// because the package path matches only pattern
		proc := processor.New(registry, tmpl, nil, processor.WithPackageRegexps(config.Regexps{
			Only: []string{"/handler$"},
			Omit: []string{"/service$"},
		}))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		// Should process 2 files in handler package
		if result.FilesProcessed != 2 {
			t.Errorf("FilesProcessed = %d, want 2", result.FilesProcessed)
		}

		// Verify service was NOT processed
		content, _ := os.ReadFile(filepath.Join(tmpDir, "service/service.go"))
		if strings.Contains(string(content), "defer trace(ctx)") {
			t.Errorf("service/service.go should not be modified")
		}
	})

	t.Run("invalid only pattern warns and skips", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}
`,
		})

		// Capture stderr
		oldStderr := os.Stderr
		r, w, _ := os.Pipe()
		os.Stderr = w

		// Invalid regex pattern in only
		proc := processor.New(registry, tmpl, nil, processor.WithPackageRegexps(config.Regexps{Only: []string{"[invalid"}}))

		// Restore stderr and read captured output
		_ = w.Close()
		os.Stderr = oldStderr
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(r)
		captured := buf.String()

		// Verify warning was printed
		if !strings.Contains(captured, "warning:") || !strings.Contains(captured, "[invalid") {
			t.Errorf("expected warning for invalid pattern, got: %q", captured)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		// With invalid only pattern skipped, empty only list means process all
		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesProcessed != 1 {
			t.Errorf("FilesProcessed = %d, want 1", result.FilesProcessed)
		}
	})
}

// TestProcess_FunctionFiltering tests function filtering by type, scope, and regex.
func TestProcess_FunctionFiltering(t *testing.T) {
	tmpl, _ := template.Parse(`defer trace({{.CtxParam}})`)
	registry := config.NewCarrierRegistry()

	t.Run("filter by function type - functions only", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}

type Service struct{}

func (s *Service) Bar(ctx context.Context) {
}
`,
		})

		proc := processor.New(registry, tmpl, nil, processor.WithFunctions(config.Functions{
			Types:  []config.FuncType{config.FuncTypeFunction},
			Scopes: []config.FuncScope{config.FuncScopeExported, config.FuncScopeUnexported},
		}))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesModified != 1 {
			t.Errorf("FilesModified = %d, want 1", result.FilesModified)
		}

		content, _ := os.ReadFile(filepath.Join(tmpDir, "main.go"))
		contentStr := string(content)
		// Foo should be modified
		if !strings.Contains(contentStr, "func Foo(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("Foo should be modified")
		}
		// Bar (method) should NOT be modified
		if strings.Contains(contentStr, "func (s *Service) Bar(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("Bar (method) should not be modified")
		}
	})

	t.Run("filter by function type - methods only", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}

type Service struct{}

func (s *Service) Bar(ctx context.Context) {
}
`,
		})

		proc := processor.New(registry, tmpl, nil, processor.WithFunctions(config.Functions{
			Types:  []config.FuncType{config.FuncTypeMethod},
			Scopes: []config.FuncScope{config.FuncScopeExported, config.FuncScopeUnexported},
		}))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesModified != 1 {
			t.Errorf("FilesModified = %d, want 1", result.FilesModified)
		}

		content, _ := os.ReadFile(filepath.Join(tmpDir, "main.go"))
		contentStr := string(content)
		// Foo should NOT be modified
		if strings.Contains(contentStr, "func Foo(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("Foo should not be modified (not a method)")
		}
		// Bar (method) should be modified
		if !strings.Contains(contentStr, "func (s *Service) Bar(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("Bar (method) should be modified")
		}
	})

	t.Run("filter by scope - exported only", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func PublicFunc(ctx context.Context) {
}

func privateFunc(ctx context.Context) {
}
`,
		})

		proc := processor.New(registry, tmpl, nil, processor.WithFunctions(config.Functions{
			Types:  []config.FuncType{config.FuncTypeFunction, config.FuncTypeMethod},
			Scopes: []config.FuncScope{config.FuncScopeExported},
		}))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesModified != 1 {
			t.Errorf("FilesModified = %d, want 1", result.FilesModified)
		}

		content, _ := os.ReadFile(filepath.Join(tmpDir, "main.go"))
		contentStr := string(content)
		// PublicFunc should be modified
		if !strings.Contains(contentStr, "func PublicFunc(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("PublicFunc should be modified")
		}
		// privateFunc should NOT be modified
		if strings.Contains(contentStr, "func privateFunc(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("privateFunc should not be modified (unexported)")
		}
	})

	t.Run("filter by scope - unexported only", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func PublicFunc(ctx context.Context) {
}

func privateFunc(ctx context.Context) {
}
`,
		})

		proc := processor.New(registry, tmpl, nil, processor.WithFunctions(config.Functions{
			Types:  []config.FuncType{config.FuncTypeFunction, config.FuncTypeMethod},
			Scopes: []config.FuncScope{config.FuncScopeUnexported},
		}))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesModified != 1 {
			t.Errorf("FilesModified = %d, want 1", result.FilesModified)
		}

		content, _ := os.ReadFile(filepath.Join(tmpDir, "main.go"))
		contentStr := string(content)
		// PublicFunc should NOT be modified
		if strings.Contains(contentStr, "func PublicFunc(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("PublicFunc should not be modified (exported)")
		}
		// privateFunc should be modified
		if !strings.Contains(contentStr, "func privateFunc(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("privateFunc should be modified")
		}
	})

	t.Run("filter by function name regex - only", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func HandleRequest(ctx context.Context) {
}

func ProcessData(ctx context.Context) {
}
`,
		})

		proc := processor.New(registry, tmpl, nil, processor.WithFunctions(config.Functions{
			Types:  []config.FuncType{config.FuncTypeFunction, config.FuncTypeMethod},
			Scopes: []config.FuncScope{config.FuncScopeExported, config.FuncScopeUnexported},
			Regexps: config.Regexps{
				Only: []string{"^Handle"},
			},
		}))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesModified != 1 {
			t.Errorf("FilesModified = %d, want 1", result.FilesModified)
		}

		content, _ := os.ReadFile(filepath.Join(tmpDir, "main.go"))
		contentStr := string(content)
		// HandleRequest should be modified
		if !strings.Contains(contentStr, "func HandleRequest(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("HandleRequest should be modified")
		}
		// ProcessData should NOT be modified
		if strings.Contains(contentStr, "func ProcessData(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("ProcessData should not be modified (doesn't match only pattern)")
		}
	})

	t.Run("filter by function name regex - omit", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func HandleRequest(ctx context.Context) {
}

func ProcessDataHelper(ctx context.Context) {
}
`,
		})

		proc := processor.New(registry, tmpl, nil, processor.WithFunctions(config.Functions{
			Types:  []config.FuncType{config.FuncTypeFunction, config.FuncTypeMethod},
			Scopes: []config.FuncScope{config.FuncScopeExported, config.FuncScopeUnexported},
			Regexps: config.Regexps{
				Omit: []string{"Helper$"},
			},
		}))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesModified != 1 {
			t.Errorf("FilesModified = %d, want 1", result.FilesModified)
		}

		content, _ := os.ReadFile(filepath.Join(tmpDir, "main.go"))
		contentStr := string(content)
		// HandleRequest should be modified
		if !strings.Contains(contentStr, "func HandleRequest(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("HandleRequest should be modified")
		}
		// ProcessDataHelper should NOT be modified
		if strings.Contains(contentStr, "func ProcessDataHelper(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("ProcessDataHelper should not be modified (matches omit pattern)")
		}
	})

	t.Run("filter by function name regex - only and omit combined", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func HandleRequest(ctx context.Context) {
}

func HandleRequestHelper(ctx context.Context) {
}

func ProcessData(ctx context.Context) {
}
`,
		})

		proc := processor.New(registry, tmpl, nil, processor.WithFunctions(config.Functions{
			Types:  []config.FuncType{config.FuncTypeFunction, config.FuncTypeMethod},
			Scopes: []config.FuncScope{config.FuncScopeExported, config.FuncScopeUnexported},
			Regexps: config.Regexps{
				Only: []string{"^Handle"},
				Omit: []string{"Helper$"},
			},
		}))

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesModified != 1 {
			t.Errorf("FilesModified = %d, want 1", result.FilesModified)
		}

		content, _ := os.ReadFile(filepath.Join(tmpDir, "main.go"))
		contentStr := string(content)
		// HandleRequest should be modified (matches only, not omit)
		if !strings.Contains(contentStr, "func HandleRequest(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("HandleRequest should be modified")
		}
		// HandleRequestHelper should NOT be modified (matches only but also matches omit)
		if strings.Contains(contentStr, "func HandleRequestHelper(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("HandleRequestHelper should not be modified (matches omit pattern)")
		}
		// ProcessData should NOT be modified (doesn't match only)
		if strings.Contains(contentStr, "func ProcessData(ctx context.Context) {\n\tdefer trace(ctx)") {
			t.Errorf("ProcessData should not be modified (doesn't match only pattern)")
		}
	})

	t.Run("invalid function regex warns and skips", func(t *testing.T) {
		tmpDir := setupTestModule(t, map[string]string{
			"main.go": `package main

import "context"

func Foo(ctx context.Context) {
}
`,
		})

		// Capture stderr
		oldStderr := os.Stderr
		r, w, _ := os.Pipe()
		os.Stderr = w

		// Invalid regex pattern in function filter
		proc := processor.New(registry, tmpl, nil, processor.WithFunctions(config.Functions{
			Types:  []config.FuncType{config.FuncTypeFunction, config.FuncTypeMethod},
			Scopes: []config.FuncScope{config.FuncScopeExported, config.FuncScopeUnexported},
			Regexps: config.Regexps{
				Only: []string{"[invalid"},
			},
		}))

		// Restore stderr and read captured output
		_ = w.Close()
		os.Stderr = oldStderr
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(r)
		captured := buf.String()

		// Verify warning was printed
		if !strings.Contains(captured, "warning:") || !strings.Contains(captured, "[invalid") {
			t.Errorf("expected warning for invalid pattern, got: %q", captured)
		}

		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		defer func() { _ = os.Chdir(oldWd) }()

		// With invalid only pattern skipped, empty only list means process all
		result, err := proc.Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}

		if result.FilesProcessed != 1 {
			t.Errorf("FilesProcessed = %d, want 1", result.FilesProcessed)
		}
	})
}

// TestProcess_Directives checks that only the canonical //ctxweaver:skip form
// skips, and that a malformed spelling is reported and has no effect.
func TestProcess_Directives(t *testing.T) {
	tmpl, _ := template.Parse(`defer trace({{.CtxParam}})`)
	registry := config.NewCarrierRegistry()

	const trace = "defer trace(ctx)"

	run := func(t *testing.T, files map[string]string, opts ...processor.Option) (*processor.ProcessResult, string) {
		t.Helper()
		tmpDir := setupTestModule(t, files)
		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		t.Cleanup(func() { _ = os.Chdir(oldWd) })

		result, err := processor.New(registry, tmpl, nil, opts...).Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}
		if len(result.Errors) > 0 {
			t.Fatalf("unexpected errors: %v", result.Errors)
		}
		return result, tmpDir
	}

	read := func(t *testing.T, dir, name string) string {
		t.Helper()
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("failed to read %s: %v", name, err)
		}
		return string(content)
	}

	t.Run("canonical forms skip at every level", func(t *testing.T) {
		result, dir := run(t, map[string]string{
			"file.go": `//ctxweaver:skip

package main

import "context"

func trace(context.Context) {}

func InSkippedFile(ctx context.Context) {
}
`,
			"funcs.go": `package main

import "context"

// SkippedFunc has other doc comments too.
//
//ctxweaver:skip // legacy code
func SkippedFunc(ctx context.Context) {
}

func Stmt(ctx context.Context) {
	defer trace(ctx) //ctxweaver:skip
}

func StmtLeading(ctx context.Context) {
	//ctxweaver:skip
	defer trace(ctx)
}

//ctxweaver:skip//glued reason
func GluedReason(ctx context.Context) {
}

//ctxweaver:skip - dash reason
func DashReason(ctx context.Context) {
}

func Woven(ctx context.Context) {
}
`,
		})

		if len(result.Warnings) > 0 {
			t.Errorf("unexpected warnings: %v", result.Warnings)
		}
		if got := read(t, dir, "file.go"); strings.Contains(got, trace) {
			t.Errorf("file-level skip should leave the file alone:\n%s", got)
		}
		got := read(t, dir, "funcs.go")
		if strings.Count(got, trace) != 3 {
			t.Errorf("want the two skipped statements and one woven into Woven only:\n%s", got)
		}
		if result.FilesHeld != 0 {
			t.Errorf("FilesHeld = %d, want 0", result.FilesHeld)
		}
		if !strings.Contains(got, "func SkippedFunc(ctx context.Context) {\n}") {
			t.Errorf("SkippedFunc should be left alone:\n%s", got)
		}
	})

	t.Run("unread directives are reported and hold the file", func(t *testing.T) {
		files := map[string]string{
			"file.go": `// ctxweaver:skip

package main

import "context"

func trace(context.Context) {}

func InFile(ctx context.Context) {
}
`,
			"funcs.go": `package main

import "context"

//ctxweaver: skip
func SpacedColon(ctx context.Context) {
}

/*ctxweaver:skip*/
func Block(ctx context.Context) {
}

// Prose mentions ctxweaver:skip partway through, which is fine.
func Prose(ctx context.Context) {
}

//ctxweaver:skipx
func Lookalike(ctx context.Context) {
}

//ctxweaver:Skip
func Uppercase(ctx context.Context) {
}

//ctxweaver:skip legacy code
func FreeText(ctx context.Context) {
}

//nolint:foo //ctxweaver:skip
func Hidden(ctx context.Context) {
}
`,
			"clean.go": `package main

import "context"

// Prose mentions ctxweaver:skip partway through, which is fine.
func Clean(ctx context.Context) {
}
`,
		}
		for _, remove := range []bool{false, true} {
			t.Run(fmt.Sprintf("remove=%v", remove), func(t *testing.T) {
				result, dir := run(t, files, processor.WithRemove(remove))

				want := []string{
					filepath.Join(dir, "file.go") + ":1: " + directive.MalformedMessage,
					filepath.Join(dir, "funcs.go") + ":5: " + directive.MalformedMessage,
					filepath.Join(dir, "funcs.go") + ":9: " + directive.MalformedMessage,
					filepath.Join(dir, "funcs.go") + ":17: " + directive.UnknownMessage + "skipx",
					filepath.Join(dir, "funcs.go") + ":21: " + directive.MalformedMessage,
					filepath.Join(dir, "funcs.go") + ":25: " + directive.SkipArgMessage,
					filepath.Join(dir, "funcs.go") + ":29: " + directive.HiddenMessage,
				}
				got := slices.Clone(result.Warnings)
				for i := range got {
					// macOS temp dirs resolve through /private.
					got[i] = strings.TrimPrefix(got[i], "/private")
				}
				for i := range want {
					want[i] = strings.TrimPrefix(want[i], "/private")
				}
				slices.Sort(got)
				slices.Sort(want)
				if !slices.Equal(got, want) {
					t.Errorf("Warnings =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
				}
				if result.FilesHeld != 2 {
					t.Errorf("FilesHeld = %d, want 2", result.FilesHeld)
				}

				for _, name := range []string{"file.go", "funcs.go"} {
					if got := read(t, dir, name); got != files[name] {
						t.Errorf("%s should be left as it is:\n%s", name, got)
					}
				}
				if got := read(t, dir, "clean.go"); strings.Contains(got, trace) == remove {
					t.Errorf("clean.go should still be processed:\n%s", got)
				}
			})
		}
	})

	t.Run("statement directive in remove mode", func(t *testing.T) {
		result, dir := run(t, map[string]string{
			"main.go": `package main

import "context"

func trace(context.Context) {}

func Kept(ctx context.Context) {
	defer trace(ctx) //ctxweaver:skip
}

func KeptWithReason(ctx context.Context) {
	defer trace(ctx) //ctxweaver:skip // reason
}

func Removed(ctx context.Context) {
	defer trace(ctx) // reason
}
`,
		}, processor.WithRemove(true))

		if len(result.Warnings) != 0 || result.FilesHeld != 0 {
			t.Errorf("Warnings = %v, FilesHeld = %d", result.Warnings, result.FilesHeld)
		}
		got := read(t, dir, "main.go")
		if !strings.Contains(got, trace+" //ctxweaver:skip\n") || !strings.Contains(got, trace+" //ctxweaver:skip // reason\n") {
			t.Errorf("a canonical statement directive should keep the statement:\n%s", got)
		}
		if strings.Count(got, trace) != 2 {
			t.Errorf("the statement without a directive should be removed:\n%s", got)
		}
	})

	t.Run("a file is held once when tests are loaded", func(t *testing.T) {
		src := `package main

import "context"

func trace(context.Context) {}

//ctxweaver:skp
func Foo(ctx context.Context) {
}
`
		result, dir := run(t, map[string]string{
			"main.go":      src,
			"main_test.go": "package main\n",
		}, processor.WithTest(true))

		if len(result.Warnings) != 1 || result.FilesHeld != 1 {
			t.Errorf("Warnings = %v, FilesHeld = %d, want one of each", result.Warnings, result.FilesHeld)
		}
		if got := read(t, dir, "main.go"); got != src {
			t.Errorf("main.go should be left as it is:\n%s", got)
		}
	})
}

func TestProcess_LineDirectives(t *testing.T) {
	tmpl, _ := template.Parse(`defer trace({{.CtxParam}})`)
	registry := config.NewCarrierRegistry()

	run := func(t *testing.T, files map[string]string, opts ...processor.Option) (*processor.ProcessResult, string) {
		t.Helper()
		tmpDir := setupTestModule(t, files)
		oldWd, _ := os.Getwd()
		_ = os.Chdir(tmpDir)
		t.Cleanup(func() { _ = os.Chdir(oldWd) })

		result, err := processor.New(registry, tmpl, nil, opts...).Process([]string{"./..."})
		if err != nil {
			t.Fatalf("Process failed: %v", err)
		}
		if len(result.Errors) > 0 {
			t.Fatalf("unexpected errors: %v", result.Errors)
		}
		return result, tmpDir
	}

	read := func(t *testing.T, dir, name string) string {
		t.Helper()
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("failed to read %s: %v", name, err)
		}
		return string(content)
	}

	t.Run("file name comes from disk", func(t *testing.T) {
		const body = `package main

import "context"

func trace(context.Context) {}

func Foo(ctx context.Context) {
	println()
}
`
		tests := map[string]string{
			"other file":    "//line fake.tmpl:1\n",
			"test file":     "//line gen_test.go:1\n",
			"testdata file": "//line /src/testdata/gen.go:1\n",
		}
		for name, directive := range tests {
			t.Run(name, func(t *testing.T) {
				result, dir := run(t, map[string]string{"main.go": directive + body})

				if result.FilesProcessed != 1 || result.FilesModified != 1 {
					t.Errorf("FilesProcessed = %d, FilesModified = %d, want 1 and 1", result.FilesProcessed, result.FilesModified)
				}
				want := directive + strings.Replace(body, "{\n", "{\n\tdefer trace(ctx)\n\n", 1)
				if got := read(t, dir, "main.go"); got != want {
					t.Errorf("main.go =\n%s\nwant\n%s", got, want)
				}
				entries, _ := os.ReadDir(dir)
				for _, e := range entries {
					if name := e.Name(); name != "go.mod" && name != "main.go" {
						t.Errorf("unexpected file %s", name)
					}
				}
			})
		}
	})

	t.Run("warning names the file on disk", func(t *testing.T) {
		result, dir := run(t, map[string]string{
			"main.go": `//line fake.tmpl:100
package main

import "context"

func trace(context.Context) {}

// ctxweaver:skip
func Foo(ctx context.Context) {
}
`,
		})

		want := filepath.Join(dir, "main.go") + ":8: " + directive.MalformedMessage
		if len(result.Warnings) != 1 || strings.TrimPrefix(result.Warnings[0], "/private") != strings.TrimPrefix(want, "/private") {
			t.Errorf("Warnings = %v, want [%s]", result.Warnings, want)
		}
	})

	t.Run("directives stay at column 1", func(t *testing.T) {
		const src = `package main

import (
	"context"
	"runtime"
)

func trace(context.Context) {}

func Woven(ctx context.Context) int {
//line woven.tmpl:10
	_, _, line, _ := runtime.Caller(0)
	return line
}

func Unwoven() int {
//line unwoven.tmpl:20
	_, _, line, _ := runtime.Caller(0)
	return line
}

func Nested(ctx context.Context) {
	if ctx != nil {
//line nested.tmpl:30
		println()
	}
}

func Indented(ctx context.Context) {
	//line indented.tmpl:40
	// see //line other.tmpl:50
	println()
}

//line top.tmpl:60
func Block() {
/*line block.tmpl:70*/
	println()
}

const Raw = ` + "`" + `
//line raw.tmpl:80
	//line raw.tmpl:90
` + "`" + `
`
		const want = `package main

import (
	"context"
	"runtime"
)

func trace(context.Context) {}

func Woven(ctx context.Context) int {
	defer trace(ctx)

//line woven.tmpl:10
	_, _, line, _ := runtime.Caller(0)
	return line
}

func Unwoven() int {
//line unwoven.tmpl:20
	_, _, line, _ := runtime.Caller(0)
	return line
}

func Nested(ctx context.Context) {
	defer trace(ctx)

	if ctx != nil {
//line nested.tmpl:30
		println()
	}
}

func Indented(ctx context.Context) {
	defer trace(ctx)

	//line indented.tmpl:40
	// see //line other.tmpl:50
	println()
}

//line top.tmpl:60
func Block() {
	/*line block.tmpl:70*/
	println()
}

const Raw = ` + "`" + `
//line raw.tmpl:80
	//line raw.tmpl:90
` + "`" + `
`
		_, dir := run(t, map[string]string{"main.go": src})

		got := read(t, dir, "main.go")
		if got != want {
			t.Errorf("main.go =\n%s\nwant\n%s", got, want)
		}
		// gofmt indents a /*line*/ directive too. It works at any column.
		formatted, err := format.Source([]byte(got))
		if err != nil {
			t.Fatalf("output does not parse: %v", err)
		}
		if string(formatted) != got {
			t.Errorf("output is not gofmt-stable:\n%s", formatted)
		}
	})

	t.Run("dropped directive does not shift the others", func(t *testing.T) {
		_, dir := run(t, map[string]string{
			"main.go": `package main

import "context"

func trace(context.Context) {}

func Removed(ctx context.Context) {
//line removed.tmpl:10
	defer trace(ctx)
//line kept.tmpl:20
	println()
}

func Kept() {
//line removed.tmpl:10
	println()
}
`,
		}, processor.WithRemove(true))

		const want = `package main

import "context"

func trace(context.Context) {}

func Removed(ctx context.Context) {
//line kept.tmpl:20
	println()
}

func Kept() {
//line removed.tmpl:10
	println()
}
`
		if got := read(t, dir, "main.go"); got != want {
			t.Errorf("main.go =\n%s\nwant\n%s", got, want)
		}
	})
}

// TestProcess_TemplateErrors checks that a template that fails for a function
// is reported with the function, and leaves the file as it is.
func TestProcess_TemplateErrors(t *testing.T) {
	tests := []struct {
		name     string
		template string
		want     string
	}{
		{name: "a template that fails to run", template: `defer trace({{.Missing}})`, want: "function Foo: failed to execute template"},
		{name: "a template that renders no statement", template: `defer trace(`, want: "function Foo: failed to parse rendered statement"},
	}
	const src = `package svc

import "context"

func trace(any) {}

func Foo(ctx context.Context) {
}
`
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := setupTestModule(t, map[string]string{"svc/svc.go": src})
			proc := processor.New(config.NewCarrierRegistry(), template.MustParse(tt.template), nil)

			t.Chdir(tmpDir)
			result, err := proc.Process([]string{"./..."})
			if err != nil {
				t.Fatalf("Process failed: %v", err)
			}
			if len(result.Errors) != 1 || !strings.Contains(result.Errors[0].Error(), tt.want) {
				t.Errorf("Errors = %v, want one containing %q", result.Errors, tt.want)
			}
			if got, _ := os.ReadFile(filepath.Join(tmpDir, "svc/svc.go")); string(got) != src {
				t.Errorf("svc.go changed:\n%s", got)
			}
		})
	}
}
