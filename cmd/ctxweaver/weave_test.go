package main

import (
	"io"
	"os"
	"testing"

	"github.com/mpyw/ctxweaver/pkg/processor"
)

// TestWeaveReport checks the summary, which counts the files left as they
// are because of a directive warning only when there are any.
func TestWeaveReport(t *testing.T) {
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
			err = weaveReport(&processor.ProcessResult{FilesProcessed: 3, FilesModified: 1, FilesHeld: tt.held}, tt.verbose, false, false)
			os.Stdout = stdout
			_ = w.Close()
			out, _ := io.ReadAll(r)
			if err != nil {
				t.Errorf("weaveReport() error = %v", err)
			}
			if string(out) != tt.want {
				t.Errorf("stdout =\n%s\nwant\n%s", out, tt.want)
			}
		})
	}
}
