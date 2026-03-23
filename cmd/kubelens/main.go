package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"sigs.k8s.io/yaml"

	"kubelens/pkg/config"
	"kubelens/pkg/diag"
	"kubelens/pkg/ext"
	"kubelens/pkg/kernel"
	"kubelens/pkg/load"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return usageError()
	}

	switch args[0] {
	case "analyze":
		return runAnalyze(ctx, args[1:], out)
	case "render":
		return runRender(ctx, args[1:], out)
	case "graph":
		return runGraph(ctx, args[1:], out)
	case "plan":
		return runPlan(ctx, args[1:], out)
	case "diagnose":
		return runDiagnose(ctx, args[1:], out)
	case "explain":
		return runExplain(ctx, args[1:], out)
	case "impact":
		return runImpact(ctx, args[1:], out)
	case "hints":
		return runHints(ctx, args[1:], out)
	default:
		return usageError()
	}
}

type analysisFlags struct {
	output     *string
	hintsPath  *string
	configPath *string
}

func addAnalysisFlags(fs *flag.FlagSet, defaultOutput, outputHelp string) analysisFlags {
	return analysisFlags{
		output:     fs.String("output", defaultOutput, outputHelp),
		hintsPath:  fs.String("hints", "", "path to a YAML or JSON hints file"),
		configPath: fs.String("config", "", "path to an analyzer config file"),
	}
}

func (f analysisFlags) options(ctx context.Context) (load.Options, error) {
	return loadOptions(ctx, *f.hintsPath, *f.configPath)
}

func runAnalyze(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	flags := addAnalysisFlags(fs, "json", "json|yaml|text")
	if err := fs.Parse(normalizeFlagArgs(args)); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: kubelens analyze <path> --output json|yaml|text [--hints file] [--config file]")
	}

	options, err := flags.options(ctx)
	if err != nil {
		return err
	}
	document, err := load.AnalyzeDocument(ctx, fs.Arg(0), options)
	if err != nil {
		return err
	}
	switch *flags.output {
	case "json", "yaml":
		return writeStructured(out, *flags.output, document)
	case "text":
		_, err := io.WriteString(out, analyzeAsText(document))
		return err
	default:
		return fmt.Errorf("unsupported analyze output %q", *flags.output)
	}
}

func runRender(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	flags := addAnalysisFlags(fs, "json", "json|yaml")
	if err := fs.Parse(normalizeFlagArgs(args)); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: kubelens render <path> --output json|yaml [--hints file] [--config file]")
	}
	options, err := flags.options(ctx)
	if err != nil {
		return err
	}
	result, err := load.Analyze(ctx, fs.Arg(0), options)
	if err != nil {
		return err
	}
	return writeStructured(out, *flags.output, result.Objects)
}

func runGraph(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("graph", flag.ContinueOnError)
	flags := addAnalysisFlags(fs, "json", "json|dot|mermaid")
	view := fs.String("view", "", "subject|object")
	if err := fs.Parse(normalizeFlagArgs(args)); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: kubelens graph <path> --output json|dot|mermaid [--view subject|object] [--hints file] [--config file]")
	}
	options, err := flags.options(ctx)
	if err != nil {
		return err
	}
	document, err := load.AnalyzeDocument(ctx, fs.Arg(0), options)
	if err != nil {
		return err
	}
	selectedView := *view
	if selectedView == "" {
		if *flags.output == "json" {
			selectedView = "subject"
		} else {
			selectedView = "object"
		}
	}

	switch *flags.output {
	case "json":
		switch selectedView {
		case "subject":
			return writeJSON(out, subjectGraphView{
				Subjects:        document.Subjects,
				Relations:       document.Relations,
				Conditions:      document.Conditions,
				GateConstraints: document.GateConstraints,
			})
		case "object":
			return writeJSON(out, objectGraphView{
				Objects: document.Objects,
				Edges:   document.Edges,
			})
		default:
			return fmt.Errorf("unsupported graph view %q", selectedView)
		}
	case "dot":
		switch selectedView {
		case "subject":
			_, err := io.WriteString(out, subjectGraphAsDOT(document))
			return err
		case "object":
			_, err := io.WriteString(out, objectGraphAsDOT(document))
			return err
		default:
			return fmt.Errorf("unsupported graph view %q", selectedView)
		}
	case "mermaid":
		switch selectedView {
		case "subject":
			_, err := io.WriteString(out, subjectGraphAsMermaid(document))
			return err
		case "object":
			_, err := io.WriteString(out, objectGraphAsMermaid(document))
			return err
		default:
			return fmt.Errorf("unsupported graph view %q", selectedView)
		}
	default:
		return fmt.Errorf("unsupported graph output %q", *flags.output)
	}
}

func runPlan(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	flags := addAnalysisFlags(fs, "json", "json|text")
	if err := fs.Parse(normalizeFlagArgs(args)); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: kubelens plan <path> --output json|text [--hints file] [--config file]")
	}
	options, err := flags.options(ctx)
	if err != nil {
		return err
	}
	result, err := load.Analyze(ctx, fs.Arg(0), options)
	if err != nil {
		return err
	}
	if *flags.output == "json" {
		return writeJSON(out, result.Plan)
	}
	if *flags.output == "text" {
		_, err := io.WriteString(out, planAsText(result))
		return err
	}
	return fmt.Errorf("unsupported plan output %q", *flags.output)
}

