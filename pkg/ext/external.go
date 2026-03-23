package ext

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"kubelens/pkg/analyzerprotocol"
	"kubelens/pkg/diag"
	"kubelens/pkg/kernel"
	"kubelens/pkg/model"
)

type CommandAnalyzer struct {
	command    []string
	descriptor Descriptor
}

func NewCommandAnalyzer(ctx context.Context, command ...string) (*CommandAnalyzer, error) {
	if len(command) == 0 {
		return nil, fmt.Errorf("external analyzer command cannot be empty")
	}

	descriptor, err := describeCommandAnalyzer(ctx, command)
	if err != nil {
		return nil, err
	}

	return &CommandAnalyzer{
		command:    append([]string(nil), command...),
		descriptor: descriptor,
	}, nil
}

func (a *CommandAnalyzer) Name() string {
	return a.descriptor.Name
}

func (a *CommandAnalyzer) Describe() Descriptor {
	return a.descriptor
}

func (a *CommandAnalyzer) Run(ctx context.Context, snapshot kernel.Snapshot, opts AnalyzeOptions) (kernel.Fragment, error) {
	response, err := runAnalyzerCommand(ctx, a.command, analyzerprotocol.Request{
		Command: analyzerprotocol.CommandRun,
		Run: &analyzerprotocol.RunRequest{
			Snapshot: analyzerprotocol.Snapshot{
				Stage:           snapshot.Stage,
				InputPath:       snapshot.InputPath,
				RepoRoot:        snapshot.RepoRoot,
				Hints:           append([]kernel.Hint(nil), snapshot.Hints...),
				Subjects:        append([]kernel.Subject(nil), snapshot.Subjects...),
				Relations:       append([]kernel.Relation(nil), snapshot.Relations...),
				Conditions:      append([]kernel.ConditionClaim(nil), snapshot.Conditions...),
				Supersessions:   append([]kernel.Supersession(nil), snapshot.Supersessions...),
				PlanConstraints: append([]kernel.PlanConstraint(nil), snapshot.PlanConstraints...),
				GateConstraints: append([]kernel.GateConstraint(nil), snapshot.GateConstraints...),
			},
			Options: analyzerprotocol.AnalyzeOptions{
				HelmValuesFiles: append([]string(nil), opts.HelmValuesFiles...),
			},
		},
	})
	if err != nil {
		return kernel.Fragment{}, err
	}
	if response.Fragment == nil {
		return kernel.Fragment{}, fmt.Errorf("external analyzer %q returned no fragment", a.Name())
	}
	return fragmentFromProtocol(*response.Fragment), nil
}

func describeCommandAnalyzer(ctx context.Context, command []string) (Descriptor, error) {
	response, err := runAnalyzerCommand(ctx, command, analyzerprotocol.Request{
		Command:  analyzerprotocol.CommandDescribe,
		Describe: &analyzerprotocol.DescribeRequest{},
	})
	if err != nil {
		return Descriptor{}, err
	}
	if response.Descriptor == nil {
		return Descriptor{}, fmt.Errorf("external analyzer %q returned no descriptor", strings.Join(command, " "))
	}
	return descriptorFromProtocol(*response.Descriptor), nil
}

func runAnalyzerCommand(ctx context.Context, command []string, request analyzerprotocol.Request) (analyzerprotocol.Response, error) {
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	stdin := new(bytes.Buffer)
	if err := json.NewEncoder(stdin).Encode(request); err != nil {
		return analyzerprotocol.Response{}, err
	}
	stdout := new(bytes.Buffer)
	stderr := new(bytes.Buffer)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	if err := cmd.Run(); err != nil {
		if stderr.Len() > 0 {
			return analyzerprotocol.Response{}, fmt.Errorf("external analyzer %q failed: %w: %s", strings.Join(command, " "), err, strings.TrimSpace(stderr.String()))
		}
		return analyzerprotocol.Response{}, fmt.Errorf("external analyzer %q failed: %w", strings.Join(command, " "), err)
	}

	var response analyzerprotocol.Response
	decoder := json.NewDecoder(bytes.NewReader(stdout.Bytes()))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&response); err != nil {
		return analyzerprotocol.Response{}, fmt.Errorf("decode external analyzer %q response: %w", strings.Join(command, " "), err)
	}
	if response.Error != nil {
		return analyzerprotocol.Response{}, fmt.Errorf("external analyzer %q error: %s", strings.Join(command, " "), response.Error.Message)
	}
	return response, nil
}

