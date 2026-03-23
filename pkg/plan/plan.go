package plan

import (
	"fmt"
	"sort"

	"kubelens/pkg/diag"
	"kubelens/pkg/kernel"
)

type Phase struct {
	Index      int      `json:"index" yaml:"index"`
	SubjectIDs []string `json:"subjectIds" yaml:"subjectIds"`
}

type Cycle struct {
	SubjectIDs []string `json:"subjectIds" yaml:"subjectIds"`
}

type Plan struct {
	Phases []Phase `json:"phases" yaml:"phases"`
	Cycles []Cycle `json:"cycles,omitempty" yaml:"cycles,omitempty"`
}

func Build(world kernel.World) (Plan, []diag.Diagnostic) {
	subjects := make(map[string]kernel.Subject, len(world.Subjects))
	order := make([]string, 0, len(world.Subjects))
	for _, subject := range world.Subjects {
		subjects[subject.ID] = subject
		if !subject.PlanParticipant {
			continue
		}
		order = append(order, subject.ID)
	}
	sort.Strings(order)

	excluded := map[string]bool{}
	for _, subjectID := range order {
		if subject, ok := subjects[subjectID]; ok && !subject.PlanParticipant {
			excluded[subjectID] = true
		}
	}

	samePhase := newDisjointSet(order)
	for _, item := range world.PlanConstraints {
		if item.Kind != kernel.PlanConstraintSamePhase {
			continue
		}
		ids := existingSubjectIDs(subjects, item.Subjects)
		if len(ids) < 2 {
			continue
		}
		base := ids[0]
		for _, id := range ids[1:] {
			samePhase.union(base, id)
		}
	}

	groupMembers := make(map[string][]string, len(order))
	for _, subjectID := range order {
		root := samePhase.find(subjectID)
		groupMembers[root] = append(groupMembers[root], subjectID)
	}

	groupIDByNode := make(map[string]string, len(order))
	groupKeys := make([]string, 0, len(groupMembers))
	groupNodes := make(map[string][]string, len(groupMembers))
	for _, members := range groupMembers {
		sort.Strings(members)
		groupID := members[0]
		groupKeys = append(groupKeys, groupID)
		groupNodes[groupID] = members
		for _, subjectID := range members {
			groupIDByNode[subjectID] = groupID
		}
	}
	sort.Strings(groupKeys)

	groupBasePhase := make(map[string]int, len(groupKeys))
	for _, item := range world.PlanConstraints {
		switch item.Kind {
		case kernel.PlanConstraintExclude:
			for _, id := range existingSubjectIDs(subjects, item.Subjects) {
				excluded[id] = true
			}
		case kernel.PlanConstraintMinPhase:
			minPhase := constraintMinPhase(item)
			for _, id := range existingSubjectIDs(subjects, item.Subjects) {
				groupID := groupIDByNode[id]
				if minPhase > groupBasePhase[groupID] {
					groupBasePhase[groupID] = minPhase
				}
			}
		}
	}

	groupAdj := make(map[string]map[string]struct{}, len(groupKeys))
	selfLoop := map[string]bool{}
	for _, groupID := range groupKeys {
		groupAdj[groupID] = map[string]struct{}{}
	}

	addEdge := func(fromID, toID string, allowSelfLoop bool) {
		fromGroup := groupIDByNode[fromID]
		toGroup := groupIDByNode[toID]
		if fromGroup == "" || toGroup == "" {
			return
		}
		if fromGroup == toGroup {
			if allowSelfLoop && fromID == toID {
				selfLoop[fromGroup] = true
			}
			return
		}
		groupAdj[fromGroup][toGroup] = struct{}{}
	}

	rawPlanAdj := make(map[string][]string, len(world.Relations))
	for _, relation := range world.Relations {
		if !planDependency(relation) {
			continue
		}
		if _, ok := subjects[relation.From.ID]; !ok {
			continue
		}
		if _, ok := subjects[relation.To.ID]; !ok {
			continue
		}
		rawPlanAdj[relation.From.ID] = append(rawPlanAdj[relation.From.ID], relation.To.ID)
	}
	for key := range rawPlanAdj {
		sort.Strings(rawPlanAdj[key])
	}

	for _, subjectID := range order {
		seen := map[string]struct{}{subjectID: {}}
		queue := append([]string(nil), rawPlanAdj[subjectID]...)
		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]
			if current == subjectID {
				addEdge(subjectID, current, true)
				continue
			}
			if _, alreadySeen := seen[current]; alreadySeen {
				continue
			}
			seen[current] = struct{}{}
			addEdge(subjectID, current, false)
			queue = append(queue, rawPlanAdj[current]...)
		}
	}
	for _, item := range world.PlanConstraints {
		if item.Kind != kernel.PlanConstraintBefore {
			continue
		}
		ids := existingSubjectIDs(subjects, item.Subjects)
		if len(ids) < 2 {
			continue
		}
		from := ids[0]
		for _, to := range ids[1:] {
			addEdge(from, to, false)
		}
	}
	for _, item := range world.GateConstraints {
		if _, ok := subjects[item.Subject.ID]; !ok {
			continue
		}
		for _, requirement := range item.Requires {
			if requirement.Subject.ID == "" || requirement.Subject.ID == item.Subject.ID {
				continue
			}
			if _, ok := subjects[requirement.Subject.ID]; !ok {
				continue
			}
			addEdge(requirement.Subject.ID, item.Subject.ID, false)
		}
	}

	adj := make(map[string][]string, len(groupAdj))
	for key, targets := range groupAdj {
		for target := range targets {
			adj[key] = append(adj[key], target)
		}
		sort.Strings(adj[key])
	}

	sccs := tarjan(groupKeys, adj)
	componentOf := map[string]int{}
	for idx, component := range sccs {
		for _, node := range component {
			componentOf[node] = idx
		}
	}

	diagnostics := make([]diag.Diagnostic, 0)
	cycles := make([]Cycle, 0)
	for _, component := range sccs {
		if len(component) == 1 && !selfLoop[component[0]] {
			continue
		}
		subjectIDs := flattenGroups(groupNodes, component)
		cycles = append(cycles, Cycle{SubjectIDs: subjectIDs})
		diagnostics = append(diagnostics, diag.Diagnostic{
			Code:       diag.CodeStronglyConnectedCycle,
			Severity:   diag.Warning,
			Message:    fmt.Sprintf("detected dependency cycle involving %d subjects", len(subjectIDs)),
			SubjectIDs: append([]string(nil), subjectIDs...),
		})
	}

	componentAdj := make(map[int]map[int]struct{}, len(sccs))
	inDegree := make(map[int]int, len(sccs))
	componentBasePhase := make(map[int]int, len(sccs))
	for idx, component := range sccs {
		base := 0
		for _, groupID := range component {
			if minPhase := groupBasePhase[groupID]; minPhase > base {
				base = minPhase
			}
		}
		componentBasePhase[idx] = base
		componentAdj[idx] = map[int]struct{}{}
	}

	for from, tos := range adj {
		fromComponent := componentOf[from]
		for _, to := range tos {
			toComponent := componentOf[to]
			if fromComponent == toComponent {
				continue
			}
			if _, exists := componentAdj[fromComponent][toComponent]; exists {
				continue
			}
			componentAdj[fromComponent][toComponent] = struct{}{}
			inDegree[toComponent]++
		}
	}

	componentPhase := make(map[int]int, len(sccs))
	ready := make([]int, 0)
	for idx := range sccs {
		componentPhase[idx] = componentBasePhase[idx]
		if inDegree[idx] == 0 {
			ready = append(ready, idx)
		}
	}
	sort.Slice(ready, func(i, j int) bool {
		return componentKey(sccs[ready[i]]) < componentKey(sccs[ready[j]])
	})

	for len(ready) > 0 {
		current := ready[0]
		ready = ready[1:]
		for next := range componentAdj[current] {
			if candidate := componentPhase[current] + 1; candidate > componentPhase[next] {
				componentPhase[next] = candidate
			}
			inDegree[next]--
			if inDegree[next] == 0 {
				ready = append(ready, next)
			}
		}
		sort.Slice(ready, func(i, j int) bool {
			return componentKey(sccs[ready[i]]) < componentKey(sccs[ready[j]])
		})
	}

	byPhase := map[int][]string{}
	for idx, component := range sccs {
		phaseIndex := componentPhase[idx]
		for _, groupID := range component {
			for _, subjectID := range groupNodes[groupID] {
				if excluded[subjectID] {
					continue
				}
				byPhase[phaseIndex] = append(byPhase[phaseIndex], subjectID)
			}
		}
	}

	phaseIndices := make([]int, 0, len(byPhase))
	for phaseIndex := range byPhase {
		phaseIndices = append(phaseIndices, phaseIndex)
	}
	sort.Ints(phaseIndices)

	phases := make([]Phase, 0, len(phaseIndices))
	for _, rawPhase := range phaseIndices {
		subjectIDs := byPhase[rawPhase]
		if len(subjectIDs) == 0 {
			continue
		}
		sort.Strings(subjectIDs)
		phases = append(phases, Phase{
			Index:      len(phases) + 1,
			SubjectIDs: subjectIDs,
		})
	}

	diag.StableSort(diagnostics)
	return Plan{Phases: phases, Cycles: cycles}, diagnostics
}

