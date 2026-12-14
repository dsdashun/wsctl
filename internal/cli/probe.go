package cli

import (
	"os"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
)

func extractRootFlag(args []string) string {
	var root string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if arg == "--root" {
			if i+1 < len(args) {
				root = args[i+1]
				i++
			}
			continue
		}
		if strings.HasPrefix(arg, "--root=") {
			root = strings.TrimPrefix(arg, "--root=")
		}
	}
	return root
}

func probeConfig(args []string, cliVersion string) *config.Config {
	rootDir := extractRootFlag(args)
	if rootDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil
		}
		found, err := config.FindRoot(wd)
		if err != nil {
			return nil
		}
		rootDir = found
	}
	cfg, err := config.Load(rootDir, cliVersion)
	if err != nil {
		return nil
	}
	return cfg
}
