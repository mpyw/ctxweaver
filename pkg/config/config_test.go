package config_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/mpyw/ctxweaver/pkg/config"
)

func TestNewCarrierRegistry(t *testing.T) {
	t.Parallel()

	r := config.NewCarrierRegistry()

	if c, ok := r.Lookup("context", "Context"); !ok || c.Template.IsSet() {
		t.Errorf("Lookup(context, Context) = %+v, %v; want the built-in carrier", c, ok)
	}

	// Only context.Context is built in. Other carriers come from the config.
	for _, typ := range [][2]string{
		{"net/http", "Request"},
		{"github.com/labstack/echo/v4", "Context"},
		{"github.com/gin-gonic/gin", "Context"},
	} {
		if _, ok := r.Lookup(typ[0], typ[1]); ok {
			t.Errorf("Lookup(%q, %q) found a carrier, want none", typ[0], typ[1])
		}
	}
	if n := len(r.All()); n != 1 {
		t.Errorf("All() has %d carriers, want 1", n)
	}
}

func TestLoadConfig(t *testing.T) {
	t.Parallel()

	// Create temp config file
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

	configContent := `template: |
  defer apm.StartSegment({{.CtxParam}}, {{.FuncName | quote}}).End()

imports:
  - github.com/example/myapp/internal/apm

carriers:
  - package: github.com/example/custom
    type: Context
    template: |
      defer apm.StartSegment({{.CtxParam}}.GetContext(), {{.FuncName | quote}}).End()

packages:
  patterns:
    - ./...

test: true
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}

	// Check template
	expectedTemplate := "defer apm.StartSegment({{.CtxParam}}, {{.FuncName | quote}}).End()\n"
	tmplContent, err := cfg.Template.Content()
	if err != nil {
		t.Fatalf("Template.Content() error = %v", err)
	}
	if tmplContent != expectedTemplate {
		t.Errorf("Template = %q, want %q", tmplContent, expectedTemplate)
	}

	// Check imports
	if len(cfg.Imports) != 1 || cfg.Imports[0] != "github.com/example/myapp/internal/apm" {
		t.Errorf("Imports = %v, want [github.com/example/myapp/internal/apm]", cfg.Imports)
	}

	// Check carriers
	if len(cfg.Carriers) != 1 {
		t.Errorf("Carriers count = %d, want 1", len(cfg.Carriers))
	} else {
		c := cfg.Carriers[0]
		if c.Package != "github.com/example/custom" || c.Type != "Context" || !c.Template.IsSet() {
			t.Errorf("Carrier = %+v, unexpected", c)
		}
	}

	// Check patterns
	if len(cfg.Packages.Patterns) != 1 || cfg.Packages.Patterns[0] != "./..." {
		t.Errorf("Packages.Patterns = %v, want [./...]", cfg.Packages.Patterns)
	}

	// Check test flag
	if !cfg.Test {
		t.Error("Test should be true")
	}
}

func TestLoadConfig_WithTemplateFile(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	// Create template file
	templatePath := filepath.Join(tmpDir, "template.txt")
	templateContent := "defer trace({{.CtxParam}})"
	if err := os.WriteFile(templatePath, []byte(templateContent), 0o644); err != nil {
		t.Fatalf("failed to write template file: %v", err)
	}

	// Create config file
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
	configContent := `template:
  file: ` + templatePath + `
packages:
  patterns:
    - ./...
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}

	tmplContent, err := cfg.Template.Content()
	if err != nil {
		t.Fatalf("Template.Content() error = %v", err)
	}
	if tmplContent != templateContent {
		t.Errorf("Template = %q, want %q", tmplContent, templateContent)
	}
}

func TestCarrierRegistry_All(t *testing.T) {
	t.Parallel()

	r := config.NewCarrierRegistry()

	all := r.All()
	if len(all) == 0 {
		t.Error("All() returned empty slice")
	}

	// Should have at least context.Context
	found := false
	for _, c := range all {
		if c.Package == "context" && c.Type == "Context" {
			found = true
			break
		}
	}
	if !found {
		t.Error("context.Context not found in All()")
	}
}

func TestLoadConfig_UnknownField(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

	configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
unknown_field: "should cause error"
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	_, err := config.LoadConfig(configPath)
	if err == nil {
		t.Error("expected error for unknown field")
	}
	if !strings.Contains(err.Error(), "additional properties") {
		t.Errorf("error should mention 'additional properties', got: %v", err)
	}
}

