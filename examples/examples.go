// Package examples holds the example configuration of each provider, as
// ctxweaver init writes it.
package examples

import (
	"embed"
	"io/fs"
	"slices"
	"strings"
)

//go:embed *.yaml
var files embed.FS

// Providers returns the providers that have an example, sorted.
func Providers() []string {
	entries, _ := fs.ReadDir(files, ".") // the embedded root always reads
	var names []string
	for _, e := range entries {
		names = append(names, strings.TrimSuffix(e.Name(), ".yaml"))
	}
	slices.Sort(names)
	return names
}

// Config returns the example configuration of provider, and whether
// there is one.
func Config(provider string) ([]byte, bool) {
	if !slices.Contains(Providers(), provider) {
		return nil, false
	}
	data, err := files.ReadFile(provider + ".yaml")
	return data, err == nil
}
