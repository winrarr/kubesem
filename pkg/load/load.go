package load

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/ext/builtin"
	"kubelens/pkg/graph"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
	"kubelens/pkg/plan"
)

type Options struct {
	HelmValuesFiles []string
	Hints           []kernel.Hint
	Registry        *ext.Registry
}

type Result struct {
	RootPath      string             `json:"rootPath" yaml:"rootPath"`
	Hints         []kernel.Hint      `json:"hints,omitempty" yaml:"hints,omitempty"`
	HintUses      []kernel.HintUse   `json:"hintUses,omitempty" yaml:"hintUses,omitempty"`
	World         kernel.World       `json:"world" yaml:"world"`
	ResolvedWorld kernel.World       `json:"-" yaml:"-"`
	Targets       []ext.Target       `json:"targets" yaml:"targets"`
	Objects       []model.Object     `json:"objects" yaml:"objects"`
	Graph         graph.Graph        `json:"graph" yaml:"graph"`
	Plan          plan.Plan          `json:"plan" yaml:"plan"`
	Assessments   []model.Assessment `json:"assessments" yaml:"assessments"`
	Diagnostics   []diag.Diagnostic  `json:"diagnostics" yaml:"diagnostics"`
}

func Analyze(ctx context.Context, path string, opts Options) (Result, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return Result{}, err
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return Result{}, err
	}

	repoRoot := absPath
	if !info.IsDir() {
		repoRoot = filepath.Dir(absPath)
	}

	registry := opts.Registry
	if registry == nil {
		registry = builtin.DefaultRegistry()
	}

	analysis, err := runAnalysis(ctx, registry, kernel.Snapshot{
		InputPath: absPath,
		RepoRoot:  repoRoot,
		Hints:     append([]kernel.Hint(nil), opts.Hints...),
	}, ext.AnalyzeOptions{
		HelmValuesFiles: opts.HelmValuesFiles,
		Hints:           append([]kernel.Hint(nil), opts.Hints...),
	})
	if err != nil {
		return Result{}, err
	}

	graphResult, graphDiagnostics := graph.Build(analysis.objects, analysis.edges, analysis.diagnostics)
	planResult, planDiagnostics := plan.Build(analysis.resolvedWorld)
	allDiagnostics := append([]diag.Diagnostic(nil), graphDiagnostics...)
	allDiagnostics = append(allDiagnostics, planDiagnostics...)
	diag.StableSort(allDiagnostics)

	assessments := BuildAssessments(analysis.resolvedWorld, planResult, allDiagnostics, analysis.assessmentSeeds)

	return Result{
		RootPath:      absPath,
		Hints:         append([]kernel.Hint(nil), opts.Hints...),
		HintUses:      analysis.hintUses,
		World:         analysis.world,
		ResolvedWorld: analysis.resolvedWorld,
		Targets:       analysis.targets,
		Objects:       graphResult.Objects,
		Graph:         graphResult,
		Plan:          planResult,
		Assessments:   assessments,
		Diagnostics:   allDiagnostics,
	}, nil
}

type analysisState struct {
	world           kernel.World
	resolvedWorld   kernel.World
	targets         []ext.Target
	objects         []model.Object
	edges           []graph.Edge
	diagnostics     []diag.Diagnostic
	assessmentSeeds []model.AssessmentSeed
	hintUses        []kernel.HintUse
}

type buildDelta struct {
	subjects        bool
	relations       bool
	conditions      bool
	supersessions   bool
	planConstraints bool
	gateConstraints bool
}

func (d buildDelta) any() bool {
	return d.subjects || d.relations || d.conditions || d.supersessions || d.planConstraints || d.gateConstraints
}

func (d buildDelta) requiresRawRestart() bool {
	return d.subjects || d.relations || d.supersessions
}