func TestLoadConfig_InvalidCarrier_MissingPackage(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

	configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
carriers:
  - type: Context
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	_, err := config.LoadConfig(configPath)
	if err == nil {
		t.Error("expected error for carrier missing package")
	}
	if !strings.Contains(err.Error(), "package") {
		t.Errorf("error should mention 'package', got: %v", err)
	}
}

func TestLoadConfig_InvalidCarrier_MissingType(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

	configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
carriers:
  - package: github.com/example/pkg
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	_, err := config.LoadConfig(configPath)
	if err == nil {
		t.Error("expected error for carrier missing type")
	}
	if !strings.Contains(err.Error(), "type") {
		t.Errorf("error should mention 'type', got: %v", err)
	}
}

func TestLoadConfig_InvalidCarrier_UnknownField(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

	configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
carriers:
  - package: github.com/example/pkg
    type: Context
    unknown: value
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	_, err := config.LoadConfig(configPath)
	if err == nil {
		t.Error("expected error for carrier with unknown field")
	}
}

func TestLoadConfig_InvalidHooks_UnknownField(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

	configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
hooks:
  pre:
    - echo hello
  unknown: value
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	_, err := config.LoadConfig(configPath)
	if err == nil {
		t.Error("expected error for hooks with unknown field")
	}
}

func TestLoadConfig_WrongType(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

	configContent := `template: 123
packages:
  patterns:
    - ./...
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	_, err := config.LoadConfig(configPath)
	if err == nil {
		t.Error("expected error for wrong type")
	}
}

func TestLoadConfig_NonExistentFile(t *testing.T) {
	t.Parallel()

	_, err := config.LoadConfig("/nonexistent/path/config.yaml")
	if err == nil {
		t.Error("expected error for non-existent file")
	}
}

func TestLoadConfig_InvalidYAML(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

	// Invalid YAML syntax (bad indentation, unclosed quote)
	configContent := `template: "defer trace({{.CtxParam}})
  imports:
- broken
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	_, err := config.LoadConfig(configPath)
	if err == nil {
		t.Error("expected error for invalid YAML syntax")
	}
}

func TestLoadConfig_WithHooks(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

	configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
hooks:
  pre:
    - go mod tidy
  post:
    - gofmt -w .
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}

	if len(cfg.Hooks.Pre) != 1 || cfg.Hooks.Pre[0] != "go mod tidy" {
		t.Errorf("Hooks.Pre = %v, want [go mod tidy]", cfg.Hooks.Pre)
	}
	if len(cfg.Hooks.Post) != 1 || cfg.Hooks.Post[0] != "gofmt -w ." {
		t.Errorf("Hooks.Post = %v, want [gofmt -w .]", cfg.Hooks.Post)
	}
}

func TestLoadConfig_WithPackageRegexps(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

	configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
  regexps:
    only:
      - "^github\\.com/myorg"
    omit:
      - "_test$"
      - "/internal/"
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}

	if len(cfg.Packages.Regexps.Only) != 1 {
		t.Errorf("Packages.Regexps.Only = %v, want 1 element", cfg.Packages.Regexps.Only)
	}
	if len(cfg.Packages.Regexps.Omit) != 2 {
		t.Errorf("Packages.Regexps.Omit = %v, want 2 elements", cfg.Packages.Regexps.Omit)
	}
}

func TestLoadConfig_WithFunctions(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

	configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
functions:
  types:
    - function
    - method
  scopes:
    - exported
  regexps:
    only:
      - "^Handle"
    omit:
      - "Mock$"
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}

	if len(cfg.Functions.Types) != 2 {
		t.Errorf("Functions.Types = %v, want 2 elements", cfg.Functions.Types)
	}
	if len(cfg.Functions.Scopes) != 1 || cfg.Functions.Scopes[0] != config.FuncScopeExported {
		t.Errorf("Functions.Scopes = %v, want [exported]", cfg.Functions.Scopes)
	}
	if len(cfg.Functions.Regexps.Only) != 1 {
		t.Errorf("Functions.Regexps.Only = %v, want 1 element", cfg.Functions.Regexps.Only)
	}
	if len(cfg.Functions.Regexps.Omit) != 1 {
		t.Errorf("Functions.Regexps.Omit = %v, want 1 element", cfg.Functions.Regexps.Omit)
	}
}

