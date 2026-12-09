package internal_test

import (
	"encoding/json"
	"io"
	"os/exec"
	"strings"
	"testing"
)

const modulePath = "github.com/hazuki3417/xiv-craftsmanship-api"
const internalPrefix = modulePath + "/internal/"

// Check production imports only; integration tests may wire concrete dependencies.
func TestLayerDependencies(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", "./...")
	output, err := cmd.Output()
	if err != nil { t.Fatal(err) }
	dec := json.NewDecoder(strings.NewReader(string(output)))
	for {
		var pkg struct { ImportPath string; Imports []string }
		if err := dec.Decode(&pkg); err == io.EOF { break } else if err != nil { t.Fatal(err) }
		for _, dep := range pkg.Imports {
			if !allowedDependency(pkg.ImportPath, dep) {
				t.Errorf("%s imports forbidden dependency %s", pkg.ImportPath, dep)
			}
		}
	}
}

func allowedDependency(source, dep string) bool {
	outer := strings.Split(strings.TrimPrefix(source, internalPrefix), "/")[0]
	if strings.HasPrefix(dep, internalPrefix) {
		target := strings.Split(strings.TrimPrefix(dep, internalPrefix), "/")[0]
		return outer == target || outer == "bootstrap" ||
			(outer == "application" && target == "domain") ||
			(outer == "presentation" && (target == "application" || target == "domain")) ||
			(outer == "infrastructure" && (target == "domain" || target == "application" || target == "config" || target == "observability"))
	}
	if dep == modulePath || strings.HasPrefix(dep, modulePath+"/") {
		return false
	}
	if outer != "domain" && outer != "application" { return true }
	// The inner layers use the standard library, except technical I/O packages.
	// This checks direct imports, not the purity of arbitrary code or transitive standard-library dependencies.
	if strings.Contains(strings.Split(dep, "/")[0], ".") { return false }
	for _, family := range []string{"database", "net", "os", "syscall", "unsafe", "plugin"} {
		if dep == family || strings.HasPrefix(dep, family+"/") { return false }
	}
	return true
}

func TestDependencyRules(t *testing.T) {
	for _, tc := range []struct {
		name, source, dep string
		want bool
	}{
		{"domain math", "domain", "math", true},
		{"application context", "application", "context", true},
		{"application domain", "application", internalPrefix+"domain", true},
		{"presentation application", "presentation/openapi", internalPrefix+"application", true},
		{"infrastructure port", "infrastructure/postgres", internalPrefix+"application", true},
		{"bootstrap wiring", "bootstrap", internalPrefix+"presentation/openapi", true},
		{"domain application", "domain", internalPrefix+"application", false},
		{"domain net", "domain", "net", false},
		{"domain filesystem", "domain", "os", false},
		{"application sql", "application", "database/sql", false},
		{"application http", "application", "net/http", false},
		{"application external", "application", "github.com/lib/pq", false},
		{"application infrastructure", "application", internalPrefix+"infrastructure/postgres", false},
		{"presentation infrastructure", "presentation/openapi", internalPrefix+"infrastructure/postgres", false},
		{"domain bootstrap", "domain", internalPrefix+"bootstrap", false},
		{"legacy module path", "application", modulePath+"/go", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := allowedDependency(internalPrefix+tc.source, tc.dep); got != tc.want {
				t.Fatalf("allowedDependency = %v, want %v", got, tc.want)
			}
		})
	}
}