func runAnalysis(ctx context.Context, registry *ext.Registry, seed kernel.Snapshot, opts ext.AnalyzeOptions) (analysisState, error) {
	subjectsByKey := map[string]kernel.Subject{}
	relationsByKey := map[string]kernel.Relation{}
	conditionsByKey := map[string]kernel.ConditionClaim{}
	supersessionsByKey := map[string]kernel.Supersession{}
	diagnosticKeys := map[string]struct{}{}
	seedKeys := map[string]struct{}{}
	hintUseKeys := map[string]struct{}{}
	planConstraintKeys := map[string]kernel.PlanConstraint{}
	gateConstraintKeys := map[string]kernel.GateConstraint{}

	state := analysisState{
		world: kernel.World{
			Subjects:        []kernel.Subject{},
			Relations:       []kernel.Relation{},
			Conditions:      []kernel.ConditionClaim{},
			Supersessions:   []kernel.Supersession{},
			PlanConstraints: []kernel.PlanConstraint{},
			GateConstraints: []kernel.GateConstraint{},
		},
		targets:         []ext.Target{},
		objects:         []model.Object{},
		edges:           []graph.Edge{},
		diagnostics:     []diag.Diagnostic{},
		assessmentSeeds: []model.AssessmentSeed{},
		hintUses:        []kernel.HintUse{},
	}

	addSubject := func(subject kernel.Subject) bool {
		if subject.ID == "" {
			return false
		}
		key := kernel.SubjectAssertionKey(subject)
		if existing, exists := subjectsByKey[key]; exists {
			merged, changed := mergeSubject(existing, subject)
			if changed {
				subjectsByKey[key] = merged
				for idx := range state.world.Subjects {
					if kernel.SubjectAssertionKey(state.world.Subjects[idx]) == key {
						state.world.Subjects[idx] = merged
						break
					}
				}
				kernel.StableSortSubjects(state.world.Subjects)
			}
			return changed
		}
		subjectsByKey[key] = subject
		state.world.Subjects = append(state.world.Subjects, subject)
		kernel.StableSortSubjects(state.world.Subjects)
		return true
	}

	addRelation := func(relation kernel.Relation) bool {
		key := kernel.RelationKey(relation)
		if _, exists := relationsByKey[key]; exists {
			return false
		}
		relationsByKey[key] = relation
		state.world.Relations = append(state.world.Relations, relation)
		kernel.StableSortRelations(state.world.Relations)
		return true
	}

	addCondition := func(item kernel.ConditionClaim) bool {
		key := kernel.ConditionClaimKey(item)
		if _, exists := conditionsByKey[key]; exists {
			return false
		}
		conditionsByKey[key] = item
		state.world.Conditions = append(state.world.Conditions, item)
		kernel.StableSortConditions(state.world.Conditions)
		return true
	}

	addSupersession := func(item kernel.Supersession) bool {
		key := kernel.SupersessionKey(item)
		if _, exists := supersessionsByKey[key]; exists {
			return false
		}
		supersessionsByKey[key] = item
		state.world.Supersessions = append(state.world.Supersessions, item)
		kernel.StableSortSupersessions(state.world.Supersessions)
		return true
	}

	addPlanConstraint := func(item kernel.PlanConstraint) bool {
		key := kernel.PlanConstraintKey(item)
		if _, exists := planConstraintKeys[key]; exists {
			return false
		}
		planConstraintKeys[key] = item
		state.world.PlanConstraints = append(state.world.PlanConstraints, item)
		kernel.StableSortPlanConstraints(state.world.PlanConstraints)
		return true
	}

	addGateConstraint := func(item kernel.GateConstraint) bool {
		key := kernel.GateConstraintKey(item)
		if _, exists := gateConstraintKeys[key]; exists {
			return false
		}
		gateConstraintKeys[key] = item
		state.world.GateConstraints = append(state.world.GateConstraints, item)
		kernel.StableSortGateConstraints(state.world.GateConstraints)
		return true
	}

	snapshotForWorld := func(stage kernel.SnapshotStage, world kernel.World) kernel.Snapshot {
		return kernel.Snapshot{
			Stage:           stage,
			InputPath:       seed.InputPath,
			RepoRoot:        seed.RepoRoot,
			Hints:           append([]kernel.Hint(nil), seed.Hints...),
			Subjects:        append([]kernel.Subject(nil), world.Subjects...),
			Relations:       append([]kernel.Relation(nil), world.Relations...),
			Conditions:      append([]kernel.ConditionClaim(nil), world.Conditions...),
			Supersessions:   append([]kernel.Supersession(nil), world.Supersessions...),
			PlanConstraints: append([]kernel.PlanConstraint(nil), world.PlanConstraints...),
			GateConstraints: append([]kernel.GateConstraint(nil), world.GateConstraints...),
		}
	}

	mergeBuildFragment := func(fragment kernel.Fragment) buildDelta {
		delta := buildDelta{}
		for _, subject := range fragment.Subjects {
			if addSubject(subject) {
				delta.subjects = true
			}
		}
		for _, relation := range fragment.Relations {
			if addRelation(relation) {
				delta.relations = true
			}
		}
		for _, condition := range fragment.Conditions {
			if addCondition(condition) {
				delta.conditions = true
			}
		}
		for _, item := range fragment.Supersessions {
			if addSupersession(item) {
				delta.supersessions = true
			}
		}
		for _, item := range fragment.PlanConstraints {
			if addPlanConstraint(item) {
				delta.planConstraints = true
			}
		}
		for _, item := range fragment.GateConstraints {
			if addGateConstraint(item) {
				delta.gateConstraints = true
			}
		}
		return delta
	}

	runBuildStage := func(stage kernel.SnapshotStage, world kernel.World) (buildDelta, error) {
		delta := buildDelta{}
		snapshot := snapshotForWorld(stage, world)
		for _, analyzer := range registry.Analyzers() {
			fragment, err := analyzer.Run(ctx, snapshot, opts)
			if err != nil {
				return buildDelta{}, fmt.Errorf("%s analyze: %w", analyzer.Name(), err)
			}
			next := mergeBuildFragment(fragment)
			delta.subjects = delta.subjects || next.subjects
			delta.relations = delta.relations || next.relations
			delta.conditions = delta.conditions || next.conditions
			delta.supersessions = delta.supersessions || next.supersessions
			delta.planConstraints = delta.planConstraints || next.planConstraints
			delta.gateConstraints = delta.gateConstraints || next.gateConstraints
		}
		return delta, nil
	}

	runBuildRawFixpoint := func() error {
		changed := true
		for changed {
			var err error
			delta, runErr := runBuildStage(kernel.SnapshotStageBuildRaw, state.world)
			changed = delta.any()
			err = runErr
			if err != nil {
				return err
			}
		}
		return nil
	}

	collectObservationFragment := func(fragment kernel.Fragment) {
		for _, item := range fragment.Diagnostics {
			key := diagnosticKey(item)
			if _, exists := diagnosticKeys[key]; exists {
				continue
			}
			diagnosticKeys[key] = struct{}{}
			state.diagnostics = append(state.diagnostics, item)
		}
		for _, item := range fragment.HintUses {
			key := item.HintKey + "|" + item.Analyzer + "|" + item.Summary + "|" + strings.Join(item.SubjectIDs, ",")
			if _, exists := hintUseKeys[key]; exists {
				continue
			}
			hintUseKeys[key] = struct{}{}
			state.hintUses = append(state.hintUses, item)
		}
		for _, seed := range fragment.AssessmentSeeds {
			key := assessmentSeedKey(seed)
			if _, exists := seedKeys[key]; exists {
				continue
			}
			seedKeys[key] = struct{}{}
			state.assessmentSeeds = append(state.assessmentSeeds, seed)
		}
	}

	runObserveStage := func(stage kernel.SnapshotStage, world kernel.World) error {
		snapshot := snapshotForWorld(stage, world)
		for _, analyzer := range registry.Analyzers() {
			fragment, err := analyzer.Run(ctx, snapshot, opts)
			if err != nil {
				return fmt.Errorf("%s analyze: %w", analyzer.Name(), err)
			}
			collectObservationFragment(fragment)
		}
		return nil
	}

	appendDiagnostic := func(item diag.Diagnostic) {
		key := diagnosticKey(item)
		if _, exists := diagnosticKeys[key]; exists {
			return
		}
		diagnosticKeys[key] = struct{}{}
		state.diagnostics = append(state.diagnostics, item)
	}

buildLoop:
	for {
		if err := runBuildRawFixpoint(); err != nil {
			return analysisState{}, err
		}

		for {
			resolvedWorld, resolutionDiagnostics := resolveWorld(state.world)
			state.resolvedWorld = resolvedWorld

			delta, err := runBuildStage(kernel.SnapshotStageBuildResolved, resolvedWorld)
			if err != nil {
				return analysisState{}, err
			}
			if !delta.any() {
				for _, item := range resolutionDiagnostics {
					appendDiagnostic(item)
				}
				break buildLoop
			}
			if delta.requiresRawRestart() {
				continue buildLoop
			}
		}
	}

	if err := runObserveStage(kernel.SnapshotStageObserveRaw, state.world); err != nil {
		return analysisState{}, err
	}
	if err := runObserveStage(kernel.SnapshotStageObserveResolved, state.resolvedWorld); err != nil {
		return analysisState{}, err
	}
	diag.StableSort(state.diagnostics)
	kernel.StableSortHintUses(state.hintUses)
	state.diagnostics = filterDiagnosticsForResolvedWorld(state.diagnostics, state.resolvedWorld)
	state.assessmentSeeds = filterAssessmentSeedsForResolvedWorld(state.assessmentSeeds, state.resolvedWorld)

	state.targets = ext.TargetsFromSubjects(state.resolvedWorld.Subjects)
	state.objects = ext.ObjectsFromSubjects(state.resolvedWorld.Subjects)
	state.edges = ext.EdgesFromRelations(state.resolvedWorld.Relations)
	appendUnusedHintDiagnostics(&state, seed.Hints)

	if len(state.targets) == 0 {
		return analysisState{}, fmt.Errorf("no analysis targets found in %s", seed.InputPath)
	}

	return state, nil
}

