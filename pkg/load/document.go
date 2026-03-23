package load

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

type Document struct {
	RootPath        string                  `json:"rootPath" yaml:"rootPath"`
	Summary         Summary                 `json:"summary" yaml:"summary"`
	Hints           []kernel.Hint           `json:"hints,omitempty" yaml:"hints,omitempty"`
	HintUses        []kernel.HintUse        `json:"hintUses,omitempty" yaml:"hintUses,omitempty"`
	Subjects        []kernel.Subject        `json:"subjects" yaml:"subjects"`
	Relations       []RelationRecord        `json:"relations" yaml:"relations"`
	Conditions      []ConditionRecord       `json:"conditions,omitempty" yaml:"conditions,omitempty"`
	Supersessions   []kernel.Supersession   `json:"supersessions,omitempty" yaml:"supersessions,omitempty"`
	PlanConstraints []kernel.PlanConstraint `json:"planConstraints,omitempty" yaml:"planConstraints,omitempty"`
	GateConstraints []GateConstraintRecord  `json:"gateConstraints,omitempty" yaml:"gateConstraints,omitempty"`
	Targets         []TargetRecord          `json:"targets" yaml:"targets"`
	Objects         []ObjectRecord          `json:"objects" yaml:"objects"`
	Assessments     []model.Assessment      `json:"assessments" yaml:"assessments"`
	Edges           []EdgeRecord            `json:"edges" yaml:"edges"`
	Phases          []PhaseRecord           `json:"phases" yaml:"phases"`
	Diagnostics     []DiagnosticRecord      `json:"diagnostics" yaml:"diagnostics"`
	Indexes         Indexes                 `json:"indexes" yaml:"indexes"`
}

type Summary struct {
	TargetCount                 int            `json:"targetCount" yaml:"targetCount"`
	SubjectCount                int            `json:"subjectCount" yaml:"subjectCount"`
	ObjectCount                 int            `json:"objectCount" yaml:"objectCount"`
	RelationCount               int            `json:"relationCount" yaml:"relationCount"`
	ConditionCount              int            `json:"conditionCount" yaml:"conditionCount"`
	SupersessionCount           int            `json:"supersessionCount" yaml:"supersessionCount"`
	PlanConstraintCount         int            `json:"planConstraintCount" yaml:"planConstraintCount"`
	GateConstraintCount         int            `json:"gateConstraintCount" yaml:"gateConstraintCount"`
	DeclaredObjectCount         int            `json:"declaredObjectCount" yaml:"declaredObjectCount"`
	DerivedObjectCount          int            `json:"derivedObjectCount" yaml:"derivedObjectCount"`
	EdgeCount                   int            `json:"edgeCount" yaml:"edgeCount"`
	PhaseCount                  int            `json:"phaseCount" yaml:"phaseCount"`
	DiagnosticCount             int            `json:"diagnosticCount" yaml:"diagnosticCount"`
	RuntimeDependentObjectCount int            `json:"runtimeDependentObjectCount" yaml:"runtimeDependentObjectCount"`
	UncertainEdgeCount          int            `json:"uncertainEdgeCount" yaml:"uncertainEdgeCount"`
	ObjectsByRenderer           map[string]int `json:"objectsByRenderer" yaml:"objectsByRenderer"`
	ObjectsByCertainty          map[string]int `json:"objectsByCertainty" yaml:"objectsByCertainty"`
	ObjectsByTag                map[string]int `json:"objectsByTag" yaml:"objectsByTag"`
	EdgesByKind                 map[string]int `json:"edgesByKind" yaml:"edgesByKind"`
	EdgesByReasonCode           map[string]int `json:"edgesByReasonCode" yaml:"edgesByReasonCode"`
	DiagnosticsByCode           map[string]int `json:"diagnosticsByCode" yaml:"diagnosticsByCode"`
	DiagnosticsBySeverity       map[string]int `json:"diagnosticsBySeverity" yaml:"diagnosticsBySeverity"`
}

type TargetRecord struct {
	Key                   string            `json:"key" yaml:"key"`
	Type                  string            `json:"type" yaml:"type"`
	Locator               string            `json:"locator" yaml:"locator"`
	PreferredMaterializer string            `json:"preferredMaterializer,omitempty" yaml:"preferredMaterializer,omitempty"`
	SourceExtension       string            `json:"sourceExtension,omitempty" yaml:"sourceExtension,omitempty"`
	SourceObjectKey       string            `json:"sourceObjectKey,omitempty" yaml:"sourceObjectKey,omitempty"`
	Metadata              map[string]string `json:"metadata,omitempty" yaml:"metadata,omitempty"`
}

type ObjectRecord struct {
	Key        string          `json:"key" yaml:"key"`
	Presence   model.Presence  `json:"presence" yaml:"presence"`
	APIVersion string          `json:"apiVersion" yaml:"apiVersion"`
	Namespaced bool            `json:"namespaced" yaml:"namespaced"`
	ID         model.ObjectID  `json:"id" yaml:"id"`
	Source     model.SourceRef `json:"source" yaml:"source"`
	Origin     model.Origin    `json:"origin" yaml:"origin"`
	Certainty  model.Certainty `json:"certainty" yaml:"certainty"`
	Phase      int             `json:"phase" yaml:"phase"`
	Raw        map[string]any  `json:"raw,omitempty" yaml:"raw,omitempty"`
}

type RelationRecord struct {
	ID         string            `json:"id" yaml:"id"`
	From       kernel.SubjectRef `json:"from" yaml:"from"`
	To         kernel.SubjectRef `json:"to" yaml:"to"`
	Kind       string            `json:"kind" yaml:"kind"`
	Title      string            `json:"title,omitempty" yaml:"title,omitempty"`
	Body       map[string]any    `json:"body,omitempty" yaml:"body,omitempty"`
	Provenance kernel.Provenance `json:"provenance,omitempty" yaml:"provenance,omitempty"`
}

type ConditionRecord struct {
	ID         string            `json:"id" yaml:"id"`
	Subject    kernel.SubjectRef `json:"subject" yaml:"subject"`
	Name       string            `json:"name" yaml:"name"`
	Title      string            `json:"title,omitempty" yaml:"title,omitempty"`
	Body       map[string]any    `json:"body,omitempty" yaml:"body,omitempty"`
	Provenance kernel.Provenance `json:"provenance,omitempty" yaml:"provenance,omitempty"`
	Active     bool              `json:"active" yaml:"active"`
}

