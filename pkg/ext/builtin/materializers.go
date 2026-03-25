package builtin

import (
	"context"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
	"kubelens/pkg/render"
)

type YAMLMaterializer struct{}

func (YAMLMaterializer) Name() string {
	return string(render.KindYAML)
}

func (YAMLMaterializer) Describe() ext.Descriptor {
	return ext.Descriptor{
		Name:        string(render.KindYAML),
		Description: "Materializes plain YAML manifest targets.",
	}
}

func (YAMLMaterializer) Run(_ context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	return materializeTargets(snapshot, string(render.KindYAML), func(target ext.Target) ([]model.Object, []diag.Diagnostic, error) {
		result, err := render.RenderYAMLFile(target.Locator)
		if err != nil {
			return nil, nil, err
		}
		return result.Objects, result.Diagnostics, nil
	})
}

type KustomizeMaterializer struct{}

func (KustomizeMaterializer) Name() string {
	return string(render.KindKustomize)
}

func (KustomizeMaterializer) Describe() ext.Descriptor {
	return ext.Descriptor{
		Name:        string(render.KindKustomize),
		Description: "Materializes local Kustomize directory targets.",
	}
}

func (KustomizeMaterializer) Run(ctx context.Context, snapshot kernel.Snapshot, _ ext.AnalyzeOptions) (kernel.Fragment, error) {
	return materializeTargets(snapshot, string(render.KindKustomize), func(target ext.Target) ([]model.Object, []diag.Diagnostic, error) {
		result, err := render.RenderKustomize(ctx, target.Locator)
		if err != nil {
			return nil, nil, err
		}
		return result.Objects, result.Diagnostics, nil
	})
}

type HelmMaterializer struct{}

func (HelmMaterializer) Name() string {
	return string(render.KindHelm)
}

func (HelmMaterializer) Describe() ext.Descriptor {
	return ext.Descriptor{
		Name:        string(render.KindHelm),
		Description: "Materializes local Helm chart targets.",
	}
}

func (HelmMaterializer) Run(ctx context.Context, snapshot kernel.Snapshot, opts ext.AnalyzeOptions) (kernel.Fragment, error) {
	return materializeTargets(snapshot, string(render.KindHelm), func(target ext.Target) ([]model.Object, []diag.Diagnostic, error) {
		result, err := render.RenderHelmChart(ctx, target.Locator, opts.HelmValuesFiles)
		if err != nil {
			return nil, nil, err
		}
		return result.Objects, result.Diagnostics, nil
	})
}

func supportsPathTarget(target ext.Target, materializer string) bool {
	if target.Type != ext.TargetTypePath {
		return false
	}
	if target.PreferredMaterializer != "" {
		return target.PreferredMaterializer == materializer
	}
	return preferredMaterializerForPath(target.Locator) == materializer
}

func annotateMaterializedObjects(target ext.Target, objects []model.Object) {
	for idx := range objects {
		objects[idx].Presence = model.PresenceDeclared
		if target.SourceObjectKey != "" {
			objects[idx].Origin.SourceObjectKey = target.SourceObjectKey
		}
		objects[idx].Origin.SourceTargetKey = target.Key()
	}
}

func materializeTargets(snapshot kernel.Snapshot, materializer string, renderFunc func(ext.Target) ([]model.Object, []diag.Diagnostic, error)) (kernel.Fragment, error) {
	targets := ext.TargetsFromSubjects(snapshot.Subjects)
	fragment := kernel.Fragment{
		Subjects:        make([]kernel.Subject, 0),
		PlanConstraints: make([]kernel.PlanConstraint, 0),
		Diagnostics:     make([]diag.Diagnostic, 0),
	}
	for _, target := range targets {
		if !supportsPathTarget(target, materializer) {
			continue
		}
		objects, diagnostics, err := renderFunc(target)
		for _, item := range diagnostics {
			fragment.Diagnostics = append(fragment.Diagnostics, item)
		}
		if err != nil {
			if target.Metadata["required"] == "true" {
				return kernel.Fragment{}, err
			}
			fragment.Diagnostics = append(fragment.Diagnostics, diag.Diagnostic{
				Code:     diag.CodeRenderFailure,
				Severity: diag.Warning,
				Message:  "failed to materialize " + target.Locator + ": " + err.Error(),
				Path:     target.Locator,
			})
			continue
		}
		annotateMaterializedObjects(target, objects)
		for _, obj := range objects {
			fragment.Subjects = append(fragment.Subjects, ext.MustObjectSubject(obj))
			fragment.PlanConstraints = append(fragment.PlanConstraints, ext.PlanConstraintsFromObject(obj)...)
		}
	}
	kernel.StableSortPlanConstraints(fragment.PlanConstraints)
	return fragment, nil
}
