package sandbox

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"mcp-digitalocean/pkg/registry/common"
)

const (
	defaultAgentWaitSeconds = 120
	maxAgentWaitSeconds     = 600
	maxAgentOutputBytes     = 1 << 20 // 1 MiB
	maxAgentEvents          = 100
	maxAgentEventDataBytes  = 2000
	defaultHistoryLimit     = 100
	maxHistoryLimit         = 500
	maxSSELineBytes         = 16 << 20
)

// Agent event types the tools act on.
const (
	agentEventRunStarted     = "run.started"
	agentEventTokenDelta     = "run.token_delta"
	agentEventHITLRequested  = "run.human_input_requested"
	agentEventHITLReceived   = "run.human_input_received"
	agentEventRunCompleted   = "run.completed"
	agentEventRunFailed      = "run.failed"
	agentEventStreamState    = "stream.state"
	agentRunStatusCompleted  = "completed"
	agentRunStatusFailed     = "failed"
	agentRunStatusApproval   = "waiting_for_approval"
	agentRunStatusRunning    = "running"
	agentStreamStateLive     = "live"
	agentHasMoreCommentLabel = "has_more="
)

// quietAgentEventTypes are left out of the events a tool returns: tokens are
// joined into output, and the rest is bookkeeping that would crowd out the
// events a caller acts on.
var quietAgentEventTypes = map[string]bool{
	agentEventTokenDelta:  true,
	agentEventStreamState: true,
	"run.log":             true,
	"run.usage_recorded":  true,
	"run.cost_accrued":    true,
}

// approvalOutcomes maps the Decision argument to the API's HITL outcome.
var approvalOutcomes = map[string]string{
	"approve": "HITL_OUTCOME_APPROVE",
	"reject":  "HITL_OUTCOME_REJECT",
	"defer":   "HITL_OUTCOME_DEFER",
}

// rawAgentEvent is the envelope of one event on the agent event stream.
type rawAgentEvent struct {
	EventID   string         `json:"event_id"`
	RunID     string         `json:"run_id"`
	Type      string         `json:"type"`
	Timestamp string         `json:"timestamp"`
	Data      map[string]any `json:"data"`
}

// readAgentEvents decodes the agent event stream, calling onEvent for each
// event until the stream ends or onEvent returns false, and onComment for each
// SSE comment line. Frames whose data is not an event envelope are skipped.
func readAgentEvents(r io.Reader, onEvent func(rawAgentEvent) bool, onComment func(string)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), maxSSELineBytes)

	var id string
	var data bytes.Buffer
	hasData := false
	dispatch := func() bool {
		if !hasData {
			return true
		}
		var ev rawAgentEvent
		err := json.Unmarshal(data.Bytes(), &ev)
		frameID := id
		id, hasData = "", false
		data.Reset()
		if err != nil || ev.Type == "" {
			return true
		}
		if ev.EventID == "" {
			ev.EventID = frameID
		}
		return onEvent(ev)
	}

	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			if !dispatch() {
				return nil
			}
		case strings.HasPrefix(line, ":"):
			if onComment != nil {
				onComment(strings.TrimSpace(line[1:]))
			}
		default:
			field, value, _ := strings.Cut(line, ":")
			value = strings.TrimPrefix(value, " ")
			switch field {
			case "id":
				id = value
			case "data":
				if hasData {
					data.WriteByte('\n')
				}
				data.WriteString(value)
				hasData = true
			}
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	dispatch()
	return nil
}

// clipEventData keeps an event's data small enough to return many of them.
func clipEventData(data map[string]any) map[string]any {
	b, err := json.Marshal(data)
	if err != nil || len(b) <= maxAgentEventDataBytes {
		return data
	}
	return map[string]any{
		"truncated": true,
		"preview":   strings.ToValidUTF8(string(b[:maxAgentEventDataBytes]), ""),
	}
}

func toAgentEvent(ev rawAgentEvent) AgentEvent {
	return AgentEvent{
		EventID:   ev.EventID,
		RunID:     ev.RunID,
		Type:      ev.Type,
		Timestamp: ev.Timestamp,
		Data:      clipEventData(ev.Data),
	}
}

func eventString(ev rawAgentEvent, key string) string {
	s, _ := ev.Data[key].(string)
	return s
}

// runCollector builds the result of one agent run from the event stream,
// ignoring other runs' events.
type runCollector struct {
	runID   string
	live    bool
	pending *AgentApproval
	output  strings.Builder
	res     AgentRunResult
}

