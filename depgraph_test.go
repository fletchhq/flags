package flags_test

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

const fletchRoot = "github.com/fletchhq/fletch"

func goList(t *testing.T, args ...string) []string {
	t.Helper()
	cmd := exec.Command("go", append([]string{"list"}, args...)...)
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list %v: %v", args, err)
	}
	return strings.Fields(string(out))
}

func TestRootPackageIsLean(t *testing.T) {
	banned := []string{
		fletchRoot + "/nock",
		"database/sql",
		"github.com/fletchhq/flags/nock",
		"modernc.org",
		"github.com/jackc",
		"github.com/lib/pq",
		"github.com/mattn/go-sqlite3",
	}
	for _, line := range goList(t, "-deps", "-f", "{{.ImportPath}}|{{.Standard}}", ".") {
		pkg, std, _ := strings.Cut(line, "|")
		for _, b := range banned {
			if pkg == b || strings.HasPrefix(pkg, b+"/") {
				t.Errorf("root package depends on %s", pkg)
			}
		}
		if std != "true" && pkg != "github.com/fletchhq/flags" {
			t.Errorf("root package depends on non-standard package %s", pkg)
		}
	}
}

func TestSubpackagesAvoidMetaModule(t *testing.T) {
	for _, pkg := range goList(t, "-deps", "-f", "{{.ImportPath}}", "./...") {
		if pkg == fletchRoot {
			t.Errorf("flags depends on the %s meta-module", fletchRoot)
		}
	}
}

func TestGoModHasNoRootRequireOrReplace(t *testing.T) {
	b, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(fletchRoot) + `\s+v`).Match(b) {
		t.Errorf("go.mod requires the %s meta-module", fletchRoot)
	}
	if regexp.MustCompile(`(?m)^replace\b`).Match(b) {
		t.Error("go.mod has a replace directive")
	}
}
