/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL COMMITS & WORKFLOWS PURE RULES (AP-06, AP-09, DC-100, I-142)

 1. Role:
    - Pure validation for commit SHAs, 64-bit numeric GitHub IDs, workflow_dispatch YAML inputs, log secret scrubbing, and deterministic input digests.
 2. Invariants:
    - Workflow YAML decoding uses strongly typed yaml.Node structures with zero untyped any/interface{} containers.
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below this header.
*/
package rules

import (
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

var (
	ghTokenPattern   = regexp.MustCompile(`\b(?:ghp|gho|ghs|ghr|github_pat)_[A-Za-z0-9_]{8,}\b`)
	bearerLogPattern = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/-]+=*`)
	pemBlockPattern  = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
)

type WorkflowInputDef struct {
	Description string   `yaml:"description"`
	Required    bool     `yaml:"required"`
	Default     string   `yaml:"default"`
	Type        string   `yaml:"type"`
	Options     []string `yaml:"options"`
}

type WorkflowDispatchDef struct {
	Inputs map[string]WorkflowInputDef `yaml:"inputs"`
}

type WorkflowTriggers struct {
	HasDispatch bool
	Dispatch    WorkflowDispatchDef
}

type WorkflowDoc struct {
	Name string           `yaml:"name"`
	On   WorkflowTriggers `yaml:"on"`
}

func (w *WorkflowTriggers) UnmarshalYAML(value *yaml.Node) error {
	if value == nil {
		return nil
	}
	switch value.Kind {
	case yaml.ScalarNode:
		w.HasDispatch = strings.TrimSpace(value.Value) == "workflow_dispatch"
		return nil
	case yaml.SequenceNode:
		return w.decodeSequence(value)
	case yaml.MappingNode:
		return w.decodeMapping(value)
	default:
		return fmt.Errorf("%w: unsupported workflow triggers node", contracts.ErrWorkflowRule)
	}
}

func (w *WorkflowTriggers) decodeSequence(value *yaml.Node) error {
	for _, item := range value.Content {
		if item.Kind == yaml.ScalarNode && strings.TrimSpace(item.Value) == "workflow_dispatch" {
			w.HasDispatch = true
			return nil
		}
	}
	return nil
}

func (w *WorkflowTriggers) decodeMapping(value *yaml.Node) error {
	for i := 0; i+1 < len(value.Content); i += 2 {
		if strings.TrimSpace(value.Content[i].Value) != "workflow_dispatch" {
			continue
		}
		w.HasDispatch = true
		valNode := value.Content[i+1]
		if valNode.Kind == yaml.ScalarNode && valNode.Tag == "!!null" {
			return nil
		}
		return valNode.Decode(&w.Dispatch)
	}
	return nil
}

func ValidCommitSHA(raw string) bool { return contracts.ValidCommitSHA(raw) }

func ValidNumericID(raw string) bool { return contracts.ValidNumericID(raw) }

func ValidBranchRef(raw string) bool { return contracts.ValidBranchRef(raw) }

func RedactLogSecrets(raw string) string {
	out := pemBlockPattern.ReplaceAllString(raw, contracts.RedactedMarker)
	out = ghTokenPattern.ReplaceAllString(out, contracts.RedactedMarker)
	return bearerLogPattern.ReplaceAllString(out, "Bearer "+contracts.RedactedMarker)
}

func ValidateWorkflowDispatch(workflowState string, yamlBytes []byte, provided map[string]string) error {
	if !strings.EqualFold(strings.TrimSpace(workflowState), "active") {
		return fmt.Errorf("%w: workflow is not active", contracts.ErrWorkflowRule)
	}
	var doc WorkflowDoc
	if err := yaml.Unmarshal(yamlBytes, &doc); err != nil {
		return fmt.Errorf("%w: workflow yaml is malformed", contracts.ErrWorkflowRule)
	}
	if !doc.On.HasDispatch {
		return fmt.Errorf("%w: workflow does not declare workflow_dispatch trigger", contracts.ErrWorkflowRule)
	}
	return validateDispatchInputs(doc.On.Dispatch.Inputs, provided)
}

func validateDispatchInputs(defs map[string]WorkflowInputDef, provided map[string]string) error {
	for k, v := range provided {
		def, ok := defs[k]
		if !ok {
			return fmt.Errorf("%w: unknown workflow_dispatch input %q", contracts.ErrWorkflowRule, k)
		}
		if err := validateTypedInputValue(k, v, def); err != nil {
			return err
		}
	}
	for name, def := range defs {
		val, present := provided[name]
		if def.Required && strings.TrimSpace(def.Default) == "" && (!present || val == "") {
			return fmt.Errorf("%w: missing required workflow_dispatch input %q", contracts.ErrWorkflowRule, name)
		}
	}
	return nil
}

func validateTypedInputValue(name, val string, def WorkflowInputDef) error {
	switch strings.ToLower(strings.TrimSpace(def.Type)) {
	case "boolean":
		if val != "true" && val != "false" {
			return fmt.Errorf("%w: boolean input %q must be true or false", contracts.ErrWorkflowRule, name)
		}
	case "number":
		f, err := strconv.ParseFloat(val, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return fmt.Errorf("%w: number input %q is invalid", contracts.ErrWorkflowRule, name)
		}
	case "choice":
		if !slices.Contains(def.Options, val) {
			return fmt.Errorf("%w: choice input %q is not in allowed options", contracts.ErrWorkflowRule, name)
		}
	}
	return nil
}

func CanonicalInputsDigest(inputs map[string]string) string {
	if len(inputs) == 0 {
		return ""
	}
	keys := make([]string, 0, len(inputs))
	for k := range inputs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+inputs[k])
	}
	return digest(parts...)
}

func IsDockerfileName(base string) bool {
	return contracts.IsDockerfileName(base)
}

func FilterDockerfiles(paths []string, repoName string) []contracts.DockerfileEntry {
	out := make([]contracts.DockerfileEntry, 0)
	for _, p := range paths {
		if IsDockerfileName(path.Base(p)) {
			dir := path.Dir(p)
			out = append(out, contracts.DockerfileEntry{Path: p, FileName: path.Base(p), ContextDir: dir, SuggestedServiceName: SuggestServiceName(dir, repoName)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