func componentKey(component []string) string {
	keys := append([]string(nil), component...)
	sort.Strings(keys)
	return keys[0]
}

func tarjan(order []string, adj map[string][]string) [][]string {
	index := 0
	stack := make([]string, 0)
	onStack := map[string]bool{}
	indices := map[string]int{}
	lowlink := map[string]int{}
	components := make([][]string, 0)

	var strongConnect func(string)
	strongConnect = func(node string) {
		indices[node] = index
		lowlink[node] = index
		index++
		stack = append(stack, node)
		onStack[node] = true

		for _, neighbor := range adj[node] {
			if _, seen := indices[neighbor]; !seen {
				strongConnect(neighbor)
				if lowlink[neighbor] < lowlink[node] {
					lowlink[node] = lowlink[neighbor]
				}
				continue
			}
			if onStack[neighbor] && indices[neighbor] < lowlink[node] {
				lowlink[node] = indices[neighbor]
			}
		}

		if lowlink[node] != indices[node] {
			return
		}

		component := make([]string, 0)
		for {
			last := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[last] = false
			component = append(component, last)
			if last == node {
				break
			}
		}
		sort.Strings(component)
		components = append(components, component)
	}

	for _, node := range order {
		if _, seen := indices[node]; !seen {
			strongConnect(node)
		}
	}

	sort.Slice(components, func(i, j int) bool {
		return componentKey(components[i]) < componentKey(components[j])
	})
	return components
}

