package e2e_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var wsctlBin string

func TestMain(m *testing.M) {
	tmpDir, err := os.MkdirTemp("", "wsctl-e2e-bin-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to create temp dir: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmpDir)

	binPath := filepath.Join(tmpDir, "wsctl")
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to resolve repo root: %v\n", err)
		os.Exit(1)
	}
	buildCmd := exec.Command("go", "build", "-o", binPath, "./cmd/wsctl")
	buildCmd.Dir = repoRoot
	if out, err := buildCmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "go build failed: %v\n%s\n", err, string(out))
		os.Exit(1)
	}
	wsctlBin = binPath
	os.Exit(m.Run())
}

func runCLI(t *testing.T, workdir string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(wsctlBin, args...)
	cmd.Dir = workdir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec failed: %v", err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func copyDirNoGit(t *testing.T, src, dst string) {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(src)
	if err != nil {
		t.Fatal(err)
	}
	src = resolved
	t.Helper()
	err = filepath.WalkDir(src, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
	if err != nil {
		t.Fatalf("copyDirNoGit failed: %v", err)
	}
}

func sha256File(t *testing.T, path string) [32]byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(raw)
}

func TestL2BlackBoxWriteLoops(t *testing.T) {
	repoCopy := t.TempDir()
	code, _, stderr := runCLI(t, repoCopy, "init", "--preset", "team", "--today", "2026-12-02")
	if code != 0 {
		t.Fatalf("init team preset failed (%d): %s", code, stderr)
	}
	// Seed additional synthetic members so participant dedupe & owner promotion always run.
	for _, member := range []struct {
		id   string
		name string
	}{
		{id: "alice-wang", name: "爱丽丝"},
		{id: "bob-li", name: "鲍勃"},
	} {
		yml := fmt.Sprintf("id: %s\nname: %s\nrole: dev\nblocks:\n  - demo\nstatus: active\nupdated: 2026-12-02\nnote: synthetic member\n", member.id, member.name)
		if err := os.WriteFile(filepath.Join(repoCopy, "team", "people", member.id+".yaml"), []byte(yml), 0644); err != nil {
			t.Fatal(err)
		}
	}

	ownerArg := "示例成员"
	partArg1 := "爱丽丝"
	partArg2 := "alice-wang"
	scopeArg := "demo"
	expectedNewID := "ISS-00001"

	// 1. issue new -> check -> readback
	newArgs := []string{
		"--root", repoCopy, "--today", "2026-12-02",
		"issue", "new",
		"--title", "端到端闭环验证事项",
		"--scope", scopeArg,
		"--owner", ownerArg,
		"--participants", ownerArg,
		"--participants", partArg1,
		"--participants", partArg2,
		"--done-when", "全部验收门禁通过",
		"--related", "00-charter.md",
	}
	code, out, stderr := runCLI(t, repoCopy, newArgs...)
	if code != 0 {
		t.Fatalf("issue new failed (%d): %s", code, stderr)
	}
	if !strings.Contains(out, expectedNewID) {
		t.Fatalf("expected %s in output: %s", expectedNewID, out)
	}
	newIssuePath := filepath.Join(repoCopy, "issues", expectedNewID+".md")
	newRaw, err := os.ReadFile(newIssuePath)
	if err != nil {
		t.Fatal(err)
	}
	newStr := string(newRaw)
	if !strings.Contains(newStr, "next_check: 2026-12-09\n") || strings.Contains(newStr, `"2026-12-09"`) {
		t.Fatalf("expected bare ISO next_check 2026-12-09:\n%s", newStr)
	}
	// Verify field order (id before title before issue_status ... before done_when before related)
	if strings.Index(newStr, "id:") > strings.Index(newStr, "title:") ||
		strings.Index(newStr, "created:") > strings.Index(newStr, "updated:") ||
		strings.Index(newStr, "done_when:") > strings.Index(newStr, "related:") {
		t.Fatalf("unexpected frontmatter key order:\n%s", newStr)
	}

	code, _, stderr = runCLI(t, repoCopy, "--root", repoCopy, "--today", "2026-12-02", "check")
	if code != 0 {
		t.Fatalf("check after issue new failed (%d): %s", code, stderr)
	}

	// 2. issue show normalization
	c1, o1, _ := runCLI(t, repoCopy, "--root", repoCopy, "issue", "show", "1")
	c2, o2, _ := runCLI(t, repoCopy, "--root", repoCopy, "issue", "show", "ISS-1")
	c3, o3, _ := runCLI(t, repoCopy, "--root", repoCopy, "issue", "show", "ISS-00001")
	if c1 != 0 || c2 != 0 || c3 != 0 || o1 != o2 || o2 != o3 {
		t.Fatalf("issue show normalization mismatch: codes=(%d,%d,%d)", c1, c2, c3)
	}

	// 3. issue log lifecycle & atomic rejection
	code, _, stderr = runCLI(t, repoCopy, "--root", repoCopy, "--today", "2026-12-02",
		"issue", "log", expectedNewID, "同日第二条记录", "--status", "waiting", "--waiting-on", "外部接口确认")
	if code != 0 {
		t.Fatalf("issue log same-day failed (%d): %s", code, stderr)
	}
	rawSameDay, _ := os.ReadFile(newIssuePath)
	if !strings.Contains(string(rawSameDay), "[状态：待开始 → 等待反馈] 同日第二条记录") {
		t.Fatalf("missing status prefix:\n%s", string(rawSameDay))
	}
	if strings.Index(string(rawSameDay), "同日第二条记录") > strings.Index(string(rawSameDay), "创建事项，开始跟踪。") {
		t.Fatalf("same-day newest entry should appear on top:\n%s", string(rawSameDay))
	}

	// Cross-day log + clear waiting-on + close done
	code, _, stderr = runCLI(t, repoCopy, "--root", repoCopy, "--today", "2026-12-03",
		"issue", "log", expectedNewID, "清空卡点并收口", "--waiting-on", "none", "--status", "done")
	if code != 0 {
		t.Fatalf("issue log close failed (%d): %s", code, stderr)
	}
	rawClosed, _ := os.ReadFile(newIssuePath)
	sClosed := string(rawClosed)
	if strings.Index(sClosed, "### 2026-12-03") > strings.Index(sClosed, "### 2026-12-02") {
		t.Fatalf("expected reverse chronological headings:\n%s", sClosed)
	}
	if strings.Contains(sClosed, "waiting_on:") || !strings.Contains(sClosed, "next_check: null\n") {
		t.Fatalf("expected waiting_on removed and next_check null:\n%s", sClosed)
	}

	// Reopen & participant manipulation
	code, _, stderr = runCLI(t, repoCopy, "--root", repoCopy, "--today", "2026-12-04",
		"issue", "log", expectedNewID, "重新打开并更换主责",
		"--status", "in_progress", "--add-participants", "鲍勃", "--owner", "爱丽丝")
	if code != 0 {
		t.Fatalf("issue log reopen failed (%d): %s", code, stderr)
	}
	rawReopen, _ := os.ReadFile(newIssuePath)
	sReopen := string(rawReopen)
	if !strings.Contains(sReopen, "owner: alice-wang\n") || !strings.Contains(sReopen, "next_check: 2026-12-11\n") {
		t.Fatalf("reopen state mismatch:\n%s", sReopen)
	}
	// alice-wang should not remain in participants once promoted to owner
	if strings.Contains(sReopen, "- alice-wang\n") || !strings.Contains(sReopen, "- bob-li\n") {
		t.Fatalf("participants promote/add mismatch:\n%s", sReopen)
	}

	// Atomic rejection on bad owner / outside related / bad due
	beforeHash := sha256File(t, newIssuePath)
	for _, badArgs := range [][]string{
		{"--root", repoCopy, "issue", "log", expectedNewID, "bad", "--owner", "not-a-person"},
		{"--root", repoCopy, "issue", "log", expectedNewID, "bad", "--add-related", "../outside.md"},
		{"--root", repoCopy, "issue", "log", expectedNewID, "bad", "--due", "2026-99-99"},
	} {
		code, _, _ := runCLI(t, repoCopy, badArgs...)
		if code == 0 {
			t.Fatalf("expected failure for args %v", badArgs)
		}
		if sha256File(t, newIssuePath) != beforeHash {
			t.Fatalf("issue file mutated on failed command %v", badArgs)
		}
	}

	code, _, stderr = runCLI(t, repoCopy, "--root", repoCopy, "--today", "2026-12-04", "check")
	if code != 0 {
		t.Fatalf("final check failed (%d): %s", code, stderr)
	}

	// 4. export --out + --check + in-repo rejection
	outDir := t.TempDir()
	code, _, stderr = runCLI(t, repoCopy, "--root", repoCopy, "--today", "2026-12-04", "export", "--out", outDir)
	if code != 0 {
		t.Fatalf("export failed (%d): %s", code, stderr)
	}
	code, _, stderr = runCLI(t, repoCopy, "--root", repoCopy, "--today", "2026-12-04", "export", "--out", outDir, "--check")
	if code != 0 {
		t.Fatalf("export --check idempotency failed (%d): %s", code, stderr)
	}
	statusExported, err := os.ReadFile(filepath.Join(outDir, "STATUS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(statusExported), "file://") {
		t.Fatalf("expected file:// absolutized links in exported STATUS.md")
	}
	// Tamper exported file -> --check returns exit 1
	if err := os.WriteFile(filepath.Join(outDir, "STATUS.md"), []byte("tampered\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, _ = runCLI(t, repoCopy, "--root", repoCopy, "--today", "2026-12-04", "export", "--out", outDir, "--check")
	if code != 1 {
		t.Fatalf("expected exit 1 on tampered export --check, got %d", code)
	}

	// In-repo export / csv rejected with exit 2 and zero files created
	insideOut := filepath.Join(repoCopy, "inside_out")
	insideCSV := filepath.Join(repoCopy, "inside.csv")
	code, _, _ = runCLI(t, repoCopy, "--root", repoCopy, "export", "--out", insideOut)
	if code != 2 {
		t.Fatalf("expected exit 2 for in-repo export, got %d", code)
	}
	code, _, _ = runCLI(t, repoCopy, "--root", repoCopy, "team", "--csv", insideCSV)
	if code != 2 {
		t.Fatalf("expected exit 2 for in-repo csv, got %d", code)
	}
	if _, err := os.Stat(insideOut); !os.IsNotExist(err) {
		t.Fatal("in-repo export dir should not exist")
	}
	if _, err := os.Stat(insideCSV); !os.IsNotExist(err) {
		t.Fatal("in-repo csv file should not exist")
	}
}

func TestL4HeterogeneousAndFaultInjection(t *testing.T) {
	// 1. Single-project preset end-to-end
	projDir := t.TempDir()
	code, _, stderr := runCLI(t, projDir, "--today", "2026-12-02", "init", "--preset", "project")
	if code != 0 {
		t.Fatalf("init --preset project failed (%d): %s", code, stderr)
	}
	if code, _, stderr = runCLI(t, projDir, "--today", "2026-12-02", "check", "--strict"); code != 0 {
		t.Fatalf("initial project check --strict failed (%d): %s", code, stderr)
	}
	if code, _, stderr = runCLI(t, projDir, "--today", "2026-12-02", "index"); code != 0 {
		t.Fatalf("project index failed (%d): %s", code, stderr)
	}
	adrContent := "---\nid: \"0001\"\ntitle: 单仓架构\nsummary: 简洁分层\ndecision_status: accepted\ndate: 2026-12-02\nscope: project\nsupersedes: []\nsuperseded_by: \"\"\n---\n\n## 变更记录\n\n| 日期 | 变更 | 依据 |\n|---|---|---|\n| 2026-12-02 | init | ADR |\n"
	if err := os.WriteFile(filepath.Join(projDir, "decisions", "0001-arch.md"), []byte(adrContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, stderr := runCLI(t, projDir, "--today", "2026-12-02", "decisions"); code != 0 || !strings.Contains(out, "单仓架构") {
		t.Fatalf("project decisions failed (%d): %s\n%s", code, stderr, out)
	}
	if code, _, stderr = runCLI(t, projDir, "--today", "2026-12-02", "issue", "new",
		"--title", "单项目测试事项", "--scope", "project", "--owner", "zhang-san", "--done-when", "通过"); code != 0 {
		t.Fatalf("project issue new failed (%d): %s", code, stderr)
	}
	if code, _, stderr = runCLI(t, projDir, "--today", "2026-12-02", "issue", "log", "1", "推进完成", "--status", "done"); code != 0 {
		t.Fatalf("project issue log failed (%d): %s", code, stderr)
	}
	if code, out, stderr := runCLI(t, projDir, "--today", "2026-12-02", "issue", "by-member", "--all"); code != 0 || !strings.Contains(out, "zhang-san") {
		t.Fatalf("project issue by-member failed (%d): %s\n%s", code, stderr, out)
	}
	if code, _, stderr = runCLI(t, projDir, "--today", "2026-12-02", "check", "--strict"); code != 0 {
		t.Fatalf("project final check failed (%d): %s", code, stderr)
	}
	// Disabled modules return exit 2
	for _, disabledCmd := range []string{"team", "overview", "milestones", "engagements"} {
		if code, _, _ := runCLI(t, projDir, disabledCmd); code != 2 {
			t.Fatalf("expected exit 2 for disabled module %s, got %d", disabledCmd, code)
		}
	}

	// 2. Subdir root discovery + missing .ws.yaml
	nested := filepath.Join(projDir, "a", "b", "c")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCLI(t, nested, "--today", "2026-12-02", "check"); code != 0 {
		t.Fatalf("nested check failed (%d): %s", code, stderr)
	}
	if code, out, stderr := runCLI(t, nested, "--today", "2026-12-02", "issue", "list", "--all"); code != 0 || !strings.Contains(out, "ISS-00001") {
		t.Fatalf("nested issue list failed (%d): %s", code, stderr)
	}
	noCfgDir := t.TempDir()
	if code, _, stderr := runCLI(t, noCfgDir, "check"); code != 2 || !strings.Contains(stderr, "WS-CFG-000") {
		t.Fatalf("expected WS-CFG-000 exit 2 in empty dir, got %d: %s", code, stderr)
	}

	// 3. Version & config gates
	gateCases := []struct {
		yaml     string
		wantCode string
	}{
		{"schema_version: 99\nmin_cli_version: \"0.1.0\"\n", "WS-CFG-001"},
		{"schema_version: 1\nmin_cli_version: \"9.9.9\"\n", "WS-CFG-002"},
		{"schema_version: 1\nmin_cli_version: \"0.1.0\"\nmodules:\n  projects: true\n  portfolio: false\n", "WS-CFG-003"},
		{"schema_version: [broken\n", "WS-CFG-000"},
	}
	for _, gc := range gateCases {
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, ".ws.yaml"), []byte(gc.yaml), 0o644); err != nil {
			t.Fatal(err)
		}
		if code, _, stderr := runCLI(t, d, "check"); code != 2 || !strings.Contains(stderr, gc.wantCode) {
			t.Fatalf("gate %s failed: code=%d stderr=%s", gc.wantCode, code, stderr)
		}
	}

	// 4. Fault injection
	// Corrupt frontmatter & non-UTF8 .drawio
	faultDir := t.TempDir()
	runCLI(t, faultDir, "--today", "2026-12-02", "init", "--preset", "project")
	_ = os.WriteFile(filepath.Join(faultDir, "00-charter.md"), []byte("---\ntitle: [broken\n---\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(faultDir, "design", "diagrams"), 0o755)
	_ = os.WriteFile(filepath.Join(faultDir, "design", "diagrams", "bad.drawio"), []byte{0xff, 0xfe, 0x00}, 0o644)
	code, _, stderr = runCLI(t, faultDir, "check")
	if code != 1 || !strings.Contains(stderr, "WS-FM-002") || !strings.Contains(stderr, "WS-DIAG-003") {
		t.Fatalf("fault injection expected exit 1 with WS-FM-002 and WS-DIAG-003, got %d:\n%s", code, stderr)
	}

	// Read-only issue file write failure leaves file untouched
	issFile := filepath.Join(projDir, "issues", "ISS-00001.md")
	issHash := sha256File(t, issFile)
	if err := os.Chmod(issFile, 0o444); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(issFile, 0o644) }()
	code, _, stderr = runCLI(t, projDir, "--today", "2026-12-03", "issue", "log", "1", "should fail")
	if code == 0 || !strings.Contains(stderr, "只读") {
		t.Fatalf("expected failure on read-only issue file, got %d: %s", code, stderr)
	}
	if sha256File(t, issFile) != issHash {
		t.Fatal("read-only issue file was modified")
	}
}

func TestL2AndL4SchemaCommandAndStrictFields(t *testing.T) {
	// 1. Scaffold team preset passes wsctl check --strict (no WS-SCHEMA-007 on templates)
	teamDir := t.TempDir()
	code, _, stderr := runCLI(t, teamDir, "--today", "2026-12-03", "init", "--preset", "team")
	if code != 0 {
		t.Fatalf("init --preset team failed (%d): %s", code, stderr)
	}
	if code, _, stderr = runCLI(t, teamDir, "--today", "2026-12-03", "check", "--strict"); code != 0 {
		t.Fatalf("team scaffold check --strict failed (%d): %s", code, stderr)
	}

	// 2. wsctl schema --list (md, text, json)
	for _, fmtArg := range []string{"md", "text", "json"} {
		code, out, stderr := runCLI(t, teamDir, "schema", "--list", "--format", fmtArg)
		if code != 0 {
			t.Fatalf("schema --list --format %s failed (%d): %s", fmtArg, code, stderr)
		}
		if !strings.Contains(out, "issue") || !strings.Contains(out, "block-status") || !strings.Contains(out, "person") {
			t.Fatalf("schema --list (%s) missing entities:\n%s", fmtArg, out)
		}
	}

	// 3. wsctl schema issue (hydrated JSON without x-ws-*) + --format md
	code, out, stderr := runCLI(t, teamDir, "schema", "issue")
	if code != 0 {
		t.Fatalf("schema issue failed (%d): %s", code, stderr)
	}
	if strings.Contains(out, "x-ws-") {
		t.Fatalf("hydrated schema output must strip x-ws-* keys:\n%s", out)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("schema issue output invalid JSON: %v", err)
	}
	props := parsed["properties"].(map[string]any)
	scopeProp := props["scope"].(map[string]any)
	enumList, ok := scopeProp["enum"].([]any)
	if !ok || len(enumList) != 2 {
		t.Fatalf("expected hydrated scope enum [demo team], got %v", scopeProp["enum"])
	}

	code, mdOut, stderr := runCLI(t, teamDir, "schema", "issue", "--format", "md")
	if code != 0 || !strings.Contains(mdOut, "issue_status") || !strings.Contains(mdOut, "demo") {
		t.Fatalf("schema issue --format md failed (%d): %s\n%s", code, stderr, mdOut)
	}

	// 4. --raw and fallback outside any .ws.yaml workspace
	emptyDir := t.TempDir()
	code, rawOut, stderr := runCLI(t, emptyDir, "schema", "issue", "--raw")
	if code != 0 || !strings.Contains(rawOut, "x-ws-enum") {
		t.Fatalf("schema issue --raw in empty dir failed (%d): %s", code, stderr)
	}
	code, fallbackOut, stderr := runCLI(t, emptyDir, "schema", "issue")
	if code != 0 || !strings.Contains(fallbackOut, "x-ws-enum") {
		t.Fatalf("schema issue fallback in empty dir failed (%d): %s", code, stderr)
	}

	// 5. Unknown entity -> exit 2
	if code, _, _ := runCLI(t, teamDir, "schema", "non-existent-entity"); code != 2 {
		t.Fatalf("expected exit 2 for unknown entity, got %d", code)
	}

	// 6. --all --out exports 8 valid .schema.json files outside repo; rejects in-repo path
	exportDir := t.TempDir()
	code, _, stderr = runCLI(t, teamDir, "schema", "--all", "--out", exportDir)
	if code != 0 {
		t.Fatalf("schema --all --out failed (%d): %s", code, stderr)
	}
	entries, err := os.ReadDir(exportDir)
	if err != nil || len(entries) != 12 {
		t.Fatalf("expected 12 exported schema files, got %d (err=%v)", len(entries), err)
	}
	for _, ent := range entries {
		data, err := os.ReadFile(filepath.Join(exportDir, ent.Name()))
		if err != nil {
			t.Fatal(err)
		}
		var doc any
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatalf("exported %s invalid JSON: %v", ent.Name(), err)
		}
	}

	insideDir := filepath.Join(teamDir, "exported_schemas")
	code, _, stderr = runCLI(t, teamDir, "schema", "--all", "--out", insideDir)
	if code != 2 || !strings.Contains(stderr, "WS-EXPORT-001") {
		t.Fatalf("expected exit 2 WS-EXPORT-001 for in-repo schema export, got %d: %s", code, stderr)
	}
	if _, err := os.Stat(insideDir); !os.IsNotExist(err) {
		t.Fatal("in-repo schema export dir must not be created")
	}

	// 7. Unknown frontmatter key triggers WS-SCHEMA-007 with exact line/col in JSON output
	charterPath := filepath.Join(teamDir, "00-charter.md")
	charterRaw, err := os.ReadFile(charterPath)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(charterRaw), "change_note:", "typo_field: bad\nchange_note:", 1)
	if err := os.WriteFile(charterPath, []byte(tampered), 0o644); err != nil {
		t.Fatal(err)
	}
	code, jsonOut, _ := runCLI(t, teamDir, "--today", "2026-12-03", "check", "--format", "json")
	if code != 1 {
		t.Fatalf("expected exit 1 for unknown field, got %d", code)
	}
	var report struct {
		Diagnostics []struct {
			Code string `json:"code"`
			File string `json:"file"`
			Line int    `json:"line"`
			Col  int    `json:"col"`
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &report); err != nil {
		t.Fatalf("check --format json invalid JSON: %v\n%s", err, jsonOut)
	}
	foundTypo := false
	for _, d := range report.Diagnostics {
		if d.Code == "WS-SCHEMA-007" && d.File == "00-charter.md" && d.Line == 6 && d.Col == 1 {
			foundTypo = true
			break
		}
	}
	if !foundTypo {
		t.Fatalf("expected WS-SCHEMA-007 at 00-charter.md:6:1 in diagnostics, got %+v", report.Diagnostics)
	}
}

func TestRepoPresetBlackBox(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	run := func(want int, args ...string) string {
		t.Helper()
		code, stdout, stderr := runCLI(t, root, args...)
		if code != want {
			t.Fatalf("%v: exit %d, want %d\n%s%s", args, code, want, stdout, stderr)
		}
		return stdout + stderr
	}
	run(0, "init", "--preset", "repo")
	run(0, "check", "--strict")
	put := func(rel, content string) {
		t.Helper()
		file := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	header := "---\ntitle: Example\nsummary: Example\n"
	plan := header + "doc_type: plan\nplan_status: active\ncreated: 2026-12-01\nupdated: 2026-12-02\nbased_on: [docs/specs/00-architecture.md]\n---\n"
	planPath := "docs/plans/20261201-work.md"
	put(planPath, plan)
	put("docs/specs/00-architecture.md", header+"doc_type: spec\nupdated: 2026-12-01\n---\n")
	put("docs/runbooks/release.md", header+"doc_type: runbook\nupdated: 2026-12-01\n---\n")
	put("docs/archive/old.md", header+"doc_type: archive\nstatus: archived\nupdated: 2026-12-01\n---\n")
	put("docs/adr/0001-example.md", header+"doc_type: adr\nid: \"0001\"\ndate: 2026-12-01\ndecision_status: accepted\nsupersedes: []\nsuperseded_by: ''\n---\n")
	put("packages/foo/README.md", "[Ignored link](missing.md)\n")
	if err := os.Symlink("AGENTS.md", filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Logf("symlink unavailable: %v", err)
	}
	run(0, "check", "--strict")
	for _, args := range [][]string{{"index"}, {"index", "specs"}, {"index", "plans"}, {"status"}, {"plans"}, {"plans", "--all"}, {"export", "--out", out}, {"export", "--out", out, "--check"}} {
		run(0, args...)
	}
	if run(0, "adr") != run(0, "decisions") {
		t.Fatal("adr and decisions outputs differ")
	}
	for _, args := range [][]string{{"team"}, {"overview"}, {"milestones"}, {"engagements"}, {"weekly-draft"}, {"index", "unmounted"}} {
		if actual := run(2, args...); !strings.Contains(actual, "WS-CFG-004") {
			t.Fatalf("%v: %s", args, actual)
		}
	}
	run(2, "export", "--out", filepath.Join(root, "export"))
	if _, err := os.Stat(filepath.Join(root, "export")); !os.IsNotExist(err) {
		t.Fatalf("unexpected in-repo export: %v", err)
	}
	put("docs/specs/00-architecture.md", header+"doc_type: spec\nupdated: 2026-12-12\n---\n")
	for _, args := range [][]string{{"check"}, {"status"}, {"plans"}} {
		if got := run(0, args...); !strings.Contains(got, "WS-DRIFT-001") {
			t.Fatalf("%v: drift missing: %s", args, got)
		}
	}
	run(1, "check", "--strict")
	put(planPath, strings.Replace(plan, "plan_status: active", "plan_status: completed", 1))
	run(0, "check", "--strict")
	put(".ws.yaml", "schema_version: 1\nmin_cli_version: 0.2.0\nlayers: [{id: specs, path: docs/specs}]\ngovernance: {docs_root: ''}\n")
	if got := run(2, "plans"); !strings.Contains(got, "WS-CFG-004") {
		t.Fatal(got)
	}
}

func TestLayerCombinationsAndFaults(t *testing.T) {
	root := t.TempDir()
	put := func(rel, body string) {
		t.Helper()
		file := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(want int, contains string, args ...string) {
		t.Helper()
		code, out, stderr := runCLI(t, root, append([]string{"--today", "2026-12-12"}, args...)...)
		if code != want || !strings.Contains(out+stderr, contains) || strings.Contains(out+stderr, "panic:") {
			t.Fatalf("%v: exit %d, stdout %q, stderr %q", args, code, out, stderr)
		}
	}
	version := "schema_version: 1\nmin_cli_version: 0.2.0\n"
	base := "---\ntitle: Example\nsummary: Example\nupdated: 2026-12-12\n"
	put(".ws.yaml", version+"layers: [{id: specs}, {id: adr}, {id: plans}]\nmodules: {issues: true}\n")
	put("docs/specs/example.md", base+"doc_type: spec\n---\n")
	run(0, "校验通过", "check", "--strict")
	run(0, "重点事项", "index")
	run(0, "ISS-00001", "issue", "new", "--title", "Hybrid", "--scope", "team", "--owner", "example", "--done-when", "Complete")
	run(0, "ISS-00001", "issue", "log", "1", "Completed", "--status", "done")
	run(0, "暂无施工计划", "plans")
	run(0, "校验通过", "check", "--strict")
	run(2, "[WS-CFG-004] weekly-draft 仅适用于知识工作区，不支持 layers 装配仓库", "weekly-draft")

	opts := "layers: [{id: specs, path: architecture, title: Custom specs}, {id: adr, path: decisions-adr}, {id: archive, path: legacy}]\nrules: {forbid_manual_index_globs: [README.md]}\ngovernance: {required_docs: [README.md]}\n"
	put(".ws.yaml", version+opts)
	put("README.md", "| [Architecture](architecture/) |\n")
	put("architecture/contract.md", base+"doc_type: spec\n---\n[Archive](../legacy/)\n")
	put("legacy/old.md", base+"doc_type: archive\nstatus: archived\n---\n/Users/example/work\n")
	run(0, "Custom specs", "index", "specs")
	run(0, "校验通过", "check", "--strict")
	put("architecture/contract.md", base+"doc_type: spec\n---\n[Old](../legacy/old.md)\n")
	run(1, "WS-LINK-003", "check")
	put("architecture/contract.md", base+"doc_type: spec\nbased_on: [legacy/old.md]\n---\n")
	run(1, "WS-LINK-004", "check")
	put("architecture/contract.md", base+"doc_type: spec\n---\n")
	put("README.md", "| [Spec](architecture/contract.md) |\n")
	run(1, "WS-PATH-002", "check")
	put("README.md", "# Entry\n")
	if err := os.Symlink(".", filepath.Join(root, "architecture", "loop")); err != nil {
		t.Logf("symlink unavailable: %v", err)
	}
	run(0, "校验通过", "check", "--strict")
	put("architecture/contract.md", "---\ninvalid: [\n---\n")
	run(1, "architecture/contract.md", "check")
	run(2, "[WS-CFG-004] weekly-draft 仅适用于知识工作区，不支持 layers 装配仓库", "weekly-draft")
	for _, cfg := range []string{
		"layers: [{id: unknown}]\n",
		"layers: [{id: specs}, {id: specs}]\n",
		"layers: [{id: specs}, {id: adr, path: docs/specs/nested}]\n",
		"layers: [{id: adr}]\nmodules: {decisions: true}\n",
		"layers: [{id: archive}]\nmodules: {archive: true}\n",
	} {
		put(".ws.yaml", version+cfg)
		run(2, "WS-CFG-005", "check")
	}
	put(".ws.yaml", version+"layers: [\n")
	run(2, "WS-CFG-000", "check")
}

func assertHelpMenu(t *testing.T, workdir string, extraArgs []string, wantGroup string, wantVisible, wantHidden []string) string {
	t.Helper()
	args := append(append([]string(nil), extraArgs...), "--help")
	code, stdout, stderr := runCLI(t, workdir, args...)
	if code != 0 {
		t.Fatalf("%v exited %d: %s", args, code, stderr)
	}
	if wantGroup != "" && !strings.Contains(stdout, wantGroup) {
		t.Fatalf("%v missing group %q:\n%s", args, wantGroup, stdout)
	}
	lines := strings.Split(stdout, "\n")
	visibleCmds := make(map[string]bool)
	for _, ln := range lines {
		if strings.HasPrefix(ln, "  ") && !strings.HasPrefix(ln, "   ") {
			fields := strings.Fields(ln)
			if len(fields) > 0 && !strings.HasPrefix(fields[0], "-") {
				visibleCmds[fields[0]] = true
			}
		}
	}
	for _, c := range wantVisible {
		if !visibleCmds[c] {
			t.Errorf("%v expected visible command %q, got visible=%v\n%s", args, c, visibleCmds, stdout)
		}
	}
	for _, c := range wantHidden {
		if visibleCmds[c] {
			t.Errorf("%v unexpectedly showed hidden command %q\n%s", args, c, stdout)
		}
	}
	return stdout
}

func TestV03DynamicMenuAndUnifiedLayers(t *testing.T) {
	// 1. 5-layer code repo (--preset repo)
	repo5 := t.TempDir()
	if code, _, stderr := runCLI(t, repo5, "init", "--preset", "repo"); code != 0 {
		t.Fatalf("init repo failed (%d): %s", code, stderr)
	}
	assertHelpMenu(t, repo5, nil, "当前仓库领域命令",
		[]string{"check", "index", "status", "export", "specs", "adr", "runbooks", "plans", "archive", "init", "schema", "version"},
		[]string{"issue", "team", "overview", "milestones", "engagements", "weekly-draft", "decisions"},
	)

	// 2. 3-layer code repo (specs + adr + plans)
	repo3 := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo3, ".ws.yaml"), []byte("schema_version: 1\nmin_cli_version: 0.2.0\nlayers:\n  - id: specs\n  - id: adr\n  - id: plans\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	assertHelpMenu(t, repo3, nil, "当前仓库领域命令",
		[]string{"check", "index", "status", "export", "specs", "adr", "plans", "init", "schema", "version"},
		[]string{"runbooks", "archive", "issue", "team", "overview", "milestones", "engagements", "weekly-draft", "decisions"},
	)
	for _, hidden := range [][]string{{"runbooks"}, {"archive"}, {"team"}, {"overview"}, {"milestones"}, {"engagements"}, {"weekly-draft"}, {"issue", "list"}} {
		code, _, stderr := runCLI(t, repo3, hidden...)
		if code != 2 || !strings.Contains(stderr, "WS-CFG-004") {
			t.Fatalf("hidden cmd %v expected exit 2 WS-CFG-004, got %d: %s", hidden, code, stderr)
		}
	}

	// 3. Hybrid repo (specs + adr + modules.issues: true)
	hybrid := t.TempDir()
	if err := os.WriteFile(filepath.Join(hybrid, ".ws.yaml"), []byte("schema_version: 1\nmin_cli_version: 0.2.0\nlayers:\n  - id: specs\n  - id: adr\nmodules:\n  issues: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	assertHelpMenu(t, hybrid, nil, "当前仓库领域命令",
		[]string{"check", "index", "status", "export", "specs", "adr", "issue", "init", "schema", "version"},
		[]string{"runbooks", "plans", "archive", "team", "overview", "milestones", "engagements", "weekly-draft", "decisions"},
	)

	// 4. Traditional multi-module knowledge repo (--preset team)
	teamRepo := t.TempDir()
	if code, _, stderr := runCLI(t, teamRepo, "init", "--preset", "team", "--today", "2026-12-14"); code != 0 {
		t.Fatalf("init team failed (%d): %s", code, stderr)
	}
	assertHelpMenu(t, teamRepo, nil, "当前仓库领域命令",
		[]string{"check", "index", "status", "export", "overview", "milestones", "engagements", "team", "decisions", "weekly-draft", "issue", "init", "schema", "version"},
		[]string{"specs", "adr", "runbooks", "plans", "archive"},
	)
	// Hidden adr alias still works in traditional repo with modules.decisions: true
	if code, out, stderr := runCLI(t, teamRepo, "adr"); code != 0 || !strings.Contains(out, "决策") {
		t.Fatalf("compat adr in team repo failed (%d): %s\n%s", code, stderr, out)
	}

	// 5. Empty dir & broken .ws.yaml dir -> exit 0, core + tooling only, no domain header, init hint
	emptyDir := t.TempDir()
	outEmpty := assertHelpMenu(t, emptyDir, nil, "初始化与工具命令",
		[]string{"check", "index", "status", "export", "init", "schema", "version"},
		[]string{"specs", "adr", "runbooks", "plans", "archive", "overview", "team", "issue", "decisions", "weekly-draft"},
	)
	if strings.Contains(outEmpty, "当前仓库领域命令") || !strings.Contains(outEmpty, "wsctl init") {
		t.Fatalf("unexpected empty-dir help:\n%s", outEmpty)
	}

	brokenDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(brokenDir, ".ws.yaml"), []byte("schema_version: [broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outBroken := assertHelpMenu(t, brokenDir, nil, "初始化与工具命令",
		[]string{"check", "index", "status", "export", "init", "schema", "version"},
		[]string{"specs", "adr", "plans", "team", "issue"},
	)
	if strings.Contains(outBroken, "当前仓库领域命令") || !strings.Contains(outBroken, "wsctl init") {
		t.Fatalf("unexpected broken-config help:\n%s", outBroken)
	}

	// 6. External dir with --root <5-layer-repo> --help
	assertHelpMenu(t, emptyDir, []string{"--root", repo5}, "当前仓库领域命令",
		[]string{"specs", "adr", "runbooks", "plans", "archive"},
		[]string{"issue", "team", "overview", "decisions"},
	)
	assertHelpMenu(t, emptyDir, []string{"--root=" + repo3}, "当前仓库领域命令",
		[]string{"specs", "adr", "plans"},
		[]string{"runbooks", "archive", "issue", "team"},
	)

	// 7. 5-layer unified list & show black-box loop
	put := func(rel, content string) {
		t.Helper()
		file := filepath.Join(repo5, rel)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("docs/specs/01-core.md", "---\ntitle: 核心契约\nsummary: 核心规范摘要\ndoc_type: spec\nupdated: 2026-12-10\nstatus: active\n---\n\n核心正文内容。\n")
	put("docs/specs/02-draft.md", "---\ntitle: 草稿设计\nsummary: 尚未定稿\ndoc_type: spec\nupdated: 2026-12-11\nstatus: draft\nbased_on: [docs/specs/01-core.md]\n---\n\n草稿正文。\n")
	put("docs/specs/03-old.md", "---\ntitle: 废止规范\nsummary: 已归档状态\ndoc_type: spec\nupdated: 2026-12-09\nstatus: archived\n---\n\n旧规范正文。\n")
	put("docs/specs/nested/01-core.md", "---\ntitle: 嵌套核心\nsummary: 歧义碰撞测试\ndoc_type: spec\nupdated: 2026-12-10\n---\n\n嵌套正文。\n")
	put("docs/adr/0001-arch.md", "---\ntitle: 架构选型\nsummary: 核心决策\ndoc_type: adr\nid: \"0001\"\ndecision_status: accepted\ndate: 2026-12-12\nsupersedes: []\nsuperseded_by: \"\"\nbased_on: [docs/specs/01-core.md]\n---\n\nADR 正文。\n")
	put("docs/runbooks/deploy.md", "---\ntitle: 发布手册\nsummary: 静态二进制发布\ndoc_type: runbook\nupdated: 2026-12-12\n---\n\n手册正文。\n")
	put("docs/plans/20261212-work.md", "---\ntitle: 施工计划一\nsummary: 进行中计划\ndoc_type: plan\nplan_status: active\ncreated: 2026-12-11\nupdated: 2026-12-13\nbased_on: [docs/specs/01-core.md]\n---\n\n计划正文。\n")
	put("docs/plans/20261201-done.md", "---\ntitle: 已完成计划\nsummary: 收口计划\ndoc_type: plan\nplan_status: completed\ncreated: 2026-12-01\nupdated: 2026-12-05\n---\n\n已完成。\n")
	put("docs/archive/history.md", "---\ntitle: 历史记录\nsummary: 归档留痕\ndoc_type: archive\nstatus: archived\nupdated: 2026-12-01\n---\n\n归档正文。\n")

	if code, _, stderr := runCLI(t, repo5, "check", "--strict"); code != 0 {
		t.Fatalf("repo5 check --strict failed (%d): %s", code, stderr)
	}

	// <layer> == <layer> list + JSON output
	for _, l := range []string{"specs", "adr", "runbooks", "plans", "archive"} {
		c1, o1, e1 := runCLI(t, repo5, l)
		c2, o2, e2 := runCLI(t, repo5, l, "list")
		if c1 != 0 || c2 != 0 || o1 != o2 {
			t.Fatalf("%s vs %s list mismatch: (%d,%d) err1=%s err2=%s", l, l, c1, c2, e1, e2)
		}
		cJSON, outJSON, errJSON := runCLI(t, repo5, l, "list", "--format", "json")
		if cJSON != 0 {
			t.Fatalf("%s list --format json failed (%d): %s", l, cJSON, errJSON)
		}
		var listObj map[string]any
		if err := json.Unmarshal([]byte(outJSON), &listObj); err != nil {
			t.Fatalf("%s invalid json: %v\n%s", l, err, outJSON)
		}
		if listObj["layer"] != l || listObj["path"] == "" || listObj["count"] == nil || listObj["items"] == nil {
			t.Fatalf("%s list json missing keys: %+v", l, listObj)
		}
	}

	// --status multi-value, --all, --q, invalid --status -> exit 2
	if code, out, _ := runCLI(t, repo5, "specs", "--status", "draft,archived"); code != 0 ||
		!strings.Contains(out, "02-draft.md") || !strings.Contains(out, "03-old.md") || strings.Contains(out, "01-core.md") {
		t.Fatalf("specs --status draft,archived unexpected (%d):\n%s", code, out)
	}
	if code, out, _ := runCLI(t, repo5, "specs", "--all"); code != 0 || !strings.Contains(out, "03-old.md") {
		t.Fatalf("specs --all missing archived spec (%d):\n%s", code, out)
	}
	if code, out, _ := runCLI(t, repo5, "plans", "--all", "--q", "收口"); code != 0 ||
		!strings.Contains(out, "20261201-done.md") || strings.Contains(out, "20261212-work.md") {
		t.Fatalf("plans --all --q unexpected (%d):\n%s", code, out)
	}
	if code, _, stderr := runCLI(t, repo5, "specs", "--status", "bogus"); code != 2 || !strings.Contains(stderr, "active") {
		t.Fatalf("invalid --status expected exit 2, got %d: %s", code, stderr)
	}

	// show resolution, referenced_by, --meta-only, --format json, missing & ambiguity -> exit 2
	code, metaOut, stderr := runCLI(t, repo5, "specs", "show", "docs/specs/01-core.md", "--meta-only")
	if code != 0 {
		t.Fatalf("specs show --meta-only failed (%d): %s", code, stderr)
	}
	for _, wantRef := range []string{"docs/specs/02-draft.md", "docs/adr/0001-arch.md", "docs/plans/20261212-work.md"} {
		if !strings.Contains(metaOut, wantRef) {
			t.Errorf("specs show missing referenced_by %q:\n%s", wantRef, metaOut)
		}
	}
	if strings.Contains(metaOut, "核心正文内容。") {
		t.Errorf("--meta-only leaked body:\n%s", metaOut)
	}

	code, showJSON, stderr := runCLI(t, repo5, "specs", "show", "docs/specs/01-core.md", "--meta-only", "--format", "json")
	if code != 0 {
		t.Fatalf("specs show json failed (%d): %s", code, stderr)
	}
	var showObj map[string]any
	if err := json.Unmarshal([]byte(showJSON), &showObj); err != nil {
		t.Fatalf("invalid show json: %v", err)
	}
	if _, hasBody := showObj["body"]; hasBody {
		t.Fatalf("--meta-only json must omit body: %s", showJSON)
	}
	if refs, ok := showObj["referenced_by"].([]any); !ok || len(refs) != 3 {
		t.Fatalf("expected 3 referenced_by, got %v", showObj["referenced_by"])
	}

	// ADR short IDs & Plan date prefix
	for _, target := range []string{"1", "0001", "ADR-0001"} {
		if code, out, stderr := runCLI(t, repo5, "adr", "show", target); code != 0 || !strings.Contains(out, "ADR 正文。") {
			t.Fatalf("adr show %s failed (%d): %s\n%s", target, code, stderr, out)
		}
	}
	if code, out, stderr := runCLI(t, repo5, "plans", "show", "20261212"); code != 0 || !strings.Contains(out, "计划正文。") {
		t.Fatalf("plans show 20261212 failed (%d): %s\n%s", code, stderr, out)
	}
	if code, out, stderr := runCLI(t, repo5, "runbooks", "show", "deploy"); code != 0 || !strings.Contains(out, "手册正文。") {
		t.Fatalf("runbooks show deploy failed (%d): %s\n%s", code, stderr, out)
	}
	if code, out, stderr := runCLI(t, repo5, "archive", "show", "history"); code != 0 || !strings.Contains(out, "归档正文。") {
		t.Fatalf("archive show history failed (%d): %s\n%s", code, stderr, out)
	}

	// Missing & Ambiguous -> exit 2
	if code, _, _ := runCLI(t, repo5, "specs", "show", "non-existent"); code != 2 {
		t.Fatalf("missing target expected exit 2, got %d", code)
	}
	if code, _, stderr := runCLI(t, repo5, "specs", "show", "01-core"); code != 2 ||
		!strings.Contains(stderr, "docs/specs/01-core.md") || !strings.Contains(stderr, "docs/specs/nested/01-core.md") {
		t.Fatalf("ambiguous target expected exit 2 with candidates, got %d: %s", code, stderr)
	}
}
