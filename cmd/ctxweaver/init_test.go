package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mpyw/ctxweaver/examples"
	"github.com/mpyw/ctxweaver/pkg/config"
)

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

			err := mainRunArgs(append([]string{"--silent"}, tt.args...)...)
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
	runErr := mainRunArgs("init", "datadog")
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

// TestInit_ExamplesLoad checks that every config init writes loads.
func TestInit_ExamplesLoad(t *testing.T) {
	for _, provider := range examples.Providers() {
		t.Run(provider, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "ctxweaver.yaml")
			if err := mainRunArgs("--silent", "--config", path, "init", provider); err != nil {
				t.Fatalf("init failed: %v", err)
			}
			if _, err := config.LoadConfig(path); err != nil {
				t.Errorf("the %s example does not load: %v", provider, err)
			}
		})
	}
}
