package render

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/chartutil"
	"helm.sh/helm/v3/pkg/engine"
	k8syaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/kustomize/api/krusty"
	kusttypes "sigs.k8s.io/kustomize/api/types"
	"sigs.k8s.io/kustomize/kyaml/filesys"
	"sigs.k8s.io/yaml"

	"kubelens/pkg/diag"
	"kubelens/pkg/model"
)

type Kind string

const (
	KindYAML      Kind = "yaml"
	KindKustomize Kind = "kustomize"
	KindHelm      Kind = "helm"
	KindDirectory Kind = "directory"
)

type Request struct {
	Path        string
	ValuesFiles []string
}

type Result struct {
	Objects     []model.Object    `json:"objects" yaml:"objects"`
	Diagnostics []diag.Diagnostic `json:"diagnostics,omitempty" yaml:"diagnostics,omitempty"`
}

type ManifestBuild struct {
	Data       []byte
	SourcePath string
	RootPath   string
	generators kustomizationMetadata
}

var lookupPattern = regexp.MustCompile(`\blookup\b`)

func DetectKind(path string) (Kind, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}

	if !info.IsDir() {
		if isYAMLPath(path) {
			return KindYAML, nil
		}
		return "", fmt.Errorf("unsupported file input %q", path)
	}

	if exists(filepath.Join(path, "Chart.yaml")) {
		return KindHelm, nil
	}

	if _, ok := findKustomizationFile(path); ok {
		return KindKustomize, nil
	}

	return KindDirectory, nil
}

func RenderPath(ctx context.Context, req Request) (Result, error) {
	kind, err := DetectKind(req.Path)
	if err != nil {
		return Result{}, err
	}

	switch kind {
	case KindYAML:
		return RenderYAMLFile(req.Path)
	case KindKustomize:
		return RenderKustomize(ctx, req.Path)
	case KindHelm:
		return RenderHelmChart(ctx, req.Path, req.ValuesFiles)
	default:
		return Result{}, fmt.Errorf("path %q is not directly renderable", req.Path)
	}
}

func RenderYAMLFile(path string) (Result, error) {
	build, err := ReadYAMLBuild(path)
	if err != nil {
		return Result{}, err
	}

	objects, err := build.ParseObjects(model.Origin{
		Renderer:  string(KindYAML),
		RootPath:  build.RootPath,
		PhaseHint: 1,
	})
	if err != nil {
		return Result{}, err
	}

	model.StableSort(objects)
	return Result{Objects: objects}, nil
}

func RenderKustomize(_ context.Context, path string) (Result, error) {
	build, err := BuildKustomize(path)
	if err != nil {
		return Result{}, err
	}

	objects, err := build.ParseObjects(model.Origin{
		Renderer:  string(KindKustomize),
		RootPath:  build.RootPath,
		PhaseHint: 1,
	})
	if err != nil {
		return Result{}, err
	}

	model.StableSort(objects)
	return Result{Objects: objects}, nil
}

func ReadYAMLBuild(path string) (ManifestBuild, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return ManifestBuild{}, err
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		return ManifestBuild{}, err
	}

	return ManifestBuild{
		Data:       data,
		SourcePath: absPath,
		RootPath:   filepath.Dir(absPath),
	}, nil
}

func BuildKustomize(path string) (ManifestBuild, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return ManifestBuild{}, err
	}

	kustomizationPath, ok := findKustomizationFile(absPath)
	if !ok {
		return ManifestBuild{}, fmt.Errorf("no kustomization file found in %q", absPath)
	}

	generators, err := readGeneratorMetadata(kustomizationPath)
	if err != nil {
		return ManifestBuild{}, err
	}

	fs := filesys.MakeFsOnDisk()
	opts := krusty.MakeDefaultOptions()
	opts.LoadRestrictions = kusttypes.LoadRestrictionsNone
	k := krusty.MakeKustomizer(opts)
	resMap, err := k.Run(fs, absPath)
	if err != nil {
		return ManifestBuild{}, err
	}

	data, err := resMap.AsYaml()
	if err != nil {
		return ManifestBuild{}, err
	}

	return ManifestBuild{
		Data:       data,
		SourcePath: kustomizationPath,
		RootPath:   absPath,
		generators: generators,
	}, nil
}