func runDiagnose(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("diagnose", flag.ContinueOnError)
	flags := addAnalysisFlags(fs, "json", "json|text")
	if err := fs.Parse(normalizeFlagArgs(args)); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: kubelens diagnose <path> --output json|text [--hints file] [--config file]")
	}
	options, err := flags.options(ctx)
	if err != nil {
		return err
	}
	result, err := load.Analyze(ctx, fs.Arg(0), options)
	if err != nil {
		return err
	}
	if *flags.output == "json" {
		return writeJSON(out, result.Diagnostics)
	}
	if *flags.output == "text" {
		_, err := io.WriteString(out, diagnosticsAsText(result.Diagnostics))
		return err
	}
	return fmt.Errorf("unsupported diagnose output %q", *flags.output)
}

func runExplain(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: kubelens explain <subject|object|relation|edge> ...")
	}

	switch args[0] {
	case "subject":
		return runExplainSubject(ctx, args[1:], out)
	case "object":
		return runExplainObject(ctx, args[1:], out)
	case "relation":
		return runExplainRelation(ctx, args[1:], out)
	case "edge":
		return runExplainEdge(ctx, args[1:], out)
	default:
		return errors.New("usage: kubelens explain <subject|object|relation|edge> ...")
	}
}

func runExplainSubject(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("explain subject", flag.ContinueOnError)
	flags := addAnalysisFlags(fs, "text", "json|yaml|text")
	if err := fs.Parse(normalizeFlagArgs(args)); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return errors.New("usage: kubelens explain subject <path> <subject-id> --output json|yaml|text [--hints file] [--config file]")
	}

	options, err := flags.options(ctx)
	if err != nil {
		return err
	}
	document, err := load.AnalyzeDocument(ctx, fs.Arg(0), options)
	if err != nil {
		return err
	}
	explanation, err := document.ExplainSubject(fs.Arg(1))
	if err != nil {
		return err
	}

	switch *flags.output {
	case "json", "yaml":
		return writeStructured(out, *flags.output, explanation)
	case "text":
		_, err := io.WriteString(out, subjectExplanationAsText(explanation))
		return err
	default:
		return fmt.Errorf("unsupported explain subject output %q", *flags.output)
	}
}

func runExplainObject(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("explain object", flag.ContinueOnError)
	flags := addAnalysisFlags(fs, "text", "json|yaml|text")
	if err := fs.Parse(normalizeFlagArgs(args)); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return errors.New("usage: kubelens explain object <path> <object-key> --output json|yaml|text [--hints file] [--config file]")
	}

	options, err := flags.options(ctx)
	if err != nil {
		return err
	}
	document, err := load.AnalyzeDocument(ctx, fs.Arg(0), options)
	if err != nil {
		return err
	}
	explanation, err := document.ExplainObject(fs.Arg(1))
	if err != nil {
		return err
	}

	switch *flags.output {
	case "json", "yaml":
		return writeStructured(out, *flags.output, explanation)
	case "text":
		_, err := io.WriteString(out, objectExplanationAsText(explanation))
		return err
	default:
		return fmt.Errorf("unsupported explain object output %q", *flags.output)
	}
}

func runExplainEdge(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("explain edge", flag.ContinueOnError)
	flags := addAnalysisFlags(fs, "text", "json|yaml|text")
	if err := fs.Parse(normalizeFlagArgs(args)); err != nil {
		return err
	}
	if fs.NArg() != 3 {
		return errors.New("usage: kubelens explain edge <path> <from-key> <to-key> --output json|yaml|text [--hints file] [--config file]")
	}

	options, err := flags.options(ctx)
	if err != nil {
		return err
	}
	document, err := load.AnalyzeDocument(ctx, fs.Arg(0), options)
	if err != nil {
		return err
	}
	explanation, err := document.ExplainEdge(fs.Arg(1), fs.Arg(2))
	if err != nil {
		return err
	}

	switch *flags.output {
	case "json", "yaml":
		return writeStructured(out, *flags.output, explanation)
	case "text":
		_, err := io.WriteString(out, edgeExplanationAsText(explanation))
		return err
	default:
		return fmt.Errorf("unsupported explain edge output %q", *flags.output)
	}
}

func runExplainRelation(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("explain relation", flag.ContinueOnError)
	flags := addAnalysisFlags(fs, "text", "json|yaml|text")
	if err := fs.Parse(normalizeFlagArgs(args)); err != nil {
		return err
	}
	if fs.NArg() != 3 {
		return errors.New("usage: kubelens explain relation <path> <from-subject-id> <to-subject-id> --output json|yaml|text [--hints file] [--config file]")
	}

	options, err := flags.options(ctx)
	if err != nil {
		return err
	}
	document, err := load.AnalyzeDocument(ctx, fs.Arg(0), options)
	if err != nil {
		return err
	}
	explanation, err := document.ExplainRelation(fs.Arg(1), fs.Arg(2))
	if err != nil {
		return err
	}

	switch *flags.output {
	case "json", "yaml":
		return writeStructured(out, *flags.output, explanation)
	case "text":
		_, err := io.WriteString(out, relationExplanationAsText(explanation))
		return err
	default:
		return fmt.Errorf("unsupported explain relation output %q", *flags.output)
	}
}

