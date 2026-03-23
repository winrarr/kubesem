package builtin

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"kubelens/pkg/ext"
	"kubelens/pkg/kernel"
	"kubelens/pkg/render"
)

type FilesystemDiscovery struct{}

func (FilesystemDiscovery) Name() string {
	return "builtin.filesystem"
}

func (FilesystemDiscovery) Describe() ext.Descriptor {
	return ext.Descriptor{
		Name:        "builtin.filesystem",
		Description: "Discovers renderable local filesystem inputs.",
	}
}

func (FilesystemDiscovery) Run(_ context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	input := snapshot.InputPath
	kind, err := render.DetectKind(input)
	if err != nil {
		return kernel.Fragment{}, err
	}

	if kind != render.KindDirectory {
		return kernel.Fragment{
			Subjects: []kernel.Subject{ext.MustTargetSubject(newPathTarget(input, string(kind), "builtin.filesystem", "", map[string]string{
				"required": "true",
			}))},
		}, nil
	}

	targets, err := discoverFilesystemTargets(input)
	if err != nil {
		return kernel.Fragment{}, err
	}
	subjects := make([]kernel.Subject, 0, len(targets))
	for _, target := range targets {
		subjects = append(subjects, ext.MustTargetSubject(target))
	}
	return kernel.Fragment{
		Subjects: subjects,
	}, nil
}

func discoverFilesystemTargets(root string) ([]ext.Target, error) {
	targets := make([]ext.Target, 0)
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".git") {
				return filepath.SkipDir
			}
			if path != root {
				if isChartRoot(path) {
					targets = append(targets, newPathTarget(path, string(render.KindHelm), "builtin.filesystem", "", nil))
					return filepath.SkipDir
				}
				if isKustomizeRoot(path) {
					targets = append(targets, newPathTarget(path, string(render.KindKustomize), "builtin.filesystem", "", nil))
					return filepath.SkipDir
				}
			}
			return nil
		}

		if isYAML(path) {
			targets = append(targets, newPathTarget(path, string(render.KindYAML), "builtin.filesystem", "", nil))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	ext.StableSortTargets(targets)
	return targets, nil
}

func newPathTarget(path, preferred, sourceExtension, sourceObjectKey string, metadata map[string]string) ext.Target {
	return ext.Target{
		Type:                  ext.TargetTypePath,
		Locator:               filepath.Clean(path),
		PreferredMaterializer: preferred,
		SourceExtension:       sourceExtension,
		SourceObjectKey:       sourceObjectKey,
		Metadata:              metadata,
	}
}

func preferredMaterializerForPath(path string) string {
	kind, err := render.DetectKind(path)
	if err != nil || kind == render.KindDirectory {
		return ""
	}
	return string(kind)
}

func isChartRoot(path string) bool {
	info, err := os.Stat(filepath.Join(path, "Chart.yaml"))
	return err == nil && !info.IsDir()
}

func isKustomizeRoot(path string) bool {
	for _, name := range []string{"kustomization.yaml", "kustomization.yml", "Kustomization"} {
		info, err := os.Stat(filepath.Join(path, name))
		if err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func isYAML(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".yaml" || ext == ".yml"
}
