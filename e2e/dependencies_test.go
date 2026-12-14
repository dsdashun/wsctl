package e2e_test

import (
	"os/exec"
	"strings"
	"testing"
)

func TestLayerDependencyDirection(t *testing.T) {
	cmd := exec.Command("go", "list", "-f", "{{.ImportPath}} {{join .Imports \" \"}}", "./internal/...")
	cmd.Dir = ".."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	const prefix = "github.com/dsdashun/wsctl/internal/"
	stages := map[string]int{"config": 1, "schema": 2, "layer": 3, "loader": 4, "validator": 5, "renderer": 6, "mutate": 7, "cli": 8}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		pkg := strings.TrimPrefix(fields[0], prefix)
		stage, ordered := stages[pkg]
		if !ordered {
			continue
		}
		for _, dep := range fields[1:] {
			target := strings.TrimPrefix(dep, prefix)
			if other, ok := stages[target]; ok && other >= stage {
				t.Errorf("%s imports %s against layer dependency order", pkg, target)
			}
		}
	}
}

func TestLayerZeroCobraDependency(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", "./internal/layer")
	cmd.Dir = ".."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps ./internal/layer: %v\n%s", err, out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		dep := strings.TrimSpace(line)
		if dep == "github.com/spf13/cobra" || strings.HasPrefix(dep, "github.com/spf13/cobra/") {
			t.Fatalf("internal/layer must not depend on cobra, found %q", dep)
		}
	}
}