func runImpact(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("impact", flag.ContinueOnError)
	flags := addAnalysisFlags(fs, "text", "json|yaml|text")
	if err := fs.Parse(normalizeFlagArgs(args)); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return errors.New("usage: kubelens impact <path> <subject-id> --output json|yaml|text [--hints file] [--config file]")
	}

	options, err := flags.options(ctx)
	if err != nil {
		return err
	}
	document, err := load.AnalyzeDocument(ctx, fs.Arg(0), options)
	if err != nil {
		return err
	}
	report, err := document.ImpactSubject(fs.Arg(1))
	if err != nil {
		return err
	}

	switch *flags.output {
	case "json", "yaml":
		return writeStructured(out, *flags.output, report)
	case "text":
		_, err := io.WriteString(out, impactAsText(report))
		return err
	default:
		return fmt.Errorf("unsupported impact output %q", *flags.output)
	}
}

func runHints(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("hints", flag.ContinueOnError)
	output := fs.String("output", "text", "json|yaml|text")
	configPath := fs.String("config", "", "path to an analyzer config file")
	if err := fs.Parse(normalizeFlagArgs(args)); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: kubelens hints --output json|yaml|text [--config file]")
	}

	options, err := loadOptions(ctx, "", *configPath)
	if err != nil {
		return err
	}
	specs := load.HintSpecs(options)
	switch *output {
	case "json", "yaml":
		return writeStructured(out, *output, specs)
	case "text":
		_, err := io.WriteString(out, hintsAsText(specs))
		return err
	default:
		return fmt.Errorf("unsupported hints output %q", *output)
	}
}

func usageError() error {
	return errors.New("usage: kubelens <analyze|render|graph|plan|diagnose|explain|impact|hints> ...")
}

func writeStructured(out io.Writer, format string, value any) error {
	switch format {
	case "json":
		return writeJSON(out, value)
	case "yaml":
		return writeYAML(out, value)
	default:
		return fmt.Errorf("unsupported output %q", format)
	}
}

func writeJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func writeYAML(out io.Writer, value any) error {
	data, err := yaml.Marshal(value)
	if err != nil {
		return err
	}
	_, err = out.Write(data)
	return err
}

func loadOptions(ctx context.Context, hintsPath, configPath string) (load.Options, error) {
	hints, err := readHints(hintsPath)
	if err != nil {
		return load.Options{}, err
	}
	registry, err := config.RegistryFromPath(ctx, configPath)
	if err != nil {
		return load.Options{}, err
	}
	return load.Options{
		Hints:    hints,
		Registry: registry,
	}, nil
}