// feed takes one event and reports whether the wait is over: the run
// completed or failed, or it is waiting for an approval once the replayed
// history has been read.
func (c *runCollector) feed(ev rawAgentEvent) bool {
	if ev.EventID != "" {
		c.res.LastEventID = ev.EventID
	}
	if ev.Type == agentEventStreamState {
		if eventString(ev, "state") == agentStreamStateLive {
			c.live = true
			if c.pending != nil {
				c.res.Status = agentRunStatusApproval
				return true
			}
		}
		return false
	}
	if c.runID == "" {
		// Without a run ID, the first run to start after the replay is ours.
		if !c.live || ev.Type != agentEventRunStarted || ev.RunID == "" {
			return false
		}
		c.runID = ev.RunID
	}
	if ev.RunID != c.runID {
		return false
	}

	switch ev.Type {
	case agentEventTokenDelta:
		if reasoning, _ := ev.Data["is_reasoning"].(bool); !reasoning {
			c.appendOutput(eventString(ev, "text"))
		}
	case agentEventHITLRequested:
		payload, _ := ev.Data["payload"].(map[string]any)
		c.pending = &AgentApproval{RequestID: eventString(ev, "hitl_id"), Payload: payload}
	case agentEventHITLReceived:
		if c.pending != nil && eventString(ev, "hitl_id") == c.pending.RequestID {
			c.pending = nil
		}
	case agentEventRunCompleted:
		c.res.Status, c.res.Usage = agentRunStatusCompleted, ev.Data
	case agentEventRunFailed:
		c.res.Status, c.res.Error = agentRunStatusFailed, ev.Data
	}
	c.addEvent(ev)

	if c.res.Status != "" {
		return true
	}
	if ev.Type == agentEventHITLRequested && c.live {
		c.res.Status = agentRunStatusApproval
		return true
	}
	return false
}

func (c *runCollector) appendOutput(text string) {
	if c.res.OutputTruncated {
		return
	}
	if room := maxAgentOutputBytes - c.output.Len(); len(text) > room {
		c.output.WriteString(strings.ToValidUTF8(text[:room], ""))
		c.res.OutputTruncated = true
		return
	}
	c.output.WriteString(text)
}

// addEvent keeps the newest maxAgentEvents events worth returning.
func (c *runCollector) addEvent(ev rawAgentEvent) {
	if quietAgentEventTypes[ev.Type] {
		return
	}
	if len(c.res.Events) == maxAgentEvents {
		copy(c.res.Events, c.res.Events[1:])
		c.res.Events = c.res.Events[:maxAgentEvents-1]
		c.res.EventsTruncated = true
	}
	c.res.Events = append(c.res.Events, toAgentEvent(ev))
}

func (c *runCollector) result() AgentRunResult {
	res := c.res
	res.RunID = c.runID
	res.Output = strings.TrimSpace(c.output.String())
	if res.Status == "" {
		res.Status = agentRunStatusRunning
	}
	if res.Status == agentRunStatusApproval || res.Status == agentRunStatusRunning {
		res.Approval = c.pending
	}
	if res.Events == nil {
		res.Events = []AgentEvent{}
	}
	return res
}

// openAgentEvents opens the agent event stream. lastEventID resumes after that
// event; otherwise the API replays the newest events first.
func (t *Tool) openAgentEvents(ctx context.Context, id string, q url.Values, lastEventID string) (io.ReadCloser, error) {
	client, err := t.client(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get DigitalOcean client: %w", err)
	}
	req, err := client.NewRequest(ctx, http.MethodGet, withQuery(sandboxPath(id, "agent", "events"), q), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/event-stream")
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	resp, err := client.DoStream(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// waitSeconds reads TimeoutSeconds, defaulting and capping it.
func waitSeconds(args map[string]any) (time.Duration, *mcp.CallToolResult) {
	n, ok := argInt(args, "TimeoutSeconds")
	if !ok {
		return defaultAgentWaitSeconds * time.Second, nil
	}
	if n < 1 || n > maxAgentWaitSeconds {
		return 0, mcp.NewToolResultError(fmt.Sprintf("TimeoutSeconds must be between 1 and %d", maxAgentWaitSeconds))
	}
	return time.Duration(n) * time.Second, nil
}

// collectRun reads the stream into c until the run ends, needs an approval,
// or ctx expires. Only a broken stream is reported, as a note on the result.
func collectRun(ctx context.Context, stream io.Reader, c *runCollector) AgentRunResult {
	err := readAgentEvents(stream, func(ev rawAgentEvent) bool { return !c.feed(ev) }, nil)
	res := c.result()
	if res.Status != agentRunStatusRunning {
		return res
	}
	switch {
	case ctx.Err() != nil:
		res.Note = "Stopped waiting; the run continues. Call sandbox-agent-wait with run_id and last_event_id as After to keep reading."
	case err != nil:
		res.Note = fmt.Sprintf("The event stream broke (%v); the run continues. Call sandbox-agent-wait with run_id and last_event_id as After to keep reading.", err)
	default:
		res.Note = "The event stream closed before the run ended; the run continues. Call sandbox-agent-wait with run_id and last_event_id as After to keep reading."
	}
	return res
}

func (t *Tool) runAgent(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	text, errRes := requireString(args, "Text")
	if errRes != nil {
		return errRes, nil
	}
	wait, errRes := waitSeconds(args)
	if errRes != nil {
		return errRes, nil
	}

	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()

	// The stream is opened before the prompt is sent, so no event of the run
	// can be missed.
	stream, err := t.openAgentEvents(ctx, id, nil, "")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to open the agent event stream", err), nil
	}
	defer stream.Close()

	var sent struct {
		RunID string `json:"run_id"`
	}
	if err := t.do(ctx, http.MethodPost, sandboxPath(id, "agent", "runs"), agentRunRequest{Text: text}, &sent); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to send the prompt to the agent", err), nil
	}

	return agentRunOut.Result(collectRun(ctx, stream, &runCollector{runID: sent.RunID}))
}

func (t *Tool) waitAgent(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	runID, errRes := requireString(args, "RunID")
	if errRes != nil {
		return errRes, nil
	}
	wait, errRes := waitSeconds(args)
	if errRes != nil {
		return errRes, nil
	}

	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()

	stream, err := t.openAgentEvents(ctx, id, nil, argString(args, "After"))
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to open the agent event stream", err), nil
	}
	defer stream.Close()

	return agentRunOut.Result(collectRun(ctx, stream, &runCollector{runID: runID}))
}

