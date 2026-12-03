// The Config tree these types spell out is the unit the package is named for,
// so this file is the package core.
//
//declscope:core
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// CarrierDef defines a context carrier type.
type CarrierDef struct {
	Package  string `yaml:"package" json:"package"`
	Type     string `yaml:"type" json:"type"`
	Accessor string `yaml:"accessor" json:"accessor,omitempty"`
	// Template, when set, is used for this carrier in place of the top-level
	// template.
	Template Template `yaml:"template" json:"template,omitzero"`
}

// Key identifies the carrier's type as "package.Type".
func (c CarrierDef) Key() string {
	return c.Package + "." + c.Type
}

// BuildContextExpr builds the expression to access context.Context from a variable.
func (c CarrierDef) BuildContextExpr(varName string) string {
	return varName + c.Accessor
}

// PackageFile defines a file that ctxweaver writes into each package that
// holds the woven statement, such as one that declares a package-level tracer.
type PackageFile struct {
	// Filename is the file written into the package itself.
	Filename string `yaml:"filename" json:"filename"`
	// TestFilename, when set, is the file written for an external test package,
	// one whose name ends in _test. It must end in _test.go.
	TestFilename string `yaml:"test_filename" json:"test_filename,omitempty"`
	// Template renders the declarations of the file. ctxweaver writes the
	// header, the package clause and the imports.
	Template Template `yaml:"template" json:"template"`
	// Imports are the import paths of the file.
	Imports []string `yaml:"imports" json:"imports,omitempty"`
}

// IsSet reports whether a package file is configured.
func (f PackageFile) IsSet() bool {
	return f.Filename != ""
}

// Hooks defines shell commands to run before and after processing.
type Hooks struct {
	// Pre are shell commands to run before processing
	Pre []string `yaml:"pre" json:"pre,omitempty"`
	// Post are shell commands to run after processing
	Post []string `yaml:"post" json:"post,omitempty"`
}

// Template can be an inline string or a reference to a file.
type Template struct {
	Inline string
	File   string
}

// UnmarshalYAML implements custom unmarshaling for Template.
// Accepts either a string (inline template) or an object with "file" field.
func (t *Template) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		// Simple string value
		t.Inline = value.Value
		return nil
	case yaml.MappingNode:
		// Object with "file" field
		var obj struct {
			File string `yaml:"file"`
		}
		if err := value.Decode(&obj); err != nil {
			return err // unreachable via LoadConfig: schema validation catches malformed objects first
		}
		t.File = obj.File
		return nil
	default:
		return fmt.Errorf("template must be a string or an object with 'file' field")
	}
}

// MarshalYAML implements custom marshaling for Template.
func (t Template) MarshalYAML() (any, error) {
	if t.File != "" {
		return map[string]string{"file": t.File}, nil
	}
	return t.Inline, nil
}

// IsSet reports whether the template has inline content or a file.
func (t Template) IsSet() bool {
	return t.Inline != "" || t.File != ""
}

// Content returns the template content, loading from file if necessary.
func (t *Template) Content() (string, error) {
	if t.Inline != "" {
		return t.Inline, nil
	}
	if t.File != "" {
		data, err := os.ReadFile(t.File)
		if err != nil {
			return "", fmt.Errorf("failed to read template file: %w", err)
		}
		return string(data), nil
	}
	return "", fmt.Errorf("template is empty")
}

// Regexps defines regex patterns for filtering.
type Regexps struct {
	// Only includes items matching these patterns (if specified)
	Only []string `yaml:"only" json:"only,omitempty"`
	// Omit excludes items matching these patterns
	Omit []string `yaml:"omit" json:"omit,omitempty"`
}

// Packages defines package filtering options.
type Packages struct {
	// Patterns are the package patterns to process (e.g., "./...")
	Patterns []string `yaml:"patterns" json:"patterns"`
	// Regexps for filtering packages by import path
	Regexps Regexps `yaml:"regexps" json:"regexps,omitzero"`
}

// FuncType represents function type for filtering.
type FuncType string

const (
	FuncTypeFunction FuncType = "function"
	FuncTypeMethod   FuncType = "method"
)

// FuncScope represents function scope for filtering.
type FuncScope string

const (
	FuncScopeExported   FuncScope = "exported"
	FuncScopeUnexported FuncScope = "unexported"
)

// Functions defines function filtering options.
type Functions struct {
	// Types filters by function type (function, method). Default: both.
	Types []FuncType `yaml:"types" json:"types,omitempty"`
	// Scopes filters by visibility (exported, unexported). Default: both.
	Scopes []FuncScope `yaml:"scopes" json:"scopes,omitempty"`
	// Regexps for filtering functions by name
	Regexps Regexps `yaml:"regexps" json:"regexps,omitzero"`
}

// Config represents the user configuration file.
type Config struct {
	// Template is the Go template for the statement to insert
	Template Template `yaml:"template" json:"template"`
	// Imports are the imports to add when the template is inserted
	Imports []string `yaml:"imports" json:"imports,omitempty"`
	// Carriers are the types other than context.Context that carry a context
	Carriers []CarrierDef `yaml:"carriers" json:"carriers,omitempty"`
	// PackageFile is written into each package that holds the woven statement
	PackageFile PackageFile `yaml:"package_file" json:"package_file,omitzero"`
	// Packages defines package filtering options
	Packages Packages `yaml:"packages" json:"packages"`
	// Functions defines function filtering options
	Functions Functions `yaml:"functions" json:"functions,omitzero"`
	// Test indicates whether to process test files
	Test bool `yaml:"test" json:"test,omitempty"`
	// Hooks are shell commands to run before and after processing
	Hooks Hooks `yaml:"hooks" json:"hooks,omitzero"`
}

// SetDefaults sets default values for optional fields.
func (c *Config) SetDefaults() {
	// Set default function types (both function and method)
	if len(c.Functions.Types) == 0 {
		c.Functions.Types = []FuncType{FuncTypeFunction, FuncTypeMethod}
	}
	// Set default function scopes (both exported and unexported)
	if len(c.Functions.Scopes) == 0 {
		c.Functions.Scopes = []FuncScope{FuncScopeExported, FuncScopeUnexported}
	}
}
