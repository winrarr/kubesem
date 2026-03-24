package load

import (
	"fmt"
	"sort"
	"strconv"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
	"kubelens/pkg/plan"
)

type tagSet map[model.RiskTag]struct{}

func newTagSet(tags ...model.RiskTag) tagSet {
	set := make(tagSet, len(tags))
	for _, tag := range tags {
		set[tag] = struct{}{}
	}
	return set
}

func (s tagSet) add(tag model.RiskTag) bool {
	if _, ok := s[tag]; ok {
		return false
	}
	s[tag] = struct{}{}
	return true
}

func (s tagSet) has(tag model.RiskTag) bool {
	_, ok := s[tag]
	return ok
}

func (s tagSet) list() []model.RiskTag {
	items := make([]model.RiskTag, 0, len(s))
	for tag := range s {
		items = append(items, tag)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i] < items[j]
	})
	return items
}

type assessmentState struct {
	SubjectID    string
	SubjectKind  string
	Local        tagSet
	Effective    tagSet
	Evidence     map[string]model.Evidence
	Propagations map[string]model.Propagation
}

func BuildAssessments(world kernel.World, p plan.Plan, diagnostics []diag.Diagnostic, seeds []model.AssessmentSeed) []model.Assessment {
	subjectByID := make(map[string]kernel.Subject, len(world.Subjects))
	activeAssertionBySubject := make(map[string]string, len(world.Subjects))
	activeAssertionSet := make(map[string]struct{}, len(world.Subjects))
	states := make(map[string]*assessmentState, len(world.Subjects))
	keys := make([]string, 0, len(world.Subjects))

	for _, subject := range world.Subjects {
		subjectByID[subject.ID] = subject
		activeAssertionBySubject[subject.ID] = kernel.SubjectAssertionID(subject)
		activeAssertionSet[kernel.SubjectAssertionKey(subject)] = struct{}{}
		keys = append(keys, subject.ID)
		states[subject.ID] = &assessmentState{
			SubjectID:    subject.ID,
			SubjectKind:  subject.Kind,
			Local:        newTagSet(),
			Effective:    newTagSet(),
			Evidence:     map[string]model.Evidence{},
			Propagations: map[string]model.Propagation{},
		}
	}
	sort.Strings(keys)

	for _, key := range keys {
		seedSubjectAssessment(subjectByID[key], states[key])
	}
	for _, seed := range seeds {
		seedAssessment(states, activeAssertionBySubject, activeAssertionSet, seed)
	}
	for _, item := range diagnostics {
		seedDiagnosticAssessment(item, states, subjectByID, activeAssertionSet)
	}
	for _, cycle := range p.Cycles {
		seedCycleAssessment(cycle, states, subjectByID)
	}

	outgoing := make(map[string][]kernel.Relation, len(world.Relations))
	for _, relation := range world.Relations {
		if _, ok := states[relation.From.ID]; !ok {
			continue
		}
		if _, ok := states[relation.To.ID]; !ok {
			continue
		}
		outgoing[relation.From.ID] = append(outgoing[relation.From.ID], relation)
	}
	for key := range outgoing {
		sort.Slice(outgoing[key], func(i, j int) bool {
			if outgoing[key][i].To.ID == outgoing[key][j].To.ID {
				if outgoing[key][i].Kind == outgoing[key][j].Kind {
					if relationCode(outgoing[key][i]) == relationCode(outgoing[key][j]) {
						return relationFieldPath(outgoing[key][i]) < relationFieldPath(outgoing[key][j])
					}
					return relationCode(outgoing[key][i]) < relationCode(outgoing[key][j])
				}
				return outgoing[key][i].Kind < outgoing[key][j].Kind
			}
			return outgoing[key][i].To.ID < outgoing[key][j].To.ID
		})
	}

	queue := append([]string(nil), keys...)
	inQueue := make(map[string]bool, len(queue))
	for _, key := range queue {
		inQueue[key] = true
	}

	for len(queue) > 0 {
		srcID := queue[0]
		queue = queue[1:]
		inQueue[srcID] = false

		src := states[srcID]
		for _, relation := range outgoing[srcID] {
			dst := states[relation.To.ID]
			candidate := transferTags(relation, src)
			changed := false
			for _, tag := range candidate {
				if dst.Effective.add(tag) {
					changed = true
				}
				addPropagation(dst, relation, src, tag)
			}
			if changed && !inQueue[dst.SubjectID] {
				queue = append(queue, dst.SubjectID)
				inQueue[dst.SubjectID] = true
				sort.Strings(queue)
			}
		}
	}

	assessments := make([]model.Assessment, 0, len(keys))
	for _, key := range keys {
		state := states[key]
		evidence := mapEvidenceValues(state.Evidence)
		propagations := mapPropagationValues(state.Propagations)
		model.StableSortEvidence(evidence)
		model.StableSortPropagations(propagations)

		effectiveTags := state.Effective.list()
		assessments = append(assessments, model.Assessment{
			SubjectID:     key,
			SubjectKind:   state.SubjectKind,
			LocalTags:     state.Local.list(),
			EffectiveTags: effectiveTags,
			Certainty:     model.CertaintyFromTags(effectiveTags),
			Flags:         model.FlagsFromTags(effectiveTags),
			Evidence:      evidence,
			Propagations:  propagations,
		})
	}
	model.StableSortAssessments(assessments)
	return assessments
}