func readHints(path string) ([]kernel.Hint, error) {
	if path == "" {
		return nil, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	type hintDocument struct {
		Hints []rawHint `json:"hints" yaml:"hints"`
	}

	trimmed := bytes.TrimSpace(data)
	var document hintDocument
	if len(trimmed) > 0 && trimmed[0] == '{' {
		if err := yaml.UnmarshalStrict(data, &document); err != nil {
			return nil, fmt.Errorf("parse hints file %s: %w", path, err)
		}
		return normalizeHints(path, document.Hints), nil
	}
	if err := yaml.UnmarshalStrict(data, &document); err == nil && len(document.Hints) > 0 {
		return normalizeHints(path, document.Hints), nil
	}

	var hints []rawHint
	if err := yaml.UnmarshalStrict(data, &hints); err != nil {
		return nil, fmt.Errorf("parse hints file %s: %w", path, err)
	}
	return normalizeHints(path, hints), nil
}

type rawHint struct {
	Kind     string              `json:"kind" yaml:"kind"`
	Targets  []kernel.HintTarget `json:"targets,omitempty" yaml:"targets,omitempty"`
	Payload  map[string]any      `json:"payload,omitempty" yaml:"payload,omitempty"`
	Metadata map[string]any      `json:"metadata,omitempty" yaml:"metadata,omitempty"`
}

func normalizeHints(path string, hints []rawHint) []kernel.Hint {
	baseDir := filepath.Dir(path)
	normalized := make([]kernel.Hint, 0, len(hints))
	for _, hint := range hints {
		normalizedHint := kernel.Hint{
			Kind:     hint.Kind,
			Targets:  append([]kernel.HintTarget(nil), hint.Targets...),
			Payload:  normalizeHintMap(baseDir, hint.Payload),
			Metadata: normalizeHintMap(baseDir, hint.Metadata),
		}
		normalized = append(normalized, normalizedHint)
	}
	kernel.StableSortHints(normalized)
	return normalized
}

func normalizeHintMap(baseDir string, values map[string]any) map[string]any {
	if len(values) == 0 {
		return nil
	}
	normalized := make(map[string]any, len(values))
	for key, value := range values {
		switch typed := value.(type) {
		case string:
			if shouldResolveHintPath(key, typed) && !filepath.IsAbs(typed) {
				typed = filepath.Clean(filepath.Join(baseDir, typed))
			}
			normalized[key] = typed
		case map[string]any:
			normalized[key] = normalizeHintMap(baseDir, typed)
		case []any:
			items := make([]any, 0, len(typed))
			for _, item := range typed {
				if nested, ok := item.(map[string]any); ok {
					items = append(items, normalizeHintMap(baseDir, nested))
					continue
				}
				items = append(items, item)
			}
			normalized[key] = items
		default:
			normalized[key] = value
		}
	}
	return normalized
}

func shouldResolveHintPath(key, value string) bool {
	if value == "" {
		return false
	}
	switch key {
	case "artifactRoot", "localPath", "path", "rootPath":
		return true
	default:
		return strings.HasSuffix(key, "Path") || strings.HasSuffix(key, "Root")
	}
}

type subjectGraphView struct {
	Subjects        []kernel.Subject            `json:"subjects" yaml:"subjects"`
	Relations       []load.RelationRecord       `json:"relations" yaml:"relations"`
	Conditions      []load.ConditionRecord      `json:"conditions,omitempty" yaml:"conditions,omitempty"`
	GateConstraints []load.GateConstraintRecord `json:"gateConstraints,omitempty" yaml:"gateConstraints,omitempty"`
}

type objectGraphView struct {
	Objects []load.ObjectRecord `json:"objects" yaml:"objects"`
	Edges   []load.EdgeRecord   `json:"edges" yaml:"edges"`
}

func objectGraphAsDOT(document load.Document) string {
	var b strings.Builder
	b.WriteString("digraph kubelens {\n")
	for _, obj := range document.Objects {
		fmt.Fprintf(&b, "  %q [label=%q];\n", obj.Key, obj.ID.ShortRef())
	}
	for _, edge := range document.Edges {
		fmt.Fprintf(&b, "  %q -> %q [label=%q];\n", edge.From, edge.To, edge.Kind)
	}
	b.WriteString("}\n")
	return b.String()
}

func objectGraphAsMermaid(document load.Document) string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	for _, obj := range document.Objects {
		fmt.Fprintf(&b, "  %s[%q]\n", mermaidID(obj.Key), obj.ID.ShortRef())
	}
	for _, edge := range document.Edges {
		fmt.Fprintf(&b, "  %s -->|%s| %s\n", mermaidID(edge.From), edge.Kind, mermaidID(edge.To))
	}
	return b.String()
}

func subjectGraphAsDOT(document load.Document) string {
	var b strings.Builder
	b.WriteString("digraph kubelens {\n")
	for _, subject := range document.Subjects {
		fmt.Fprintf(&b, "  %q [label=%q];\n", subject.ID, subjectLabel(subject))
	}
	for _, relation := range document.Relations {
		fmt.Fprintf(&b, "  %q -> %q [label=%q];\n", relation.From.ID, relation.To.ID, relation.Kind)
	}
	for _, gate := range document.GateConstraints {
		for _, requirement := range gate.Requires {
			fmt.Fprintf(&b, "  %q -> %q [label=%q,style=dashed];\n", requirement.Subject.ID, gate.Subject.ID, "gate:"+requirement.Name)
		}
	}
	b.WriteString("}\n")
	return b.String()
}

func subjectGraphAsMermaid(document load.Document) string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	for _, subject := range document.Subjects {
		fmt.Fprintf(&b, "  %s[%q]\n", mermaidID(subject.ID), subjectLabel(subject))
	}
	for _, relation := range document.Relations {
		fmt.Fprintf(&b, "  %s -->|%s| %s\n", mermaidID(relation.From.ID), relation.Kind, mermaidID(relation.To.ID))
	}
	for _, gate := range document.GateConstraints {
		for _, requirement := range gate.Requires {
			fmt.Fprintf(&b, "  %s -.->|gate:%s| %s\n", mermaidID(requirement.Subject.ID), requirement.Name, mermaidID(gate.Subject.ID))
		}
	}
	return b.String()
}

func subjectLabel(subject kernel.Subject) string {
	if subject.Title != "" {
		return subject.Title
	}
	return subject.ID
}

func mermaidID(value string) string {
	replacer := strings.NewReplacer("/", "_", ".", "_", "-", "_", "|", "_")
	return "n_" + replacer.Replace(value)
}