type GateConstraintRecord struct {
	ID         string                `json:"id" yaml:"id"`
	Subject    kernel.SubjectRef     `json:"subject" yaml:"subject"`
	Requires   []kernel.ConditionRef `json:"requires" yaml:"requires"`
	Title      string                `json:"title,omitempty" yaml:"title,omitempty"`
	Body       map[string]any        `json:"body,omitempty" yaml:"body,omitempty"`
	Provenance kernel.Provenance     `json:"provenance,omitempty" yaml:"provenance,omitempty"`
	Active     bool                  `json:"active" yaml:"active"`
}

type EdgeRecord struct {
	ID              string          `json:"id" yaml:"id"`
	From            string          `json:"from" yaml:"from"`
	To              string          `json:"to" yaml:"to"`
	Kind            graph.EdgeKind  `json:"kind" yaml:"kind"`
	ReasonCode      string          `json:"reasonCode" yaml:"reasonCode"`
	Explanation     string          `json:"explanation" yaml:"explanation"`
	SourceFieldPath string          `json:"sourceFieldPath,omitempty" yaml:"sourceFieldPath,omitempty"`
	Certainty       model.Certainty `json:"certainty" yaml:"certainty"`
	Contributor     string          `json:"contributor,omitempty" yaml:"contributor,omitempty"`
}

type PhaseRecord struct {
	Index      int      `json:"index" yaml:"index"`
	SubjectIDs []string `json:"subjectIds" yaml:"subjectIds"`
}

type DiagnosticRecord struct {
	ID         string            `json:"id" yaml:"id"`
	Code       string            `json:"code" yaml:"code"`
	Severity   diag.Severity     `json:"severity" yaml:"severity"`
	Message    string            `json:"message" yaml:"message"`
	Path       string            `json:"path,omitempty" yaml:"path,omitempty"`
	SubjectIDs []string          `json:"subjectIds,omitempty" yaml:"subjectIds,omitempty"`
	Details    map[string]string `json:"details,omitempty" yaml:"details,omitempty"`
}

type Indexes struct {
	PhaseBySubject             map[string]int      `json:"phaseBySubject" yaml:"phaseBySubject"`
	TargetsBySourceObject      map[string][]string `json:"targetsBySourceObject" yaml:"targetsBySourceObject"`
	IncomingRelationsBySubject map[string][]string `json:"incomingRelationsBySubject" yaml:"incomingRelationsBySubject"`
	OutgoingRelationsBySubject map[string][]string `json:"outgoingRelationsBySubject" yaml:"outgoingRelationsBySubject"`
	ConditionsBySubject        map[string][]string `json:"conditionsBySubject" yaml:"conditionsBySubject"`
	BlockingGatesBySubject     map[string][]string `json:"blockingGatesBySubject" yaml:"blockingGatesBySubject"`
	RequiredBySubject          map[string][]string `json:"requiredBySubject" yaml:"requiredBySubject"`
	DiagnosticsBySubject       map[string][]string `json:"diagnosticsBySubject" yaml:"diagnosticsBySubject"`
	ObjectsByTag               map[string][]string `json:"objectsByTag" yaml:"objectsByTag"`
	ObjectsByNamespace         map[string][]string `json:"objectsByNamespace" yaml:"objectsByNamespace"`
	ObjectsByKind              map[string][]string `json:"objectsByKind" yaml:"objectsByKind"`
	ObjectsBySourcePath        map[string][]string `json:"objectsBySourcePath" yaml:"objectsBySourcePath"`
}

type SubjectExplanation struct {
	SubjectID          string                   `json:"subjectId" yaml:"subjectId"`
	Assertions         []SubjectAssertionRecord `json:"assertions" yaml:"assertions"`
	ObjectProjection   *ObjectRecord            `json:"objectProjection,omitempty" yaml:"objectProjection,omitempty"`
	Assessment         model.Assessment         `json:"assessment" yaml:"assessment"`
	Phase              PhaseRecord              `json:"phase" yaml:"phase"`
	IncomingRelations  []RelationRecord         `json:"incomingRelations" yaml:"incomingRelations"`
	OutgoingRelations  []RelationRecord         `json:"outgoingRelations" yaml:"outgoingRelations"`
	Conditions         []ConditionRecord        `json:"conditions" yaml:"conditions"`
	BlockingGates      []GateConstraintRecord   `json:"blockingGates" yaml:"blockingGates"`
	RequiredByGates    []GateConstraintRecord   `json:"requiredByGates" yaml:"requiredByGates"`
	DirectDependencies []kernel.Subject         `json:"directDependencies" yaml:"directDependencies"`
	DirectDependents   []kernel.Subject         `json:"directDependents" yaml:"directDependents"`
	Supersessions      []kernel.Supersession    `json:"supersessions,omitempty" yaml:"supersessions,omitempty"`
	Diagnostics        []DiagnosticRecord       `json:"diagnostics" yaml:"diagnostics"`
}

type SubjectAssertionRecord struct {
	Subject      kernel.Subject `json:"subject" yaml:"subject"`
	Active       bool           `json:"active" yaml:"active"`
	Supersedes   []string       `json:"supersedes,omitempty" yaml:"supersedes,omitempty"`
	SupersededBy []string       `json:"supersededBy,omitempty" yaml:"supersededBy,omitempty"`
}

type ObjectExplanation struct {
	Object             ObjectRecord       `json:"object" yaml:"object"`
	Subject            kernel.Subject     `json:"subject" yaml:"subject"`
	Assessment         model.Assessment   `json:"assessment" yaml:"assessment"`
	Phase              PhaseRecord        `json:"phase" yaml:"phase"`
	IncomingRelations  []RelationRecord   `json:"incomingRelations" yaml:"incomingRelations"`
	OutgoingRelations  []RelationRecord   `json:"outgoingRelations" yaml:"outgoingRelations"`
	IncomingEdges      []EdgeRecord       `json:"incomingEdges" yaml:"incomingEdges"`
	OutgoingEdges      []EdgeRecord       `json:"outgoingEdges" yaml:"outgoingEdges"`
	DirectDependencies []ObjectRecord     `json:"directDependencies" yaml:"directDependencies"`
	DirectDependents   []ObjectRecord     `json:"directDependents" yaml:"directDependents"`
	Diagnostics        []DiagnosticRecord `json:"diagnostics" yaml:"diagnostics"`
}

