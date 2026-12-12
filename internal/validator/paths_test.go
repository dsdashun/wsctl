package validator

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
)

func TestAbsolutePathsByWorkspace(t *testing.T) {
	root := t.TempDir()
	const file = "doc.md"
	const fixture = `/users/me
/users/123
~/.config/app
~/Library/Application Support/app
/tmp/out
/Users/<user>
~/...
/tmp/...
/Users/...
/home/...
/mnt/.../work
/Users/
/home/
/mnt/
/Users/example/work
/home/dev/repo
/mnt/c/work
C:\Users\dev\repo
c:\Users\dev\repo
/HOME/dev/repo
/MNT/c/work
/users/example/work
/home/_dev/repo
`
	if err := os.WriteFile(filepath.Join(root, file), []byte(fixture), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		layers []config.LayerMount
		lines  []int
	}{
		{"layers", []config.LayerMount{{ID: "specs", Path: "specs"}}, []int{15, 16, 17, 18, 19, 23}},
		{"knowledge", nil, []int{3, 4, 5, 7, 8, 10, 16, 23}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			col := diag.NewCollector()
			CheckAbsolutePaths(&config.Config{Root: root, Layers: tc.layers}, []string{file}, col)
			var lines []int
			for _, item := range col.All() {
				if item.Code != "WS-PATH-001" || item.Severity != diag.SeverityError || item.File != file || item.Col != 1 {
					t.Errorf("unexpected diagnostic: %+v", item)
				}
				lines = append(lines, item.Line)
			}
			if !slices.Equal(lines, tc.lines) {
				t.Fatalf("got lines %v, want %v", lines, tc.lines)
			}
		})
	}
}