func HintSpecs(opts Options) []ext.HintSpec {
	registry := opts.Registry
	if registry == nil {
		registry = builtin.DefaultRegistry()
	}
	return registry.HintSpecs()
}

func diagnosticKey(item diag.Diagnostic) string {
	subjectIDs := append([]string(nil), item.SubjectIDs...)
	sort.Strings(subjectIDs)
	assertionParents := append([]string(nil), item.AssertionParents...)
	sort.Strings(assertionParents)

	detailKeys := make([]string, 0, len(item.Details))
	for key := range item.Details {
		detailKeys = append(detailKeys, key)
	}
	sort.Strings(detailKeys)
	parts := []string{item.Code, string(item.Severity), item.Message, item.Path, strings.Join(subjectIDs, ","), strings.Join(assertionParents, ",")}
	for _, key := range detailKeys {
		parts = append(parts, key+"="+item.Details[key])
	}
	return strings.Join(parts, "|")
}

func mergeSubject(existing, incoming kernel.Subject) (kernel.Subject, bool) {
	changed := false
	merged := existing

	if merged.AssertionID == "" && incoming.AssertionID != "" {
		merged.AssertionID = incoming.AssertionID
		changed = true
	}
	if merged.Kind == "" && incoming.Kind != "" {
		merged.Kind = incoming.Kind
		changed = true
	}
	if merged.Presence == "" && incoming.Presence != "" {
		merged.Presence = incoming.Presence
		changed = true
	}
	if !merged.PlanParticipant && incoming.PlanParticipant {
		merged.PlanParticipant = true
		changed = true
	}
	if merged.Title == "" && incoming.Title != "" {
		merged.Title = incoming.Title
		changed = true
	}
	if merged.Body == nil && incoming.Body != nil {
		merged.Body = cloneAnyMap(incoming.Body)
		changed = true
	} else if merged.Body != nil && incoming.Body != nil {
		for key, value := range incoming.Body {
			existingValue, exists := merged.Body[key]
			if !exists || (isZeroLike(existingValue) && !isZeroLike(value)) {
				merged.Body[key] = value
				changed = true
			}
		}
	}
	if merged.Provenance.Analyzer == "" && incoming.Provenance.Analyzer != "" {
		merged.Provenance.Analyzer = incoming.Provenance.Analyzer
		changed = true
	}
	if len(merged.Provenance.Parents) == 0 && len(incoming.Provenance.Parents) > 0 {
		merged.Provenance.Parents = append([]string(nil), incoming.Provenance.Parents...)
		changed = true
	}
	if len(merged.Provenance.Metadata) == 0 && len(incoming.Provenance.Metadata) > 0 {
		merged.Provenance.Metadata = cloneStringMapLocal(incoming.Provenance.Metadata)
		changed = true
	}
	return merged, changed
}

