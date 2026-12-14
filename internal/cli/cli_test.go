package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractRootFlag(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{"--help"}, ""},
		{[]string{"--root", "/tmp/ws", "--help"}, "/tmp/ws"},
		{[]string{"--help", "--root=/tmp/ws2"}, "/tmp/ws2"},
		{[]string{"check", "--root", "/a", "--root", "/b"}, "/b"},
		{[]string{"--help", "--", "--root", "/ignored"}, ""},
		{[]string{"--root"}, ""},
	}
	for _, tc := range cases {
		if got := extractRootFlag(tc.args); got != tc.want {
			t.Errorf("extractRootFlag(%v) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestProbeConfigAndHelpMenuContexts(t *testing.T) {
	layers5 := "schema_version: 1\nmin_cli_version: 0.2.0\nlayers:\n  - id: specs\n  - id: adr\n  - id: runbooks\n  - id: plans\n  - id: archive\n"
	repo5 := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo5, ".ws.yaml"), []byte(layers5), 0o644); err != nil {
		t.Fatal(err)
	}

	if cfg := probeConfig([]string{"--root", repo5, "--help"}, Version); cfg == nil || len(cfg.Layers) != 5 {
		t.Fatalf("expected 5 layers from probeConfig, got %+v", cfg)
	}

	var stdout, stderr bytes.Buffer
	code := Execute([]string{"--root", repo5, "--help"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("help exited %d: %s", code, stderr.String())
	}
	helpOut := stdout.String()
	for _, want := range []string{"工作区通用命令", "当前仓库领域命令", "初始化与工具命令", "specs", "adr", "runbooks", "plans", "archive"} {
		if !strings.Contains(helpOut, want) {
			t.Errorf("help missing %q:\n%s", want, helpOut)
		}
	}
	for _, forbid := range []string{"weekly-draft", "overview", "milestones", "engagements", "decisions", "issue", "team"} {
		if strings.Contains(helpOut, "\n  "+forbid+" ") {
			t.Errorf("help leaked forbidden command %q:\n%s", forbid, helpOut)
		}
	}
}
