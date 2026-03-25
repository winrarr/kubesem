package builtin

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"

	"github.com/drone/envsubst/v2"
	envparse "github.com/drone/envsubst/v2/parse"
	k8syaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/yaml"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
	"kubelens/pkg/render"
)

const (
	fluxManagedMaterializer    = "builtin.flux-kustomization-materializer"
	fluxSubstituteDisableKey   = "kustomize.toolkit.fluxcd.io/substitute"
	fluxSubstituteDisableValue = "disabled"
)

var fluxSubstituteVarPattern = regexp.MustCompile(`^[_[:alpha:]][_[:alpha:][:digit:]]*$`)

type FluxKustomizationMaterializer struct{}

func (FluxKustomizationMaterializer) Name() string {
	return fluxManagedMaterializer
}

func (FluxKustomizationMaterializer) Describe() ext.Descriptor {
	return ext.Descriptor{
		Name:        fluxManagedMaterializer,
		Description: "Materializes Flux Kustomization targets with postBuild substitution semantics.",
	}
}

func (FluxKustomizationMaterializer) Run(ctx context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	objectsByKey := make(map[string]model.Object)
	for _, obj := range ext.ObjectsFromSubjects(snapshot.Subjects) {
		objectsByKey[obj.Key()] = obj
	}

	return materializeTargets(snapshot, fluxManagedMaterializer, func(target ext.Target) ([]model.Object, []diag.Diagnostic, error) {
		owner, ok := objectsByKey[target.SourceObjectKey]
		if !ok || !isFluxKustomization(owner.ID) {
			return nil, []diag.Diagnostic{{
				Code:     diag.CodeUnresolvedSource,
				Severity: diag.Warning,
				Message:  fmt.Sprintf("Flux-managed target %s no longer has a resolvable owning Kustomization", target.Locator),
				Path:     target.Locator,
			}}, nil
		}

		build, err := fluxBuildManifest(ctx, target)
		if err != nil {
			return nil, nil, err
		}

		vars, diagnostics, ready, err := fluxPostBuildVariables(owner, objectsByKey)
		if err != nil {
			return nil, diagnostics, err
		}
		if !ready {
			return nil, diagnostics, nil
		}

		data, substitutionDiagnostics, err := substituteFluxPostBuild(build.Data, owner, target, vars)
		diagnostics = append(diagnostics, substitutionDiagnostics...)
		if err != nil {
			return nil, diagnostics, err
		}

		build.Data = data
		objects, err := build.ParseObjects(model.Origin{
			Renderer:  FluxKustomizationExtension{}.Name(),
			RootPath:  build.RootPath,
			PhaseHint: 1,
		})
		if err != nil {
			return nil, diagnostics, err
		}
		return objects, diagnostics, nil
	})
}

func fluxBuildManifest(ctx context.Context, target ext.Target) (render.ManifestBuild, error) {
	kind, err := render.DetectKind(target.Locator)
	if err != nil {
		return render.ManifestBuild{}, err
	}

	switch kind {
	case render.KindYAML:
		return render.ReadYAMLBuild(target.Locator)
	case render.KindKustomize:
		return render.BuildKustomize(target.Locator)
	case render.KindHelm:
		return render.ManifestBuild{}, fmt.Errorf("Flux Kustomization target %q resolves to a Helm chart root, which is not directly renderable by the Flux postBuild materializer", target.Locator)
	default:
		return render.ManifestBuild{}, fmt.Errorf("Flux Kustomization target %q is not directly renderable", target.Locator)
	}
}