func resolveWorld(world kernel.World) (kernel.World, []diag.Diagnostic) {
	subjectsByID := map[string][]kernel.Subject{}
	subjectsByKey := map[string]kernel.Subject{}
	for _, subject := range world.Subjects {
		subjectsByID[subject.ID] = append(subjectsByID[subject.ID], subject)
		subjectsByKey[kernel.SubjectAssertionKey(subject)] = subject
	}
	for key := range subjectsByID {
		kernel.StableSortSubjects(subjectsByID[key])
	}

	superseded := map[string]struct{}{}
	for _, item := range world.Supersessions {
		if item.SubjectID == "" || item.WinnerAssertionID == "" || item.LoserAssertionID == "" {
			continue
		}
		winnerKey := item.SubjectID + "|" + item.WinnerAssertionID
		loserKey := item.SubjectID + "|" + item.LoserAssertionID
		if _, ok := subjectsByKey[winnerKey]; !ok {
			continue
		}
		if _, ok := subjectsByKey[loserKey]; !ok {
			continue
		}
		superseded[loserKey] = struct{}{}
	}

	resolved := kernel.World{
		Subjects:        make([]kernel.Subject, 0, len(world.Subjects)),
		Supersessions:   append([]kernel.Supersession(nil), world.Supersessions...),
		Conditions:      make([]kernel.ConditionClaim, 0, len(world.Conditions)),
		PlanConstraints: make([]kernel.PlanConstraint, 0, len(world.PlanConstraints)),
		GateConstraints: make([]kernel.GateConstraint, 0, len(world.GateConstraints)),
	}
	diagnostics := make([]diag.Diagnostic, 0)

	for subjectID, candidates := range subjectsByID {
		active := make([]kernel.Subject, 0, len(candidates))
		for _, subject := range candidates {
			if _, removed := superseded[kernel.SubjectAssertionKey(subject)]; removed {
				continue
			}
			active = append(active, subject)
		}
		switch len(active) {
		case 0:
			diagnostics = append(diagnostics, diag.Diagnostic{
				Code:     diag.CodeConflictingAssertions,
				Severity: diag.Warning,
				Message:  fmt.Sprintf("all assertions for subject %q were superseded", subjectID),
				Details: map[string]string{
					"subjectId": subjectID,
				},
			})
		case 1:
			resolved.Subjects = append(resolved.Subjects, active[0])
		default:
			kernel.StableSortSubjects(active)
			assertionIDs := make([]string, 0, len(active))
			for _, item := range active {
				assertionIDs = append(assertionIDs, kernel.SubjectAssertionID(item))
			}
			diagnostics = append(diagnostics, diag.Diagnostic{
				Code:       diag.CodeConflictingAssertions,
				Severity:   diag.Warning,
				Message:    fmt.Sprintf("subject %q has multiple active assertions with no explicit supersession", subjectID),
				SubjectIDs: []string{subjectID},
				Details: map[string]string{
					"subjectId":     subjectID,
					"assertionIds":  strings.Join(assertionIDs, ","),
					"activeCount":   fmt.Sprintf("%d", len(active)),
					"selectedClaim": kernel.SubjectAssertionID(active[0]),
				},
			})
			resolved.Subjects = append(resolved.Subjects, active[0])
		}
	}

	activeAssertionBySubject := make(map[string]string, len(resolved.Subjects))
	for _, subject := range resolved.Subjects {
		activeAssertionBySubject[subject.ID] = kernel.SubjectAssertionID(subject)
	}

	for _, relation := range world.Relations {
		if contributionTouchesSupersededParent(relation.Provenance, superseded) {
			continue
		}
		if subjectRefTouchesSupersededAssertion(relation.From, activeAssertionBySubject, superseded) {
			continue
		}
		if subjectRefTouchesSupersededAssertion(relation.To, activeAssertionBySubject, superseded) {
			continue
		}
		resolved.Relations = append(resolved.Relations, relation)
	}
	for _, item := range world.Conditions {
		if contributionTouchesSupersededParent(item.Provenance, superseded) {
			continue
		}
		if subjectRefTouchesSupersededAssertion(item.Subject, activeAssertionBySubject, superseded) {
			continue
		}
		resolved.Conditions = append(resolved.Conditions, item)
	}
	for _, item := range world.PlanConstraints {
		if contributionTouchesSupersededParent(item.Provenance, superseded) {
			continue
		}
		if constraintTouchesSupersededAssertion(item, activeAssertionBySubject, superseded) {
			continue
		}
		resolved.PlanConstraints = append(resolved.PlanConstraints, item)
	}
	for _, item := range world.GateConstraints {
		if contributionTouchesSupersededParent(item.Provenance, superseded) {
			continue
		}
		if gateConstraintTouchesSupersededAssertion(item, activeAssertionBySubject, superseded) {
			continue
		}
		resolved.GateConstraints = append(resolved.GateConstraints, item)
	}

	kernel.StableSortRelations(resolved.Relations)
	kernel.StableSortConditions(resolved.Conditions)
	kernel.StableSortPlanConstraints(resolved.PlanConstraints)
	kernel.StableSortGateConstraints(resolved.GateConstraints)
	kernel.StableSortSubjects(resolved.Subjects)
	diag.StableSort(diagnostics)
	return resolved, diagnostics
}

