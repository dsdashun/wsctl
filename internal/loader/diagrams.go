package loader

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
)

var (
	diagramBadNameRe = regexp.MustCompile(`(?i)([._-]v\d+|最终版|终版|草稿|-old|-new|backup)`)
	drawioPageRe     = regexp.MustCompile(`<diagram\b[^>]*\bname="([^"]+)"`)
	drawioModRe      = regexp.MustCompile(`<mxfile\b[^>]*\bmodified="(\d{4}-\d{2}-\d{2})`)
	gitISODateRe     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

func diagramUpdatedDate(root, abs, rel, text string) string {
	if fi, err := os.Stat(filepath.Join(root, ".git")); err == nil && fi.IsDir() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		stCmd := exec.CommandContext(ctx, "git", "status", "--porcelain", "--", rel)
		stCmd.Dir = root
		if stOut, err := stCmd.Output(); err == nil && strings.TrimSpace(string(stOut)) == "" {
			logCmd := exec.CommandContext(ctx, "git", "log", "-1", "--format=%cs", "--", rel)
			logCmd.Dir = root
			if logOut, err := logCmd.Output(); err == nil {
				dStr := strings.TrimSpace(string(logOut))
				if gitISODateRe.MatchString(dStr) {
					return dStr
				}
			}
		}
	}
	if m := drawioModRe.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	if fi, err := os.Stat(abs); err == nil {
		return fi.ModTime().Format("2006-01-02")
	}
	return ""
}

func loadDiagrams(cfg *config.Config, col *diag.Collector) []model.Diagram {
	type scanTarget struct {
		blockID string
		dir     string
	}
	var targets []scanTarget
	if cfg.Modules.Portfolio {
		for _, blockID := range cfg.Portfolio.Blocks {
			targets = append(targets, scanTarget{
				blockID: blockID,
				dir:     filepath.Join(cfg.Root, "portfolio", blockID, "design", "diagrams"),
			})
		}
	} else {
		targets = append(targets, scanTarget{
			blockID: cfg.Workspace.RootScope,
			dir:     filepath.Join(cfg.Root, "design", "diagrams"),
		})
	}

	var items []model.Diagram
	for _, tgt := range targets {
		info, err := os.Stat(tgt.dir)
		if err != nil || !info.IsDir() {
			continue
		}
		var paths []string
		_ = filepath.WalkDir(tgt.dir, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			paths = append(paths, p)
			return nil
		})
		sort.Strings(paths)

		for _, abs := range paths {
			rel := relPath(cfg.Root, abs)
			base := filepath.Base(abs)
			ext := strings.ToLower(filepath.Ext(abs))
			stem := strings.TrimSuffix(base, filepath.Ext(base))

			if ext != ".drawio" && ext != ".excalidraw" && ext != ".svg" {
				col.Error("WS-DIAG-001", rel, 1, 1, "design/diagrams/ 仅允许纯文本矢量图源（.drawio, .excalidraw, .svg），禁止存放位图或二进制交付物")
				continue
			}
			if diagramBadNameRe.MatchString(stem) {
				col.Error("WS-DIAG-002", rel, 1, 1, "图源文件名不应带过程版本号或草稿后缀，应使用稳定语义名并靠 git 留痕")
			}
			fi, err := os.Stat(abs)
			var size int64
			if err == nil {
				size = fi.Size()
				maxBytes := int64(cfg.Rules.DiagramMaxKB) * 1024
				if size > maxBytes {
					col.Warnf("WS-DIAG-005", rel, 1, 1, "图源体积 %d KB 超过 %d KB，确认未内嵌大图", size/1024, cfg.Rules.DiagramMaxKB)
				}
			}
			raw, err := os.ReadFile(abs)
			if err != nil {
				col.Errorf("WS-DIAG-003", rel, 1, 1, "读取图源失败：%v", err)
				continue
			}
			if !utf8.Valid(raw) {
				col.Error("WS-DIAG-003", rel, 1, 1, "图源必须是 UTF-8 纯文本文件")
				continue
			}
			text := string(raw)
			desc := stem
			switch ext {
			case ".drawio":
				if !strings.Contains(text, "<mxGraphModel") {
					col.Error("WS-DIAG-003", rel, 1, 1, ".drawio 须保存为未压缩 XML 格式（取消勾选 Compressed，须含 <mxGraphModel）")
				}
				matches := drawioPageRe.FindAllStringSubmatch(text, -1)
				if len(matches) == 1 {
					desc = fmt.Sprintf("draw.io 矢量图源：%s", matches[0][1])
				} else if len(matches) > 1 {
					names := make([]string, 0, len(matches))
					for _, m := range matches {
						names = append(names, m[1])
					}
					desc = fmt.Sprintf("draw.io 矢量图源（%d 页：%s）", len(names), strings.Join(names, " / "))
				}
			case ".excalidraw":
				if !json.Valid(raw) {
					col.Error("WS-DIAG-003", rel, 1, 1, ".excalidraw JSON 解析失败")
				}
				desc = fmt.Sprintf("Excalidraw 矢量图源：%s", stem)
			case ".svg":
				if !strings.Contains(text, "<svg") {
					col.Error("WS-DIAG-003", rel, 1, 1, "无效的 SVG 文件")
				}
				desc = fmt.Sprintf("SVG 矢量图源：%s", stem)
			}
			sizeKB := (size + 512) / 1024
			if sizeKB < 1 {
				sizeKB = 1
			}
			items = append(items, model.Diagram{
				Path:    rel,
				Block:   tgt.blockID,
				Name:    base,
				Ext:     ext,
				Desc:    desc,
				Updated: diagramUpdatedDate(cfg.Root, abs, rel, text),
				SizeKB:  sizeKB,
			})
		}
	}
	return items
}