func descriptorFromProtocol(item analyzerprotocol.Descriptor) Descriptor {
	specs := make([]HintSpec, 0, len(item.HintSpecs))
	for _, spec := range item.HintSpecs {
		fields := make([]HintField, 0, len(spec.PayloadFields))
		for _, field := range spec.PayloadFields {
			fields = append(fields, HintField{
				Name:        field.Name,
				Type:        field.Type,
				Required:    field.Required,
				Description: field.Description,
			})
		}
		specs = append(specs, HintSpec{
			Kind:          spec.Kind,
			Extension:     spec.Extension,
			Description:   spec.Description,
			PayloadFields: fields,
		})
	}
	return Descriptor{
		Name:        item.Name,
		Description: item.Description,
		HintSpecs:   specs,
	}
}

func fragmentFromProtocol(item analyzerprotocol.Fragment) kernel.Fragment {
	seeds := make([]model.AssessmentSeed, 0, len(item.AssessmentSeeds))
	for _, seed := range item.AssessmentSeeds {
		evidence := make([]model.Evidence, 0, len(seed.Evidence))
		for _, entry := range seed.Evidence {
			evidence = append(evidence, model.Evidence{
				Kind:            model.EvidenceKind(entry.Kind),
				Tag:             model.RiskTag(entry.Tag),
				Summary:         entry.Summary,
				DiagnosticCode:  entry.DiagnosticCode,
				FromSubjectID:   entry.FromSubjectID,
				RelationKind:    entry.RelationKind,
				RelationCode:    entry.RelationCode,
				SourceFieldPath: entry.SourceFieldPath,
				Details:         cloneProtocolStringMap(entry.Details),
			})
		}
		tags := make([]model.RiskTag, 0, len(seed.Tags))
		for _, tag := range seed.Tags {
			tags = append(tags, model.RiskTag(tag))
		}
		seeds = append(seeds, model.AssessmentSeed{
			SubjectID:        seed.SubjectID,
			AssertionID:      seed.AssertionID,
			AssertionParents: append([]string(nil), seed.AssertionParents...),
			Tags:             tags,
			Evidence:         evidence,
		})
	}

	diagnostics := make([]diag.Diagnostic, 0, len(item.Diagnostics))
	for _, entry := range item.Diagnostics {
		diagnostics = append(diagnostics, diag.Diagnostic{
			Code:             entry.Code,
			Severity:         diag.Severity(entry.Severity),
			Message:          entry.Message,
			SubjectIDs:       append([]string(nil), entry.SubjectIDs...),
			AssertionParents: append([]string(nil), entry.AssertionParents...),
			Path:             entry.Path,
			Details:          cloneProtocolStringMap(entry.Details),
		})
	}

	return kernel.Fragment{
		Subjects:        append([]kernel.Subject(nil), item.Subjects...),
		Relations:       append([]kernel.Relation(nil), item.Relations...),
		Conditions:      append([]kernel.ConditionClaim(nil), item.Conditions...),
		Supersessions:   append([]kernel.Supersession(nil), item.Supersessions...),
		PlanConstraints: append([]kernel.PlanConstraint(nil), item.PlanConstraints...),
		GateConstraints: append([]kernel.GateConstraint(nil), item.GateConstraints...),
		Diagnostics:     diagnostics,
		AssessmentSeeds: seeds,
		HintUses:        append([]kernel.HintUse(nil), item.HintUses...),
	}
}

func cloneProtocolStringMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	cloned := make(map[string]string, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}