type RelationExplanation struct {
	From        kernel.Subject     `json:"from" yaml:"from"`
	To          kernel.Subject     `json:"to" yaml:"to"`
	Relations   []RelationRecord   `json:"relations" yaml:"relations"`
	Diagnostics []DiagnosticRecord `json:"diagnostics,omitempty" yaml:"diagnostics,omitempty"`
}

type EdgeExplanation struct {
	From        ObjectRecord       `json:"from" yaml:"from"`
	To          ObjectRecord       `json:"to" yaml:"to"`
	Edges       []EdgeRecord       `json:"edges" yaml:"edges"`
	Diagnostics []DiagnosticRecord `json:"diagnostics,omitempty" yaml:"diagnostics,omitempty"`
}

type ImpactReport struct {
	Subject                kernel.Subject     `json:"subject" yaml:"subject"`
	ObjectProjection       *ObjectRecord      `json:"objectProjection,omitempty" yaml:"objectProjection,omitempty"`
	Assessment             model.Assessment   `json:"assessment" yaml:"assessment"`
	DirectDependencies     []kernel.Subject   `json:"directDependencies" yaml:"directDependencies"`
	TransitiveDependencies []kernel.Subject   `json:"transitiveDependencies" yaml:"transitiveDependencies"`
	DirectDependents       []kernel.Subject   `json:"directDependents" yaml:"directDependents"`
	TransitiveDependents   []kernel.Subject   `json:"transitiveDependents" yaml:"transitiveDependents"`
	AffectedPhases         []int              `json:"affectedPhases" yaml:"affectedPhases"`
	Diagnostics            []DiagnosticRecord `json:"diagnostics" yaml:"diagnostics"`
}

func AnalyzeDocument(ctx context.Context, path string, opts Options) (Document, error) {
	result, err := Analyze(ctx, path, opts)
	if err != nil {
		return Document{}, err
	}
	return BuildDocument(result), nil
}

func BuildDocument(result Result) Document {
	assessmentBySubject := make(map[string]model.Assessment, len(result.Assessments))
	for _, assessment := range result.Assessments {
		assessmentBySubject[assessment.SubjectID] = assessment
	}
	activeConditionKeys := make(map[string]struct{}, len(result.ResolvedWorld.Conditions))
	for _, item := range result.ResolvedWorld.Conditions {
		activeConditionKeys[kernel.ConditionClaimKey(item)] = struct{}{}
	}
	activeGateKeys := make(map[string]struct{}, len(result.ResolvedWorld.GateConstraints))
	for _, item := range result.ResolvedWorld.GateConstraints {
		activeGateKeys[kernel.GateConstraintKey(item)] = struct{}{}
	}

	phaseBySubject := make(map[string]int)
	phases := make([]PhaseRecord, 0, len(result.Plan.Phases))
	for _, phase := range result.Plan.Phases {
		subjectIDs := append([]string(nil), phase.SubjectIDs...)
		sort.Strings(subjectIDs)
		for _, subjectID := range subjectIDs {
			phaseBySubject[subjectID] = phase.Index
		}
		phases = append(phases, PhaseRecord{
			Index:      phase.Index,
			SubjectIDs: subjectIDs,
		})
	}

	targets := make([]TargetRecord, 0, len(result.Targets))
	for _, target := range result.Targets {
		targets = append(targets, targetRecord(target))
	}

	objects := make([]ObjectRecord, 0, len(result.Objects))
	for _, obj := range result.Objects {
		assessment := assessmentBySubject[obj.Key()]
		objects = append(objects, ObjectRecord{
			Key:        obj.Key(),
			Presence:   obj.EffectivePresence(),
			APIVersion: obj.ID.APIVersion(),
			Namespaced: obj.ID.Namespace != "",
			ID:         obj.ID,
			Source:     obj.Source,
			Origin:     obj.Origin,
			Certainty:  assessment.Certainty,
			Phase:      phaseBySubject[obj.Key()],
			Raw:        obj.Raw,
		})
	}

	relations := make([]RelationRecord, 0, len(result.World.Relations))
	for idx, relation := range result.World.Relations {
		relations = append(relations, RelationRecord{
			ID:         fmt.Sprintf("rel-%04d", idx+1),
			From:       relation.From,
			To:         relation.To,
			Kind:       relation.Kind,
			Title:      relation.Title,
			Body:       relation.Body,
			Provenance: relation.Provenance,
		})
	}
	conditions := make([]ConditionRecord, 0, len(result.World.Conditions))
	for idx, item := range result.World.Conditions {
		_, active := activeConditionKeys[kernel.ConditionClaimKey(item)]
		conditions = append(conditions, ConditionRecord{
			ID:         fmt.Sprintf("cond-%04d", idx+1),
			Subject:    item.Subject,
			Name:       item.Name,
			Title:      item.Title,
			Body:       item.Body,
			Provenance: item.Provenance,
			Active:     active,
		})
	}
	gateConstraints := make([]GateConstraintRecord, 0, len(result.World.GateConstraints))
	for idx, item := range result.World.GateConstraints {
		_, active := activeGateKeys[kernel.GateConstraintKey(item)]
		gateConstraints = append(gateConstraints, GateConstraintRecord{
			ID:         fmt.Sprintf("gate-%04d", idx+1),
			Subject:    item.Subject,
			Requires:   append([]kernel.ConditionRef(nil), item.Requires...),
			Title:      item.Title,
			Body:       item.Body,
			Provenance: item.Provenance,
			Active:     active,
		})
	}

	edges := make([]EdgeRecord, 0, len(result.Graph.Edges))
	for idx, edge := range result.Graph.Edges {
		edges = append(edges, EdgeRecord{
			ID:              fmt.Sprintf("edge-%04d", idx+1),
			From:            edge.From,
			To:              edge.To,
			Kind:            edge.Kind,
			ReasonCode:      edge.ReasonCode,
			Explanation:     edge.Explanation,
			SourceFieldPath: edge.SourceFieldPath,
			Certainty:       edge.Certainty,
			Contributor:     edge.Contributor,
		})
	}

	diagnostics := make([]DiagnosticRecord, 0, len(result.Diagnostics))
	for idx, item := range result.Diagnostics {
		subjectIDs := append([]string(nil), item.SubjectIDs...)
		sort.Strings(subjectIDs)
		diagnostics = append(diagnostics, DiagnosticRecord{
			ID:         fmt.Sprintf("diag-%04d", idx+1),
			Code:       item.Code,
			Severity:   item.Severity,
			Message:    item.Message,
			Path:       item.Path,
			SubjectIDs: subjectIDs,
			Details:    item.Details,
		})
	}

	assessments := append([]model.Assessment(nil), result.Assessments...)
	model.StableSortAssessments(assessments)

	indexes := buildIndexes(phases, targets, objects, assessments, relations, conditions, gateConstraints, diagnostics)

	return Document{
		RootPath:        result.RootPath,
		Summary:         buildSummary(result.World, targets, objects, assessments, edges, diagnostics),
		Hints:           append([]kernel.Hint(nil), result.Hints...),
		HintUses:        append([]kernel.HintUse(nil), result.HintUses...),
		Subjects:        append([]kernel.Subject(nil), result.World.Subjects...),
		Relations:       relations,
		Conditions:      conditions,
		Supersessions:   append([]kernel.Supersession(nil), result.World.Supersessions...),
		PlanConstraints: append([]kernel.PlanConstraint(nil), result.World.PlanConstraints...),
		GateConstraints: gateConstraints,
		Targets:         targets,
		Objects:         objects,
		Assessments:     assessments,
		Edges:           edges,
		Phases:          phases,
		Diagnostics:     diagnostics,
		Indexes:         indexes,
	}
}

