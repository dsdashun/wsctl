package config

import (
	"fmt"
	"path"
	"strings"
)

type LayerMount struct {
	ID    string `yaml:"id"`
	Path  string `yaml:"path"`
	Title string `yaml:"title"`
}

// StandardLayer supplies shared mount metadata without a dependency on plugin implementations.
func StandardLayer(id string) (LayerMount, bool) {
	var title string
	switch id {
	case "specs":
		title = "规范"
	case "adr":
		title = "架构决策"
	case "runbooks":
		title = "运行手册"
	case "plans":
		title = "施工计划"
	case "archive":
		title = "归档"
	default:
		return LayerMount{}, false
	}
	return LayerMount{ID: id, Path: "docs/" + id, Title: title}, true
}

func (c *Config) HasLayers() bool { return c.Layers != nil }

func (c *Config) LayerMount(id string) (LayerMount, bool) {
	for _, mount := range c.Layers {
		if mount.ID == id {
			return mount, true
		}
	}
	return LayerMount{}, false
}

func (c *Config) RequireLayer(id string) error {
	if _, ok := c.LayerMount(id); ok {
		return nil
	}
	return &ConfigError{Code: "WS-CFG-004", Msg: fmt.Sprintf("当前工作区未挂载 %s Layer，请在 .ws.yaml 的 layers 中添加 id: %s", id, id)}
}

func (c *Config) LineLimit() int {
	if c.Rules.LineLimit != nil {
		return *c.Rules.LineLimit
	}
	if c.HasLayers() {
		return 0
	}
	return 150
}

func (c *Config) RequireChangelog() bool {
	if c.Rules.RequireChangelog != nil {
		return *c.Rules.RequireChangelog
	}
	return !c.HasLayers()
}

func (c *Config) DocsRoot() string {
	if c.Governance.DocsRoot == nil {
		return ""
	}
	return *c.Governance.DocsRoot
}

func (c *Config) resolveLayers() error {
	if !c.HasLayers() {
		return nil
	}
	conflict := func(format string, args ...any) error {
		return &ConfigError{Code: "WS-CFG-005", Msg: fmt.Sprintf(format, args...)}
	}
	modules := c.Modules
	if modules.Portfolio || modules.Projects || modules.Team || modules.References {
		return conflict("layers 与 modules.portfolio、projects、team、references 互斥")
	}
	for i := range c.Layers {
		mount := &c.Layers[i]
		defaults, ok := StandardLayer(mount.ID)
		if !ok {
			return conflict("未知 Layer %q", mount.ID)
		}
		if (mount.ID == "adr" && modules.Decisions) || (mount.ID == "archive" && modules.Archive) {
			return conflict("Layer %s 与已开启模块存在语义重叠", mount.ID)
		}
		if mount.Path == "" {
			mount.Path = defaults.Path
		}
		normalized, ok := repositoryPath(mount.Path)
		if !ok {
			return conflict("Layer %s 挂载路径 %q 必须位于仓库内", mount.ID, mount.Path)
		}
		mount.Path = normalized
		if mount.Title == "" {
			mount.Title = defaults.Title
		}
		for _, previous := range c.Layers[:i] {
			if previous.ID == mount.ID {
				return conflict("重复声明 Layer %s", mount.ID)
			}
			if previous.Path == mount.Path || strings.HasPrefix(previous.Path, mount.Path+"/") || strings.HasPrefix(mount.Path, previous.Path+"/") {
				return conflict("Layer %s 与 %s 的路径重叠", previous.ID, mount.ID)
			}
		}
		if c.Governance.DocsRoot == nil && strings.HasPrefix(mount.Path, "docs/") {
			root := "docs"
			c.Governance.DocsRoot = &root
		}
	}
	if root := c.DocsRoot(); root != "" {
		normalized, ok := repositoryPath(root)
		if !ok {
			return conflict("governance.docs_root %q 必须位于仓库内", root)
		}
		c.Governance.DocsRoot = &normalized
	}
	return nil
}

func repositoryPath(value string) (string, bool) {
	value = path.Clean(strings.ReplaceAll(value, `\`, "/"))
	return value, value != "." && value != ".." && !strings.HasPrefix(value, "../") &&
		!path.IsAbs(value) && !strings.ContainsAny(value, ":\x00")
}