func seedAssessment(states map[string]*assessmentState, activeAssertionBySubject map[string]string, activeAssertionSet map[string]struct{}, seed model.AssessmentSeed) {
	state := states[seed.SubjectID]
	if state == nil {
		return
	}
	if seed.AssertionID != "" {
		if activeAssertionBySubject[seed.SubjectID] != seed.AssertionID {
			return
		}
	}
	if !assertionParentsActive(seed.AssertionParents, activeAssertionSet) {
		return
	}
	for _, tag := range seed.Tags {
		state.Local.add(tag)
		state.Effective.add(tag)
	}
	for _, evidence := range seed.Evidence {
		state.Evidence[evidenceKey(evidence)] = evidence
	}
}

func seedSubjectAssessment(subject kernel.Subject, state *assessmentState) {
	if subject.Kind != ext.SubjectKindKubernetesObject {
		return
	}
	obj, ok := ext.ObjectFromSubject(subject)
	if !ok {
		return
	}
	if obj.Origin.RuntimeDependent {
		addLocalTag(state, model.TagRuntimeState, model.Evidence{
			Kind:    model.EvidenceRenderer,
			Tag:     model.TagRuntimeState,
			Summary: fmt.Sprintf("%s renderer marked %s runtime-dependent", obj.Origin.Renderer, obj.ID.ShortRef()),
			Details: map[string]string{
				"renderer": obj.Origin.Renderer,
			},
		})
	}
	if obj.Origin.Metadata != nil && obj.Origin.Metadata["conditional"] == "true" {
		addLocalTag(state, model.TagConditionalInput, model.Evidence{
			Kind:    model.EvidenceRenderer,
			Tag:     model.TagConditionalInput,
			Summary: fmt.Sprintf("%s renderer marked %s conditional", obj.Origin.Renderer, obj.ID.ShortRef()),
			Details: map[string]string{
				"renderer": obj.Origin.Renderer,
			},
		})
	}
}