func subjectRefTouchesSupersededAssertion(ref kernel.SubjectRef, activeAssertionBySubject map[string]string, superseded map[string]struct{}) bool {
	if ref.ID == "" {
		return false
	}
	assertionID := ref.AssertionID
	if assertionID == "" {
		assertionID = activeAssertionBySubject[ref.ID]
	}
	if assertionID == "" {
		return false
	}
	if _, ok := superseded[ref.ID+"|"+assertionID]; ok {
		return true
	}
	return false
}

func constraintTouchesSupersededAssertion(item kernel.PlanConstraint, activeAssertionBySubject map[string]string, superseded map[string]struct{}) bool {
	for _, ref := range item.Subjects {
		if subjectRefTouchesSupersededAssertion(ref, activeAssertionBySubject, superseded) {
			return true
		}
	}
	return false
}

func gateConstraintTouchesSupersededAssertion(item kernel.GateConstraint, activeAssertionBySubject map[string]string, superseded map[string]struct{}) bool {
	if subjectRefTouchesSupersededAssertion(item.Subject, activeAssertionBySubject, superseded) {
		return true
	}
	for _, ref := range item.Requires {
		if subjectRefTouchesSupersededAssertion(ref.Subject, activeAssertionBySubject, superseded) {
			return true
		}
	}
	return false
}