func analyzeAsText(document load.Document) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Root %s\n", document.RootPath)
	if len(document.Hints) > 0 {
		fmt.Fprintf(&b, "Hints %d\n", len(document.Hints))
	}
	fmt.Fprintf(&b, "Targets %d\n", document.Summary.TargetCount)
	fmt.Fprintf(&b, "Subjects %d\n", document.Summary.SubjectCount)
	fmt.Fprintf(&b, "Objects %d\n", document.Summary.ObjectCount)
	fmt.Fprintf(&b, "Relations %d\n", document.Summary.RelationCount)
	if document.Summary.ConditionCount > 0 {
		fmt.Fprintf(&b, "Conditions %d\n", document.Summary.ConditionCount)
	}
	if document.Summary.SupersessionCount > 0 {
		fmt.Fprintf(&b, "Supersessions %d\n", document.Summary.SupersessionCount)
	}
	if document.Summary.PlanConstraintCount > 0 {
		fmt.Fprintf(&b, "PlanConstraints %d\n", document.Summary.PlanConstraintCount)
	}
	if document.Summary.GateConstraintCount > 0 {
		fmt.Fprintf(&b, "GateConstraints %d\n", document.Summary.GateConstraintCount)
	}
	if document.Summary.DerivedObjectCount > 0 {
		fmt.Fprintf(&b, "DeclaredObjects %d\n", document.Summary.DeclaredObjectCount)
		fmt.Fprintf(&b, "DerivedObjects %d\n", document.Summary.DerivedObjectCount)
	}
	fmt.Fprintf(&b, "Edges %d\n", document.Summary.EdgeCount)
	fmt.Fprintf(&b, "Phases %d\n", document.Summary.PhaseCount)
	fmt.Fprintf(&b, "Diagnostics %d\n", document.Summary.DiagnosticCount)
	if document.Summary.RuntimeDependentObjectCount > 0 {
		fmt.Fprintf(&b, "RuntimeDependentObjects %d\n", document.Summary.RuntimeDependentObjectCount)
	}
	if document.Summary.UncertainEdgeCount > 0 {
		fmt.Fprintf(&b, "UncertainEdges %d\n", document.Summary.UncertainEdgeCount)
	}
	if len(document.Summary.ObjectsByTag) > 0 {
		b.WriteString("Tags\n")
		tagKeys := make([]string, 0, len(document.Summary.ObjectsByTag))
		for key := range document.Summary.ObjectsByTag {
			tagKeys = append(tagKeys, key)
		}
		sort.Strings(tagKeys)
		for _, key := range tagKeys {
			fmt.Fprintf(&b, "  - %s: %d\n", key, document.Summary.ObjectsByTag[key])
		}
	}
	b.WriteString("\nPhases\n")
	for _, phase := range document.Phases {
		fmt.Fprintf(&b, "  - Phase %d: %d subjects\n", phase.Index, len(phase.SubjectIDs))
	}
	return b.String()
}

func planAsText(result load.Result) string {
	var b strings.Builder
	objectsByID := make(map[string]load.ObjectRecord)
	for _, obj := range result.Objects {
		objectsByID[obj.Key()] = load.ObjectRecord{
			Key: obj.Key(),
			ID:  obj.ID,
		}
	}
	for _, phase := range result.Plan.Phases {
		fmt.Fprintf(&b, "Phase %d\n", phase.Index)
		for _, subjectID := range phase.SubjectIDs {
			if obj, ok := objectsByID[subjectID]; ok {
				fmt.Fprintf(&b, "  - %s\n", obj.ID.ShortRef())
				continue
			}
			fmt.Fprintf(&b, "  - %s\n", subjectID)
		}
	}
	if len(result.Plan.Cycles) > 0 {
		b.WriteString("Cycles\n")
		for _, cycle := range result.Plan.Cycles {
			fmt.Fprintf(&b, "  - %s\n", strings.Join(cycle.SubjectIDs, ", "))
		}
	}
	return b.String()
}

func objectExplanationAsText(explanation load.ObjectExplanation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Object %s\n", explanation.Object.Key)
	fmt.Fprintf(&b, "Presence %s\n", explanation.Object.Presence)
	fmt.Fprintf(&b, "Phase %d\n", explanation.Object.Phase)
	fmt.Fprintf(&b, "Source %s#%d\n", explanation.Object.Source.Path, explanation.Object.Source.DocumentIndex)
	fmt.Fprintf(&b, "Renderer %s\n", explanation.Object.Origin.Renderer)
	fmt.Fprintf(&b, "Certainty %s\n", explanation.Assessment.Certainty)
	fmt.Fprintf(&b, "Flags runtimeDependent=%t ambiguous=%t unsatisfied=%t phaseTentative=%t\n",
		explanation.Assessment.Flags.RuntimeDependent,
		explanation.Assessment.Flags.HasAmbiguousDependency,
		explanation.Assessment.Flags.HasUnsatisfiedPrereqs,
		explanation.Assessment.Flags.PhaseTentative,
	)
	b.WriteString("Local Tags\n")
	if len(explanation.Assessment.LocalTags) == 0 {
		b.WriteString("  - none\n")
	} else {
		for _, tag := range explanation.Assessment.LocalTags {
			fmt.Fprintf(&b, "  - %s\n", tag)
		}
	}
	b.WriteString("Effective Tags\n")
	if len(explanation.Assessment.EffectiveTags) == 0 {
		b.WriteString("  - none\n")
	} else {
		for _, tag := range explanation.Assessment.EffectiveTags {
			fmt.Fprintf(&b, "  - %s\n", tag)
		}
	}

	b.WriteString("Direct Dependencies\n")
	for _, obj := range explanation.DirectDependencies {
		fmt.Fprintf(&b, "  - %s\n", obj.Key)
	}
	if len(explanation.DirectDependencies) == 0 {
		b.WriteString("  - none\n")
	}

	b.WriteString("Direct Dependents\n")
	for _, obj := range explanation.DirectDependents {
		fmt.Fprintf(&b, "  - %s\n", obj.Key)
	}
	if len(explanation.DirectDependents) == 0 {
		b.WriteString("  - none\n")
	}

	b.WriteString("Incoming Edges\n")
	for _, edge := range explanation.IncomingEdges {
		fmt.Fprintf(&b, "  - %s <- %s (%s, %s)\n", edge.To, edge.From, edge.Kind, edge.ReasonCode)
	}
	if len(explanation.IncomingEdges) == 0 {
		b.WriteString("  - none\n")
	}

	b.WriteString("Outgoing Edges\n")
	for _, edge := range explanation.OutgoingEdges {
		fmt.Fprintf(&b, "  - %s -> %s (%s, %s)\n", edge.From, edge.To, edge.Kind, edge.ReasonCode)
	}
	if len(explanation.OutgoingEdges) == 0 {
		b.WriteString("  - none\n")
	}

	if len(explanation.Diagnostics) > 0 {
		b.WriteString("Diagnostics\n")
		for _, item := range explanation.Diagnostics {
			fmt.Fprintf(&b, "  - [%s] %s: %s\n", item.Severity, item.Code, item.Message)
		}
	}
	if len(explanation.Assessment.Evidence) > 0 {
		b.WriteString("Evidence\n")
		for _, item := range explanation.Assessment.Evidence {
			fmt.Fprintf(&b, "  - [%s] %s: %s\n", item.Kind, item.Tag, item.Summary)
		}
	}
	if len(explanation.Assessment.Propagations) > 0 {
		b.WriteString("Propagations\n")
		for _, item := range explanation.Assessment.Propagations {
			fmt.Fprintf(&b, "  - %s from %s via %s (%s)\n", item.Tag, item.FromSubjectID, item.RelationKind, item.RelationCode)
		}
	}

	return b.String()
}

