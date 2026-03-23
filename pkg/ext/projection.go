package ext

import (
	"encoding/json"
	"fmt"

	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

func SubjectFromTarget(target Target) kernel.Subject {
	body := map[string]any{
		"type":                  target.Type,
		"locator":               target.Locator,
		"preferredMaterializer": target.PreferredMaterializer,
		"sourceExtension":       target.SourceExtension,
		"sourceObjectKey":       target.SourceObjectKey,
	}
	if len(target.Metadata) > 0 {
		body["metadata"] = cloneStringMap(target.Metadata)
	}

	return kernel.Subject{
		ID:          "target:" + target.Key(),
		AssertionID: targetAssertionID(target),
		Kind:        SubjectKindAnalysisTargetPath,
		Title:       target.Locator,
		Body:        body,
		Provenance:  kernel.Provenance{Analyzer: target.SourceExtension},
	}
}

func TargetFromSubject(subject kernel.Subject) (Target, bool) {
	if subject.Kind != SubjectKindAnalysisTargetPath {
		return Target{}, false
	}

	target := Target{
		AssertionID:           kernel.SubjectAssertionID(subject),
		Type:                  bodyString(subject.Body, "type"),
		Locator:               bodyString(subject.Body, "locator"),
		PreferredMaterializer: bodyString(subject.Body, "preferredMaterializer"),
		SourceExtension:       bodyString(subject.Body, "sourceExtension"),
		SourceObjectKey:       bodyString(subject.Body, "sourceObjectKey"),
		Metadata:              bodyStringMap(subject.Body, "metadata"),
	}
	if target.Type == "" || target.Locator == "" {
		return Target{}, false
	}
	return target, true
}

func TargetsFromSubjects(subjects []kernel.Subject) []Target {
	targets := make([]Target, 0)
	for _, subject := range subjects {
		target, ok := TargetFromSubject(subject)
		if !ok {
			continue
		}
		targets = append(targets, target)
	}
	StableSortTargets(targets)
	return targets
}

func SubjectFromObject(obj model.Object) kernel.Subject {
	body := map[string]any{
		"group":     obj.ID.Group,
		"version":   obj.ID.Version,
		"kind":      obj.ID.Kind,
		"namespace": obj.ID.Namespace,
		"name":      obj.ID.Name,
		"source": map[string]any{
			"path":          obj.Source.Path,
			"documentIndex": obj.Source.DocumentIndex,
		},
		"origin": map[string]any{
			"renderer":         obj.Origin.Renderer,
			"rootPath":         obj.Origin.RootPath,
			"templatePath":     obj.Origin.TemplatePath,
			"phaseHint":        obj.Origin.PhaseHint,
			"runtimeDependent": obj.Origin.RuntimeDependent,
			"sourceTargetKey":  obj.Origin.SourceTargetKey,
			"sourceObjectKey":  obj.Origin.SourceObjectKey,
			"metadata":         cloneStringMap(obj.Origin.Metadata),
		},
		"raw": obj.Raw,
	}
	if obj.Origin.Generated != nil {
		body["origin"].(map[string]any)["generated"] = map[string]any{
			"baseName":              obj.Origin.Generated.BaseName,
			"disableNameSuffixHash": obj.Origin.Generated.DisableNameSuffixHash,
		}
	}

	return kernel.Subject{
		ID:              obj.Key(),
		AssertionID:     objectAssertionID(obj),
		Kind:            SubjectKindKubernetesObject,
		Presence:        string(obj.EffectivePresence()),
		PlanParticipant: obj.IsDeclared(),
		Title:           obj.ID.ShortRef(),
		Body:            body,
		Provenance: kernel.Provenance{
			Analyzer: obj.Origin.Renderer,
			Parents:  compactParents(obj.Origin.SourceTargetKey, obj.Origin.SourceObjectKey),
		},
	}
}

func ObjectFromSubject(subject kernel.Subject) (model.Object, bool) {
	if subject.Kind != SubjectKindKubernetesObject {
		return model.Object{}, false
	}

	sourceBody, _ := subject.Body["source"].(map[string]any)
	originBody, _ := subject.Body["origin"].(map[string]any)
	id := model.ObjectID{
		Group:     bodyString(subject.Body, "group"),
		Version:   bodyString(subject.Body, "version"),
		Kind:      bodyString(subject.Body, "kind"),
		Namespace: bodyString(subject.Body, "namespace"),
		Name:      bodyString(subject.Body, "name"),
	}
	if id.Version == "" || id.Kind == "" || id.Name == "" {
		return model.Object{}, false
	}

	obj := model.Object{
		AssertionID: kernel.SubjectAssertionID(subject),
		Presence:    model.Presence(subject.Presence),
		ID:          id,
		Source: model.SourceRef{
			Path:          bodyString(sourceBody, "path"),
			DocumentIndex: bodyInt(sourceBody, "documentIndex"),
		},
		Origin: model.Origin{
			Renderer:         bodyString(originBody, "renderer"),
			RootPath:         bodyString(originBody, "rootPath"),
			TemplatePath:     bodyString(originBody, "templatePath"),
			PhaseHint:        bodyInt(originBody, "phaseHint"),
			RuntimeDependent: bodyBool(originBody, "runtimeDependent"),
			SourceTargetKey:  bodyString(originBody, "sourceTargetKey"),
			SourceObjectKey:  bodyString(originBody, "sourceObjectKey"),
			Metadata:         bodyStringMap(originBody, "metadata"),
		},
		Raw: bodyMap(subject.Body, "raw"),
	}

	generatedBody, _ := originBody["generated"].(map[string]any)
	if len(generatedBody) > 0 {
		obj.Origin.Generated = &model.GeneratedNameInfo{
			BaseName:              bodyString(generatedBody, "baseName"),
			DisableNameSuffixHash: bodyBool(generatedBody, "disableNameSuffixHash"),
		}
	}

	return obj, true
}

func ObjectsFromSubjects(subjects []kernel.Subject) []model.Object {
	objects := make([]model.Object, 0)
	for _, subject := range subjects {
		obj, ok := ObjectFromSubject(subject)
		if !ok {
			continue
		}
		objects = append(objects, obj)
	}
	model.StableSort(objects)
	return objects
}

func RelationFromEdge(edge graph.Edge) kernel.Relation {
	body := map[string]any{
		"reasonCode":      edge.ReasonCode,
		"explanation":     edge.Explanation,
		"sourceFieldPath": edge.SourceFieldPath,
		"certainty":       string(edge.Certainty),
		"contributor":     edge.Contributor,
		"planDependency":  true,
	}
	return kernel.Relation{
		From: kernel.SubjectRef{
			ID:          edge.From,
			AssertionID: edge.FromAssertionID,
		},
		To: kernel.SubjectRef{
			ID:          edge.To,
			AssertionID: edge.ToAssertionID,
		},
		Kind:  string(edge.Kind),
		Title: edge.Explanation,
		Body:  body,
		Provenance: kernel.Provenance{
			Analyzer: edge.Contributor,
		},
	}
}

func EdgeFromRelation(relation kernel.Relation) (graph.Edge, bool) {
	kind := graph.EdgeKind(relation.Kind)
	switch kind {
	case graph.ApplyBefore, graph.WaitFor, graph.References, graph.UncertainDependency:
	default:
		return graph.Edge{}, false
	}

	certainty := model.Certainty(bodyString(relation.Body, "certainty"))
	if certainty == "" {
		certainty = model.Unknown
	}

	return graph.Edge{
		From:            relation.From.ID,
		FromAssertionID: relation.From.AssertionID,
		To:              relation.To.ID,
		ToAssertionID:   relation.To.AssertionID,
		Kind:            kind,
		ReasonCode:      bodyString(relation.Body, "reasonCode"),
		Explanation:     bodyString(relation.Body, "explanation"),
		SourceFieldPath: bodyString(relation.Body, "sourceFieldPath"),
		Certainty:       certainty,
		Contributor:     bodyString(relation.Body, "contributor"),
	}, true
}

func EdgesFromRelations(relations []kernel.Relation) []graph.Edge {
	edges := make([]graph.Edge, 0)
	for _, relation := range relations {
		edge, ok := EdgeFromRelation(relation)
		if !ok {
			continue
		}
		edges = append(edges, edge)
	}
	return edges
}

func HintPayloadString(hint Hint, key string) string {
	if hint.Payload == nil {
		return ""
	}
	return bodyString(hint.Payload, key)
}

func PlanConstraintsFromObject(obj model.Object) []kernel.PlanConstraint {
	assertionKey := objectAssertionKey(obj)
	provenance := kernel.Provenance{
		Analyzer: obj.Origin.Renderer,
		Parents:  compactParents(assertionKey, obj.Origin.SourceTargetKey, obj.Origin.SourceObjectKey),
	}

	constraints := make([]kernel.PlanConstraint, 0, 2)
	if obj.Origin.PhaseHint > 0 {
		constraints = append(constraints, kernel.PlanConstraint{
			Kind: kernel.PlanConstraintMinPhase,
			Subjects: []kernel.SubjectRef{{
				ID:          obj.Key(),
				AssertionID: objectAssertionID(obj),
			}},
			Title: fmt.Sprintf("%s should not be scheduled before phase %d", obj.ID.ShortRef(), obj.Origin.PhaseHint),
			Body: map[string]any{
				"minPhase": obj.Origin.PhaseHint,
			},
			Provenance: provenance,
		})
	}
	if !obj.IsDeclared() {
		constraints = append(constraints, kernel.PlanConstraint{
			Kind: kernel.PlanConstraintExclude,
			Subjects: []kernel.SubjectRef{{
				ID:          obj.Key(),
				AssertionID: objectAssertionID(obj),
			}},
			Title:      fmt.Sprintf("%s is modeled for semantics but should not appear in the apply plan", obj.ID.ShortRef()),
			Provenance: provenance,
		})
	}
	return constraints
}

func compactParents(values ...string) []string {
	parents := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		parents = append(parents, value)
	}
	return parents
}

func cloneStringMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	cloned := make(map[string]string, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

func bodyString(body map[string]any, key string) string {
	if body == nil {
		return ""
	}
	value, _ := body[key].(string)
	return value
}

func bodyInt(body map[string]any, key string) int {
	if body == nil {
		return 0
	}
	switch value := body[key].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	default:
		return 0
	}
}

func bodyBool(body map[string]any, key string) bool {
	if body == nil {
		return false
	}
	value, _ := body[key].(bool)
	return value
}

func bodyMap(body map[string]any, key string) map[string]any {
	if body == nil {
		return nil
	}
	value, _ := body[key].(map[string]any)
	return value
}

func bodyStringMap(body map[string]any, key string) map[string]string {
	if body == nil {
		return nil
	}
	switch value := body[key].(type) {
	case map[string]string:
		return cloneStringMap(value)
	case map[string]any:
		out := make(map[string]string, len(value))
		for itemKey, itemValue := range value {
			text, ok := itemValue.(string)
			if !ok {
				continue
			}
			out[itemKey] = text
		}
		if len(out) == 0 {
			return nil
		}
		return out
	default:
		return nil
	}
}

func MustTargetSubject(target Target) kernel.Subject {
	return SubjectFromTarget(target)
}

func MustObjectSubject(obj model.Object) kernel.Subject {
	return SubjectFromObject(obj)
}

