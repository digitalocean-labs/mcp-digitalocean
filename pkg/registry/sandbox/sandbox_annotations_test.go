package sandbox

import (
	"context"
	"strings"
	"testing"

	"mcp-digitalocean/pkg/registry/common"

	"github.com/digitalocean/godo"
)

// expectedAnnotations is the per-tool annotation contract enforced by
// TestToolAnnotations. Adding a tool to this package WITHOUT a row here, or
// changing an annotation in code without updating the row, fails the test.
//
// Order: readOnly, destructive, idempotent, openWorld, operation, risk,
// parallelizable, streamingSafe. See common/annotations.go for the rationale
// behind the profile categories these rows map to.
var expectedAnnotations = map[string]struct {
	readOnly, destructive, idempotent, openWorld bool
	operation                                    common.Operation
	risk                                         common.Risk
	parallelizable, streamingSafe                bool
}{
	// sandboxes_tools.go
	"sandbox-list":            {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-create":          {false, false, false, false, common.OpCreate, common.RiskMedium, false, false},
	"sandbox-update":          {false, false, false, false, common.OpUpdate, common.RiskMedium, false, false},
	"sandbox-fork":            {false, false, false, false, common.OpCreate, common.RiskMedium, false, false},
	"sandbox-rollback":        {false, true, false, false, common.OpUpdate, common.RiskHigh, false, false},
	"sandbox-ingress-get":     {false, false, true, false, common.OpUpdate, common.RiskLow, false, false},
	"sandbox-get":             {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-delete":          {false, true, true, false, common.OpDelete, common.RiskHigh, false, false},
	"sandbox-pause":           {false, false, true, false, common.OpUpdate, common.RiskLow, false, false},
	"sandbox-resume":          {false, false, true, false, common.OpUpdate, common.RiskLow, false, false},
	"sandbox-snapshot-create": {false, false, false, false, common.OpCreate, common.RiskMedium, false, false},
	"sandbox-snapshot-list":   {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-snapshot-get":    {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-snapshot-delete": {false, true, true, false, common.OpDelete, common.RiskMedium, false, false},

	// templates_tools.go
	"sandbox-template-list":       {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-template-get":        {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-template-create":     {false, false, false, false, common.OpCreate, common.RiskMedium, false, false},
	"sandbox-template-update":     {false, true, true, false, common.OpUpdate, common.RiskMedium, false, false},
	"sandbox-template-delete":     {false, true, true, false, common.OpDelete, common.RiskHigh, false, false},
	"sandbox-template-build-list": {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-template-build-get":  {true, false, true, false, common.OpRead, common.RiskLow, false, false},

	// workspaces_tools.go
	"sandbox-workspace-create": {false, false, false, false, common.OpCreate, common.RiskMedium, false, false},
	"sandbox-workspace-list":   {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-workspace-get":    {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-workspace-delete": {false, true, true, false, common.OpDelete, common.RiskHigh, false, false},

	// commands_tools.go, exec_tools.go
	"sandbox-command-list":   {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-command-start":  {false, false, false, false, common.OpCreate, common.RiskHigh, false, false},
	"sandbox-command-signal": {false, false, false, false, common.OpUpdate, common.RiskMedium, false, false},
	"sandbox-command-stdin":  {false, false, false, false, common.OpUpdate, common.RiskMedium, false, false},
	"sandbox-exec-start":     {false, false, false, false, common.OpCreate, common.RiskHigh, false, false},

	// files_tools.go
	"sandbox-file-list":           {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-file-info":           {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-file-exists":         {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-file-download":       {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-file-upload":         {false, true, true, false, common.OpUpdate, common.RiskMedium, false, false},
	"sandbox-file-make-directory": {false, false, false, false, common.OpUpdate, common.RiskLow, false, false},
	"sandbox-file-move":           {false, false, false, false, common.OpUpdate, common.RiskMedium, false, false},
	"sandbox-file-remove":         {false, true, true, false, common.OpDelete, common.RiskHigh, false, false},

	// agent_tools.go
	"sandbox-agent-run":     {false, false, false, false, common.OpUpdate, common.RiskHigh, false, false},
	"sandbox-agent-wait":    {true, false, true, false, common.OpRead, common.RiskLow, false, false},
	"sandbox-agent-approve": {false, false, false, false, common.OpUpdate, common.RiskHigh, false, false},
	"sandbox-agent-cancel":  {false, false, false, false, common.OpUpdate, common.RiskLow, false, false},
	"sandbox-agent-history": {true, false, true, false, common.OpRead, common.RiskLow, false, false},
}

func TestToolAnnotations(t *testing.T) {
	clientFn := func(context.Context) (*godo.Client, error) {
		return godo.NewFromToken("test-token"), nil
	}

	all := NewTool(clientFn).Tools()

	if len(all) != len(expectedAnnotations) {
		t.Fatalf("tool count mismatch: registered=%d, expected=%d (add new tools to expectedAnnotations)", len(all), len(expectedAnnotations))
	}

	seen := make(map[string]bool, len(all))
	for _, st := range all {
		name := st.Tool.Name
		if seen[name] {
			t.Errorf("duplicate tool registration: %q", name)
			continue
		}
		seen[name] = true

		want, ok := expectedAnnotations[name]
		if !ok {
			t.Errorf("tool %q has no expected annotation row — add one to expectedAnnotations", name)
			continue
		}

		a := st.Tool.Annotations
		if a.ReadOnlyHint == nil || a.DestructiveHint == nil || a.IdempotentHint == nil || a.OpenWorldHint == nil {
			t.Errorf("tool %q is missing one or more annotation hints (got %+v)", name, a)
			continue
		}
		if got := *a.ReadOnlyHint; got != want.readOnly {
			t.Errorf("tool %q readOnlyHint = %v, want %v", name, got, want.readOnly)
		}
		if got := *a.DestructiveHint; got != want.destructive {
			t.Errorf("tool %q destructiveHint = %v, want %v", name, got, want.destructive)
		}
		if got := *a.IdempotentHint; got != want.idempotent {
			t.Errorf("tool %q idempotentHint = %v, want %v", name, got, want.idempotent)
		}
		if got := *a.OpenWorldHint; got != want.openWorld {
			t.Errorf("tool %q openWorldHint = %v, want %v", name, got, want.openWorld)
		}

		// Registry metadata (_meta), set by the hint profile.
		if st.Tool.Meta == nil || st.Tool.Meta.AdditionalFields == nil {
			t.Errorf("tool %q is missing _meta", name)
			continue
		}
		reg, ok := st.Tool.Meta.AdditionalFields[common.RegistryMetaKey].(map[string]any)
		if !ok {
			t.Errorf("tool %q is missing %q registry metadata", name, common.RegistryMetaKey)
			continue
		}
		wantPerm := "tools.digitalocean." + strings.ReplaceAll(name, "-", "_")
		if got, _ := reg["permission"].(string); got != wantPerm {
			t.Errorf("tool %q permission = %q, want %q", name, got, wantPerm)
		}
		if got, _ := reg["operation"].(string); got != string(want.operation) {
			t.Errorf("tool %q operation = %q, want %q", name, got, want.operation)
		}
		if got, _ := reg["risk"].(string); got != string(want.risk) {
			t.Errorf("tool %q risk = %q, want %q", name, got, want.risk)
		}
		if got, _ := reg["parallelizable"].(bool); got != want.parallelizable {
			t.Errorf("tool %q parallelizable = %v, want %v", name, got, want.parallelizable)
		}
		if got, _ := reg["streamingSafe"].(bool); got != want.streamingSafe {
			t.Errorf("tool %q streamingSafe = %v, want %v", name, got, want.streamingSafe)
		}
	}
}