func fluxPostBuildVariables(owner model.Object, objectsByKey map[string]model.Object) (map[string]string, []diag.Diagnostic, bool, error) {
	vars := map[string]string{}
	diagnostics := make([]diag.Diagnostic, 0)

	for _, ref := range fluxPostBuildRefs(owner) {
		target, ok := objectsByKey[ref.Target.Key()]
		if !ok {
			if ref.Optional {
				continue
			}
			return nil, diagnostics, false, nil
		}
		if target.Origin.SourceObjectKey == owner.Key() {
			if ref.Optional {
				continue
			}
			diagnostics = append(diagnostics, diag.Diagnostic{
				Code:       diag.CodeUnresolvedReference,
				Severity:   diag.Warning,
				Message:    fmt.Sprintf("%s references %s via spec.postBuild.substituteFrom, but that object is managed by the same Flux Kustomization and is not available during substitution", owner.ID.ShortRef(), target.ID.ShortRef()),
				SubjectIDs: []string{owner.Key()},
				Details: map[string]string{
					"fieldPath": "spec.postBuild.substituteFrom",
					"target":    target.Key(),
				},
			})
			return nil, diagnostics, false, nil
		}

		sourceVars, err := fluxVariablesFromObject(target)
		if err != nil {
			return nil, diagnostics, false, err
		}
		for key, value := range sourceVars {
			if err := validateFluxSubstituteVar(key); err != nil {
				return nil, diagnostics, false, err
			}
			vars[key] = value
		}
	}

	for key, value := range fluxInlineSubstitute(owner) {
		if err := validateFluxSubstituteVar(key); err != nil {
			return nil, diagnostics, false, err
		}
		vars[key] = stripFluxSubstituteValue(value)
	}

	return vars, diagnostics, true, nil
}

func fluxPostBuildRefs(obj model.Object) []fluxReference {
	all := fluxConfigRefs(obj)
	refs := make([]fluxReference, 0, len(all))
	for _, ref := range all {
		if ref.ReasonCode == "flux-postbuild-substitute-from" {
			refs = append(refs, ref)
		}
	}
	return refs
}

func fluxInlineSubstitute(obj model.Object) map[string]string {
	spec, _ := obj.Raw["spec"].(map[string]any)
	postBuild, _ := spec["postBuild"].(map[string]any)
	rawValues, _ := postBuild["substitute"].(map[string]any)
	if len(rawValues) == 0 {
		return nil
	}

	values := make(map[string]string, len(rawValues))
	for key, raw := range rawValues {
		value, _ := raw.(string)
		values[key] = value
	}
	return values
}

func fluxVariablesFromObject(obj model.Object) (map[string]string, error) {
	switch obj.ID.Kind {
	case "ConfigMap":
		return fluxConfigMapVariables(obj.Raw), nil
	case "Secret":
		return fluxSecretVariables(obj.Raw)
	default:
		return nil, fmt.Errorf("unsupported Flux postBuild source kind %s", obj.ID.Kind)
	}
}

func fluxConfigMapVariables(raw map[string]any) map[string]string {
	vars := make(map[string]string)
	data, _ := raw["data"].(map[string]any)
	for key, value := range data {
		text, _ := value.(string)
		vars[key] = stripFluxSubstituteValue(text)
	}
	return vars
}

func fluxSecretVariables(raw map[string]any) (map[string]string, error) {
	vars := make(map[string]string)

	data, _ := raw["data"].(map[string]any)
	for key, value := range data {
		encoded, _ := value.(string)
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, fmt.Errorf("decode Secret data key %q: %w", key, err)
		}
		vars[key] = stripFluxSubstituteValue(string(decoded))
	}

	stringData, _ := raw["stringData"].(map[string]any)
	for key, value := range stringData {
		text, _ := value.(string)
		vars[key] = stripFluxSubstituteValue(text)
	}

	return vars, nil
}

func stripFluxSubstituteValue(value string) string {
	return strings.ReplaceAll(value, "\n", "")
}

func validateFluxSubstituteVar(name string) error {
	if fluxSubstituteVarPattern.MatchString(name) {
		return nil
	}
	return fmt.Errorf("Flux postBuild variable %q is invalid, expected %s", name, fluxSubstituteVarPattern.String())
}

func substituteFluxPostBuild(data []byte, owner model.Object, target ext.Target, vars map[string]string) ([]byte, []diag.Diagnostic, error) {
	reader := k8syaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(data)))
	var rendered bytes.Buffer
	diagnostics := make([]diag.Diagnostic, 0)
	docIndex := 0

	for {
		doc, err := reader.Read()
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, diagnostics, fmt.Errorf("read %s: %w", target.Locator, err)
		}

		trimmed := bytes.TrimSpace(doc)
		if len(trimmed) == 0 {
			continue
		}

		disabled, err := fluxSubstitutionDisabled(trimmed)
		if err != nil {
			return nil, diagnostics, fmt.Errorf("inspect substitution metadata for %s document %d: %w", target.Locator, docIndex, err)
		}

		usedVars, err := fluxInspectVariables(trimmed)
		if err != nil {
			return nil, diagnostics, fmt.Errorf("inspect postBuild variables for %s document %d: %w", target.Locator, docIndex, err)
		}
		if !disabled {
			diagnostics = append(diagnostics, fluxMissingVariableDiagnostics(owner, target, usedVars, vars)...)
		}

		finalDoc := trimmed
		if !disabled && len(vars) > 0 {
			substituted, err := envsubst.Eval(string(trimmed), func(name string) string {
				return vars[name]
			})
			if err != nil {
				return nil, diagnostics, fmt.Errorf("substitute %s document %d: %w", target.Locator, docIndex, err)
			}
			finalDoc = []byte(substituted)
		}

		if rendered.Len() > 0 {
			rendered.WriteString("---\n")
		}
		rendered.Write(finalDoc)
		rendered.WriteByte('\n')
		docIndex++
	}

	return rendered.Bytes(), diagnostics, nil
}