func seedDiagnosticAssessment(item diag.Diagnostic, states map[string]*assessmentState, subjectByID map[string]kernel.Subject, activeAssertionSet map[string]struct{}) {
	if !assertionParentsActive(item.AssertionParents, activeAssertionSet) {
		return
	}
	switch item.Code {
	case diag.CodeMissingNamespace:
		for _, subjectID := range item.SubjectIDs {
			state := states[subjectID]
			if state == nil {
				continue
			}
			summary := diagnosticSummary(item, subjectByID[subjectID])
			addLocalTag(state, model.TagMissingNamespace, diagnosticEvidence(item, model.TagMissingNamespace, summary))
			addLocalTag(state, model.TagUnsatisfiedPrerequisite, diagnosticEvidence(item, model.TagUnsatisfiedPrerequisite, summary))
		}
	case diag.CodeMissingCRD:
		for _, subjectID := range item.SubjectIDs {
			state := states[subjectID]
			if state == nil {
				continue
			}
			summary := diagnosticSummary(item, subjectByID[subjectID])
			addLocalTag(state, model.TagMissingCRD, diagnosticEvidence(item, model.TagMissingCRD, summary))
			addLocalTag(state, model.TagUnsatisfiedPrerequisite, diagnosticEvidence(item, model.TagUnsatisfiedPrerequisite, summary))
		}
	case diag.CodeUnresolvedSource:
		for _, subjectID := range item.SubjectIDs {
			state := states[subjectID]
			if state == nil {
				continue
			}
			summary := diagnosticSummary(item, subjectByID[subjectID])
			addLocalTag(state, model.TagUnresolvedSource, diagnosticEvidence(item, model.TagUnresolvedSource, summary))
			addLocalTag(state, model.TagUnsatisfiedPrerequisite, diagnosticEvidence(item, model.TagUnsatisfiedPrerequisite, summary))
		}
	case diag.CodeUnresolvedReference:
		for _, subjectID := range item.SubjectIDs {
			state := states[subjectID]
			if state == nil {
				continue
			}
			summary := diagnosticSummary(item, subjectByID[subjectID])
			addLocalTag(state, model.TagUnresolvedReference, diagnosticEvidence(item, model.TagUnresolvedReference, summary))
			addLocalTag(state, model.TagUnsatisfiedPrerequisite, diagnosticEvidence(item, model.TagUnsatisfiedPrerequisite, summary))
		}
	case diag.CodeMissingReferenceKey:
		subjectIDs := item.SubjectIDs
		if consumer := item.Details["consumer"]; consumer != "" {
			subjectIDs = []string{consumer}
		} else if len(subjectIDs) > 1 {
			subjectIDs = subjectIDs[:1]
		}
		for _, subjectID := range subjectIDs {
			state := states[subjectID]
			if state == nil {
				continue
			}
			summary := diagnosticSummary(item, subjectByID[subjectID])
			addLocalTag(state, model.TagUnresolvedReference, diagnosticEvidence(item, model.TagUnresolvedReference, summary))
			addLocalTag(state, model.TagUnsatisfiedPrerequisite, diagnosticEvidence(item, model.TagUnsatisfiedPrerequisite, summary))
		}
	case diag.CodeAmbiguousReference:
		subjectIDs := item.SubjectIDs
		if consumer := item.Details["consumer"]; consumer != "" {
			subjectIDs = []string{consumer}
		} else if len(subjectIDs) > 1 {
			subjectIDs = subjectIDs[:1]
		}
		for _, subjectID := range subjectIDs {
			state := states[subjectID]
			if state == nil {
				continue
			}
			summary := diagnosticSummary(item, subjectByID[subjectID])
			addLocalTag(state, model.TagAmbiguousReference, diagnosticEvidence(item, model.TagAmbiguousReference, summary))
		}
	}
}

func seedCycleAssessment(cycle plan.Cycle, states map[string]*assessmentState, subjectByID map[string]kernel.Subject) {
	for _, subjectID := range cycle.SubjectIDs {
		state := states[subjectID]
		if state == nil {
			continue
		}
		subject := subjectByID[subjectID]
		addLocalTag(state, model.TagCycleMember, model.Evidence{
			Kind:    model.EvidenceCycle,
			Tag:     model.TagCycleMember,
			Summary: fmt.Sprintf("%s is part of a dependency cycle of size %d", subjectSummary(subject), len(cycle.SubjectIDs)),
			Details: map[string]string{
				"cycleSize": strconv.Itoa(len(cycle.SubjectIDs)),
			},
		})
	}
}

func addLocalTag(state *assessmentState, tag model.RiskTag, evidence model.Evidence) {
	state.Local.add(tag)
	state.Effective.add(tag)
	state.Evidence[evidenceKey(evidence)] = evidence
}

func diagnosticEvidence(item diag.Diagnostic, tag model.RiskTag, summary string) model.Evidence {
	return model.Evidence{
		Kind:           model.EvidenceDiagnostic,
		Tag:            tag,
		Summary:        summary,
		DiagnosticCode: item.Code,
		Details:        cloneStringMap(item.Details),
	}
}

