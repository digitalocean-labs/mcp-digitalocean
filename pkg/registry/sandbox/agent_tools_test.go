package sandbox

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// sseEvent renders one agent event as an SSE frame.
func sseEvent(id, runID, typ string, data map[string]any) string {
	env, _ := json.Marshal(map[string]any{"event_id": id, "run_id": runID, "type": typ, "data": data})
	var b strings.Builder
	if id != "" {
		fmt.Fprintf(&b, "id: %s\n", id)
	}
	fmt.Fprintf(&b, "event: %s\ndata: %s\n\n", typ, env)
	return b.String()
}

func streamState(state string) string {
	return sseEvent("", "", "stream.state", map[string]any{"state": state, "cursor": ""})
}

// agentFake serves the agent API. The event stream writes replay, then waits
// for the prompt to be posted before writing live, then holds the stream open
// until the client goes away.
type agentFake struct {
	t        *testing.T
	runID    string // returned by POST /agent/runs
	replay   string
	live     string
	mu       sync.Mutex
	order    []string
	query    string
	lastID   string
	runBody  map[string]any
	posted   chan struct{}
	postOnce sync.Once
}

func newAgentFake(t *testing.T, runID, replay, live string) *agentFake {
	return &agentFake{t: t, runID: runID, replay: replay, live: live, posted: make(chan struct{})}
}

func (f *agentFake) record(s string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, s)
}

func (f *agentFake) handler(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v2/sandboxes/sb1/agent/events":
		f.record("events")
		f.query = r.URL.RawQuery
		f.lastID = r.Header.Get("Last-Event-ID")
		require.Equal(f.t, "text/event-stream", r.Header.Get("Accept"))
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		_, _ = w.Write([]byte(": keepalive\n\n" + f.replay))
		flusher.Flush()
		if r.URL.Query().Get("replay_only") == "true" {
			return
		}
		select {
		case <-f.posted:
		case <-r.Context().Done():
			return
		}
		_, _ = w.Write([]byte(f.live))
		flusher.Flush()
		<-r.Context().Done()
	case r.Method == http.MethodPost && r.URL.Path == "/v2/sandboxes/sb1/agent/runs":
		f.record("runs")
		_ = json.NewDecoder(r.Body).Decode(&f.runBody)
		body := map[string]any{}
		if f.runID != "" {
			body["run_id"] = f.runID
		}
		writeJSON(w, http.StatusOK, body)
		f.postOnce.Do(func() { close(f.posted) })
	default:
		http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
	}
}

func decodeRun(t *testing.T, tool *Tool, name string, args map[string]any) AgentRunResult {
	t.Helper()
	res := call(t, tool, name, args)
	require.False(t, res.IsError, callText(t, res))
	var got AgentRunResult
	decodeText(t, res, &got)
	return got
}

func eventTypes(events []AgentEvent) []string {
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, e.Type)
	}
	return out
}

