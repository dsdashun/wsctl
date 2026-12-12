package scaffold

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed all:templates
var templateFS embed.FS

func Init(targetDir, preset string, today time.Time) error {
	if preset != "project" && preset != "team" && preset != "repo" {
		return fmt.Errorf("未知 preset：%q（可选 team、project 或 repo）", preset)
	}
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(absTarget, ".ws.yaml")); err == nil {
		return fmt.Errorf("目标目录已存在 .ws.yaml，拒绝覆盖初始化：%s", absTarget)
	}
	if err := os.MkdirAll(absTarget, 0o755); err != nil {
		return err
	}

	todayStr := today.Format("2006-01-02")
	nextReviewStr := today.AddDate(0, 0, 90).Format("2006-01-02")
	prefix := "templates/" + preset

	return fs.WalkDir(templateFS, prefix, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel := strings.TrimPrefix(p, prefix)
		rel = strings.TrimPrefix(rel, "/")
		if rel == "" {
			return nil
		}
		dest := filepath.Join(absTarget, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		raw, err := templateFS.ReadFile(p)
		if err != nil {
			return err
		}
		rendered := strings.ReplaceAll(string(raw), "{{TODAY}}", todayStr)
		rendered = strings.ReplaceAll(rendered, "{{NEXT_REVIEW}}", nextReviewStr)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dest, []byte(rendered), 0o644)
	})
}