func existingSubjectIDs(subjects map[string]kernel.Subject, refs []kernel.SubjectRef) []string {
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		if _, ok := subjects[ref.ID]; !ok {
			continue
		}
		ids = append(ids, ref.ID)
	}
	return ids
}

func flattenGroups(groups map[string][]string, groupIDs []string) []string {
	subjectIDs := make([]string, 0)
	for _, groupID := range groupIDs {
		subjectIDs = append(subjectIDs, groups[groupID]...)
	}
	sort.Strings(subjectIDs)
	return subjectIDs
}

func constraintMinPhase(item kernel.PlanConstraint) int {
	if item.Body == nil {
		return 0
	}
	switch value := item.Body["minPhase"].(type) {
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

func planDependency(relation kernel.Relation) bool {
	if relation.Body == nil {
		return false
	}
	value, _ := relation.Body["planDependency"].(bool)
	return value
}

type disjointSet struct {
	parent map[string]string
	rank   map[string]int
}

func newDisjointSet(keys []string) *disjointSet {
	parent := make(map[string]string, len(keys))
	rank := make(map[string]int, len(keys))
	for _, key := range keys {
		parent[key] = key
	}
	return &disjointSet{parent: parent, rank: rank}
}

func (d *disjointSet) find(key string) string {
	parent, ok := d.parent[key]
	if !ok {
		return ""
	}
	if parent == key {
		return key
	}
	root := d.find(parent)
	d.parent[key] = root
	return root
}

func (d *disjointSet) union(left, right string) {
	leftRoot := d.find(left)
	rightRoot := d.find(right)
	if leftRoot == "" || rightRoot == "" || leftRoot == rightRoot {
		return
	}
	leftRank := d.rank[leftRoot]
	rightRank := d.rank[rightRoot]
	if leftRank < rightRank {
		d.parent[leftRoot] = rightRoot
		return
	}
	if leftRank > rightRank {
		d.parent[rightRoot] = leftRoot
		return
	}
	d.parent[rightRoot] = leftRoot
	d.rank[leftRoot]++
}