func ObjectAssertionKey(obj model.Object) string {
	return objectAssertionKey(obj)
}

func MustRelation(edge graph.Edge) kernel.Relation {
	return RelationFromEdge(edge)
}

func SubjectDebugString(subject kernel.Subject) string {
	return fmt.Sprintf("%s:%s", subject.Kind, subject.ID)
}

func objectAssertionID(obj model.Object) string {
	if obj.AssertionID != "" {
		return obj.AssertionID
	}
	payload := map[string]any{
		"presence":        obj.EffectivePresence(),
		"renderer":        obj.Origin.Renderer,
		"rootPath":        obj.Origin.RootPath,
		"templatePath":    obj.Origin.TemplatePath,
		"sourcePath":      obj.Source.Path,
		"documentIndex":   obj.Source.DocumentIndex,
		"sourceTargetKey": obj.Origin.SourceTargetKey,
		"sourceObjectKey": obj.Origin.SourceObjectKey,
		"runtime":         obj.Origin.RuntimeDependent,
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return obj.Key()
	}
	return string(data)
}

func objectAssertionKey(obj model.Object) string {
	return obj.Key() + "|" + objectAssertionID(obj)
}

func targetAssertionID(target Target) string {
	if target.AssertionID != "" {
		return target.AssertionID
	}
	payload := map[string]any{
		"type":                  target.Type,
		"locator":               target.Locator,
		"preferredMaterializer": target.PreferredMaterializer,
		"sourceExtension":       target.SourceExtension,
		"sourceObjectKey":       target.SourceObjectKey,
		"metadata":              target.Metadata,
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "target:" + target.Key()
	}
	return string(data)
}
