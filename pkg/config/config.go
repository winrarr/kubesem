package config

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"sigs.k8s.io/yaml"

	"kubelens/pkg/ext"
	"kubelens/pkg/ext/builtin"
)

type AnalyzerConfig struct {
	IncludeBuiltins   *bool                    `json:"includeBuiltins,omitempty" yaml:"includeBuiltins,omitempty"`
	ExternalAnalyzers []ExternalAnalyzerConfig `json:"externalAnalyzers,omitempty" yaml:"externalAnalyzers,omitempty"`
}

type ExternalAnalyzerConfig struct {
	Command []string `json:"command" yaml:"command"`
}

func RegistryFromPath(ctx context.Context, path string) (*ext.Registry, error) {
	if path == "" {
		return builtin.DefaultRegistry(), nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg AnalyzerConfig
	if err := yaml.UnmarshalStrict(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse analyzer config %s: %w", path, err)
	}

	return RegistryFromConfig(ctx, cfg, filepath.Dir(path))
}

func RegistryFromConfig(ctx context.Context, cfg AnalyzerConfig, baseDir string) (*ext.Registry, error) {
	var registry *ext.Registry
	if cfg.IncludeBuiltins == nil || *cfg.IncludeBuiltins {
		registry = builtin.DefaultRegistry()
	} else {
		registry = ext.NewRegistry()
	}

	for _, analyzerCfg := range cfg.ExternalAnalyzers {
		command, err := resolveAnalyzerCommand(baseDir, analyzerCfg.Command)
		if err != nil {
			return nil, err
		}
		analyzer, err := ext.NewCommandAnalyzer(ctx, command...)
		if err != nil {
			return nil, err
		}
		registry.Register(analyzer)
	}

	return registry, nil
}

func resolveAnalyzerCommand(baseDir string, command []string) ([]string, error) {
	if len(command) == 0 {
		return nil, fmt.Errorf("external analyzer command cannot be empty")
	}
	resolved := append([]string(nil), command...)
	if filepath.IsAbs(resolved[0]) || !strings.ContainsRune(resolved[0], filepath.Separator) && !strings.ContainsRune(resolved[0], '/') {
		return resolved, nil
	}
	resolved[0] = filepath.Clean(filepath.Join(baseDir, resolved[0]))
	return resolved, nil
}