func subjectExplanationAsText(explanation load.SubjectExplanation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Subject %s\n", explanation.SubjectID)
	fmt.Fprintf(&b, "Phase %d\n", explanation.Phase.Index)
	fmt.Fprintf(&b, "Certainty %s\n", explanation.Assessment.Certainty)
	if explanation.ObjectProjection != nil {
		fmt.Fprintf(&b, "ObjectProjection %s\n", explanation.ObjectProjection.Key)
	}
	fmt.Fprintf(&b, "Flags runtimeDependent=%t ambiguous=%t unsatisfied=%t phaseTentative=%t\n",
		explanation.Assessment.Flags.RuntimeDependent,
		explanation.Assessment.Flags.HasAmbiguousDependency,
		explanation.Assessment.Flags.HasUnsatisfiedPrereqs,
		explanation.Assessment.Flags.PhaseTentative,
	)

	b.WriteString("Assertions\n")
	if len(explanation.Assertions) == 0 {
		b.WriteString("  - none\n")
	} else {
		for _, assertion := range explanation.Assertions {
			status := "superseded"
			if assertion.Active {
				status = "active"
			}
			fmt.Fprintf(&b, "  - %s (%s", assertion.Subject.AssertionID, status)
			if assertion.Subject.Kind != "" {
				fmt.Fprintf(&b, ", kind=%s", assertion.Subject.Kind)
			}
			if assertion.Subject.Presence != "" {
				fmt.Fprintf(&b, ", presence=%s", assertion.Subject.Presence)
			}
			fmt.Fprintf(&b, ")\n")
			if len(assertion.Supersedes) > 0 {
				fmt.Fprintf(&b, "    supersedes: %s\n", strings.Join(assertion.Supersedes, ", "))
			}
			if len(assertion.SupersededBy) > 0 {
				fmt.Fprintf(&b, "    supersededBy: %s\n", strings.Join(assertion.SupersededBy, ", "))
			}
		}
	}

	b.WriteString("Local Tags\n")
	if len(explanation.Assessment.LocalTags) == 0 {
		b.WriteString("  - none\n")
	} else {
		for _, tag := range explanation.Assessment.LocalTags {
			fmt.Fprintf(&b, "  - %s\n", tag)
		}
	}

	b.WriteString("Effective Tags\n")
	if len(explanation.Assessment.EffectiveTags) == 0 {
		b.WriteString("  - none\n")
	} else {
		for _, tag := range explanation.Assessment.EffectiveTags {
			fmt.Fprintf(&b, "  - %s\n", tag)
		}
	}

	b.WriteString("Direct Dependencies\n")
	if len(explanation.DirectDependencies) == 0 {
		b.WriteString("  - none\n")
	} else {
		for _, subject := range explanation.DirectDependencies {
			fmt.Fprintf(&b, "  - %s\n", subjectLabel(subject))
		}
	}

	b.WriteString("Direct Dependents\n")
	if len(explanation.DirectDependents) == 0 {
		b.WriteString("  - none\n")
	} else {
		for _, subject := range explanation.DirectDependents {
			fmt.Fprintf(&b, "  - %s\n", subjectLabel(subject))
		}
	}

	b.WriteString("Incoming Relations\n")
	if len(explanation.IncomingRelations) == 0 {
		b.WriteString("  - none\n")
	} else {
		for _, relation := range explanation.IncomingRelations {
			fmt.Fprintf(&b, "  - %s <- %s (%s, %s)\n", relation.To.ID, relation.From.ID, relation.Kind, relationReasonCode(relation))
		}
	}

	b.WriteString("Outgoing Relations\n")
	if len(explanation.OutgoingRelations) == 0 {
		b.WriteString("  - none\n")
	} else {
		for _, relation := range explanation.OutgoingRelations {
			fmt.Fprintf(&b, "  - %s -> %s (%s, %s)\n", relation.From.ID, relation.To.ID, relation.Kind, relationReasonCode(relation))
		}
	}

	b.WriteString("Conditions\n")
	if len(explanation.Conditions) == 0 {
		b.WriteString("  - none\n")
	} else {
		for _, condition := range explanation.Conditions {
			status := "inactive"
			if condition.Active {
				status = "active"
			}
			fmt.Fprintf(&b, "  - %s (%s)\n", condition.Name, status)
		}
	}

	b.WriteString("Blocking Gates\n")
	if len(explanation.BlockingGates) == 0 {
		b.WriteString("  - none\n")
	} else {
		for _, gate := range explanation.BlockingGates {
			requirements := make([]string, 0, len(gate.Requires))
			for _, requirement := range gate.Requires {
				requirements = append(requirements, requirement.Subject.ID+"."+requirement.Name)
			}
			status := "inactive"
			if gate.Active {
				status = "active"
			}
			fmt.Fprintf(&b, "  - %s <= %s (%s)\n", gate.Subject.ID, strings.Join(requirements, ", "), status)
		}
	}

	b.WriteString("Required By Gates\n")
	if len(explanation.RequiredByGates) == 0 {
		b.WriteString("  - none\n")
	} else {
		for _, gate := range explanation.RequiredByGates {
			requirements := make([]string, 0, len(gate.Requires))
			for _, requirement := range gate.Requires {
				requirements = append(requirements, requirement.Subject.ID+"."+requirement.Name)
			}
			status := "inactive"
			if gate.Active {
				status = "active"
			}
			fmt.Fprintf(&b, "  - %s <= %s (%s)\n", gate.Subject.ID, strings.Join(requirements, ", "), status)
		}
	}

	if len(explanation.Diagnostics) > 0 {
		b.WriteString("Diagnostics\n")
		for _, item := range explanation.Diagnostics {
			fmt.Fprintf(&b, "  - [%s] %s: %s\n", item.Severity, item.Code, item.Message)
		}
	}
	if len(explanation.Supersessions) > 0 {
		b.WriteString("Supersessions\n")
		for _, item := range explanation.Supersessions {
			fmt.Fprintf(&b, "  - %s supersedes %s", item.WinnerAssertionID, item.LoserAssertionID)
			if item.ReasonCode != "" {
				fmt.Fprintf(&b, " (%s)", item.ReasonCode)
			}
			b.WriteString("\n")
		}
	}
	if len(explanation.Assessment.Evidence) > 0 {
		b.WriteString("Evidence\n")
		for _, item := range explanation.Assessment.Evidence {
			fmt.Fprintf(&b, "  - [%s] %s: %s\n", item.Kind, item.Tag, item.Summary)
		}
	}
	if len(explanation.Assessment.Propagations) > 0 {
		b.WriteString("Propagations\n")
		for _, item := range explanation.Assessment.Propagations {
			fmt.Fprintf(&b, "  - %s from %s via %s (%s)\n", item.Tag, item.FromSubjectID, item.RelationKind, item.RelationCode)
		}
	}

	return b.String()
}