func fluxSubstitutionDisabled(doc []byte) (bool, error) {
	raw := map[string]any{}
	if err := yaml.Unmarshal(doc, &raw); err != nil {
		return false, err
	}

	metadata, _ := raw["metadata"].(map[string]any)
	labels, _ := metadata["labels"].(map[string]any)
	annotations, _ := metadata["annotations"].(map[string]any)
	return nestedStringMapValue(labels, fluxSubstituteDisableKey) == fluxSubstituteDisableValue ||
		nestedStringMapValue(annotations, fluxSubstituteDisableKey) == fluxSubstituteDisableValue, nil
}

func nestedStringMapValue(items map[string]any, key string) string {
	if items == nil {
		return ""
	}
	value, _ := items[key].(string)
	return value
}

func fluxInspectVariables(data []byte) (map[string]string, error) {
	template, err := envparse.Parse(string(data))
	if err != nil {
		return nil, err
	}

	vars := make(map[string]string)
	fluxTraverseTemplateVariables(template.Root, vars)
	return vars, nil
}

func fluxTraverseTemplateVariables(node envparse.Node, vars map[string]string) {
	switch value := node.(type) {
	case *envparse.ListNode:
		for _, child := range value.Nodes {
			fluxTraverseTemplateVariables(child, vars)
		}
	case *envparse.FuncNode:
		if _, exists := vars[value.Param]; exists {
			return
		}
		var builder strings.Builder
		for _, arg := range value.Args {
			switch item := arg.(type) {
			case *envparse.FuncNode:
				builder.WriteString("${")
				builder.WriteString(item.Param)
				builder.WriteString("}")
			case *envparse.TextNode:
				builder.WriteString(item.Value)
			}
		}
		vars[value.Param] = builder.String()
	}
}

func fluxMissingVariableDiagnostics(owner model.Object, target ext.Target, usedVars map[string]string, vars map[string]string) []diag.Diagnostic {
	if len(usedVars) == 0 {
		return nil
	}

	if len(vars) == 0 {
		names := make([]string, 0, len(usedVars))
		for name := range usedVars {
			names = append(names, name)
		}
		sort.Strings(names)
		return []diag.Diagnostic{{
			Code:       diag.CodeMissingSubstitutionVar,
			Severity:   diag.Warning,
			Message:    fmt.Sprintf("%s uses Flux postBuild variables %s, but no substitution values were loaded; Flux leaves those placeholders unchanged until at least one value is available", owner.ID.ShortRef(), strings.Join(names, ", ")),
			SubjectIDs: []string{owner.Key()},
			Path:       target.Locator,
			Details: map[string]string{
				"fieldPath": "spec.postBuild",
				"variables": strings.Join(names, ","),
			},
		}}
	}

	diagnostics := make([]diag.Diagnostic, 0)
	for name, defaultValue := range usedVars {
		if defaultValue != "" {
			continue
		}
		if _, ok := vars[name]; ok {
			continue
		}
		diagnostics = append(diagnostics, diag.Diagnostic{
			Code:       diag.CodeMissingSubstitutionVar,
			Severity:   diag.Warning,
			Message:    fmt.Sprintf("%s references Flux postBuild variable %q, but no value was loaded for it; Flux will substitute an empty string", owner.ID.ShortRef(), name),
			SubjectIDs: []string{owner.Key()},
			Path:       target.Locator,
			Details: map[string]string{
				"fieldPath": "spec.postBuild",
				"variable":  name,
			},
		})
	}
	diag.StableSort(diagnostics)
	return diagnostics
}