func buildSummary(world kernel.World, targets []TargetRecord, objects []ObjectRecord, assessments []model.Assessment, edges []EdgeRecord, diagnostics []DiagnosticRecord) Summary {
	summary := Summary{
		TargetCount:           len(targets),
		SubjectCount:          len(world.Subjects),
		ObjectCount:           len(objects),
		RelationCount:         len(world.Relations),
		ConditionCount:        len(world.Conditions),
		SupersessionCount:     len(world.Supersessions),
		PlanConstraintCount:   len(world.PlanConstraints),
		GateConstraintCount:   len(world.GateConstraints),
		DiagnosticCount:       len(diagnostics),
		EdgeCount:             len(edges),
		ObjectsByRenderer:     map[string]int{},
		ObjectsByCertainty:    map[string]int{},
		ObjectsByTag:          map[string]int{},
		EdgesByKind:           map[string]int{},
		EdgesByReasonCode:     map[string]int{},
		DiagnosticsByCode:     map[string]int{},
		DiagnosticsBySeverity: map[string]int{},
	}

	phaseSet := map[int]struct{}{}
	assessmentBySubject := make(map[string]model.Assessment, len(assessments))
	for _, assessment := range assessments {
		assessmentBySubject[assessment.SubjectID] = assessment
	}
	for _, obj := range objects {
		assessment := assessmentBySubject[obj.Key]
		summary.ObjectsByRenderer[obj.Origin.Renderer]++
		if obj.Presence == model.PresenceDerived {
			summary.DerivedObjectCount++
		} else {
			summary.DeclaredObjectCount++
		}
		summary.ObjectsByCertainty[string(assessment.Certainty)]++
		for _, tag := range assessment.EffectiveTags {
			summary.ObjectsByTag[string(tag)]++
		}
		if assessment.Certainty == model.RuntimeDependent {
			summary.RuntimeDependentObjectCount++
		}
		if obj.Presence != model.PresenceDerived && obj.Phase > 0 {
			phaseSet[obj.Phase] = struct{}{}
		}
	}
	for _, edge := range edges {
		summary.EdgesByKind[string(edge.Kind)]++
		summary.EdgesByReasonCode[edge.ReasonCode]++
		if edge.Certainty != model.Certain {
			summary.UncertainEdgeCount++
		}
	}
	for _, item := range diagnostics {
		summary.DiagnosticsByCode[item.Code]++
		summary.DiagnosticsBySeverity[string(item.Severity)]++
	}
	summary.PhaseCount = len(phaseSet)

	return summary
}

