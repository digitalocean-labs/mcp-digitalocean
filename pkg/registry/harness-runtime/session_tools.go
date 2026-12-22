package harnessruntime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/digitalocean/godo"
	"github.com/google/uuid"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"mcp-digitalocean/pkg/registry/common"
)

const (
	sessionsPath        = "v2/harness-runtime/sessions"
	sessionStatusPaused = "SESSION_STATUS_PAUSED"
)

// Session is the user-facing record of a managed agent + sandbox pair.
type Session struct {
	SessionID            string     `json:"session_id"`
	Name                 string     `json:"name,omitempty"`
	ParentSessionID      string     `json:"parent_session_id,omitempty"`
	ForkID               string     `json:"fork_id,omitempty"`
	ForkFromCheckpointID string     `json:"fork_from_checkpoint_id,omitempty"`
	ForkCutoffEventID    string     `json:"fork_cutoff_event_id,omitempty"`
	ForkedAt             *time.Time `json:"forked_at,omitempty"`
	AgentKind            string     `json:"agent_kind,omitempty"`
	Status               string     `json:"status,omitempty"`
	SandboxID            string     `json:"sandbox_id,omitempty"`
	CreatedAt            *time.Time `json:"created_at,omitempty"`
	LastEventAt          *time.Time `json:"last_event_at,omitempty"`
	KeepWarm             bool       `json:"keep_warm,omitempty"`
	ResumeOnTopoff       bool       `json:"resume_on_topoff,omitempty"`
	WorkspaceID          string     `json:"workspace_id,omitempty"`
	PauseReason          string     `json:"pause_reason,omitempty"`
	IdleTimeoutSeconds   int64      `json:"idle_timeout_seconds,omitempty"`
	RepoHint             string     `json:"repo_hint,omitempty"`
	Warnings             []string   `json:"warnings,omitempty"`
	ConfigID             string     `json:"config_id,omitempty"`
	OpenAISessionID      string     `json:"openai_session_id,omitempty"`
	OpenAIEnvironmentID  string     `json:"openai_environment_id,omitempty"`
	// Update is the latest live config update (see harness-runtime-update-session-manifest).
	Update *SessionConfigUpdate `json:"update,omitempty"`
	// ConfigDrifted is true when the running config differs from the created manifest.
	ConfigDrifted bool `json:"config_drifted,omitempty"`
	// ConfigDiff summarises the drift per section.
	ConfigDiff *SessionConfigChanges `json:"config_diff,omitempty"`
	// Manifest is the effective manifest; only present when ConfigDrifted. Never contains secret values.
	Manifest map[string]any `json:"manifest,omitempty"`
}

// SessionConfigSectionChanges lists the keys touched in one manifest section.
type SessionConfigSectionChanges struct {
	Added   []string `json:"added,omitempty"`
	Removed []string `json:"removed,omitempty"`
	Changed []string `json:"changed,omitempty"`
}

// SessionConfigEgressChanges lists the hosts and IP addresses an egress change
// added or removed. Mode is the new egress mode, set only when it changed.
type SessionConfigEgressChanges struct {
	Mode    string   `json:"mode,omitempty"`
	Added   []string `json:"added,omitempty"`
	Removed []string `json:"removed,omitempty"`
}

// SessionConfigChanges summarises changes per manifest section.
type SessionConfigChanges struct {
	Tools   *SessionConfigSectionChanges `json:"tools,omitempty"`
	Env     *SessionConfigSectionChanges `json:"env,omitempty"`
	Secrets *SessionConfigSectionChanges `json:"secrets,omitempty"`
	Egress  *SessionConfigEgressChanges  `json:"egress,omitempty"`
}

// SessionConfigUpdate describes one live config update (or rollback) of a session.
type SessionConfigUpdate struct {
	UpdateID     string                `json:"update_id,omitempty"`
	SessionID    string                `json:"session_id,omitempty"`
	Kind         string                `json:"kind,omitempty"`
	State        string                `json:"state,omitempty"`
	Sections     []string              `json:"sections,omitempty"`
	Changes      *SessionConfigChanges `json:"changes,omitempty"`
	Error        string                `json:"error,omitempty"`
	Reverted     bool                  `json:"reverted,omitempty"`
	Detail       string                `json:"detail,omitempty"`
	ManifestHash string                `json:"manifest_hash,omitempty"`
	PreviousHash string                `json:"previous_hash,omitempty"`
	UserUUID     string                `json:"user_uuid,omitempty"`
	UserEmail    string                `json:"user_email,omitempty"`
	StartedAt    *time.Time            `json:"started_at,omitempty"`
	FinishedAt   *time.Time            `json:"finished_at,omitempty"`
}

