/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SANDBOXED GO TEMPLATE RENDERER ADAPTER (D-TPL, V-51, V-52)

 1. Role:
    - Implements ports.TemplateRendererPort using Go stdlib text/template with strict missingkey=error
    and zero custom unsafe FuncMap functions.
    - Validates rendered YAML files with gopkg.in/yaml.v3 and enforces output path/symlink containment.
 2. Invariants:
    - Zero network access, zero filesystem reads outside provided template files, zero credentials.
    - Zero comments below the package declaration; <= 30 lines and <= 5 params per function.
*/
package adapters

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"text/template"

	"go.opentelemetry.io/otel/attribute"
	"gopkg.in/yaml.v3"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/domain/rules"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

type SandboxTemplateRendererAdapter struct{}

var _ ports.TemplateRendererPort = (*SandboxTemplateRendererAdapter)(nil)

func NewSandboxTemplateRendererAdapter() *SandboxTemplateRendererAdapter {
	return &SandboxTemplateRendererAdapter{}
}

func (a *SandboxTemplateRendererAdapter) Render(ctx context.Context, in ports.RenderInput) (ports.RenderOutput, error) {
	return instrument.ClientSpanResult(ctx, "renderer.service_templates.sandbox", func(c context.Context) (ports.RenderOutput, error) {
		if err := checkContainment(c, in.TemplateFiles, in.PolicyConfig); err != nil {
			return ports.RenderOutput{}, err
		}
		data := buildAnswerData(in.Answers)
		rendered, err := renderAllFiles(in.TemplateFiles, data)
		if err != nil {
			return ports.RenderOutput{}, instrument.FromExternal(err)
		}
		if err := checkContainment(c, rendered, in.PolicyConfig); err != nil {
			return ports.RenderOutput{}, err
		}
		return ports.RenderOutput{Files: rendered}, nil
	}, attribute.String("template.id", in.TemplateID), attribute.Int("template.file_count", len(in.TemplateFiles)))
}

func checkContainment(ctx context.Context, files []contracts.RenderedFile, cfg contracts.ServiceTemplatesPolicyConfig) error {
	return instrument.WrapRole(ctx, instrument.RoleSpanSpec{Feature: "service-templates", Role: "rules", Op: "output_path_containment", MinDepth: instrument.D3}, func(context.Context) error {
		return instrument.FromExternal(rules.ValidateOutputPathContainment(files, cfg))
	})
}

func buildAnswerData(answers []contracts.TemplateAnswer) map[string]string {
	out := make(map[string]string, len(answers))
	for _, a := range answers {
		out[a.Key] = a.Value
	}
	return out
}

func renderAllFiles(files []contracts.RenderedFile, data map[string]string) ([]contracts.RenderedFile, error) {
	out := make([]contracts.RenderedFile, 0, len(files))
	for _, f := range files {
		renderedPath, err := renderText(f.Path, f.Path, data)
		if err != nil {
			return nil, err
		}
		renderedContent, err := renderText(renderedPath, f.Content, data)
		if err != nil {
			return nil, err
		}
		if err := validateRenderedYAMLIfApplicable(renderedPath, renderedContent); err != nil {
			return nil, err
		}
		out = append(out, contracts.RenderedFile{Path: filepath.ToSlash(filepath.Clean(renderedPath)), Content: renderedContent})
	}
	return out, nil
}

func renderText(name string, src string, data map[string]string) (string, error) {
	tmpl, err := template.New(name).Option("missingkey=error").Parse(src)
	if err != nil {
		return "", contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-TPL-01", "template parse error: "+err.Error())
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-TPL-02", "template render error: "+err.Error())
	}
	return buf.String(), nil
}

func validateRenderedYAMLIfApplicable(path string, content string) error {
	lower := strings.ToLower(path)
	if !strings.HasSuffix(lower, ".yaml") && !strings.HasSuffix(lower, ".yml") {
		return nil
	}
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(content), &node); err != nil {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-TPL-03", "rendered YAML invalid in "+path+": "+err.Error())
	}
	return nil
}