func buildIndexes(phases []PhaseRecord, targets []TargetRecord, objects []ObjectRecord, assessments []model.Assessment, relations []RelationRecord, conditions []ConditionRecord, gateConstraints []GateConstraintRecord, diagnostics []DiagnosticRecord) Indexes {
	indexes := Indexes{
		PhaseBySubject:             map[string]int{},
		TargetsBySourceObject:      map[string][]string{},
		IncomingRelationsBySubject: map[string][]string{},
		OutgoingRelationsBySubject: map[string][]string{},
		ConditionsBySubject:        map[string][]string{},
		BlockingGatesBySubject:     map[string][]string{},
		RequiredBySubject:          map[string][]string{},
		DiagnosticsBySubject:       map[string][]string{},
		ObjectsByTag:               map[string][]string{},
		ObjectsByNamespace:         map[string][]string{},
		ObjectsByKind:              map[string][]string{},
		ObjectsBySourcePath:        map[string][]string{},
	}

	objectSet := make(map[string]struct{}, len(objects))
	for _, phase := range phases {
		for _, subjectID := range phase.SubjectIDs {
			indexes.PhaseBySubject[subjectID] = phase.Index
		}
	}

	for _, target := range targets {
		if target.SourceObjectKey == "" {
			continue
		}
		indexes.TargetsBySourceObject[target.SourceObjectKey] = append(indexes.TargetsBySourceObject[target.SourceObjectKey], target.Key)
	}

	for _, obj := range objects {
		objectSet[obj.Key] = struct{}{}
		namespaceKey := obj.ID.Namespace
		if namespaceKey == "" {
			namespaceKey = "_cluster"
		}
		indexes.ObjectsByNamespace[namespaceKey] = append(indexes.ObjectsByNamespace[namespaceKey], obj.Key)
		indexes.ObjectsByKind[obj.ID.Kind] = append(indexes.ObjectsByKind[obj.ID.Kind], obj.Key)
		indexes.ObjectsBySourcePath[obj.Source.Path] = append(indexes.ObjectsBySourcePath[obj.Source.Path], obj.Key)
	}

	for _, relation := range relations {
		indexes.OutgoingRelationsBySubject[relation.From.ID] = append(indexes.OutgoingRelationsBySubject[relation.From.ID], relation.ID)
		indexes.IncomingRelationsBySubject[relation.To.ID] = append(indexes.IncomingRelationsBySubject[relation.To.ID], relation.ID)
	}
	for _, item := range conditions {
		indexes.ConditionsBySubject[item.Subject.ID] = append(indexes.ConditionsBySubject[item.Subject.ID], item.ID)
	}
	for _, item := range gateConstraints {
		indexes.BlockingGatesBySubject[item.Subject.ID] = append(indexes.BlockingGatesBySubject[item.Subject.ID], item.ID)
		for _, requirement := range item.Requires {
			indexes.RequiredBySubject[requirement.Subject.ID] = append(indexes.RequiredBySubject[requirement.Subject.ID], item.ID)
		}
	}

	for _, item := range diagnostics {
		for _, subjectID := range item.SubjectIDs {
			indexes.DiagnosticsBySubject[subjectID] = append(indexes.DiagnosticsBySubject[subjectID], item.ID)
		}
	}

	for _, assessment := range assessments {
		if _, ok := objectSet[assessment.SubjectID]; !ok {
			continue
		}
		for _, tag := range assessment.EffectiveTags {
			indexes.ObjectsByTag[string(tag)] = append(indexes.ObjectsByTag[string(tag)], assessment.SubjectID)
		}
	}

	sortStringSliceMap(indexes.TargetsBySourceObject)
	sortStringSliceMap(indexes.IncomingRelationsBySubject)
	sortStringSliceMap(indexes.OutgoingRelationsBySubject)
	sortStringSliceMap(indexes.ConditionsBySubject)
	sortStringSliceMap(indexes.BlockingGatesBySubject)
	sortStringSliceMap(indexes.RequiredBySubject)
	sortStringSliceMap(indexes.DiagnosticsBySubject)
	sortStringSliceMap(indexes.ObjectsByTag)
	sortStringSliceMap(indexes.ObjectsByNamespace)
	sortStringSliceMap(indexes.ObjectsByKind)
	sortStringSliceMap(indexes.ObjectsBySourcePath)

	return indexes
}

func sortStringSliceMap(items map[string][]string) {
	for key := range items {
		sort.Strings(items[key])
	}
}

func targetRecord(target ext.Target) TargetRecord {
	return TargetRecord{
		Key:                   target.Key(),
		Type:                  target.Type,
		Locator:               target.Locator,
		PreferredMaterializer: target.PreferredMaterializer,
		SourceExtension:       target.SourceExtension,
		SourceObjectKey:       target.SourceObjectKey,
		Metadata:              target.Metadata,
	}
}

func (d Document) ResolveSubjectID(selector string) (string, error) {
	if selector == "" {
		return "", fmt.Errorf("subject selector is empty")
	}

	subjects := d.subjectAssertionsMap()
	if _, ok := subjects[selector]; ok {
		return selector, nil
	}

	if resolvedKey, err := d.ResolveObjectKey(selector); err == nil {
		return resolvedKey, nil
	}

	return "", fmt.Errorf("subject %q not found", selector)
}

func (d Document) ExplainSubject(selector string) (SubjectExplanation, error) {
	subjectID, err := d.ResolveSubjectID(selector)
	if err != nil {
		return SubjectExplanation{}, err
	}

	subjectsByID := d.activeSubjectMap()
	assertionsByID := d.subjectAssertionsMap()
	assertions, ok := assertionsByID[subjectID]
	if !ok || len(assertions) == 0 {
		return SubjectExplanation{}, fmt.Errorf("subject %q not found", selector)
	}

	relationsByID := d.relationMap()
	conditionsByID := d.conditionMap()
	gatesByID := d.gateMap()
	incoming := recordsByRelationID(d.Indexes.IncomingRelationsBySubject[subjectID], relationsByID)
	outgoing := recordsByRelationID(d.Indexes.OutgoingRelationsBySubject[subjectID], relationsByID)
	conditions := recordsByConditionID(d.Indexes.ConditionsBySubject[subjectID], conditionsByID)
	blockingGates := recordsByGateID(d.Indexes.BlockingGatesBySubject[subjectID], gatesByID)
	requiredByGates := recordsByGateID(d.Indexes.RequiredBySubject[subjectID], gatesByID)
	diagnostics := recordsByDiagnosticID(d.Indexes.DiagnosticsBySubject[subjectID], d.diagnosticMap())

	explanation := SubjectExplanation{
		SubjectID:          subjectID,
		Assertions:         d.subjectAssertionRecords(subjectID),
		Assessment:         d.assessmentMap()[subjectID],
		Phase:              d.phaseRecord(d.Indexes.PhaseBySubject[subjectID]),
		IncomingRelations:  incoming,
		OutgoingRelations:  outgoing,
		Conditions:         conditions,
		BlockingGates:      blockingGates,
		RequiredByGates:    requiredByGates,
		DirectDependencies: uniqueSubjectsByIDs(combineSubjectIDs(dependencySubjectIDs(incoming, true), gateDependencySubjectIDs(blockingGates, true)), subjectsByID),
		DirectDependents:   uniqueSubjectsByIDs(combineSubjectIDs(dependencySubjectIDs(outgoing, false), gateDependencySubjectIDs(requiredByGates, false)), subjectsByID),
		Supersessions:      d.supersessionsForSubject(subjectID),
		Diagnostics:        diagnostics,
	}
	if object, ok := d.objectMap()[subjectID]; ok {
		objectCopy := object
		explanation.ObjectProjection = &objectCopy
	}

	return explanation, nil
}

