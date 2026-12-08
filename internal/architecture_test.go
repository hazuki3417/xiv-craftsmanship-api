package internal_test

import (
	"encoding/json"
	"io"
	"os/exec"
	"strings"
	"testing"
)

// Check production imports only; integration tests may wire concrete dependencies.
func TestLayerDependencies(t *testing.T) {
	const root = "github.com/hazuki3417/xiv-craftsmanship-api/internal/"
	cmd := exec.Command("go", "list", "-json", "./...")
	output, err := cmd.Output()
	if err != nil { t.Fatal(err) }
	dec := json.NewDecoder(strings.NewReader(string(output)))
	for {
		var pkg struct { ImportPath string; Imports []string }
		if err := dec.Decode(&pkg); err == io.EOF { break } else if err != nil { t.Fatal(err) }
		relative := strings.TrimPrefix(pkg.ImportPath, root)
		outer := strings.Split(relative, "/")[0]
		for _, dep := range pkg.Imports {
			if !strings.HasPrefix(dep, root) {
				if outer == "domain" || outer == "application" {
					// Standard library import paths have no dot in their first segment.
					if strings.Contains(strings.Split(dep, "/")[0], ".") || strings.HasPrefix(dep, "database/") || strings.HasPrefix(dep, "net/") {
						t.Errorf("%s imports technology detail %s", pkg.ImportPath, dep)
					}
				}
				continue
			}
			target := strings.Split(strings.TrimPrefix(dep, root), "/")[0]
			allowed := outer == target || outer == "bootstrap" ||
				(outer == "application" && target == "domain") ||
				(outer == "presentation" && (target == "application" || target == "domain")) ||
				(outer == "infrastructure" && (target == "domain" || target == "application" || target == "config" || target == "observability"))
			if !allowed { t.Errorf("%s imports forbidden layer %s", pkg.ImportPath, dep) }
		}
	}
}