func (t *Tool) approveAgent(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	requestID, errRes := requireString(args, "RequestID")
	if errRes != nil {
		return errRes, nil
	}
	decision := strings.ToLower(argString(args, "Decision"))
	outcome, ok := approvalOutcomes[decision]
	if !ok {
		return mcp.NewToolResultError("Decision must be approve, reject, or defer"), nil
	}

	body := agentApprovalRequest{Outcome: outcome, Reason: argString(args, "Reason")}
	if err := t.do(ctx, http.MethodPost, sandboxPath(id, "agent", "approvals", requestID), body, nil); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to answer the approval request", err), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Answered approval request %s with %s. Call sandbox-agent-wait to follow the run.", requestID, decision)), nil
}

func (t *Tool) cancelAgent(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}

	var out agentCancelResponse
	body := agentCancelRequest{RunID: argString(args, "RunID")}
	if err := t.do(ctx, http.MethodPost, sandboxPath(id, "agent", "cancel"), body, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to cancel the agent run", err), nil
	}
	return agentCancelOut.Result(out)
}

func (t *Tool) agentHistory(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	limit := defaultHistoryLimit
	if n, ok := argInt(args, "Limit"); ok {
		if n < 1 || n > maxHistoryLimit {
			return mcp.NewToolResultError(fmt.Sprintf("Limit must be between 1 and %d", maxHistoryLimit)), nil
		}
		limit = int(n)
	}

	q := url.Values{"replay_only": {"true"}}
	if after := argString(args, "After"); after != "" {
		q.Set("replay_from", after)
	}
	stream, err := t.openAgentEvents(ctx, id, q, "")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to read the agent transcript", err), nil
	}
	defer stream.Close()

	res := AgentHistoryResult{Events: []AgentEvent{}}
	var tokens *AgentEvent
	flush := func() {
		if tokens != nil {
			res.Events = append(res.Events, *tokens)
			tokens = nil
		}
	}
	onEvent := func(ev rawAgentEvent) bool {
		if ev.Type == agentEventStreamState {
			return true
		}
		// Consecutive answer tokens of a run become one event; reasoning
		// tokens are dropped.
		if ev.Type == agentEventTokenDelta {
			if reasoning, _ := ev.Data["is_reasoning"].(bool); reasoning {
				return true
			}
			if tokens != nil && tokens.RunID == ev.RunID {
				tokens.Data["text"] = tokens.Data["text"].(string) + eventString(ev, "text")
				tokens.EventID = ev.EventID
				return true
			}
			flush()
			if len(res.Events) == limit {
				res.HasMore = true
				return false
			}
			tokens = &AgentEvent{EventID: ev.EventID, RunID: ev.RunID, Type: ev.Type, Timestamp: ev.Timestamp,
				Data: map[string]any{"text": eventString(ev, "text")}}
			return true
		}
		flush()
		if len(res.Events) == limit {
			res.HasMore = true
			return false
		}
		res.Events = append(res.Events, toAgentEvent(ev))
		return true
	}
	onComment := func(comment string) {
		if v, ok := strings.CutPrefix(comment, agentHasMoreCommentLabel); ok {
			if more, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil && more {
				res.HasMore = true
			}
		}
	}
	if err := readAgentEvents(stream, onEvent, onComment); err != nil && !errors.Is(err, context.Canceled) {
		return mcp.NewToolResultErrorFromErr("Failed to read the agent transcript", err), nil
	}
	flush()
	if len(res.Events) > limit {
		res.Events, res.HasMore = res.Events[:limit], true
	}
	for i := len(res.Events) - 1; i >= 0; i-- {
		if res.Events[i].EventID != "" {
			res.LastEventID = res.Events[i].EventID
			break
		}
	}
	return agentHistoryOut.Result(res)
}

