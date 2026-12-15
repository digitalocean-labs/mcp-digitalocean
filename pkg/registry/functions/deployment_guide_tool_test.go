package functions

import (
	"context"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"
)

func TestDeploymentGuideTool_ReturnsEmbeddedSpec(t *testing.T) {
	tool := NewDeploymentGuideTool()

	resp, err := tool.getDeploymentGuide(context.Background(), mcp.CallToolRequest{})
	require.NoError(t, err)
	require.False(t, resp.IsError)
	require.NotEmpty(t, resp.Content)

	text := resp.Content[0].(mcp.TextContent).Text
	require.NotEmpty(t, text, "deployment guide must not be empty")

	// Sanity-check that the embedded content is the deploy spec, not some
	// other file. These headings must stay stable; if they change, update
	// the assertions along with the spec.
	for _, marker := range []string{
		"DigitalOcean Functions",
		"doctl serverless",
		"Preflight",
		"Deploy",
		"reference copy",
		"follow the skill",
	} {
		require.True(t,
			strings.Contains(text, marker),
			"deployment guide missing expected marker %q", marker,
		)
	}
	require.False(t,
		strings.Contains(text, "It is the single source of truth"),
		"DEPLOY_SPEC must not claim to be the single source of truth over marketplace skills",
	)
	require.False(t,
		strings.Contains(text, "nodejs:20") || strings.Contains(text, "go:1.22"),
		"DEPLOY_SPEC must not recommend unsupported runtimes nodejs:20 or go:1.22",
	)
	require.Contains(t, text, "Do not use `php:8.0`")
	require.Contains(t, text, "wait for a yes before running it")
	require.Contains(t, text, "web: false")
	require.Contains(t, text, "Omitting\n`web` does **not** make the function private")
	require.Contains(t, text, "Before running deploy")
	require.Contains(t, text, "init` writes `web: true`")
	require.Contains(t, text, "Required immediately after init")
	require.Contains(t, text, "or omitted `web`")
	require.Contains(t, text, "functions-invoke-action")
	require.Contains(t, text, "Verify (optional)")
	require.Contains(t, text, "invoke response itself")
	require.Contains(t, text, "functions-create-or-update-action")
	require.Contains(t, text, "webSecure: '<password>'")
	require.NotContains(t, text, "webSecure: true")
	require.Contains(t, text, "always need a fresh yes")
	require.NotContains(t, text, "PHP 8.0/8.2")
	require.Contains(t, text, "sourceType: scheduler")
	require.Contains(t, text, "Remote-build does not apply `project.yml` triggers")
	require.Contains(t, text, "does **not** delete existing MCP")
	require.NotContains(t, text, "deploys that omit them can overwrite")
	require.Contains(t, text, "continue to **Phase 2 (§3.1)**")
	require.NotContains(t, text, "continue to Phase 2.3")
	require.Contains(t, text, "unknown terminal")
	require.NotContains(t, text, "printf '%s\\n' \"$DO_MCP_TOKEN\" | doctl auth init")
	require.Contains(t, text, "create or replace — there is no create-only mode")
	// Skill authority: project-path rows must defer to the skill when loaded.
	require.Contains(t, text, "If the **functions-deploy** skill is loaded, follow that skill and its bundled")
	require.NotContains(t, text, "| Follow this guide — you will need `doctl serverless init`")
	// Namespace target must be confirmed even when only one exists.
	require.Contains(t, text, "Do **not** auto-select even when exactly one exists")
	require.NotContains(t, text, "If exactly one namespace exists:** use it")
	require.Contains(t, text, "lon1")
	require.Contains(t, text, "mkc1")
	// Omitted web is a write-time public gate, not only a deploy-time one.
	require.Contains(t, text, "writing `web: true` or leaving `web` omitted")
	require.Contains(t, text, "before writing `web: true` or leaving `web` omitted")
	// §3.3a option (B) is interactive user auth init — never agent-fed MCP token.
	require.NotContains(t, text, "from the MCP token")
	require.NotContains(t, text, "not readable from disk")
	require.Contains(t, text, "interactive user-run `doctl auth init`")
	require.Contains(t, text, "**Never** run `doctl auth init` yourself")
	require.NotContains(t, text, "run `doctl auth init` without `--context`")
	require.Contains(t, text, "first state free-allowance then overage")
	require.Contains(t, text, "Do **not** invent placeholder values")
	require.NotContains(t, text, "Pick a minimal, sensible test payload")
	require.Contains(t, text, "Confirm yes (name and effect)")
	require.Contains(t, text, "Do **not** run `doctl serverless connect` with no argument")
	require.NotContains(t, text, "auto-connect if only one namespace")
}

func TestDeploymentGuideTool_ToolMetadata(t *testing.T) {
	tool := NewDeploymentGuideTool()
	tools := tool.Tools()
	require.Len(t, tools, 1)

	st := tools[0]
	require.Equal(t, "functions-deployment-guide", st.Tool.Name)
	require.NotEmpty(t, st.Tool.Description)
	require.NotNil(t, st.Handler)

	// Anthropic / marketplace review: this tool must not claim to override
	// the scanned plugin skill, and must require yes for side effects even
	// when no skill is loaded (standalone path).
	require.Contains(t, st.Tool.Description, "reference")
	require.Contains(t, st.Tool.Description, "skill")
	require.Contains(t, st.Tool.Description, "when no marketplace skill is loaded")
	require.Contains(t, st.Tool.Description, "explicit yes")
	require.Contains(t, st.Tool.Description, "whether or not a marketplace skill is loaded")
	require.NotContains(t, st.Tool.Description, "when the skill requires confirmation")
	require.NotContains(t, st.Tool.Description, "authoritative step-by-step")
	require.NotContains(t, st.Tool.Description, "Call when the request")
}