// PatchSessionResponse is the response of PATCH /v2/harness-runtime/sessions/{id}.
// Outcome is ACCEPTED (HTTP 202, update applying) or UNCHANGED (HTTP 200); it is
// empty for a resume_on_topoff-only patch.
type PatchSessionResponse struct {
	Session  Session  `json:"session"`
	Outcome  string   `json:"outcome,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// CreateSessionResponse is the response of POST /v2/harness-runtime/sessions.
type CreateSessionResponse struct {
	Session Session `json:"session"`
}

// GetSessionResponse is the response of GET /v2/harness-runtime/sessions/{id}.
type GetSessionResponse struct {
	Session Session `json:"session"`
}

// ListSessionsResponse is the response of GET /v2/harness-runtime/sessions.
type ListSessionsResponse struct {
	Sessions      []Session `json:"sessions"`
	NextPageToken string    `json:"next_page_token,omitempty"`
}

// SendInputResponse is the response of POST /v2/harness-runtime/sessions/{id}/input.
type SendInputResponse struct {
	RunID string `json:"run_id,omitempty"`
}

// createSession provisions a new session using the JSON config-reference form.
func (t *Tool) createSession(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	args := req.GetArguments()
	configID, _ := args["ConfigID"].(string)
	if configID == "" {
		return mcp.NewToolResultError("ConfigID is required"), nil
	}
	if _, err := uuid.Parse(configID); err != nil {
		return mcp.NewToolResultError("ConfigID must be a UUID"), nil
	}
	name, _ := args["Name"].(string)
	if name == "" {
		return mcp.NewToolResultError("Name is required"), nil
	}

	body := map[string]any{
		"config_id": configID,
		"name":      name,
	}
	if v, ok := args["ResumeOnTopoff"].(bool); ok {
		body["resume_on_topoff"] = v
	}
	if v, _ := args["WorkspaceID"].(string); v != "" {
		body["workspace_id"] = v
	}

	encoded, err := json.Marshal(body)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to encode request body", err), nil
	}

	apiReq, err := client.NewRequest(ctx, http.MethodPost, sessionsPath, nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}
	apiReq.Header.Set("Content-Type", "application/json")
	apiReq.Body = io.NopCloser(bytes.NewReader(encoded))
	apiReq.ContentLength = int64(len(encoded))

	var out CreateSessionResponse
	if _, err := client.Do(ctx, apiReq, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create session", err), nil
	}
	return sessionCreateOut.Result(out)
}

// getSession returns the current snapshot of one session.
func (t *Tool) getSession(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	sessionID, _ := req.GetArguments()["SessionID"].(string)
	if sessionID == "" {
		return mcp.NewToolResultError("SessionID is required"), nil
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return mcp.NewToolResultError("SessionID must be a UUID"), nil
	}

	apiReq, err := client.NewRequest(ctx, http.MethodGet, sessionsPath+"/"+sessionID, nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}

	var out GetSessionResponse
	if _, err := client.Do(ctx, apiReq, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to get session", err), nil
	}
	return sessionOut.Result(out)
}

// listSessions enumerates sessions for the caller's team.
func (t *Tool) listSessions(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	args := req.GetArguments()
	query := url.Values{}

	if v, ok := args["PageSize"].(float64); ok {
		if v != math.Trunc(v) || v < 1 || v > maxPageSize {
			return mcp.NewToolResultError(fmt.Sprintf("PageSize must be an integer between 1 and %d", maxPageSize)), nil
		}
		query.Set("page_size", strconv.Itoa(int(v)))
	}
	if v, _ := args["PageToken"].(string); v != "" {
		query.Set("page_token", v)
	}
	if v, _ := args["Status"].(string); v != "" {
		query.Set("status", v)
	}
	if v, _ := args["Name"].(string); v != "" {
		query.Set("name", v)
	}
	if v, _ := args["Search"].(string); v != "" {
		query.Set("search", v)
	}

	path := sessionsPath
	if len(query) > 0 {
		path += "?" + query.Encode()
	}

	apiReq, err := client.NewRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}

	var out ListSessionsResponse
	if _, err := client.Do(ctx, apiReq, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to list sessions", err), nil
	}
	if out.Sessions == nil {
		out.Sessions = []Session{}
	}
	return sessionListOut.Result(out)
}

// destroySession tears down the sandbox and marks the session DESTROYED.
func (t *Tool) destroySession(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	sessionID, _ := req.GetArguments()["SessionID"].(string)
	if sessionID == "" {
		return mcp.NewToolResultError("SessionID is required"), nil
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return mcp.NewToolResultError("SessionID must be a UUID"), nil
	}

	apiReq, err := client.NewRequest(ctx, http.MethodDelete, sessionsPath+"/"+sessionID, nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}

	if _, err := client.Do(ctx, apiReq, nil); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to destroy session", err), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Session %s destroyed successfully.", sessionID)), nil
}

// sendInput delivers a user chat message into the session.
func (t *Tool) sendInput(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	args := req.GetArguments()
	sessionID, _ := args["SessionID"].(string)
	if sessionID == "" {
		return mcp.NewToolResultError("SessionID is required"), nil
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return mcp.NewToolResultError("SessionID must be a UUID"), nil
	}
	text, _ := args["Text"].(string)
	inputs, hasInputs := args["Inputs"].(map[string]any)
	if text == "" && !hasInputs {
		return mcp.NewToolResultError("At least one of Text or Inputs must be provided"), nil
	}

	// The input endpoint wakes a PAUSED session on its own; refuse instead so
	// resuming stays an explicit harness-runtime-resume-session call.
	statusReq, err := client.NewRequest(ctx, http.MethodGet, sessionsPath+"/"+sessionID, nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}
	var current GetSessionResponse
	if _, err := client.Do(ctx, statusReq, &current); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to check session status", err), nil
	}
	if current.Session.Status == sessionStatusPaused {
		return mcp.NewToolResultError(fmt.Sprintf("Session %s is paused. Resume it with harness-runtime-resume-session, then send the input again.", sessionID)), nil
	}

	body := map[string]any{}
	if text != "" {
		body["text"] = text
	}
	if hasInputs {
		body["inputs"] = inputs
	}

	encoded, err := json.Marshal(body)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to encode request body", err), nil
	}

	apiReq, err := client.NewRequest(ctx, http.MethodPost, sessionsPath+"/"+sessionID+"/input", nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}
	apiReq.Header.Set("Content-Type", "application/json")
	apiReq.Body = io.NopCloser(bytes.NewReader(encoded))
	apiReq.ContentLength = int64(len(encoded))

	var out SendInputResponse
	if _, err := client.Do(ctx, apiReq, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to send input", err), nil
	}
	return sendInputOut.Result(out)
}

// pauseSession freezes the session's microVM sandbox.
func (t *Tool) pauseSession(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	sessionID, _ := req.GetArguments()["SessionID"].(string)
	if sessionID == "" {
		return mcp.NewToolResultError("SessionID is required"), nil
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return mcp.NewToolResultError("SessionID must be a UUID"), nil
	}

	apiReq, err := client.NewRequest(ctx, http.MethodPost, sessionsPath+"/"+sessionID+"/pause", nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}

	if _, err := client.Do(ctx, apiReq, nil); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to pause session", err), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Session %s paused successfully.", sessionID)), nil
}

// resumeSession explicitly thaws a PAUSED session's microVM sandbox.
func (t *Tool) resumeSession(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	sessionID, _ := req.GetArguments()["SessionID"].(string)
	if sessionID == "" {
		return mcp.NewToolResultError("SessionID is required"), nil
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return mcp.NewToolResultError("SessionID must be a UUID"), nil
	}

	apiReq, err := client.NewRequest(ctx, http.MethodPost, sessionsPath+"/"+sessionID+"/resume", nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}

	if _, err := client.Do(ctx, apiReq, nil); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to resume session", err), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Session %s resumed successfully.", sessionID)), nil
}

// updateSessionSettings changes the name, keep-warm, and resume-on-topoff
// settings of an existing session.
func (t *Tool) updateSessionSettings(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	args := req.GetArguments()
	sessionID, _ := args["SessionID"].(string)
	if sessionID == "" {
		return mcp.NewToolResultError("SessionID is required"), nil
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return mcp.NewToolResultError("SessionID must be a UUID"), nil
	}

	// Only what the caller named is sent: the API leaves an absent setting
	// alone, so a rename must not also rewrite keep_warm.
	body := map[string]any{}
	if v, ok := args["ResumeOnTopoff"].(bool); ok {
		body["resume_on_topoff"] = v
	}
	if v, ok := args["Name"].(string); ok {
		body["name"] = v
	}
	if v, ok := args["KeepWarm"].(bool); ok {
		body["keep_warm"] = v
	}
	if len(body) == 0 {
		return mcp.NewToolResultError("Provide at least one of ResumeOnTopoff, Name or KeepWarm"), nil
	}
	return sendSessionPatch(ctx, client, sessionID, body)
}

// updateSessionManifest applies a partial manifest (tools, env, secrets,
// egress, permissions) to a live session.
func (t *Tool) updateSessionManifest(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	args := req.GetArguments()
	sessionID, _ := args["SessionID"].(string)
	if sessionID == "" {
		return mcp.NewToolResultError("SessionID is required"), nil
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return mcp.NewToolResultError("SessionID must be a UUID"), nil
	}

	manifest := args["Manifest"]
	if manifest == nil {
		return mcp.NewToolResultError("Manifest is required"), nil
	}
	manifestYAML, errMsg := manifestArgToYAML(manifest)
	if errMsg != "" {
		return mcp.NewToolResultError(errMsg), nil
	}
	return sendSessionPatch(ctx, client, sessionID, map[string]any{"manifest_yaml": manifestYAML})
}

func sendSessionPatch(ctx context.Context, client *godo.Client, sessionID string, body map[string]any) (*mcp.CallToolResult, error) {
	encoded, err := json.Marshal(body)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to encode request body", err), nil
	}

	apiReq, err := client.NewRequest(ctx, http.MethodPatch, sessionsPath+"/"+sessionID, nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}
	apiReq.Header.Set("Content-Type", "application/json")
	apiReq.Body = io.NopCloser(bytes.NewReader(encoded))
	apiReq.ContentLength = int64(len(encoded))

	var out PatchSessionResponse
	if _, err := client.Do(ctx, apiReq, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to update session", err), nil
	}
	return sessionPatchOut.Result(out)
}

// resolveHITL records the user's decision on a pending HITL request.
func (t *Tool) resolveHITL(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	args := req.GetArguments()
	sessionID, _ := args["SessionID"].(string)
	if sessionID == "" {
		return mcp.NewToolResultError("SessionID is required"), nil
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return mcp.NewToolResultError("SessionID must be a UUID"), nil
	}
	requestID, _ := args["RequestID"].(string)
	if requestID == "" {
		return mcp.NewToolResultError("RequestID is required"), nil
	}
	outcome, _ := args["Outcome"].(string)
	if outcome == "" {
		return mcp.NewToolResultError("Outcome is required"), nil
	}
	validOutcomes := map[string]bool{
		"HITL_OUTCOME_APPROVE": true,
		"HITL_OUTCOME_REJECT":  true,
		"HITL_OUTCOME_DEFER":   true,
	}
	if !validOutcomes[outcome] {
		return mcp.NewToolResultError("Outcome must be one of: HITL_OUTCOME_APPROVE, HITL_OUTCOME_REJECT, HITL_OUTCOME_DEFER"), nil
	}

	body := map[string]any{
		"outcome": outcome,
	}
	if v, _ := args["Reason"].(string); v != "" {
		body["reason"] = v
	}
	if v, ok := args["Content"].(map[string]any); ok && len(v) > 0 {
		body["content"] = v
	}

	encoded, err := json.Marshal(body)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to encode request body", err), nil
	}

	path := sessionsPath + "/" + sessionID + "/hitl/" + requestID
	apiReq, err := client.NewRequest(ctx, http.MethodPost, path, nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}
	apiReq.Header.Set("Content-Type", "application/json")
	apiReq.Body = io.NopCloser(bytes.NewReader(encoded))
	apiReq.ContentLength = int64(len(encoded))

	if _, err := client.Do(ctx, apiReq, nil); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to resolve HITL request", err), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("HITL request %s on session %s resolved with outcome %s.", requestID, sessionID, outcome)), nil
}

// ForkSessionResponse is the response of POST .../fork.
type ForkSessionResponse struct {
	Sessions []Session `json:"sessions"`
}

// ExecInSandboxResponse is the response of POST .../sandbox/exec.
type ExecInSandboxResponse struct {
	ExitCode   int32  `json:"exit_code"`
	Stdout     string `json:"stdout,omitempty"`
	Stderr     string `json:"stderr,omitempty"`
	DurationMs int64  `json:"duration_ms,omitempty"`
}

// SessionIngressURL is the public HTTPS URL to a guest port of the session's sandbox.
type SessionIngressURL struct {
	IngressURLID string `json:"ingress_url_id,omitempty"`
	SessionID    string `json:"session_id,omitempty"`
	Port         int64  `json:"port,omitempty"`
	URL          string `json:"url,omitempty"`
	State        string `json:"state,omitempty"`
}

// GetIngressURLResponse is the response of GET .../ingress.
type GetIngressURLResponse struct {
	IngressURL SessionIngressURL `json:"ingress_url"`
}

// CancelTurnResponse is the response of POST .../cancel.
type CancelTurnResponse struct {
	Outcome string `json:"outcome,omitempty"`
	RunID   string `json:"run_id,omitempty"`
}

// forkSession creates child sessions from a checkpoint of this session.
func (t *Tool) forkSession(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	args := req.GetArguments()
	sessionID, _ := args["SessionID"].(string)
	if sessionID == "" {
		return mcp.NewToolResultError("SessionID is required"), nil
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return mcp.NewToolResultError("SessionID must be a UUID"), nil
	}

	body := map[string]any{}
	if v, _ := args["FromCheckpointID"].(string); v != "" {
		body["from_checkpoint_id"] = v
	}
	if v, ok := args["Count"].(float64); ok {
		count := int(v)
		if count < 1 || count > 4 {
			return mcp.NewToolResultError("Count must be between 1 and 4"), nil
		}
		body["count"] = count
	}

	encoded, err := json.Marshal(body)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to encode request body", err), nil
	}

	apiReq, err := client.NewRequest(ctx, http.MethodPost, sessionsPath+"/"+sessionID+"/fork", nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}
	apiReq.Header.Set("Content-Type", "application/json")
	apiReq.Body = io.NopCloser(bytes.NewReader(encoded))
	apiReq.ContentLength = int64(len(encoded))

	var out ForkSessionResponse
	if _, err := client.Do(ctx, apiReq, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to fork session", err), nil
	}
	if out.Sessions == nil {
		out.Sessions = []Session{}
	}
	return forkSessionOut.Result(out)
}

// execInSandbox runs a one-shot command inside the session's sandbox.
func (t *Tool) execInSandbox(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	args := req.GetArguments()
	sessionID, _ := args["SessionID"].(string)
	if sessionID == "" {
		return mcp.NewToolResultError("SessionID is required"), nil
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return mcp.NewToolResultError("SessionID must be a UUID"), nil
	}

	rawArgv := args["Argv"]
	if rawArgv == nil {
		return mcp.NewToolResultError("Argv is required"), nil
	}
	argvSlice, ok := rawArgv.([]any)
	if !ok || len(argvSlice) == 0 {
		return mcp.NewToolResultError("Argv must be a non-empty array of strings"), nil
	}
	argv := make([]string, 0, len(argvSlice))
	for _, a := range argvSlice {
		s, ok := a.(string)
		if !ok {
			return mcp.NewToolResultError("Each element of Argv must be a string"), nil
		}
		argv = append(argv, s)
	}

	body := map[string]any{
		"argv": argv,
	}
	if v, _ := args["Workdir"].(string); v != "" {
		body["workdir"] = v
	}
	if v, _ := args["Stdin"].(string); v != "" {
		body["stdin"] = v
	}
	if v, ok := args["TimeoutSeconds"].(float64); ok {
		body["timeout_seconds"] = int64(v)
	}

	encoded, err := json.Marshal(body)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to encode request body", err), nil
	}

	apiReq, err := client.NewRequest(ctx, http.MethodPost, sessionsPath+"/"+sessionID+"/sandbox/exec", nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}
	apiReq.Header.Set("Content-Type", "application/json")
	apiReq.Body = io.NopCloser(bytes.NewReader(encoded))
	apiReq.ContentLength = int64(len(encoded))

	var out ExecInSandboxResponse
	if _, err := client.Do(ctx, apiReq, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to exec in sandbox", err), nil
	}
	return execInSandboxOut.Result(out)
}

// getIngressURL returns the public HTTPS URL of the session's sandbox ingress.
func (t *Tool) getIngressURL(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	sessionID, _ := req.GetArguments()["SessionID"].(string)
	if sessionID == "" {
		return mcp.NewToolResultError("SessionID is required"), nil
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return mcp.NewToolResultError("SessionID must be a UUID"), nil
	}

	apiReq, err := client.NewRequest(ctx, http.MethodGet, sessionsPath+"/"+sessionID+"/ingress", nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}

	var out GetIngressURLResponse
	if _, err := client.Do(ctx, apiReq, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to get ingress URL", err), nil
	}
	return ingressURLOut.Result(out)
}

// cancelTurn stops the turn the agent is running right now and leaves the session idle.
func (t *Tool) cancelTurn(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}

	args := req.GetArguments()
	sessionID, _ := args["SessionID"].(string)
	if sessionID == "" {
		return mcp.NewToolResultError("SessionID is required"), nil
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return mcp.NewToolResultError("SessionID must be a UUID"), nil
	}

	body := map[string]any{}
	if v, _ := args["RunID"].(string); v != "" {
		body["run_id"] = v
	}

	encoded, err := json.Marshal(body)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to encode request body", err), nil
	}

	apiReq, err := client.NewRequest(ctx, http.MethodPost, sessionsPath+"/"+sessionID+"/cancel", nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create request", err), nil
	}
	apiReq.Header.Set("Content-Type", "application/json")
	apiReq.Body = io.NopCloser(bytes.NewReader(encoded))
	apiReq.ContentLength = int64(len(encoded))

	var out CancelTurnResponse
	if _, err := client.Do(ctx, apiReq, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to cancel turn", err), nil
	}
	return cancelTurnOut.Result(out)
}

// sessionTools returns the session MCP tools to be merged into Tools().
func (t *Tool) sessionTools() []server.ServerTool {
	return []server.ServerTool{
		{
			Handler: t.createSession,
			Tool: mcp.NewTool("harness-runtime-create-session",
				common.WithHints(common.HintsCreate),
				common.WithRisk(common.RiskMedium),
				sessionCreateOut.Schema(),
				mcp.WithDescription("Provision a new agent session, an isolated cloud sandbox that runs the agent, from an existing Agent Config. Returns the session row immediately; sandbox boot completes asynchronously. Poll harness-runtime-get-session until status is SESSION_STATUS_READY before sending input."),
				mcp.WithString("ConfigID", mcp.Required(), mcp.Description("Agent Config UUID to create the session from (use harness-runtime-list-agent-configs to find one)")),
				mcp.WithString("Name", mcp.Required(), mcp.Description("Session name (1-64 characters; must not be UUID-shaped; must be unique among live sessions for the team)")),
				mcp.WithBoolean("ResumeOnTopoff", mcp.Description("Opt the session in to automatic resumption when the team's prepayment balance is restored (default false)")),
				mcp.WithString("WorkspaceID", mcp.Description("Persistent workspace to attach (1-64 non-whitespace characters; not GA for all teams)")),
			),
		},
		{
			Handler: t.getSession,
			Tool: mcp.NewTool("harness-runtime-get-session",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				sessionOut.Schema(),
				mcp.WithDescription("Get the current snapshot of an agent session by its UUID, including status, agent kind, sandbox id, lineage fields, and pause_reason when paused. Known pause reasons: manual, idle, zero_balance, and trigger (a reuse trigger paused the session after a firing). An unrecognized reason is opaque."),
				mcp.WithString("SessionID", mcp.Required(), mcp.Description("The session UUID")),
			),
		},
		{
			Handler: t.listSessions,
			Tool: mcp.NewTool("harness-runtime-list-sessions",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				sessionListOut.Schema(),
				mcp.WithDescription("List agent sessions for the team. By default omits destroyed and failed sessions; pass Status=SESSION_STATUS_ALL to include every session. Keyset-paginated; pass next_page_token back as PageToken for the next page."),
				mcp.WithNumber("PageSize", mcp.Description("Page size (1-200, default 50)")),
				mcp.WithString("PageToken", mcp.Description("Opaque cursor from the previous response's next_page_token")),
				mcp.WithString("Status", mcp.Description("Optional status filter: SESSION_STATUS_UNSPECIFIED, SESSION_STATUS_PROVISIONING, SESSION_STATUS_READY, SESSION_STATUS_DETACHED, SESSION_STATUS_DESTROYING, SESSION_STATUS_DESTROYED, SESSION_STATUS_FAILED, SESSION_STATUS_PAUSED, SESSION_STATUS_ALL")),
				mcp.WithString("Name", mcp.Description("Optional exact-name filter (case-insensitive) — resolves to the single live session currently holding this name")),
				mcp.WithString("Search", mcp.Description("Optional case-insensitive substring filter on session name (max 64 characters); may return multiple results")),
			),
		},
		{
			Handler: t.destroySession,
			Tool: mcp.NewTool("harness-runtime-destroy-session",
				common.WithHints(common.HintsDelete),
				common.WithRisk(common.RiskHigh),
				mcp.WithDescription("Tear down the sandbox and permanently mark the session DESTROYED. Persistent workspace contents are retained per tenant policy. Returns 204 on success."),
				mcp.WithString("SessionID", mcp.Required(), mcp.Description("The session UUID to destroy")),
			),
		},
		{
			Handler: t.sendInput,
			Tool: mcp.NewTool("harness-runtime-send-input",
				common.WithHints(common.HintsAction),
				common.WithRisk(common.RiskMedium),
				sendInputOut.Schema(),
				mcp.WithDescription("Deliver a user chat message into a session. The agent acts on it using the tools and permissions configured for the session. A PAUSED session is refused; resume it first with harness-runtime-resume-session. READY and DETACHED sessions take the message as-is. If this session is the bound session of a reuse trigger, sending input can interrupt a firing that is waiting for the session to pause. Returns the run_id the input was attributed to."),
				mcp.WithString("SessionID", mcp.Required(), mcp.Description("The session UUID")),
				mcp.WithString("Text", mcp.Description("The user message to deliver (required if Inputs is not provided)")),
				mcp.WithObject("Inputs", mcp.Description("Optional structured kickoff inputs for agents whose entry point takes a dict (e.g. CrewAI); flat object of string/number/boolean values")),
			),
		},
		{
			Handler: t.pauseSession,
			Tool: mcp.NewTool("harness-runtime-pause-session",
				common.WithHints(common.HintsAction),
				common.WithRisk(common.RiskMedium),
				mcp.WithDescription("Freeze a READY or DETACHED session's microVM sandbox. Supported on microvm-substrate sessions only. Paused sessions still count against quota. If this session is the bound session of a reuse trigger, pausing it is what lets a waiting firing start. Returns 204 on success."),
				mcp.WithString("SessionID", mcp.Required(), mcp.Description("The session UUID to pause")),
			),
		},
		{
			Handler: t.resumeSession,
			Tool: mcp.NewTool("harness-runtime-resume-session",
				common.WithHints(common.HintsAction),
				common.WithRisk(common.RiskMedium),
				mcp.WithDescription("Explicitly thaw a PAUSED session's microVM sandbox. Returns synchronously once the sandbox is ready. If this session is the bound session of a reuse trigger, resuming it keeps a waiting firing from starting until the session is paused again. Returns 204 on success."),
				mcp.WithString("SessionID", mcp.Required(), mcp.Description("The session UUID to resume")),
			),
		},
		{
			Handler: t.updateSessionSettings,
			Tool: mcp.NewTool("harness-runtime-update-session-settings",
				common.WithHints(common.HintsToggle),
				common.WithRisk(common.RiskMedium),
				sessionPatchOut.Schema(),
				mcp.WithDescription("Update the settings of an existing non-terminal session (DESTROYING, DESTROYED and FAILED sessions are refused): ResumeOnTopoff, Name, KeepWarm, in any combination; they are applied at once (HTTP 200) and the updated session is returned. To change the live config (tools, env, secrets, egress, permissions), use harness-runtime-update-session-manifest. Errors: 400 invalid patch (an empty, malformed or UUID-shaped Name included), 403 feature not enabled for the team (Name and KeepWarm need it too, and are refused whether or not the session exists), 409 session status does not allow it, Name is already taken by another live session of the team, or KeepWarm is true on a session with idle_timeout_seconds set."),
				mcp.WithString("SessionID", mcp.Required(), mcp.Description("The session UUID to update")),
				mcp.WithBoolean("ResumeOnTopoff", mcp.Description("Set whether this session opts in to automatic resumption when the team's prepayment balance is restored.")),
				mcp.WithString("Name", mcp.Description("Rename the session: 1-64 characters of letters, digits, '-', '.' and '_', starting and ending with a letter or digit, and never a UUID (400 otherwise; it cannot be emptied). Must be free among the team's live sessions (409 otherwise). The rename is immediate, so the old name no longer resolves in harness-runtime-list-sessions ?name= lookups; the agent config the session came from keeps its own name.")),
				mcp.WithBoolean("KeepWarm", mcp.Description("Set whether idle auto-pause skips this session, replacing what its manifest or agent kind set at create. False starts a full idle timeout from now, so the session pauses after that much inactivity. True stops the next auto-pause but does not resume a session that is already paused (use harness-runtime-resume-session) and does not stop a pause already under way; it is 409 on a session with idle_timeout_seconds set. Read the current value from harness-runtime-get-session (`keep_warm`).")),
			),
		},
		{
			Handler: t.updateSessionManifest,
			Tool: mcp.NewTool("harness-runtime-update-session-manifest",
				common.WithHints(common.HintsToggle.Destructive()),
				common.WithRisk(common.RiskMedium),
				sessionPatchOut.Schema(),
				mcp.WithDescription("Update the live config of an existing non-terminal session (DESTROYING, DESTROYED and FAILED sessions are refused): tools, env, secrets, egress, permissions; see the Manifest parameter for the rules and the stricter status requirements. Each section you include replaces the current one, so anything left out of it is removed. Response has `outcome`: UNCHANGED (nothing to do) or ACCEPTED (the session is now SESSION_STATUS_UPDATING): on ACCEPTED, poll harness-runtime-get-session until status leaves SESSION_STATUS_UPDATING, then read `update` (state APPLIED, APPLIED_RESTARTED or FAILED with `reverted`/`detail`). This tool does not wait. Errors: 400 invalid patch, 403 feature not enabled for the team (a Manifest with a permissions section also needs permission updates enabled), 409 session status does not allow it, a turn/approval is in progress, a custom MCP server change on a session whose mutability.custom_tools is false (update_unsupported), or the agent can't apply a permissions change (nothing applied; the message lists the unsupported changes), 422 requires a new session, 423 session locked."),
				mcp.WithString("SessionID", mcp.Required(), mcp.Description("The session UUID to update")),
				mcp.WithObject("Manifest", mcp.Required(), mcp.Description("Partial manifest of the sections to change (tools, env, secrets, egress, permissions), as a JSON object or a YAML string. Absent sections are untouched; any other top-level key is 400, including model. The model is set in `env`, in the key that matches the endpoint the session was created with: HARNESS_INFERENCE_MODEL for DigitalOcean Serverless Inference (a model id or router:<name>); MODEL (read before OPENAI_MODEL) for its own OpenAI-compatible endpoint (OPENAI_BASE_URL); ANTHROPIC_MODEL (read before MODEL) for its own Anthropic endpoint (ANTHROPIC_BASE_URL) or the Anthropic API (an ANTHROPIC_API_KEY secret). A session keeps its endpoint: changing the provider or base URL, or adding or removing HARNESS_INFERENCE_MODEL, is 422. On a session with its own endpoint, removing the model key selects the agent's default model, and the provider key (OPENAI_API_KEY or ANTHROPIC_API_KEY) can only be rotated (a new value or {}); removing it, adding it, or changing its url or scheme is 422. A model name must be one line of at most 256 bytes with no leading or trailing whitespace and no \" #\" or \": \" (400). `permissions` is a FULL replace of the policy (`default` and the whole rules list; a rule left out is removed), same flat fields as at create; rules are checked in order and the last match wins, so moving a rule is a change; `permissions: {}` removes the policy (agent's built-in default) unless it holds a rule the agent can't change (see below), `permissions: null` is 400. No restart, rules apply from the next tool call, except on langgraph where a do.actions/<tool> rule or `default` change restarts the agent. Only sessions created after live permissions shipped can change it (older: 409, create a new session), and any `permissions` section, even an unchanged one, needs permission updates enabled for the team (403 otherwise). What can change depends on the agent: claude-code/opencode `default` and bash/file.read/file.write/mcp/do.actions/<tool> rules, any action; openhands `default` and bash/file.read/file.write/web.fetch rules (not mcp, do.actions/<tool>), and while the session uses do.actions tools its `default` can't change (it would move the session to a new Action Gateway endpoint, which openhands can't pick up live); codex `default` and bash/do.actions/<tool> rules, allow/ask/deny (not file.read, file.write, web.fetch, mcp); hermes/langgraph only do.actions/<tool> rules and `default`, allow/deny only (no ask); crewai, cursor and other agents nothing; permissions.filesystem/network never change: omit them to keep the session's, setting them to something else is 409. Only added, removed, changed or moved rules and a changed `default` are checked. A removed rule is checked like an added one: a rule of a type the agent can't change can't be removed, so every `permissions` section must keep it, and `permissions: {}` is 409 while the policy has one (e.g. a file.read rule on codex, a bash rule on hermes); don't retry {}, resend with those rules kept. Any unsupported change: 409 ending `(update_unsupported)`, nothing applied (other sections included); the message lists the unsupported changes, so remove them and resend. After the update, `update.changes.permissions` lists the new `default` (empty when removed) and the rules added, removed and changed. `tools` is the full replacement list. Action Gateway (do.actions) entries can change. A custom MCP server (name, url) can be added, modified or removed only where the session's mutability.custom_tools is true (read it from harness-runtime-get-session); otherwise 409 (update_unsupported). Include the session's other custom MCP servers exactly as they are. A custom MCP server change restarts the agent when it alters the agent's environment (APPLIED_RESTARTED); an allowlist-only edit ends APPLIED. A server with auth that is added, moved to another url or given another secret slot must carry its credential: send the secret's value in secrets, or use a URL-bound secret whose url covers the server's URL (host, path prefix, default port); otherwise 400. `env` and `secrets` are FULL sets: a key left out is removed; a secret value is a string (set/rotate) or {} (keep the current value); read the current manifest first via harness-runtime-get-session (`manifest`, present when `config_drifted`) or harness-runtime-get-agent-config. URL-bound secrets (the egress proxy sends the value only to requests matching `url`; the agent never receives it): a string rotates the value and keeps `url` and `scheme`; {value, url, scheme} moves one (a new host or path, or scheme raw, requires value: 400 otherwise); {value, url} adds one (scheme defaults to bearer); {url} binds an existing plain secret to a URL and keeps its value; leaving one out removes it. `url` must be https:// with an exact hostname, an optional path, and no port, query or fragment. A URL-bound secret cannot become a plain secret again. `egress` replaces the allowlist and must be the object form {allow_hosts: [hostnames], allow_ips: [exact IPv4/IPv6 addresses, not CIDRs]} (other egress forms are not supported in an update); a host or IP left out is removed. The VPC cannot change: omit vpc_uuid and subnet_uuid or send their current values (a different value: 422). URL-bound secret and egress changes do not restart the agent (state APPLIED) and apply on the next outbound connection; open connections stay open. They need URL-bound secret and egress updates enabled for the team (403 otherwise). A session created with unrestricted egress and no URL-bound secrets cannot gain either one (the update ends FAILED with requires_new_session). Requires status SESSION_STATUS_READY, SESSION_STATUS_DETACHED or SESSION_STATUS_PAUSED (resumed for the update and paused again; not when paused for zero balance), with no turn running and no approval pending; PROVISIONING and UPDATING are 409. Env and plain secret changes, and on langgraph tools changes and permissions changes to `default` or do.actions/<tool> rules, restart the agent and can take about 2 minutes.")),
			),
		},
		{
			Handler: t.resolveHITL,
			Tool: mcp.NewTool("harness-runtime-resolve-hitl",
				common.WithHints(common.HintsAction),
				common.WithRisk(common.RiskMedium),
				mcp.WithDescription("Record the user's decision on a pending Human-in-the-Loop (HITL) request. Unblocks the gated agent action and echoes the resolution to all attached clients. Returns 204 on success."),
				mcp.WithString("SessionID", mcp.Required(), mcp.Description("The session UUID that owns the HITL request")),
				mcp.WithString("RequestID", mcp.Required(), mcp.Description("The HITL request id to resolve")),
				mcp.WithString("Outcome", mcp.Required(), mcp.Description("Decision: HITL_OUTCOME_APPROVE, HITL_OUTCOME_REJECT, or HITL_OUTCOME_DEFER (back off without rejecting)")),
				mcp.WithString("Reason", mcp.Description("Optional free-text reason captured in the audit trail")),
				mcp.WithObject("Content", mcp.Description("Optional structured answer for a gated request that asks for DATA (e.g. form elicitation); a flat object matching the requestedSchema")),
			),
		},
		{
			Handler: t.forkSession,
			Tool: mcp.NewTool("harness-runtime-fork-session",
				common.WithHints(common.HintsCreate),
				common.WithRisk(common.RiskMedium),
				forkSessionOut.Schema(),
				mcp.WithDescription("Create 1-4 child sessions from a checkpoint of this session. Each child boots a fresh sandbox from the checkpoint's machine-state capture and is drivable exactly like any other session. When FromCheckpointID is omitted, an implicit checkpoint of the session \"now\" is captured first. All-or-nothing: on failure nothing is left running. parent_session_id and fork_id are set on the returned sessions for lineage tracking. NOTE: only original (non-forked) sessions can be forked — a session that already has a parent_session_id returns 409. Use harness-runtime-get-session to check lineage before forking."),
				mcp.WithString("SessionID", mcp.Required(), mcp.Description("The parent session UUID to fork from")),
				mcp.WithString("FromCheckpointID", mcp.Description("Checkpoint to fork from (must be READY); omit to capture an implicit checkpoint of the session \"now\" first")),
				mcp.WithNumber("Count", mcp.Description("Number of child sessions to create (1-4, default 1)")),
			),
		},
		{
			Handler: t.execInSandbox,
			Tool: mcp.NewTool("harness-runtime-exec-in-sandbox",
				common.WithHints(common.HintsAction.Destructive().OpenWorld()),
				common.WithRisk(common.RiskMedium),
				execInSandboxOut.Schema(),
				mcp.WithDescription("Run a one-shot command inside the session's sandbox. Argv is run directly with no shell interpretation. Buffers stdout/stderr (capped at 1 MiB each) and returns them with the guest exit code. A non-zero exit code is still a success response — check exit_code in the result. Use argv=[\"bash\",\"-lc\",\"...\"] for pipelines. Each call is a fresh process; env/directory changes do not persist. timeout_seconds is clamped server-side to at most 240."),
				mcp.WithString("SessionID", mcp.Required(), mcp.Description("The session UUID to exec into")),
				mcp.WithArray("Argv", mcp.Required(), mcp.Description("Program and arguments as an array of strings (e.g. [\"ls\", \"-la\", \"/workspace\"]); run directly, no shell expansion"), mcp.Items(map[string]any{"type": "string"})),
				mcp.WithString("Workdir", mcp.Description("Working directory inside the sandbox (default /workspace)")),
				mcp.WithString("Stdin", mcp.Description("Optional base64-encoded stdin payload delivered in full then closed (one-shot only, no streaming stdin)")),
				mcp.WithNumber("TimeoutSeconds", mcp.Description("Optional timeout in seconds (server clamps to 240 max)")),
			),
		},
		{
			Handler: t.getIngressURL,
			Tool: mcp.NewTool("harness-runtime-get-ingress-url",
				common.WithHints(common.HintsToggle.OpenWorld()),
				common.WithRisk(common.RiskLow),
				ingressURLOut.Schema(),
				mcp.WithDescription("Get (or provision on first call) the public HTTPS URL of the session's sandbox ingress port (8000, the OpenHands Agent Server). Provisioning exposes the sandbox's agent server on the public internet. Idempotent while the session runs: the same URL is returned on every call. The URL is revoked on pause/lock/rollback — re-fetch after those operations. Poll until state is INGRESS_URL_STATE_READY. Only READY and DETACHED sessions are served; PAUSED returns 409. Only OpenHands sessions support ingress. Requests to the URL require the caller's DO token as a Bearer header."),
				mcp.WithString("SessionID", mcp.Required(), mcp.Description("The session UUID")),
			),
		},
		{
			Handler: t.cancelTurn,
			Tool: mcp.NewTool("harness-runtime-cancel-turn",
				common.WithHints(common.HintsAction.Destructive()),
				common.WithRisk(common.RiskMedium),
				cancelTurnOut.Schema(),
				mcp.WithDescription("Stop the turn the agent is running right now and leave the session alive and idle, ready for the next prompt (the Ctrl-C / Esc equivalent). The turn terminates on the data-plane stream as run.failed with code RUN_FAILURE_CODE_CANCELLED. Outcome: 'acked' (cancel forwarded), 'no_turn' (nothing running, not an error), 'unsupported' (agent cannot be interrupted). Not a pause or rollback — the microVM keeps running. If this session is the bound session of a reuse trigger, cancelling the turn does not pause the session, so a firing waiting on that pause keeps waiting. Never billing-gated."),
				mcp.WithString("SessionID", mcp.Required(), mcp.Description("The session UUID")),
				mcp.WithString("RunID", mcp.Description("Optional: the run_id of the specific turn to cancel (as returned by send-input); omit to cancel whatever turn is currently in flight")),
			),
		},
	}
}
