package diag

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestCollectorAndFormatting(t *testing.T) {
	c := NewCollector()
	if c.HasErrors() || c.HasWarnings() {
		t.Fatal("new collector should be empty")
	}

	c.Error("WS-DATE-002", "portfolio/cloud-db/status.md", 4, 10, "日期不应加引号")
	c.Warnf("WS-LIMIT-001", "docs/guide.md", 1, 1, "超过 %d 行", 150)

	if !c.HasErrors() || !c.HasWarnings() {
		t.Fatalf("expected both errors and warnings, got err=%v warn=%v", c.HasErrors(), c.HasWarnings())
	}
	if got := len(c.Errors()); got != 1 {
		t.Fatalf("expected 1 error, got %d", got)
	}
	if got := len(c.Warnings()); got != 1 {
		t.Fatalf("expected 1 warning, got %d", got)
	}
	if got := c.Errors()[0].String(); !strings.Contains(got, "portfolio/cloud-db/status.md:4:10 [WS-DATE-002] 日期不应加引号") {
		t.Fatalf("unexpected diagnostic string: %q", got)
	}

	var txt bytes.Buffer
	if err := c.FormatText(&txt); err != nil {
		t.Fatalf("FormatText failed: %v", err)
	}
	if !strings.Contains(txt.String(), "ERROR") || !strings.Contains(txt.String(), "WARN") {
		t.Fatalf("FormatText missing severity lines: %q", txt.String())
	}

	var js bytes.Buffer
	summary := map[string]int{"errors": 1, "warnings": 1}
	if err := c.FormatJSON(&js, 1, "/repo", summary); err != nil {
		t.Fatalf("FormatJSON failed: %v", err)
	}
	var parsed JSONReport
	if err := json.Unmarshal(js.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid json output: %v", err)
	}
	if parsed.SchemaVersion != 1 || parsed.Root != "/repo" || len(parsed.Diagnostics) != 2 {
		t.Fatalf("unexpected json report: %+v", parsed)
	}
}