// agentTools returns the tools that drive a sandbox's managed agent.
func (t *Tool) agentTools() []server.ServerTool {
	runNote := " The result's status is completed, failed, waiting_for_approval (answer approval.request_id with sandbox-agent-approve, then call sandbox-agent-wait), or running when TimeoutSeconds passed first (call sandbox-agent-wait with run_id and last_event_id as After). output is the agent's answer text; events lists its tool calls and approvals, newest 100, with large data cut short."
	return []server.ServerTool{
		{
			Handler: t.runAgent,
			Tool: mcp.NewTool("sandbox-agent-run",
				common.WithHints(common.HintsAction),
				common.WithRisk(common.RiskHigh),
				agentRunOut.Schema(),
				mcp.WithDescription("Send a prompt to the coding agent of a sandbox created with Agent, and wait for the run to finish, up to TimeoutSeconds. The agent acts inside the sandbox: it can run commands and change files there."+runNote+" Requires the sandbox:update and sandbox:read scopes."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("A running sandbox that was created with Agent")),
				mcp.WithString("Text", mcp.Required(), mcp.Description("The prompt")),
				mcp.WithNumber("TimeoutSeconds", mcp.Description(fmt.Sprintf("How long to wait for the run, 1 to %d seconds (default %d). The run keeps going after the tool stops waiting.", maxAgentWaitSeconds, defaultAgentWaitSeconds))),
			),
		},
		{
			Handler: t.waitAgent,
			Tool: mcp.NewTool("sandbox-agent-wait",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				agentRunOut.Schema(),
				mcp.WithDescription("Keep waiting for an agent run started with sandbox-agent-run, up to TimeoutSeconds, and return what it did. Without After it first replays the newest events, so a run that already ended reports its result at once and an unanswered approval request is returned."+runNote+" Requires the sandbox:read scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithString("RunID", mcp.Required(), mcp.Description("run_id from sandbox-agent-run")),
				mcp.WithString("After", mcp.Description("last_event_id from the previous result: read only the events after it")),
				mcp.WithNumber("TimeoutSeconds", mcp.Description(fmt.Sprintf("How long to wait, 1 to %d seconds (default %d)", maxAgentWaitSeconds, defaultAgentWaitSeconds))),
			),
		},
		{
			Handler: t.approveAgent,
			Tool: mcp.NewTool("sandbox-agent-approve",
				common.WithHints(common.HintsAction),
				common.WithRisk(common.RiskHigh),
				mcp.WithDescription("Answer an agent's approval request (a run with status waiting_for_approval). approve lets the agent go ahead with the action in approval.payload, and reject refuses it. A request takes exactly one decision: the first one wins and later calls for the same request change nothing, so defer is final too, not a way to decide later. Then call sandbox-agent-wait to follow the run. Requires the sandbox:update scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithString("RequestID", mcp.Required(), mcp.Description("approval.request_id from sandbox-agent-run or sandbox-agent-wait")),
				mcp.WithString("Decision", mcp.Required(), mcp.Enum("approve", "reject", "defer"), mcp.Description("approve, reject, or defer")),
				mcp.WithString("Reason", mcp.Description("Optional reason, passed to the agent")),
			),
		},
		{
			Handler: t.cancelAgent,
			Tool: mcp.NewTool("sandbox-agent-cancel",
				common.WithHints(common.HintsAction),
				common.WithRisk(common.RiskLow),
				agentCancelOut.Schema(),
				mcp.WithDescription("Stop the agent's run in flight. outcome is acked (the agent was told to stop), no_turn (nothing was running), or unsupported (this agent cannot be interrupted). The sandbox keeps running. Requires the sandbox:update scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithString("RunID", mcp.Description("Only stop this run; omit to stop whatever is running")),
			),
		},
		{
			Handler: t.agentHistory,
			Tool: mcp.NewTool("sandbox-agent-history",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				agentHistoryOut.Schema(),
				mcp.WithDescription("Read the agent's transcript, oldest first: prompts (run.started), answer text (run.token_delta, joined per run), tool calls, approvals, and run results, across all runs. Without After it returns the newest transcript the API keeps. When has_more is true, pass last_event_id as After for the next page. Requires the sandbox:read scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithString("After", mcp.Description("Read the events after this event ID (last_event_id of the previous page)")),
				mcp.WithNumber("Limit", mcp.Description(fmt.Sprintf("Most events to return, 1 to %d (default %d)", maxHistoryLimit, defaultHistoryLimit))),
			),
		},
	}
}