func RenderHelmChart(_ context.Context, path string, valuesFiles []string) (Result, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return Result{}, err
	}

	chrt, err := loader.Load(absPath)
	if err != nil {
		return Result{}, err
	}

	vals, err := mergeHelmValues(absPath, valuesFiles)
	if err != nil {
		return Result{}, err
	}

	renderValues, err := chartutil.ToRenderValues(chrt, vals, chartutil.ReleaseOptions{
		Name:      chrt.Metadata.Name,
		Namespace: "default",
		IsInstall: true,
		Revision:  1,
	}, nil)
	if err != nil {
		return Result{}, err
	}

	rendered, err := engine.Render(chrt, renderValues)
	if err != nil {
		return Result{}, err
	}

	runtimeDependent := chartUsesLookup(chrt)
	objects := make([]model.Object, 0)

	templateNames := make([]string, 0, len(rendered))
	for name := range rendered {
		templateNames = append(templateNames, name)
	}
	sort.Strings(templateNames)

	for _, name := range templateNames {
		content := rendered[name]
		templatePath := filepath.Join(absPath, name)
		parsed, err := parseObjects([]byte(content), templatePath, func(docIndex int, raw map[string]any) model.Object {
			return baseObject(raw, model.SourceRef{
				Path:          templatePath,
				DocumentIndex: docIndex,
			}, model.Origin{
				Renderer:         string(KindHelm),
				RootPath:         absPath,
				TemplatePath:     templatePath,
				PhaseHint:        1,
				RuntimeDependent: runtimeDependent,
			})
		})
		if err != nil {
			return Result{}, err
		}
		objects = append(objects, parsed...)
	}

	for _, crdFile := range chrt.CRDObjects() {
		crdPath := filepath.Join(absPath, crdFile.Name)
		parsed, err := parseObjects(crdFile.File.Data, crdPath, func(docIndex int, raw map[string]any) model.Object {
			return baseObject(raw, model.SourceRef{
				Path:          crdPath,
				DocumentIndex: docIndex,
			}, model.Origin{
				Renderer:  string(KindHelm),
				RootPath:  absPath,
				PhaseHint: 0,
				Metadata: map[string]string{
					"helmCRD": "true",
				},
			})
		})
		if err != nil {
			return Result{}, err
		}
		objects = append(objects, parsed...)
	}

	result := Result{Objects: objects}
	if runtimeDependent {
		result.Diagnostics = append(result.Diagnostics, diag.Diagnostic{
			Code:     diag.CodeRuntimeDependentHelm,
			Severity: diag.Warning,
			Message:  fmt.Sprintf("chart %s uses Helm lookup and was marked runtime-dependent", absPath),
			Path:     absPath,
		})
	}

	model.StableSort(result.Objects)
	diag.StableSort(result.Diagnostics)
	return result, nil
}

func (build ManifestBuild) ParseObjects(origin model.Origin) ([]model.Object, error) {
	objects, err := parseObjects(build.Data, build.SourcePath, func(docIndex int, raw map[string]any) model.Object {
		return baseObject(raw, model.SourceRef{
			Path:          build.SourcePath,
			DocumentIndex: docIndex,
		}, origin)
	})
	if err != nil {
		return nil, err
	}
	for idx := range objects {
		attachGeneratorInfo(&objects[idx], build.generators)
	}
	return objects, nil
}

func parseObjects(data []byte, sourcePath string, makeObject func(docIndex int, raw map[string]any) model.Object) ([]model.Object, error) {
	decoder := k8syaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
	objects := make([]model.Object, 0)

	for docIndex := 0; ; docIndex++ {
		raw := map[string]any{}
		if err := decoder.Decode(&raw); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fmt.Errorf("parse %s: %w", sourcePath, err)
		}

		if len(raw) == 0 {
			continue
		}

		obj := makeObject(docIndex, raw)
		if err := populateObjectID(&obj); err != nil {
			return nil, fmt.Errorf("normalize %s document %d: %w", sourcePath, docIndex, err)
		}
		objects = append(objects, obj)
	}

	return objects, nil
}

func baseObject(raw map[string]any, source model.SourceRef, origin model.Origin) model.Object {
	return model.Object{
		Presence: model.PresenceDeclared,
		Source:   source,
		Origin:   origin,
		Raw:      raw,
	}
}

func populateObjectID(obj *model.Object) error {
	id, err := model.ExtractObjectID(obj.Raw)
	if err != nil {
		return err
	}
	obj.ID = id
	return nil
}

