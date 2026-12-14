package layer

import (
	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
	"github.com/dsdashun/wsctl/internal/schema"
)

type CommandSpec struct {
	Use             string
	Short           string
	AllowedStatuses []string
	DefaultStatuses []string
	HasIDPrefix     bool
	HasDatePrefix   bool
}

type Layer interface {
	ID() string
	DefaultPath() string
	DefaultTitle() string
	Role() model.LayerRole
	SchemaID() string
	CommandSpec() CommandSpec
	Load(*config.Config, config.LayerMount, *schema.Set, *diag.Collector) ([]model.LayerDoc, []model.Decision)
	RenderIndexSection([]model.LayerDoc, []model.DriftNotice) string
}

type Registry struct{}