func TestAgentRunCollectsTheRun(t *testing.T) {
	replay := streamState("catching_up") +
		sseEvent("e0", "r0", "run.completed", map[string]any{"total_tokens_out": 1}) +
		streamState("live")
	live := sseEvent("e1", "r1", "run.started", map[string]any{"agent": "hi"}) +
		sseEvent("e2", "r1", "run.token_delta", map[string]any{"text": "thinking", "is_reasoning": true}) +
		sseEvent("e3", "r1", "run.token_delta", map[string]any{"text": "Hel", "is_reasoning": false}) +
		sseEvent("e4", "r2", "run.token_delta", map[string]any{"text": "other run", "is_reasoning": false}) +
		sseEvent("e5", "r1", "run.tool_call_started", map[string]any{"tool_call_id": "c1", "name": "write"}) +
		sseEvent("e6", "r1", "run.tool_call_completed", map[string]any{"tool_call_id": "c1", "ok": true}) +
		sseEvent("e7", "r1", "run.usage_recorded", map[string]any{"tokens_in": 3}) +
		sseEvent("e8", "r1", "run.token_delta", map[string]any{"text": "lo\n", "is_reasoning": false}) +
		sseEvent("e9", "r1", "run.completed", map[string]any{"total_tokens_in": 10, "total_tokens_out": 2})
	f := newAgentFake(t, "r1", replay, live)
	tool := newTestTool(t, f.handler)

	got := decodeRun(t, tool, "sandbox-agent-run", map[string]any{"SandboxID": "sb1", "Text": "say hello"})
	require.Equal(t, []string{"events", "runs"}, f.order, "the stream must be open before the prompt is sent")
	require.Equal(t, map[string]any{"text": "say hello"}, f.runBody)
	require.Equal(t, "r1", got.RunID)
	require.Equal(t, "completed", got.Status)
	require.Equal(t, "Hello", got.Output)
	require.Equal(t, []string{"run.started", "run.tool_call_started", "run.tool_call_completed", "run.completed"}, eventTypes(got.Events))
	require.Equal(t, float64(10), got.Usage["total_tokens_in"])
	require.Equal(t, "e9", got.LastEventID)
	require.Nil(t, got.Approval)
	require.Empty(t, got.Note)
}

func TestAgentRunFailed(t *testing.T) {
	live := sseEvent("e1", "r1", "run.started", nil) +
		sseEvent("e2", "r1", "run.failed", map[string]any{"code": 2, "message": "model unavailable"})
	f := newAgentFake(t, "r1", streamState("live"), live)

	got := decodeRun(t, newTestTool(t, f.handler), "sandbox-agent-run", map[string]any{"SandboxID": "sb1", "Text": "x"})
	require.Equal(t, "failed", got.Status)
	require.Equal(t, "model unavailable", got.Error["message"])
}

func TestAgentRunStopsForApproval(t *testing.T) {
	live := sseEvent("e1", "r1", "run.started", nil) +
		sseEvent("e2", "r1", "run.tool_call_started", map[string]any{"tool_call_id": "c1", "name": "bash"}) +
		sseEvent("e3", "r1", "run.human_input_requested", map[string]any{"hitl_id": "h1", "payload": map[string]any{"category": "permission"}})
	f := newAgentFake(t, "r1", streamState("live"), live)

	got := decodeRun(t, newTestTool(t, f.handler), "sandbox-agent-run", map[string]any{"SandboxID": "sb1", "Text": "x"})
	require.Equal(t, "waiting_for_approval", got.Status)
	require.NotNil(t, got.Approval)
	require.Equal(t, "h1", got.Approval.RequestID)
	require.Equal(t, "permission", got.Approval.Payload["category"])
	require.Equal(t, "e3", got.LastEventID)
}

func TestAgentRunTimesOutWhileRunning(t *testing.T) {
	live := sseEvent("e1", "r1", "run.started", nil) +
		sseEvent("e2", "r1", "run.token_delta", map[string]any{"text": "partial"})
	f := newAgentFake(t, "r1", streamState("live"), live)

	got := decodeRun(t, newTestTool(t, f.handler), "sandbox-agent-run", map[string]any{"SandboxID": "sb1", "Text": "x", "TimeoutSeconds": float64(1)})
	require.Equal(t, "running", got.Status)
	require.Equal(t, "partial", got.Output)
	require.Equal(t, "e2", got.LastEventID)
	require.Contains(t, got.Note, "sandbox-agent-wait")
}

func TestAgentRunWithoutRunIDLocksOnFirstLiveRun(t *testing.T) {
	replay := streamState("catching_up") +
		sseEvent("e0", "r0", "run.started", nil) +
		streamState("live")
	live := sseEvent("e1", "r1", "run.started", nil) +
		sseEvent("e2", "r1", "run.token_delta", map[string]any{"text": "ok"}) +
		sseEvent("e3", "r1", "run.completed", nil)
	f := newAgentFake(t, "", replay, live)

	got := decodeRun(t, newTestTool(t, f.handler), "sandbox-agent-run", map[string]any{"SandboxID": "sb1", "Text": "x"})
	require.Equal(t, "r1", got.RunID)
	require.Equal(t, "completed", got.Status)
	require.Equal(t, "ok", got.Output)
}