type generatorEntry struct {
	Kind                  string
	BaseName              string
	DisableNameSuffixHash bool
}

type kustomizationMetadata struct {
	Generators []generatorEntry
}

type kustomizationFile struct {
	GeneratorOptions struct {
		DisableNameSuffixHash bool `yaml:"disableNameSuffixHash"`
	} `yaml:"generatorOptions"`
	ConfigMapGenerator []struct {
		Name    string `yaml:"name"`
		Options struct {
			DisableNameSuffixHash bool `yaml:"disableNameSuffixHash"`
		} `yaml:"options"`
	} `yaml:"configMapGenerator"`
	SecretGenerator []struct {
		Name    string `yaml:"name"`
		Options struct {
			DisableNameSuffixHash bool `yaml:"disableNameSuffixHash"`
		} `yaml:"options"`
	} `yaml:"secretGenerator"`
}

func readGeneratorMetadata(kustomizationPath string) (kustomizationMetadata, error) {
	data, err := os.ReadFile(kustomizationPath)
	if err != nil {
		return kustomizationMetadata{}, err
	}

	var parsed kustomizationFile
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		return kustomizationMetadata{}, err
	}

	meta := kustomizationMetadata{}
	for _, entry := range parsed.ConfigMapGenerator {
		if entry.Name == "" {
			continue
		}
		disable := parsed.GeneratorOptions.DisableNameSuffixHash || entry.Options.DisableNameSuffixHash
		meta.Generators = append(meta.Generators, generatorEntry{
			Kind:                  "ConfigMap",
			BaseName:              entry.Name,
			DisableNameSuffixHash: disable,
		})
	}

	for _, entry := range parsed.SecretGenerator {
		if entry.Name == "" {
			continue
		}
		disable := parsed.GeneratorOptions.DisableNameSuffixHash || entry.Options.DisableNameSuffixHash
		meta.Generators = append(meta.Generators, generatorEntry{
			Kind:                  "Secret",
			BaseName:              entry.Name,
			DisableNameSuffixHash: disable,
		})
	}

	return meta, nil
}

func attachGeneratorInfo(obj *model.Object, meta kustomizationMetadata) {
	for _, entry := range meta.Generators {
		if obj.ID.Kind != entry.Kind {
			continue
		}
		if obj.ID.Name == entry.BaseName || strings.HasPrefix(obj.ID.Name, entry.BaseName+"-") {
			obj.Origin.Generated = &model.GeneratedNameInfo{
				BaseName:              entry.BaseName,
				DisableNameSuffixHash: entry.DisableNameSuffixHash,
			}
			return
		}
	}
}

func mergeHelmValues(chartPath string, valuesFiles []string) (map[string]any, error) {
	merged := map[string]any{}
	defaultValues := filepath.Join(chartPath, "values.yaml")
	if exists(defaultValues) {
		if err := mergeValuesFile(merged, defaultValues); err != nil {
			return nil, err
		}
	}

	for _, valueFile := range valuesFiles {
		resolved := valueFile
		if !filepath.IsAbs(resolved) {
			resolved = filepath.Join(chartPath, valueFile)
		}
		if err := mergeValuesFile(merged, resolved); err != nil {
			return nil, err
		}
	}

	return merged, nil
}

func mergeValuesFile(dest map[string]any, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	var values map[string]any
	if err := yaml.Unmarshal(data, &values); err != nil {
		return err
	}
	mergeMaps(dest, values)
	return nil
}

func mergeMaps(dest, src map[string]any) {
	for key, value := range src {
		srcMap, srcOK := value.(map[string]any)
		if !srcOK {
			dest[key] = value
			continue
		}

		destMap, destOK := dest[key].(map[string]any)
		if !destOK {
			destMap = map[string]any{}
			dest[key] = destMap
		}
		mergeMaps(destMap, srcMap)
	}
}

func chartUsesLookup(chrt *chart.Chart) bool {
	for _, tmpl := range chrt.Templates {
		if lookupPattern.Match(tmpl.Data) {
			return true
		}
	}
	return false
}

func findKustomizationFile(path string) (string, bool) {
	for _, name := range []string{"kustomization.yaml", "kustomization.yml", "Kustomization"} {
		candidate := filepath.Join(path, name)
		if exists(candidate) {
			return candidate, true
		}
	}
	return "", false
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func isYAMLPath(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".yaml" || ext == ".yml"
}