func relationExplanationAsText(explanation load.RelationExplanation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "From %s\n", explanation.From.ID)
	fmt.Fprintf(&b, "To %s\n", explanation.To.ID)
	for _, relation := range explanation.Relations {
		fmt.Fprintf(&b, "Relation %s\n", relation.ID)
		fmt.Fprintf(&b, "  Kind %s\n", relation.Kind)
		if relation.Title != "" {
			fmt.Fprintf(&b, "  Title %s\n", relation.Title)
		}
		if len(relation.Body) > 0 {
			keys := make([]string, 0, len(relation.Body))
			for key := range relation.Body {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				fmt.Fprintf(&b, "  %s %v\n", key, relation.Body[key])
			}
		}
	}
	if len(explanation.Diagnostics) > 0 {
		b.WriteString("Related Diagnostics\n")
		for _, item := range explanation.Diagnostics {
			fmt.Fprintf(&b, "  - [%s] %s: %s\n", item.Severity, item.Code, item.Message)
		}
	}
	return b.String()
}

func edgeExplanationAsText(explanation load.EdgeExplanation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "From %s\n", explanation.From.Key)
	fmt.Fprintf(&b, "To %s\n", explanation.To.Key)
	for _, edge := range explanation.Edges {
		fmt.Fprintf(&b, "Edge %s\n", edge.ID)
		fmt.Fprintf(&b, "  Kind %s\n", edge.Kind)
		fmt.Fprintf(&b, "  ReasonCode %s\n", edge.ReasonCode)
		fmt.Fprintf(&b, "  Certainty %s\n", edge.Certainty)
		if edge.SourceFieldPath != "" {
			fmt.Fprintf(&b, "  SourceFieldPath %s\n", edge.SourceFieldPath)
		}
		fmt.Fprintf(&b, "  Explanation %s\n", edge.Explanation)
	}
	if len(explanation.Diagnostics) > 0 {
		b.WriteString("Related Diagnostics\n")
		for _, item := range explanation.Diagnostics {
			fmt.Fprintf(&b, "  - [%s] %s: %s\n", item.Severity, item.Code, item.Message)
		}
	}
	return b.String()
}

