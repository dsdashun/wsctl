package scaffold

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/filewrite"
	"github.com/dsdashun/wsctl/internal/frontmatter"
	"github.com/dsdashun/wsctl/internal/schema"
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

	todayStr := today.Format("2006-01-02")
	nextReviewStr := today.AddDate(0, 0, 90).Format("2006-01-02")
	prefix := "templates/" + preset

	type template struct {
		name      string
		body      []byte
		directory bool
	}
	var templates []template
	if err := fs.WalkDir(templateFS, prefix, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, ok := strings.CutPrefix(p, prefix+"/")
		if !ok {
			return nil
		}
		item := template{name: filepath.FromSlash(rel), directory: d.IsDir()}
		if !d.IsDir() {
			raw, err := templateFS.ReadFile(p)
			if err != nil {
				return err
			}
			rendered := strings.ReplaceAll(string(raw), "{{TODAY}}", todayStr)
			rendered = strings.ReplaceAll(rendered, "{{NEXT_REVIEW}}", nextReviewStr)
			item.body = []byte(rendered)
			if preset == "repo" && strings.HasPrefix(rel, "docs/specs/") {
				document, found, err := frontmatter.Split(rendered)
				if err != nil || !found {
					return fmt.Errorf("模板 %s 缺少有效 frontmatter", rel)
				}
				col := diag.NewCollector()
				if !schema.NewSet(nil).Validate("repo-doc", document, rel, col) {
					return fmt.Errorf("模板校验失败：%v", col.All())
				}
			}
		}
		templates = append(templates, item)
		return nil
	}); err != nil {
		return err
	}
	if err := os.MkdirAll(absTarget, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(absTarget)
	if err != nil {
		return err
	}
	defer root.Close()
	if _, err := root.Lstat(".ws.yaml"); err == nil {
		return fmt.Errorf("目标目录已存在 .ws.yaml，拒绝覆盖初始化：%s", absTarget)
	} else if !os.IsNotExist(err) {
		return err
	}
	for _, item := range templates {
		if item.directory {
			continue
		}
		if _, err := root.Lstat(item.name); err == nil {
			return fmt.Errorf("目标文件已存在，拒绝覆盖初始化：%s", item.name)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	var manifest []byte
	for _, item := range templates {
		switch {
		case item.directory:
			if err := root.MkdirAll(item.name, 0755); err != nil {
				return err
			}
		case item.name == ".ws.yaml":
			manifest = item.body
		default:
			if err := filewrite.Atomic(root, item.name, item.body); err != nil {
				return err
			}
		}
	}
	return filewrite.Atomic(root, ".ws.yaml", manifest)
}