func contributionTouchesSupersededParent(provenance kernel.Provenance, superseded map[string]struct{}) bool {
	for _, parent := range provenance.Parents {
		if _, ok := superseded[parent]; ok {
			return true
		}
	}
	return false
}

func appendUnusedHintDiagnostics(state *analysisState, hints []kernel.Hint) {
	used := map[string]struct{}{}
	for _, item := range state.hintUses {
		used[item.HintKey] = struct{}{}
	}
	for _, hint := range hints {
		key := kernel.HintKey(hint)
		if _, exists := used[key]; exists {
			continue
		}
		state.diagnostics = append(state.diagnostics, diag.Diagnostic{
			Code:     diag.CodeUnusedHint,
			Severity: diag.Warning,
			Message:  fmt.Sprintf("hint %q was provided but not consumed by any analyzer", hint.Kind),
			Details: map[string]string{
				"hintKey": key,
			},
		})
	}
	diag.StableSort(state.diagnostics)
}

func assessmentSeedKey(seed model.AssessmentSeed) string {
	parents := append([]string(nil), seed.AssertionParents...)
	sort.Strings(parents)
	return seed.SubjectID + "|" + seed.AssertionID + "|" + strings.Join(parents, ",") + "|" + riskTagsKey(seed.Tags) + "|" + seedEvidenceKey(seed.Evidence)
}