func TestTemplate_UnmarshalYAML(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		yaml       string
		wantInline string
		wantFile   string
		wantErr    bool
	}{
		{
			name:       "inline string",
			yaml:       `template: "defer trace({{.CtxParam}})"`,
			wantInline: "defer trace({{.CtxParam}})",
		},
		{
			name:     "file reference",
			yaml:     `template: {file: "./template.txt"}`,
			wantFile: "./template.txt",
		},
		{
			name: "multiline inline",
			yaml: `template: |
  defer trace({{.CtxParam}})`,
			wantInline: "defer trace({{.CtxParam}})\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

			configContent := tt.yaml + `
packages:
  patterns:
    - ./...
`
			if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
				t.Fatalf("failed to write config file: %v", err)
			}

			cfg, err := config.LoadConfig(configPath)
			if (err != nil) != tt.wantErr {
				t.Fatalf("LoadConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}

			if cfg.Template.Inline != tt.wantInline {
				t.Errorf("Template.Inline = %q, want %q", cfg.Template.Inline, tt.wantInline)
			}
			if cfg.Template.File != tt.wantFile {
				t.Errorf("Template.File = %q, want %q", cfg.Template.File, tt.wantFile)
			}
		})
	}
}

func TestTemplate_UnmarshalYAML_InvalidType(t *testing.T) {
	t.Parallel()

	// Test that template as array/other type returns error via schema validation
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

	// Template as array (invalid)
	configContent := `template:
  - item1
  - item2
packages:
  patterns:
    - ./...
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	_, err := config.LoadConfig(configPath)
	if err == nil {
		t.Error("expected error for template as array")
	}
	// Schema validation catches this before UnmarshalYAML
	if !strings.Contains(err.Error(), "template") {
		t.Errorf("error should mention 'template', got: %v", err)
	}
}

func TestTemplate_UnmarshalYAML_DirectInvalidType(t *testing.T) {
	t.Parallel()

	// Directly test UnmarshalYAML with invalid node types (bypassing schema validation)
	// This tests the library API when used directly without LoadConfig
	var tmpl config.Template

	// Test with sequence node (array)
	seqNode := &yaml.Node{
		Kind: yaml.SequenceNode,
	}
	err := tmpl.UnmarshalYAML(seqNode)
	if err == nil {
		t.Error("expected error for sequence node")
	}
	if !strings.Contains(err.Error(), "template must be a string or an object with 'file' field") {
		t.Errorf("error should mention expected format, got: %v", err)
	}
}

func TestTemplate_Content_FileReadFailure(t *testing.T) {
	t.Parallel()

	tmpl := config.Template{
		File: "/nonexistent/path/template.txt",
	}

	_, err := tmpl.Content()
	if err == nil {
		t.Error("expected error for non-existent file")
	}
	if !strings.Contains(err.Error(), "failed to read template file") {
		t.Errorf("error should mention 'failed to read template file', got: %v", err)
	}
}

func TestTemplate_Content_EmptyTemplate(t *testing.T) {
	t.Parallel()

	tmpl := config.Template{}

	_, err := tmpl.Content()
	if err == nil {
		t.Error("expected error for empty template")
	}
	if !strings.Contains(err.Error(), "template is empty") {
		t.Errorf("error should mention 'template is empty', got: %v", err)
	}
}

func TestTemplate_MarshalYAML(t *testing.T) {
	t.Parallel()

	t.Run("marshal inline template", func(t *testing.T) {
		t.Parallel()

		tmpl := config.Template{Inline: "defer trace({{.CtxParam}})"}
		result, err := tmpl.MarshalYAML()
		if err != nil {
			t.Fatalf("MarshalYAML() error = %v", err)
		}
		if result != "defer trace({{.CtxParam}})" {
			t.Errorf("MarshalYAML() = %v, want inline string", result)
		}
	})

	t.Run("marshal file reference", func(t *testing.T) {
		t.Parallel()

		tmpl := config.Template{File: "./template.txt"}
		result, err := tmpl.MarshalYAML()
		if err != nil {
			t.Fatalf("MarshalYAML() error = %v", err)
		}
		mapResult, ok := result.(map[string]string)
		if !ok {
			t.Errorf("MarshalYAML() = %T, want map[string]string", result)
		}
		if mapResult["file"] != "./template.txt" {
			t.Errorf("MarshalYAML()[file] = %v, want ./template.txt", mapResult["file"])
		}
	})
}

func TestLoadConfig_CarrierTemplate(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	templatePath := filepath.Join(tmpDir, "request.tmpl")
	if err := os.WriteFile(templatePath, []byte("defer trace({{.CtxParam}})"), 0o644); err != nil {
		t.Fatalf("failed to write template file: %v", err)
	}

	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
	configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
carriers:
  - package: github.com/example/inline
    type: Context
    template: "defer inline({{.CtxParam}})"
  - package: github.com/example/file
    type: Context
    template:
      file: ` + templatePath + `
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if len(cfg.Carriers) != 2 {
		t.Fatalf("Carriers count = %d, want 2", len(cfg.Carriers))
	}

	tests := map[string]struct {
		carrier config.CarrierDef
		want    string
	}{
		"inline": {carrier: cfg.Carriers[0], want: "defer inline({{.CtxParam}})"},
		"file":   {carrier: cfg.Carriers[1], want: "defer trace({{.CtxParam}})"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := tt.carrier.Template.Content()
			if err != nil {
				t.Fatalf("Template.Content() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("Template = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestLoadConfig_CarrierWithoutTemplateRejected checks that a carrier must
// have a template: only context.Context uses the top-level one.
func TestLoadConfig_CarrierWithoutTemplateRejected(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
	configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
carriers:
  - package: net/http
    type: Request
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	if _, err := config.LoadConfig(configPath); err == nil {
		t.Error("LoadConfig() error = nil, want an error for a carrier without a template")
	}
}

// TestLoadConfig_AccessorRejected checks that the removed accessor field is an
// error, not silently ignored.
func TestLoadConfig_AccessorRejected(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
	configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
carriers:
  - package: net/http
    type: Request
    accessor: .Context()
    template: "defer trace({{.CtxParam}}.Context())"
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	if _, err := config.LoadConfig(configPath); err == nil {
		t.Error("LoadConfig() error = nil, want an error for the removed accessor field")
	}
}

func TestLoadConfig_CarriersObjectFormRejected(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "ctxweaver.yaml")
	configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
carriers:
  custom:
    - package: github.com/example/custom
      type: Context
  default: false
`
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	if _, err := config.LoadConfig(configPath); err == nil {
		t.Error("LoadConfig() error = nil, want an error for the removed object form")
	}
}

