package validator

import (
	"regexp"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
)

var issueRelRe = regexp.MustCompile(`^issues/ISS-\d{5}\.md$`)

func ValidateWorkspace(cfg *config.Config, ws *model.Workspace, col *diag.Collector) error {
	allMD, err := CheckAllMarkdownClassified(cfg, ws, col)
	if err != nil {
		return err
	}
	ws.AllMarkdown = allMD

	CheckAllChangelogs(cfg, ws, allMD, col)
	CheckAbsolutePaths(cfg, allMD, col)
	CheckNoManualIndexes(cfg, allMD, col)
	CheckLineLimits(cfg, allMD, col)
	CheckLinks(cfg, ws, allMD, col)
	if cfg.HasLayers() {
		CheckBasedOnDAGAndDrift(cfg, ws, col)
	}
	return nil
}

func isIssueRelPath(rel string) bool {
	return issueRelRe.MatchString(rel)
}

func isExemptRefOrIssue(rel string) bool {
	return (strings.HasPrefix(rel, "references/") && rel != "references/README.md") || isIssueRelPath(rel)
}

func stripFencedCodeLines(text string) []string {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	out := make([]string, len(lines))
	inFence := false
	for i, ln := range lines {
		trimmed := strings.TrimSpace(ln)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			out[i] = ""
			continue
		}
		if inFence {
			out[i] = ""
		} else {
			out[i] = ln
		}
	}
	return out
}

func splitPythonLines(text string) []string {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	if norm == "" {
		return nil
	}
	norm = strings.TrimSuffix(norm, "\n")
	if norm == "" {
		return []string{""}
	}
	return strings.Split(norm, "\n")
}