func diagnosticSummary(item diag.Diagnostic, subject kernel.Subject) string {
	label := subjectSummary(subject)
	if label != "" {
		return fmt.Sprintf("%s: %s", label, item.Message)
	}
	return item.Message
}

func subjectSummary(subject kernel.Subject) string {
	if subject.Title != "" {
		return subject.Title
	}
	if subject.ID != "" {
		return subject.ID
	}
	return subject.Kind
}

func transferTags(relation kernel.Relation, src *assessmentState) []model.RiskTag {
	if relation.Kind == "UncertainDependency" || relationCertainty(relation) != model.Certain {
		return []model.RiskTag{model.TagAmbiguousReference}
	}

	result := newTagSet()
	if src.Effective.has(model.TagConditionalInput) {
		result.add(model.TagConditionalInput)
	}
	if src.Effective.has(model.TagRuntimeState) {
		result.add(model.TagRuntimeState)
	}
	if src.Effective.has(model.TagAmbiguousReference) || src.Effective.has(model.TagAmbiguousUpstream) {
		result.add(model.TagAmbiguousUpstream)
	}
	if hasUnsatisfiedPrerequisite(src.Effective) {
		result.add(model.TagUnsatisfiedPrerequisite)
	}

	return result.list()
}

func relationCertainty(relation kernel.Relation) model.Certainty {
	if relation.Body == nil {
		return model.Certain
	}
	if certainty, ok := relation.Body["certainty"].(string); ok && certainty != "" {
		return model.Certainty(certainty)
	}
	return model.Certain
}

func relationCode(relation kernel.Relation) string {
	if relation.Body == nil {
		return ""
	}
	if code, ok := relation.Body["reasonCode"].(string); ok {
		return code
	}
	return ""
}

func relationFieldPath(relation kernel.Relation) string {
	if relation.Body == nil {
		return ""
	}
	if fieldPath, ok := relation.Body["sourceFieldPath"].(string); ok {
		return fieldPath
	}
	return ""
}

func hasUnsatisfiedPrerequisite(tags tagSet) bool {
	for _, tag := range []model.RiskTag{
		model.TagUnsatisfiedPrerequisite,
		model.TagMissingNamespace,
		model.TagMissingCRD,
		model.TagUnresolvedSource,
		model.TagUnresolvedReference,
	} {
		if tags.has(tag) {
			return true
		}
	}
	return false
}

func addPropagation(dst *assessmentState, relation kernel.Relation, src *assessmentState, tag model.RiskTag) {
	item := model.Propagation{
		Tag:             tag,
		FromSubjectID:   src.SubjectID,
		RelationKind:    relation.Kind,
		RelationCode:    relationCode(relation),
		SourceFieldPath: relationFieldPath(relation),
		Summary:         propagationSummary(tag, src.SubjectID, relation),
	}
	dst.Propagations[propagationKey(item)] = item
}

func propagationSummary(tag model.RiskTag, fromID string, relation kernel.Relation) string {
	summary := fmt.Sprintf("%s propagated from %s via %s", tag, fromID, relation.Kind)
	if fieldPath := relationFieldPath(relation); fieldPath != "" {
		summary += " (" + fieldPath + ")"
	}
	return summary
}

func evidenceKey(item model.Evidence) string {
	return string(item.Kind) + "|" + string(item.Tag) + "|" + item.DiagnosticCode + "|" + item.FromSubjectID + "|" + item.RelationCode + "|" + item.SourceFieldPath + "|" + item.Summary
}

func propagationKey(item model.Propagation) string {
	return string(item.Tag) + "|" + item.FromSubjectID + "|" + item.RelationKind + "|" + item.RelationCode + "|" + item.SourceFieldPath
}

func mapEvidenceValues(items map[string]model.Evidence) []model.Evidence {
	result := make([]model.Evidence, 0, len(items))
	for _, item := range items {
		result = append(result, item)
	}
	return result
}

func mapPropagationValues(items map[string]model.Propagation) []model.Propagation {
	result := make([]model.Propagation, 0, len(items))
	for _, item := range items {
		result = append(result, item)
	}
	return result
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