func TestAgentWaitResumesAfterEvent(t *testing.T) {
	replay := streamState("live") +
		sseEvent("e4", "r1", "run.human_input_received", map[string]any{"hitl_id": "h1", "outcome": 1}) +
		sseEvent("e5", "r1", "run.token_delta", map[string]any{"text": "done"}) +
		sseEvent("e6", "r1", "run.completed", nil)
	f := newAgentFake(t, "", replay, "")

	got := decodeRun(t, newTestTool(t, f.handler), "sandbox-agent-wait", map[string]any{"SandboxID": "sb1", "RunID": "r1", "After": "e3"})
	require.Equal(t, "e3", f.lastID, "After must be sent as Last-Event-ID")
	require.Equal(t, "completed", got.Status, got.Note)
	require.Equal(t, "done", got.Output)
	require.Nil(t, got.Approval)
}

func TestAgentWaitWithoutAfterFindsUnansweredApproval(t *testing.T) {
	replay := streamState("catching_up") +
		sseEvent("e1", "r1", "run.started", nil) +
		sseEvent("e2", "r1", "run.human_input_requested", map[string]any{"hitl_id": "h1"}) +
		sseEvent("e3", "r1", "run.human_input_received", map[string]any{"hitl_id": "h1", "outcome": 1}) +
		sseEvent("e4", "r1", "run.human_input_requested", map[string]any{"hitl_id": "h2"}) +
		streamState("live")
	f := newAgentFake(t, "", replay, "")

	got := decodeRun(t, newTestTool(t, f.handler), "sandbox-agent-wait", map[string]any{"SandboxID": "sb1", "RunID": "r1"})
	require.Empty(t, f.lastID)
	require.Equal(t, "waiting_for_approval", got.Status)
	require.Equal(t, "h2", got.Approval.RequestID, "an answered request must not be reported")
}

func TestAgentWaitReportsFinishedRunAtOnce(t *testing.T) {
	replay := streamState("catching_up") +
		sseEvent("e1", "r1", "run.started", nil) +
		sseEvent("e2", "r1", "run.human_input_requested", map[string]any{"hitl_id": "h1"}) +
		sseEvent("e3", "r1", "run.human_input_received", map[string]any{"hitl_id": "h1"}) +
		sseEvent("e4", "r1", "run.completed", nil) +
		streamState("live")
	f := newAgentFake(t, "", replay, "")

	got := decodeRun(t, newTestTool(t, f.handler), "sandbox-agent-wait", map[string]any{"SandboxID": "sb1", "RunID": "r1"})
	require.Equal(t, "completed", got.Status)
	require.Nil(t, got.Approval)
}

func TestAgentHistoryMergesTokensAndPages(t *testing.T) {
	replay := sseEvent("e1", "r1", "run.started", map[string]any{"agent": "hi"}) +
		sseEvent("e2", "r1", "run.token_delta", map[string]any{"text": "plan", "is_reasoning": true}) +
		sseEvent("e3", "r1", "run.token_delta", map[string]any{"text": "Hel"}) +
		sseEvent("e4", "r1", "run.token_delta", map[string]any{"text": "lo"}) +
		sseEvent("e5", "r1", "run.completed", nil) +
		sseEvent("e6", "r2", "run.started", nil)
	f := newAgentFake(t, "", replay, "")
	tool := newTestTool(t, f.handler)

	res := call(t, tool, "sandbox-agent-history", map[string]any{"SandboxID": "sb1", "After": "e0", "Limit": float64(3)})
	require.False(t, res.IsError, callText(t, res))
	require.Equal(t, "replay_from=e0&replay_only=true", f.query)

	var got AgentHistoryResult
	decodeText(t, res, &got)
	require.Equal(t, []string{"run.started", "run.token_delta", "run.completed"}, eventTypes(got.Events))
	require.Equal(t, "Hello", got.Events[1].Data["text"])
	require.Equal(t, "e4", got.Events[1].EventID, "a merged token event carries its last event ID")
	require.True(t, got.HasMore, "events past Limit mean there is more")
	require.Equal(t, "e5", got.LastEventID)
}

