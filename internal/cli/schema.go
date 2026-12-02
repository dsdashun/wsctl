package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/renderer"
	"github.com/dsdashun/wsctl/internal/schema"
	"github.com/spf13/cobra"
)

func (a *appCtx) tryLoadOptionalConfig() (*config.Config, error) {
	if a.rootFlag != "" {
		return config.Load(a.rootFlag, Version)
	}
	wd, err := os.Getwd()
	if err != nil {
		return nil, &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 无法获取当前目录：%v", err)}
	}
	found, err := config.FindRoot(wd)
	if err != nil {
		var ce *config.ConfigError
		if errors.As(err, &ce) && ce.Code == "WS-CFG-000" {
			if a.verbose {
				fmt.Fprintln(a.stderr, "[verbose] 未找到 .ws.yaml，自动回退为 --raw 内置模板模式")
			}
			return nil, nil
		}
		return nil, err
	}
	return config.Load(found, Version)
}

func newSchemaCmd(app *appCtx) *cobra.Command {
	var listFlag bool
	var rawFlag bool
	var allFlag bool
	var outDir string

	cmd := &cobra.Command{
		Use:   "schema [entity]",
		Short: "查看或导出内置实体 JSON Schema（可选结合当前 .ws.yaml 动态枚举）",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if allFlag {
				if len(args) > 0 {
					return &ExitError{Code: 2, Msg: "ERROR --all 不能与具体实体名同时使用"}
				}
				if strings.TrimSpace(outDir) == "" {
					return &ExitError{Code: 2, Msg: "ERROR 使用 --all 必须指定 --out <仓外目录>"}
				}
				cfg, err := app.tryLoadOptionalConfig()
				if err != nil {
					return err
				}

				targetDir, err := resolveSchemaOutDir(cfg, outDir)
				if err != nil {
					return err
				}
				if err := os.MkdirAll(targetDir, 0o755); err != nil {
					return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 创建导出目录失败：%v", err)}
				}
				entities := schema.Entities()
				for _, em := range entities {
					data, err := schema.ResolvedJSON(em.ID, cfg, rawFlag)
					if err != nil {
						return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 生成 %s schema 失败：%v", em.ID, err)}
					}
					dest := filepath.Join(targetDir, em.FileName)
					if err := atomicWriteSchemaFile(dest, data); err != nil {
						return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 写入 %s 失败：%v", dest, err)}
					}
				}
				fmt.Fprintf(app.stdout, "已导出 %d 份 JSON Schema 至：%s\n", len(entities), targetDir)
				return nil
			}

			if outDir != "" {
				return &ExitError{Code: 2, Msg: "ERROR --out 仅能与 --all 配合使用"}
			}

			if listFlag || len(args) == 0 {
				fmtName := app.format
				if fmtName == "" {
					fmtName = "md"
				}
				out, err := schema.RenderList(fmtName)
				if err != nil {
					return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR %v", err)}
				}
				fmt.Fprint(app.stdout, out)
				return nil
			}

			entityID := args[0]
			if !schema.HasEntity(entityID) {
				return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 未知实体 schema：%q（运行 wsctl schema --list 查看可用实体）", entityID)}
			}

			var cfg *config.Config
			if !rawFlag {
				var err error
				cfg, err = app.tryLoadOptionalConfig()
				if err != nil {
					return err
				}
			}

			fmtName := app.format
			if fmtName == "" {
				fmtName = "json"
			}
			switch fmtName {
			case "json":
				data, err := schema.ResolvedJSON(entityID, cfg, rawFlag)
				if err != nil {
					return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR %v", err)}
				}
				fmt.Fprint(app.stdout, string(data))
				return nil
			case "md":
				out, err := schema.RenderMarkdown(entityID, cfg, rawFlag)
				if err != nil {
					return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR %v", err)}
				}
				fmt.Fprint(app.stdout, out)
				return nil
			default:
				return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR wsctl schema <entity> 仅支持 --format json 或 md，不支持 %q", fmtName)}
			}
		},
	}

	cmd.Flags().BoolVar(&listFlag, "list", false, "列出全部内置实体 schema")
	cmd.Flags().BoolVar(&rawFlag, "raw", false, "输出未注入 .ws.yaml 动态枚举的原始内置模板")
	cmd.Flags().BoolVar(&allFlag, "all", false, "批量导出全部内置 JSON Schema 到 --out 指定目录")
	cmd.Flags().StringVar(&outDir, "out", "", "导出目录（必须在仓库外）")
	return cmd
}

func resolveSchemaOutDir(cfg *config.Config, outDir string) (string, error) {
	if cfg != nil {
		return renderer.EnsureOutsideRepo(cfg.Root, outDir, "--out")
	}
	p := strings.TrimSpace(outDir)
	if p == "" {
		return "", &ExitError{Code: 2, Msg: "ERROR --out 不能为空"}
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 无法解析用户主目录：%v", err)}
		}
		p = filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 无法解析目标路径：%v", err)}
	}
	return abs, nil
}

func atomicWriteSchemaFile(target string, data []byte) error {
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, ".wsctl-schema-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