func (d Document) ExplainObject(selector string) (ObjectExplanation, error) {
	objectKey, err := d.ResolveObjectKey(selector)
	if err != nil {
		return ObjectExplanation{}, err
	}

	object, ok := d.objectMap()[objectKey]
	if !ok {
		return ObjectExplanation{}, fmt.Errorf("object %q not found", selector)
	}

	subjectExplanation, err := d.ExplainSubject(objectKey)
	if err != nil {
		return ObjectExplanation{}, err
	}
	activeSubject, ok := firstActiveAssertion(subjectExplanation.Assertions)
	if !ok {
		return ObjectExplanation{}, fmt.Errorf("active subject %q not found", objectKey)
	}

	edgesByID := d.edgeMap()
	incomingEdges := recordsByEdgeID(d.incomingEdgeIDs(objectKey), edgesByID)
	outgoingEdges := recordsByEdgeID(d.outgoingEdgeIDs(objectKey), edgesByID)

	return ObjectExplanation{
		Object:             object,
		Subject:            activeSubject,
		Assessment:         subjectExplanation.Assessment,
		Phase:              subjectExplanation.Phase,
		IncomingRelations:  subjectExplanation.IncomingRelations,
		OutgoingRelations:  subjectExplanation.OutgoingRelations,
		IncomingEdges:      incomingEdges,
		OutgoingEdges:      outgoingEdges,
		DirectDependencies: uniqueObjectsByKeys(dependencyEdgeObjectKeys(incomingEdges, true), d.objectMap()),
		DirectDependents:   uniqueObjectsByKeys(dependencyEdgeObjectKeys(outgoingEdges, false), d.objectMap()),
		Diagnostics:        subjectExplanation.Diagnostics,
	}, nil
}

func (d Document) ExplainRelation(fromSelector, toSelector string) (RelationExplanation, error) {
	fromID, err := d.ResolveSubjectID(fromSelector)
	if err != nil {
		return RelationExplanation{}, err
	}
	toID, err := d.ResolveSubjectID(toSelector)
	if err != nil {
		return RelationExplanation{}, err
	}

	subjects := d.activeSubjectMap()
	from, ok := subjects[fromID]
	if !ok {
		return RelationExplanation{}, fmt.Errorf("subject %q not found", fromSelector)
	}
	to, ok := subjects[toID]
	if !ok {
		return RelationExplanation{}, fmt.Errorf("subject %q not found", toSelector)
	}

	relations := make([]RelationRecord, 0)
	for _, relation := range d.Relations {
		if relation.From.ID == fromID && relation.To.ID == toID {
			relations = append(relations, relation)
		}
	}
	if len(relations) == 0 {
		return RelationExplanation{}, fmt.Errorf("no relations found from %q to %q", fromSelector, toSelector)
	}

	diagnostics := make([]DiagnosticRecord, 0)
	for _, item := range d.Diagnostics {
		if contains(item.SubjectIDs, fromID) || contains(item.SubjectIDs, toID) {
			diagnostics = append(diagnostics, item)
		}
	}

	return RelationExplanation{
		From:        from,
		To:          to,
		Relations:   relations,
		Diagnostics: diagnostics,
	}, nil
}

func (d Document) ExplainEdge(fromSelector, toSelector string) (EdgeExplanation, error) {
	fromKey, err := d.ResolveObjectKey(fromSelector)
	if err != nil {
		return EdgeExplanation{}, err
	}
	toKey, err := d.ResolveObjectKey(toSelector)
	if err != nil {
		return EdgeExplanation{}, err
	}

	objects := d.objectMap()
	from, ok := objects[fromKey]
	if !ok {
		return EdgeExplanation{}, fmt.Errorf("object %q not found", fromSelector)
	}
	to, ok := objects[toKey]
	if !ok {
		return EdgeExplanation{}, fmt.Errorf("object %q not found", toSelector)
	}

	edges := make([]EdgeRecord, 0)
	for _, edge := range d.Edges {
		if edge.From == fromKey && edge.To == toKey {
			edges = append(edges, edge)
		}
	}
	if len(edges) == 0 {
		return EdgeExplanation{}, fmt.Errorf("no edges found from %q to %q", fromSelector, toSelector)
	}

	diagnostics := make([]DiagnosticRecord, 0)
	for _, item := range d.Diagnostics {
		if contains(item.SubjectIDs, fromKey) || contains(item.SubjectIDs, toKey) {
			diagnostics = append(diagnostics, item)
		}
	}

	return EdgeExplanation{
		From:        from,
		To:          to,
		Edges:       edges,
		Diagnostics: diagnostics,
	}, nil
}

func (d Document) ImpactSubject(selector string) (ImpactReport, error) {
	subjectID, err := d.ResolveSubjectID(selector)
	if err != nil {
		return ImpactReport{}, err
	}

	subjectsByID := d.activeSubjectMap()
	subject, ok := subjectsByID[subjectID]
	if !ok {
		return ImpactReport{}, fmt.Errorf("subject %q not found", selector)
	}

	upstream := d.walkSubjects(subjectID, true)
	downstream := d.walkSubjects(subjectID, false)
	relations := d.relationMap()
	gates := d.gateMap()
	directIncoming := combineSubjectIDs(
		dependencySubjectIDs(recordsByRelationID(d.Indexes.IncomingRelationsBySubject[subjectID], relations), true),
		gateDependencySubjectIDs(recordsByGateID(d.Indexes.BlockingGatesBySubject[subjectID], gates), true),
	)
	directOutgoing := combineSubjectIDs(
		dependencySubjectIDs(recordsByRelationID(d.Indexes.OutgoingRelationsBySubject[subjectID], relations), false),
		gateDependencySubjectIDs(recordsByGateID(d.Indexes.RequiredBySubject[subjectID], gates), false),
	)

	phaseSet := map[int]struct{}{}
	if phase := d.Indexes.PhaseBySubject[subjectID]; phase > 0 {
		phaseSet[phase] = struct{}{}
	}
	for _, dependent := range downstream {
		if phase := d.Indexes.PhaseBySubject[dependent]; phase > 0 {
			phaseSet[phase] = struct{}{}
		}
	}
	affectedPhases := make([]int, 0, len(phaseSet))
	for phase := range phaseSet {
		affectedPhases = append(affectedPhases, phase)
	}
	sort.Ints(affectedPhases)

	report := ImpactReport{
		Subject:                subject,
		Assessment:             d.assessmentMap()[subjectID],
		DirectDependencies:     uniqueSubjectsByIDs(directIncoming, subjectsByID),
		TransitiveDependencies: uniqueSubjectsByIDs(upstream, subjectsByID),
		DirectDependents:       uniqueSubjectsByIDs(directOutgoing, subjectsByID),
		TransitiveDependents:   uniqueSubjectsByIDs(downstream, subjectsByID),
		AffectedPhases:         affectedPhases,
		Diagnostics:            recordsByDiagnosticID(d.Indexes.DiagnosticsBySubject[subjectID], d.diagnosticMap()),
	}
	if object, ok := d.objectMap()[subjectID]; ok {
		objectCopy := object
		report.ObjectProjection = &objectCopy
	}

	return report, nil
}

