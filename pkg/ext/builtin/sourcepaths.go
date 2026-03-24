package builtin

import (
	"fmt"
	"path/filepath"
	"strings"

	"kubelens/pkg/ext"
	"kubelens/pkg/render"
)

func sourceTargetsForBoundPath(artifactRoot, sourcePath, sourceExtension, sourceObjectKey string, metadata map[string]string) ([]ext.Target, error) {
	targetPath, err := resolveBoundSourcePath(artifactRoot, sourcePath)
	if err != nil {
		return nil, err
	}

	kind, err := render.DetectKind(targetPath)
	if err != nil {
		return nil, err
	}
	if kind != render.KindDirectory {
		return []ext.Target{newPathTarget(targetPath, string(kind), sourceExtension, sourceObjectKey, cloneStringMap(metadata))}, nil
	}

	targets, err := discoverFilesystemTargets(targetPath)
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("no renderable inputs found in %q", targetPath)
	}

	for idx := range targets {
		targets[idx].SourceExtension = sourceExtension
		targets[idx].SourceObjectKey = sourceObjectKey
		if len(metadata) > 0 {
			targets[idx].Metadata = cloneStringMap(metadata)
		}
	}
	return targets, nil
}

func resolveBoundSourcePath(artifactRoot, sourcePath string) (string, error) {
	cleanRoot := filepath.Clean(artifactRoot)
	if sourcePath == "" || sourcePath == "." {
		return cleanRoot, nil
	}

	targetPath := filepath.Clean(filepath.Join(cleanRoot, sourcePath))
	relative, err := filepath.Rel(cleanRoot, targetPath)
	if err != nil {
		return "", err
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes artifact root %q", sourcePath, cleanRoot)
	}
	return targetPath, nil
}

func cloneStringMap(items map[string]string) map[string]string {
	if len(items) == 0 {
		return nil
	}
	cloned := make(map[string]string, len(items))
	for key, value := range items {
		cloned[key] = value
	}
	return cloned
}