func filterDiagnosticsForResolvedWorld(items []diag.Diagnostic, world kernel.World) []diag.Diagnostic {
	if len(items) == 0 {
		return nil
	}
	activeSet := activeAssertionSet(world)
	filtered := make([]diag.Diagnostic, 0, len(items))
	for _, item := range items {
		if !assertionParentsActive(item.AssertionParents, activeSet) {
			continue
		}
		filtered = append(filtered, item)
	}
	diag.StableSort(filtered)
	return filtered
}

func filterAssessmentSeedsForResolvedWorld(items []model.AssessmentSeed, world kernel.World) []model.AssessmentSeed {
	if len(items) == 0 {
		return nil
	}
	activeBySubject := activeAssertionBySubject(world)
	activeSet := activeAssertionSet(world)
	filtered := make([]model.AssessmentSeed, 0, len(items))
	for _, item := range items {
		if item.AssertionID != "" {
			if activeAssertion, ok := activeBySubject[item.SubjectID]; !ok || activeAssertion != item.AssertionID {
				continue
			}
		}
		if !assertionParentsActive(item.AssertionParents, activeSet) {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func activeAssertionBySubject(world kernel.World) map[string]string {
	items := make(map[string]string, len(world.Subjects))
	for _, subject := range world.Subjects {
		items[subject.ID] = kernel.SubjectAssertionID(subject)
	}
	return items
}

func activeAssertionSet(world kernel.World) map[string]struct{} {
	items := make(map[string]struct{}, len(world.Subjects))
	for _, subject := range world.Subjects {
		items[kernel.SubjectAssertionKey(subject)] = struct{}{}
	}
	return items
}

func assertionParentsActive(parents []string, active map[string]struct{}) bool {
	for _, parent := range parents {
		if _, ok := active[parent]; !ok {
			return false
		}
	}
	return true
}

func riskTagsKey(tags []model.RiskTag) string {
	items := append([]model.RiskTag(nil), tags...)
	sort.Slice(items, func(i, j int) bool { return items[i] < items[j] })
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, string(item))
	}
	return strings.Join(parts, ",")
}

func seedEvidenceKey(items []model.Evidence) string {
	copied := append([]model.Evidence(nil), items...)
	model.StableSortEvidence(copied)
	parts := make([]string, 0, len(copied))
	for _, item := range copied {
		parts = append(parts, string(item.Kind)+"|"+string(item.Tag)+"|"+item.DiagnosticCode+"|"+item.FromSubjectID+"|"+item.RelationKind+"|"+item.RelationCode+"|"+item.SourceFieldPath+"|"+item.Summary)
	}
	return strings.Join(parts, ";")
}

func cloneAnyMap(values map[string]any) map[string]any {
	if len(values) == 0 {
		return nil
	}
	cloned := make(map[string]any, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

func isZeroLike(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return typed == ""
	case bool:
		return !typed
	case int:
		return typed == 0
	case int64:
		return typed == 0
	case float64:
		return typed == 0
	case []any:
		return len(typed) == 0
	case []string:
		return len(typed) == 0
	case map[string]any:
		return len(typed) == 0
	case map[string]string:
		return len(typed) == 0
	default:
		return false
	}
}

func cloneStringMapLocal(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	cloned := make(map[string]string, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}
