package web

import (
	"io/fs"
	"testing"
)

// TestEmbeddedStaticFiles checks that the dashboard files are embedded in the
// binary and are not empty (docs/desktop.md §6).
func TestEmbeddedStaticFiles(t *testing.T) {
	for _, name := range []string{"index.html", "app.js", "style.css"} {
		data, err := fs.ReadFile(staticFiles, "static/"+name)
		if err != nil {
			t.Fatalf("read embedded %s: %v", name, err)
		}
		if len(data) == 0 {
			t.Fatalf("embedded %s is empty", name)
		}
	}
}