func TestAgentHistoryReadsHasMoreComment(t *testing.T) {
	replay := ": has_more=true\n\n" + sseEvent("e1", "r1", "run.started", nil)
	f := newAgentFake(t, "", replay, "")

	res := call(t, newTestTool(t, f.handler), "sandbox-agent-history", map[string]any{"SandboxID": "sb1"})
	require.False(t, res.IsError, callText(t, res))
	var got AgentHistoryResult
	decodeText(t, res, &got)
	require.Len(t, got.Events, 1)
	require.True(t, got.HasMore)
}

func TestAgentHistoryWithoutMore(t *testing.T) {
	replay := streamState("catching_up") + sseEvent("e1", "r1", "run.started", nil)
	f := newAgentFake(t, "", replay, "")

	res := call(t, newTestTool(t, f.handler), "sandbox-agent-history", map[string]any{"SandboxID": "sb1"})
	require.False(t, res.IsError, callText(t, res))
	require.Equal(t, "replay_only=true", f.query)
	var got AgentHistoryResult
	decodeText(t, res, &got)
	require.Equal(t, []string{"run.started"}, eventTypes(got.Events))
	require.False(t, got.HasMore)
	require.Equal(t, "e1", got.LastEventID)
}

func TestReadAgentEventsParsesFrames(t *testing.T) {
	stream := ": connected\n\n" +
		"id: frame-id\nevent: run.log\ndata: {\"type\":\"run.log\",\ndata: \"run_id\":\"r1\"}\n\n" +
		"data: not json\n\n" +
		"data: {\"event_id\":\"e2\",\"type\":\"run.started\"}\n"
	var events []rawAgentEvent
	var comments []string
	err := readAgentEvents(strings.NewReader(stream), func(ev rawAgentEvent) bool {
		events = append(events, ev)
		return true
	}, func(c string) { comments = append(comments, c) })
	require.NoError(t, err)
	require.Equal(t, []string{"connected"}, comments)
	require.Len(t, events, 2)
	require.Equal(t, "frame-id", events[0].EventID, "the SSE id stands in for a missing event_id")
	require.Equal(t, "r1", events[0].RunID, "multi-line data is joined")
	require.Equal(t, "e2", events[1].EventID)
}

func TestRunCollectorCapsOutputAndEvents(t *testing.T) {
	c := &runCollector{runID: "r1", live: true}
	chunk := strings.Repeat("a", 1000)
	for i := 0; i < maxAgentOutputBytes/1000+5; i++ {
		c.feed(rawAgentEvent{RunID: "r1", Type: "run.token_delta", Data: map[string]any{"text": chunk}})
	}
	for i := 0; i < maxAgentEvents+20; i++ {
		c.feed(rawAgentEvent{EventID: fmt.Sprintf("t%d", i), RunID: "r1", Type: "run.tool_call_started",
			Data: map[string]any{"input": strings.Repeat("x", maxAgentEventDataBytes)}})
	}
	res := c.result()
	require.Len(t, res.Output, maxAgentOutputBytes)
	require.True(t, res.OutputTruncated)
	require.Len(t, res.Events, maxAgentEvents)
	require.True(t, res.EventsTruncated)
	require.Equal(t, fmt.Sprintf("t%d", maxAgentEvents+19), res.Events[maxAgentEvents-1].EventID, "the newest events are kept")
	require.Equal(t, true, res.Events[0].Data["truncated"])
}