func relationReasonCode(relation load.RelationRecord) string {
	if relation.Body == nil {
		return ""
	}
	code, _ := relation.Body["reasonCode"].(string)
	return code
}

func impactAsText(report load.ImpactReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Subject %s\n", report.Subject.ID)
	fmt.Fprintf(&b, "Kind %s\n", report.Subject.Kind)
	if report.ObjectProjection != nil {
		fmt.Fprintf(&b, "ObjectProjection %s\n", report.ObjectProjection.Key)
	}
	fmt.Fprintf(&b, "Certainty %s\n", report.Assessment.Certainty)
	if len(report.Assessment.EffectiveTags) > 0 {
		b.WriteString("Effective Tags\n")
		for _, tag := range report.Assessment.EffectiveTags {
			fmt.Fprintf(&b, "  - %s\n", tag)
		}
	}

	b.WriteString("Direct Dependencies\n")
	for _, subject := range report.DirectDependencies {
		fmt.Fprintf(&b, "  - %s\n", subjectLabel(subject))
	}
	if len(report.DirectDependencies) == 0 {
		b.WriteString("  - none\n")
	}

	b.WriteString("Transitive Dependencies\n")
	for _, subject := range report.TransitiveDependencies {
		fmt.Fprintf(&b, "  - %s\n", subjectLabel(subject))
	}
	if len(report.TransitiveDependencies) == 0 {
		b.WriteString("  - none\n")
	}

	b.WriteString("Direct Dependents\n")
	for _, subject := range report.DirectDependents {
		fmt.Fprintf(&b, "  - %s\n", subjectLabel(subject))
	}
	if len(report.DirectDependents) == 0 {
		b.WriteString("  - none\n")
	}

	b.WriteString("Transitive Dependents\n")
	for _, subject := range report.TransitiveDependents {
		fmt.Fprintf(&b, "  - %s\n", subjectLabel(subject))
	}
	if len(report.TransitiveDependents) == 0 {
		b.WriteString("  - none\n")
	}

	fmt.Fprintf(&b, "Affected Phases %v\n", report.AffectedPhases)
	return b.String()
}

func hintsAsText(specs []ext.HintSpec) string {
	if len(specs) == 0 {
		return "No hint kinds registered\n"
	}

	var b strings.Builder
	for _, spec := range specs {
		fmt.Fprintf(&b, "Kind %s\n", spec.Kind)
		fmt.Fprintf(&b, "Extension %s\n", spec.Extension)
		fmt.Fprintf(&b, "Description %s\n", spec.Description)
		if len(spec.PayloadFields) == 0 {
			continue
		}
		b.WriteString("PayloadFields\n")
		for _, field := range spec.PayloadFields {
			required := "optional"
			if field.Required {
				required = "required"
			}
			if field.Type != "" {
				fmt.Fprintf(&b, "  - %s <%s> (%s): %s\n", field.Name, field.Type, required, field.Description)
				continue
			}
			fmt.Fprintf(&b, "  - %s (%s): %s\n", field.Name, required, field.Description)
		}
	}
	return b.String()
}

func diagnosticsAsText(items []diag.Diagnostic) string {
	sorted := append([]diag.Diagnostic(nil), items...)
	diag.StableSort(sorted)
	var b strings.Builder
	for _, item := range sorted {
		fmt.Fprintf(&b, "[%s] %s: %s\n", item.Severity, item.Code, item.Message)
		if item.Path != "" {
			fmt.Fprintf(&b, "  path: %s\n", item.Path)
		}
		if len(item.SubjectIDs) > 0 {
			sort.Strings(item.SubjectIDs)
			fmt.Fprintf(&b, "  subjects: %s\n", strings.Join(item.SubjectIDs, ", "))
		}
	}
	return b.String()
}

func normalizeFlagArgs(args []string) []string {
	flags := make([]string, 0, len(args))
	positionals := make([]string, 0, len(args))

	for idx := 0; idx < len(args); idx++ {
		arg := args[idx]
		if strings.HasPrefix(arg, "-") {
			flags = append(flags, arg)
			if flagExpectsValue(arg) && idx+1 < len(args) && !strings.HasPrefix(args[idx+1], "-") {
				idx++
				flags = append(flags, args[idx])
			}
			continue
		}
		positionals = append(positionals, arg)
	}

	return append(flags, positionals...)
}

func flagExpectsValue(arg string) bool {
	switch arg {
	case "-output", "--output", "-hints", "--hints", "-config", "--config":
		return true
	default:
		return false
	}
}