func TestLoadConfig_DefaultValues(t *testing.T) {
	t.Parallel()

	t.Run("sets default function types when empty", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

		// Config without functions section
		configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
`
		if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
			t.Fatalf("failed to write config file: %v", err)
		}

		cfg, err := config.LoadConfig(configPath)
		if err != nil {
			t.Fatalf("LoadConfig() error = %v", err)
		}

		// Should have default types: function and method
		if len(cfg.Functions.Types) != 2 {
			t.Errorf("Functions.Types = %v, want 2 elements", cfg.Functions.Types)
		}
		hasFunction := false
		hasMethod := false
		for _, ft := range cfg.Functions.Types {
			if ft == config.FuncTypeFunction {
				hasFunction = true
			}
			if ft == config.FuncTypeMethod {
				hasMethod = true
			}
		}
		if !hasFunction || !hasMethod {
			t.Errorf("Functions.Types should contain both 'function' and 'method', got %v", cfg.Functions.Types)
		}
	})

	t.Run("sets default function scopes when empty", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

		// Config without functions section
		configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
`
		if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
			t.Fatalf("failed to write config file: %v", err)
		}

		cfg, err := config.LoadConfig(configPath)
		if err != nil {
			t.Fatalf("LoadConfig() error = %v", err)
		}

		// Should have default scopes: exported and unexported
		if len(cfg.Functions.Scopes) != 2 {
			t.Errorf("Functions.Scopes = %v, want 2 elements", cfg.Functions.Scopes)
		}
		hasExported := false
		hasUnexported := false
		for _, fs := range cfg.Functions.Scopes {
			if fs == config.FuncScopeExported {
				hasExported = true
			}
			if fs == config.FuncScopeUnexported {
				hasUnexported = true
			}
		}
		if !hasExported || !hasUnexported {
			t.Errorf("Functions.Scopes should contain both 'exported' and 'unexported', got %v", cfg.Functions.Scopes)
		}
	})

	t.Run("preserves explicit types when specified", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

		configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
functions:
  types:
    - function
`
		if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
			t.Fatalf("failed to write config file: %v", err)
		}

		cfg, err := config.LoadConfig(configPath)
		if err != nil {
			t.Fatalf("LoadConfig() error = %v", err)
		}

		// Should only have function type
		if len(cfg.Functions.Types) != 1 {
			t.Errorf("Functions.Types = %v, want 1 element", cfg.Functions.Types)
		}
		if cfg.Functions.Types[0] != config.FuncTypeFunction {
			t.Errorf("Functions.Types[0] = %v, want 'function'", cfg.Functions.Types[0])
		}
	})

	t.Run("preserves explicit scopes when specified", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "ctxweaver.yaml")

		configContent := `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
functions:
  scopes:
    - exported
`
		if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
			t.Fatalf("failed to write config file: %v", err)
		}

		cfg, err := config.LoadConfig(configPath)
		if err != nil {
			t.Fatalf("LoadConfig() error = %v", err)
		}

		// Should only have exported scope
		if len(cfg.Functions.Scopes) != 1 {
			t.Errorf("Functions.Scopes = %v, want 1 element", cfg.Functions.Scopes)
		}
		if cfg.Functions.Scopes[0] != config.FuncScopeExported {
			t.Errorf("Functions.Scopes[0] = %v, want 'exported'", cfg.Functions.Scopes[0])
		}
	})
}

func TestLoadConfig_PackageFiles(t *testing.T) {
	t.Parallel()

	const base = `template: "defer trace({{.CtxParam}})"
packages:
  patterns:
    - ./...
`
	tests := []struct {
		name    string
		section string
		want    []config.PackageFile
		wantErr bool
	}{
		{
			name: "every field",
			section: `package_files:
  - filename: tracer.go
    template: "var tracer = otel.Tracer({{.PackagePath | quote}})"
    imports:
      - go.opentelemetry.io/otel
  - filename: tracer_test.go
    external_test_package: true
    template:
      file: tracer.tmpl
`,
			want: []config.PackageFile{
				{
					Filename: "tracer.go",
					Template: config.Template{Inline: "var tracer = otel.Tracer({{.PackagePath | quote}})"},
					Imports:  []string{"go.opentelemetry.io/otel"},
				},
				{Filename: "tracer_test.go", ExternalTestPackage: true, Template: config.Template{File: "tracer.tmpl"}},
			},
		},
		{
			name:    "an in-package test file",
			section: "package_files:\n  - filename: fake_test.go\n    template: x\n",
			want:    []config.PackageFile{{Filename: "fake_test.go", Template: config.Template{Inline: "x"}}},
		},
		{
			name:    "missing filename",
			section: "package_files:\n  - template: x\n",
			wantErr: true,
		},
		{
			name:    "missing template",
			section: "package_files:\n  - filename: tracer.go\n",
			wantErr: true,
		},
		{
			name:    "filename in a directory",
			section: "package_files:\n  - filename: sub/tracer.go\n    template: x\n",
			wantErr: true,
		},
		{
			name:    "external test package file that is not a test file",
			section: "package_files:\n  - filename: tracer.go\n    external_test_package: true\n    template: x\n",
			wantErr: true,
		},
		{
			name:    "unknown field",
			section: "package_files:\n  - filename: tracer.go\n    template: x\n    content: x\n",
			wantErr: true,
		},
		{
			name:    "an object in place of the list",
			section: "package_files:\n  filename: tracer.go\n  template: x\n",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			configPath := filepath.Join(t.TempDir(), "ctxweaver.yaml")
			if err := os.WriteFile(configPath, []byte(base+tt.section), 0o644); err != nil {
				t.Fatalf("failed to write config file: %v", err)
			}
			cfg, err := config.LoadConfig(configPath)
			if tt.wantErr {
				if err == nil {
					t.Error("LoadConfig() error = nil, want an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadConfig() error = %v", err)
			}
			if !reflect.DeepEqual(cfg.PackageFiles, tt.want) {
				t.Errorf("PackageFiles = %+v, want %+v", cfg.PackageFiles, tt.want)
			}
		})
	}
}

// TestLoadConfig_Examples checks that each provider's example under examples/
// loads, and that each one with carriers covers the same carriers. An example
// for a framework that traces requests itself, such as Laravel Go, has none.
func TestLoadConfig_Examples(t *testing.T) {
	t.Parallel()

	paths, err := filepath.Glob("../../examples/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) < 4 {
		t.Fatalf("found %d examples, want one for each of otel, newrelic, datadog and otel-laravel: %v", len(paths), paths)
	}
	var want []string
	for _, path := range paths {
		cfg, err := config.LoadConfig(path)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		var keys []string
		for _, c := range cfg.Carriers {
			keys = append(keys, c.Key())
		}
		if len(keys) == 0 {
			continue
		}
		if want == nil {
			want = keys
		} else if !slices.Equal(keys, want) {
			t.Errorf("%s: carriers = %v, want %v as in %s", path, keys, want, paths[0])
		}
	}
}