func (d Document) Impact(selector string) (ImpactReport, error) {
	objectKey, err := d.ResolveObjectKey(selector)
	if err != nil {
		return ImpactReport{}, err
	}
	return d.ImpactSubject(objectKey)
}

func (d Document) ResolveObjectKey(selector string) (string, error) {
	if selector == "" {
		return "", fmt.Errorf("object selector is empty")
	}

	objects := d.objectMap()
	if _, ok := objects[selector]; ok {
		return selector, nil
	}

	candidates := make([]string, 0)
	for key, object := range objects {
		if strings.TrimPrefix(key, "core/") == selector {
			candidates = append(candidates, key)
			continue
		}

		kindName := object.ID.Kind + "/" + object.ID.Name
		kindNamespaceName := object.ID.Kind + "/" + object.ID.Namespace + "/" + object.ID.Name
		apiKindName := object.ID.Version + "/" + object.ID.Kind + "/" + object.ID.Name
		apiKindNamespaceName := object.ID.Version + "/" + object.ID.Kind + "/" + object.ID.Namespace + "/" + object.ID.Name
		if object.ID.Group != "" {
			apiKindName = object.ID.Group + "/" + apiKindName
			apiKindNamespaceName = object.ID.Group + "/" + apiKindNamespaceName
		}

		for _, candidate := range []string{
			kindName,
			kindNamespaceName,
			apiKindName,
			apiKindNamespaceName,
		} {
			if candidate == selector {
				candidates = append(candidates, key)
				break
			}
		}
	}

	if len(candidates) == 0 {
		return "", fmt.Errorf("object %q not found", selector)
	}
	sort.Strings(candidates)
	if len(candidates) > 1 {
		return "", fmt.Errorf("object selector %q is ambiguous: %s", selector, strings.Join(candidates, ", "))
	}
	return candidates[0], nil
}

func (d Document) walkSubjects(start string, reverse bool) []string {
	relationsByID := d.relationMap()
	gatesByID := d.gateMap()
	seen := map[string]struct{}{start: {}}
	queue := []string{start}
	result := make([]string, 0)

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		var relationIDs []string
		if reverse {
			relationIDs = d.Indexes.IncomingRelationsBySubject[current]
		} else {
			relationIDs = d.Indexes.OutgoingRelationsBySubject[current]
		}

		for _, relationID := range relationIDs {
			relation, ok := relationsByID[relationID]
			if !ok {
				continue
			}
			next := relation.To.ID
			if reverse {
				next = relation.From.ID
			}
			if _, exists := seen[next]; exists {
				continue
			}
			seen[next] = struct{}{}
			queue = append(queue, next)
			result = append(result, next)
		}

		var gateIDs []string
		if reverse {
			gateIDs = d.Indexes.BlockingGatesBySubject[current]
		} else {
			gateIDs = d.Indexes.RequiredBySubject[current]
		}
		for _, gateID := range gateIDs {
			gate, ok := gatesByID[gateID]
			if !ok {
				continue
			}
			for _, next := range gateDependencySubjectIDs([]GateConstraintRecord{gate}, reverse) {
				if _, exists := seen[next]; exists {
					continue
				}
				seen[next] = struct{}{}
				queue = append(queue, next)
				result = append(result, next)
			}
		}
	}

	sort.Strings(result)
	return result
}

func dependencySubjectIDs(relations []RelationRecord, incoming bool) []string {
	keys := make([]string, 0, len(relations))
	for _, relation := range relations {
		if incoming {
			keys = append(keys, relation.From.ID)
			continue
		}
		keys = append(keys, relation.To.ID)
	}
	sort.Strings(keys)
	return keys
}

func dependencyEdgeObjectKeys(edges []EdgeRecord, incoming bool) []string {
	keys := make([]string, 0, len(edges))
	for _, edge := range edges {
		if incoming {
			keys = append(keys, edge.From)
			continue
		}
		keys = append(keys, edge.To)
	}
	sort.Strings(keys)
	return keys
}

func gateDependencySubjectIDs(items []GateConstraintRecord, incoming bool) []string {
	keys := make([]string, 0)
	for _, item := range items {
		if incoming {
			for _, requirement := range item.Requires {
				keys = append(keys, requirement.Subject.ID)
			}
			continue
		}
		keys = append(keys, item.Subject.ID)
	}
	sort.Strings(keys)
	return keys
}

func combineSubjectIDs(parts ...[]string) []string {
	combined := make([]string, 0)
	for _, items := range parts {
		combined = append(combined, items...)
	}
	sort.Strings(combined)
	return combined
}

func uniqueSubjectsByIDs(ids []string, subjects map[string]kernel.Subject) []kernel.Subject {
	seen := map[string]struct{}{}
	result := make([]kernel.Subject, 0, len(ids))
	for _, id := range ids {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		if subject, ok := subjects[id]; ok {
			result = append(result, subject)
		}
	}
	kernel.StableSortSubjects(result)
	return result
}

func uniqueObjectsByKeys(keys []string, objects map[string]ObjectRecord) []ObjectRecord {
	seen := map[string]struct{}{}
	result := make([]ObjectRecord, 0, len(keys))
	for _, key := range keys {
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		if object, ok := objects[key]; ok {
			result = append(result, object)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Key < result[j].Key
	})
	return result
}

