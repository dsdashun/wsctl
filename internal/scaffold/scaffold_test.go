package scaffold

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/loader"
	"github.com/dsdashun/wsctl/internal/validator"
)

func TestInitPresetsPassValidationCleanly(t *testing.T) {
	today := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	for _, preset := range []string{"project", "team", "repo"} {
		t.Run(preset, func(t *testing.T) {
			dir := t.TempDir()
			if err := Init(dir, preset, today); err != nil {
				t.Fatalf("Init(%s) failed: %v", preset, err)
			}
			// Second Init in same dir must refuse
			if err := Init(dir, preset, today); err == nil {
				t.Fatal("expected second Init to refuse overwriting existing .ws.yaml")
			}

			cfg, err := config.Load(dir, "0.2.0")
			if err != nil {
				t.Fatalf("config.Load failed: %v", err)
			}
			col := diag.NewCollector()
			ws, err := loader.LoadWorkspace(cfg, today, col)
			if err != nil {
				t.Fatalf("LoadWorkspace failed: %v", err)
			}
			if err := validator.ValidateWorkspace(cfg, ws, col); err != nil {
				t.Fatalf("ValidateWorkspace failed: %v", err)
			}
			if col.HasErrors() || col.HasWarnings() {
				t.Fatalf("preset %s should initialize with 0 errors and 0 warnings, got:\n%v", preset, col.All())
			}
			if _, err := os.Stat(filepath.Join(dir, ".ws.yaml")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