func recordsByRelationID(ids []string, items map[string]RelationRecord) []RelationRecord {
	result := make([]RelationRecord, 0, len(ids))
	for _, id := range ids {
		if item, ok := items[id]; ok {
			result = append(result, item)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	return result
}

func recordsByConditionID(ids []string, items map[string]ConditionRecord) []ConditionRecord {
	result := make([]ConditionRecord, 0, len(ids))
	for _, id := range ids {
		if item, ok := items[id]; ok {
			result = append(result, item)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	return result
}

func recordsByGateID(ids []string, items map[string]GateConstraintRecord) []GateConstraintRecord {
	result := make([]GateConstraintRecord, 0, len(ids))
	for _, id := range ids {
		if item, ok := items[id]; ok {
			result = append(result, item)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	return result
}

func recordsByEdgeID(ids []string, items map[string]EdgeRecord) []EdgeRecord {
	result := make([]EdgeRecord, 0, len(ids))
	for _, id := range ids {
		if item, ok := items[id]; ok {
			result = append(result, item)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	return result
}

func recordsByDiagnosticID(ids []string, items map[string]DiagnosticRecord) []DiagnosticRecord {
	result := make([]DiagnosticRecord, 0, len(ids))
	for _, id := range ids {
		if item, ok := items[id]; ok {
			result = append(result, item)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	return result
}

func (d Document) activeSubjectMap() map[string]kernel.Subject {
	activeAssertionKeys := d.activeAssertionKeysBySubject()
	items := make(map[string]kernel.Subject, len(activeAssertionKeys))
	for _, item := range d.Subjects {
		activeKeys, ok := activeAssertionKeys[item.ID]
		if !ok {
			continue
		}
		if _, ok := activeKeys[kernel.SubjectAssertionID(item)]; !ok {
			continue
		}
		if _, exists := items[item.ID]; exists {
			continue
		}
		items[item.ID] = item
	}
	return items
}

func (d Document) subjectAssertionsMap() map[string][]kernel.Subject {
	items := make(map[string][]kernel.Subject)
	for _, item := range d.Subjects {
		items[item.ID] = append(items[item.ID], item)
	}
	for key := range items {
		sort.Slice(items[key], func(i, j int) bool {
			return kernel.SubjectAssertionID(items[key][i]) < kernel.SubjectAssertionID(items[key][j])
		})
	}
	return items
}

func (d Document) activeAssertionKeysBySubject() map[string]map[string]struct{} {
	subjectsByID := d.subjectAssertionsMap()
	superseded := make(map[string]map[string]struct{})
	for _, item := range d.Supersessions {
		if _, ok := superseded[item.SubjectID]; !ok {
			superseded[item.SubjectID] = map[string]struct{}{}
		}
		superseded[item.SubjectID][item.LoserAssertionID] = struct{}{}
	}

	active := make(map[string]map[string]struct{}, len(subjectsByID))
	for subjectID, assertions := range subjectsByID {
		active[subjectID] = map[string]struct{}{}
		for _, assertion := range assertions {
			assertionID := kernel.SubjectAssertionID(assertion)
			if _, ok := superseded[subjectID][assertionID]; ok {
				continue
			}
			active[subjectID][assertionID] = struct{}{}
		}
	}
	return active
}

func (d Document) subjectAssertionRecords(subjectID string) []SubjectAssertionRecord {
	assertions := d.subjectAssertionsMap()[subjectID]
	active := d.activeAssertionKeysBySubject()[subjectID]
	supersededBy := map[string][]string{}
	supersedes := map[string][]string{}
	for _, item := range d.supersessionsForSubject(subjectID) {
		supersededBy[item.LoserAssertionID] = append(supersededBy[item.LoserAssertionID], item.WinnerAssertionID)
		supersedes[item.WinnerAssertionID] = append(supersedes[item.WinnerAssertionID], item.LoserAssertionID)
	}

	records := make([]SubjectAssertionRecord, 0, len(assertions))
	for _, assertion := range assertions {
		assertionID := kernel.SubjectAssertionID(assertion)
		record := SubjectAssertionRecord{
			Subject:      assertion,
			Supersedes:   append([]string(nil), supersedes[assertionID]...),
			SupersededBy: append([]string(nil), supersededBy[assertionID]...),
		}
		_, record.Active = active[assertionID]
		sort.Strings(record.Supersedes)
		sort.Strings(record.SupersededBy)
		records = append(records, record)
	}
	return records
}

func (d Document) supersessionsForSubject(subjectID string) []kernel.Supersession {
	items := make([]kernel.Supersession, 0)
	for _, item := range d.Supersessions {
		if item.SubjectID == subjectID {
			items = append(items, item)
		}
	}
	kernel.StableSortSupersessions(items)
	return items
}

func firstActiveAssertion(records []SubjectAssertionRecord) (kernel.Subject, bool) {
	for _, item := range records {
		if item.Active {
			return item.Subject, true
		}
	}
	return kernel.Subject{}, false
}

func (d Document) objectMap() map[string]ObjectRecord {
	items := make(map[string]ObjectRecord, len(d.Objects))
	for _, item := range d.Objects {
		items[item.Key] = item
	}
	return items
}

func (d Document) relationMap() map[string]RelationRecord {
	items := make(map[string]RelationRecord, len(d.Relations))
	for _, item := range d.Relations {
		items[item.ID] = item
	}
	return items
}

func (d Document) conditionMap() map[string]ConditionRecord {
	items := make(map[string]ConditionRecord, len(d.Conditions))
	for _, item := range d.Conditions {
		items[item.ID] = item
	}
	return items
}

func (d Document) gateMap() map[string]GateConstraintRecord {
	items := make(map[string]GateConstraintRecord, len(d.GateConstraints))
	for _, item := range d.GateConstraints {
		items[item.ID] = item
	}
	return items
}

func (d Document) edgeMap() map[string]EdgeRecord {
	items := make(map[string]EdgeRecord, len(d.Edges))
	for _, item := range d.Edges {
		items[item.ID] = item
	}
	return items
}

func (d Document) assessmentMap() map[string]model.Assessment {
	items := make(map[string]model.Assessment, len(d.Assessments))
	for _, item := range d.Assessments {
		items[item.SubjectID] = item
	}
	return items
}

func (d Document) diagnosticMap() map[string]DiagnosticRecord {
	items := make(map[string]DiagnosticRecord, len(d.Diagnostics))
	for _, item := range d.Diagnostics {
		items[item.ID] = item
	}
	return items
}

func (d Document) phaseRecord(index int) PhaseRecord {
	for _, phase := range d.Phases {
		if phase.Index == index {
			return phase
		}
	}
	return PhaseRecord{Index: index}
}

func (d Document) incomingEdgeIDs(objectKey string) []string {
	ids := make([]string, 0)
	for _, edge := range d.Edges {
		if edge.To == objectKey {
			ids = append(ids, edge.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

func (d Document) outgoingEdgeIDs(objectKey string) []string {
	ids := make([]string, 0)
	for _, edge := range d.Edges {
		if edge.From == objectKey {
			ids = append(ids, edge.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

func contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
