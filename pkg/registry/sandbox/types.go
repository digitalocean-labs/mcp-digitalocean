package sandbox

import (
	"strconv"
	"strings"
	"time"

	"mcp-digitalocean/pkg/registry/common"
)

// int64String decodes the API's string-encoded 64-bit integers ("123") and
// accepts bare numbers too. It encodes as a JSON number, so the published
// output schema (integer) matches what the tool returns.
type int64String int64

func (n *int64String) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	v, err := strconv.ParseInt(strings.Trim(string(b), `"`), 10, 64)
	if err != nil {
		return err
	}
	*n = int64String(v)
	return nil
}

// Sandbox is a microVM sandbox.
type Sandbox struct {
	SandboxID              string         `json:"sandbox_id"`
	Template               string         `json:"template"`
	State                  string         `json:"state"`
	SizeSlug               string         `json:"size_slug,omitempty"`
	CreatedAt              time.Time      `json:"created_at"`
	WorkspaceID            string         `json:"workspace_id,omitempty"`
	RestoredFromSnapshotID string         `json:"restored_from_snapshot_id,omitempty"`
	IngressPorts           []int64String  `json:"ingress_ports,omitempty"`
	MaxTimeoutSeconds      int32          `json:"max_timeout_seconds,omitempty"`
	ExpiresAt              *time.Time     `json:"expires_at,omitempty"`
	Agent                  map[string]any `json:"agent,omitempty"`
}

// Workspace is a persistent disk that outlives any one sandbox.
type Workspace struct {
	WorkspaceID       string      `json:"workspace_id"`
	Name              string      `json:"name,omitempty"`
	SizeLimitGiB      int64String `json:"size_limit_gib"`
	State             string      `json:"state"`
	AttachedSandboxID string      `json:"attached_sandbox_id,omitempty"`
	LastSavedAt       *time.Time  `json:"last_saved_at,omitempty"`
	CreatedAt         time.Time   `json:"created_at"`
}

// IngressURL is the HTTPS preview URL for one port of a sandbox.
type IngressURL struct {
	IngressURLID string      `json:"ingress_url_id"`
	SandboxID    string      `json:"sandbox_id"`
	Port         int64String `json:"port"`
	URL          string      `json:"url"`
	State        string      `json:"state"`
	CreatedAt    *time.Time  `json:"created_at,omitempty"`
}

// ForkResult is the outcome of one fork: exactly one of Sandbox and Error.
type ForkResult struct {
	Sandbox *ForkedSandbox `json:"sandbox,omitempty"`
	Error   *ForkError     `json:"error,omitempty"`
}

// ForkedSandbox is a sandbox started by a fork.
type ForkedSandbox struct {
	SandboxID  string     `json:"sandbox_id"`
	State      string     `json:"state"`
	SizeSlug   string     `json:"size_slug,omitempty"`
	CreatedAt  *time.Time `json:"created_at,omitempty"`
	SnapshotID string     `json:"snapshot_id"`
}

// ForkError says why one fork did not start.
type ForkError struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

// Snapshot is a point-in-time capture of a sandbox.
type Snapshot struct {
	SnapshotID   string      `json:"snapshot_id"`
	SandboxID    string      `json:"sandbox_id"`
	Name         string      `json:"name,omitempty"`
	State        string      `json:"state"`
	SizeBytes    int64String `json:"size_bytes,omitempty"`
	CreatedAt    time.Time   `json:"created_at"`
	ErrorMessage string      `json:"error_message,omitempty"`
	TTL          string      `json:"ttl,omitempty"`
}

// Template is a team sandbox template.
type Template struct {
	TemplateID string         `json:"template_id"`
	Name       string         `json:"name"`
	Spec       map[string]any `json:"spec,omitempty"`
	Status     string         `json:"status"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

// TemplateBuild is one build of a sandbox template.
type TemplateBuild struct {
	BuildID    string         `json:"build_id"`
	TemplateID string         `json:"template_id"`
	Name       string         `json:"name,omitempty"`
	Spec       map[string]any `json:"spec,omitempty"`
	Status     string         `json:"status"`
	Error      string         `json:"error,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

// Command is a process started inside a sandbox.
type Command struct {
	PID int64  `json:"pid"`
	Cmd string `json:"cmd"`
	Cwd string `json:"cwd,omitempty"`
}

// FileEntry describes one file or directory in a sandbox.
type FileEntry struct {
	Name          string      `json:"name"`
	Type          string      `json:"type"`
	Path          string      `json:"path"`
	Size          int64String `json:"size"`
	Mode          int64       `json:"mode"`
	Permissions   string      `json:"permissions,omitempty"`
	Owner         string      `json:"owner,omitempty"`
	Group         string      `json:"group,omitempty"`
	ModifiedTime  time.Time   `json:"modified_time"`
	SymlinkTarget string      `json:"symlink_target,omitempty"`
}

// --- Request bodies ---

type createSandboxRequest struct {
	Template              string            `json:"template"`
	SizeSlug              string            `json:"size_slug"`
	AllowInternetAccess   *bool             `json:"allow_internet_access,omitempty"`
	EnvVars               map[string]string `json:"env_vars,omitempty"`
	RestoreFromSnapshotID string            `json:"restore_from_snapshot_id,omitempty"`
	Network               *sandboxNetwork   `json:"network,omitempty"`
	WorkspaceID           string            `json:"workspace_id,omitempty"`
	IngressPorts          []int64           `json:"ingress_ports,omitempty"`
	Mounts                []map[string]any  `json:"mounts,omitempty"`
	Agent                 map[string]any    `json:"agent,omitempty"`
	MaxTimeoutSeconds     int64             `json:"max_timeout_seconds,omitempty"`
}

type updateSandboxRequest struct {
	MaxTimeoutSeconds int64 `json:"max_timeout_seconds,omitempty"`
}

type forkSandboxRequest struct {
	Count int64 `json:"count"`
}

type rollbackSandboxRequest struct {
	SnapshotID string `json:"snapshot_id"`
}

type workspaceCreateRequest struct {
	Name         string `json:"name,omitempty"`
	SizeLimitGiB int64  `json:"size_limit_gib"`
}

type agentRunRequest struct {
	Text string `json:"text"`
}

type agentApprovalRequest struct {
	Outcome string `json:"outcome"`
	Reason  string `json:"reason,omitempty"`
}

type agentCancelRequest struct {
	RunID string `json:"run_id,omitempty"`
}

type fileTransferStartRequest struct {
	Path      string `json:"path"`
	IsArchive bool   `json:"is_archive,omitempty"`
	AsArchive bool   `json:"as_archive,omitempty"`
	SizeBytes int64  `json:"size_bytes,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
}

type fileUploadCommitRequest struct {
	SHA256 string `json:"sha256,omitempty"`
}

// sandboxNetwork is the create-time egress configuration. It cannot be
// changed after the sandbox is created and is not returned by sandbox-get.
type sandboxNetwork struct {
	AllowHosts []string `json:"allow_hosts,omitempty"`
	AllowIPs   []string `json:"allow_ips,omitempty"`
	VPCUUID    string   `json:"vpc_uuid,omitempty"`
	SubnetUUID string   `json:"subnet_uuid,omitempty"`
}

type createSnapshotRequest struct {
	Name string `json:"name,omitempty"`
	TTL  string `json:"ttl,omitempty"`
}

type templateCreateRequest struct {
	Name         string `json:"name"`
	BaseTemplate string `json:"base_template"`
	SourceOCIRef string `json:"source_oci_ref"`
}

type templateUpdateRequest struct {
	BaseTemplate string `json:"base_template,omitempty"`
	SourceOCIRef string `json:"source_oci_ref,omitempty"`
}

type commandStartRequest struct {
	Cmd            string            `json:"cmd"`
	Args           []string          `json:"args,omitempty"`
	Cwd            string            `json:"cwd,omitempty"`
	EnvVars        map[string]string `json:"env_vars,omitempty"`
	Stdin          bool              `json:"stdin,omitempty"`
	TimeoutSeconds int64             `json:"timeout_seconds,string,omitempty"`
}

type commandSignalRequest struct {
	Signal string `json:"signal"`
}

type commandStdinRequest struct {
	Data string `json:"data"`
	EOF  bool   `json:"eof,omitempty"`
}

type execRequest struct {
	Argv           []string          `json:"argv"`
	Workdir        string            `json:"workdir,omitempty"`
	EnvVars        map[string]string `json:"env_vars,omitempty"`
	TimeoutSeconds int64             `json:"timeout_seconds,string,omitempty"`
	Stdin          string            `json:"stdin,omitempty"`
}

type fileRemoveRequest struct {
	Path string `json:"path"`
}

type fileMakeDirectoryRequest struct {
	Path string `json:"path"`
}

type fileMoveRequest struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
}

// --- Response envelopes ---

type sandboxResponse struct {
	Sandbox Sandbox `json:"sandbox"`
}

type sandboxListResponse struct {
	Sandboxes     []Sandbox `json:"sandboxes"`
	NextPageToken string    `json:"next_page_token,omitempty"`
}

type snapshotResponse struct {
	Snapshot Snapshot `json:"snapshot"`
}

type snapshotListResponse struct {
	Snapshots     []Snapshot `json:"snapshots"`
	NextPageToken string     `json:"next_page_token,omitempty"`
}

type templateResponse struct {
	Template Template `json:"template"`
}

type templateListResponse struct {
	Templates     []Template `json:"templates"`
	NextPageToken string     `json:"next_page_token,omitempty"`
}

type templateBuildResponse struct {
	Build TemplateBuild `json:"build"`
}

type templateBuildListResponse struct {
	Builds        []TemplateBuild `json:"builds"`
	NextPageToken string          `json:"next_page_token,omitempty"`
}

type commandListResponse struct {
	Commands []Command `json:"commands"`
}

type commandStartResponse struct {
	PID int64 `json:"pid"`
}

type fileListResponse struct {
	Entries []FileEntry `json:"entries"`
}

type fileInfoResponse struct {
	Entry FileEntry `json:"entry"`
}

type fileExistsResponse struct {
	Exists bool `json:"exists"`
}

type fileMakeDirectoryResponse struct {
	Created bool      `json:"created"`
	Entry   FileEntry `json:"entry"`
}

type fileMoveResponse struct {
	Entry FileEntry `json:"entry"`
}

type workspaceResponse struct {
	Workspace Workspace `json:"workspace"`
}

type workspaceListResponse struct {
	Workspaces    []Workspace `json:"workspaces"`
	NextPageToken string      `json:"next_page_token,omitempty"`
}

type ingressURLResponse struct {
	IngressURL IngressURL `json:"ingress_url"`
}

type forkResponse struct {
	Forks []ForkResult `json:"forks"`
}

type agentCancelResponse struct {
	Outcome string `json:"outcome"`
	RunID   string `json:"run_id,omitempty"`
}

// fileTransferStarted is the response of starting a staged upload or download.
type fileTransferStarted struct {
	TransferID string `json:"transfer_id"`
	Status     string `json:"status"`
	PartURLs   []struct {
		PartNumber int32  `json:"part_number"`
		UploadURL  string `json:"upload_url"`
	} `json:"part_urls,omitempty"`
}

// fileTransferStatus is the state of a staged upload or download.
type fileTransferStatus struct {
	TransferID   string      `json:"transfer_id"`
	Status       string      `json:"status"`
	BytesWritten int64String `json:"bytes_written"`
	SHA256       string      `json:"sha256"`
	DownloadURL  string      `json:"download_url"`
	ExpiresAt    string      `json:"expires_at"`
	ErrorMessage string      `json:"error_message"`
}

// FileUploadResult is a file written into a sandbox.
type FileUploadResult struct {
	Path         string `json:"path"`
	BytesWritten int64  `json:"bytes_written"`
	SHA256       string `json:"sha256"`
}

// FileDownloadResult is a file read from a sandbox. Content is UTF-8 text when
// the payload is valid UTF-8, and base64 otherwise (Encoding says which). A
// file over the inline limit has no Content; DownloadURL fetches it instead.
type FileDownloadResult struct {
	Path        string `json:"path"`
	SizeBytes   int64  `json:"size_bytes"`
	SHA256      string `json:"sha256"`
	Encoding    string `json:"encoding,omitempty"`
	Content     string `json:"content,omitempty"`
	DownloadURL string `json:"download_url,omitempty"`
	ExpiresAt   string `json:"expires_at,omitempty"`
}

// AgentEvent is one event from a sandbox agent's event stream.
type AgentEvent struct {
	EventID   string         `json:"event_id"`
	RunID     string         `json:"run_id,omitempty"`
	Type      string         `json:"type"`
	Timestamp string         `json:"timestamp,omitempty"`
	Data      map[string]any `json:"data,omitempty"`
}

// AgentApproval is a pending human-in-the-loop request from the agent.
type AgentApproval struct {
	RequestID string         `json:"request_id"`
	Payload   map[string]any `json:"payload,omitempty"`
}

// AgentRunResult is what one agent run did, up to the point the tool stopped
// waiting. Status is completed, failed, waiting_for_approval, or running when
// the wait timed out first.
type AgentRunResult struct {
	RunID           string         `json:"run_id"`
	Status          string         `json:"status"`
	Output          string         `json:"output"`
	OutputTruncated bool           `json:"output_truncated,omitempty"`
	Approval        *AgentApproval `json:"approval,omitempty"`
	Error           map[string]any `json:"error,omitempty"`
	Usage           map[string]any `json:"usage,omitempty"`
	Events          []AgentEvent   `json:"events"`
	EventsTruncated bool           `json:"events_truncated,omitempty"`
	LastEventID     string         `json:"last_event_id,omitempty"`
	Note            string         `json:"note,omitempty"`
}

// AgentHistoryResult is a slice of an agent's transcript, oldest first.
type AgentHistoryResult struct {
	Events      []AgentEvent `json:"events"`
	HasMore     bool         `json:"has_more"`
	LastEventID string       `json:"last_event_id,omitempty"`
}

// ExecResult is the outcome of a one-shot command run with sandbox exec.
type ExecResult struct {
	ExecID          string `json:"exec_id,omitempty"`
	ExitCode        int32  `json:"exit_code"`
	DurationMS      int64  `json:"duration_ms,omitempty"`
	Status          string `json:"status,omitempty"`
	Error           string `json:"error,omitempty"`
	Stdout          string `json:"stdout"`
	Stderr          string `json:"stderr"`
	StdoutTruncated bool   `json:"stdout_truncated,omitempty"`
	StderrTruncated bool   `json:"stderr_truncated,omitempty"`
}

// --- Output schemas ---

var (
	sandboxOut       = common.NewObjectOutput[sandboxResponse]()
	sandboxListOut   = common.NewObjectOutput[sandboxListResponse]()
	snapshotOut      = common.NewObjectOutput[snapshotResponse]()
	snapshotListOut  = common.NewObjectOutput[snapshotListResponse]()
	templateOut      = common.NewObjectOutput[templateResponse]()
	templateListOut  = common.NewObjectOutput[templateListResponse]()
	buildOut         = common.NewObjectOutput[templateBuildResponse]()
	buildListOut     = common.NewObjectOutput[templateBuildListResponse]()
	commandListOut   = common.NewObjectOutput[commandListResponse]()
	commandStartOut  = common.NewObjectOutput[commandStartResponse]()
	execOut          = common.NewObjectOutput[ExecResult]()
	fileListOut      = common.NewObjectOutput[fileListResponse]()
	fileInfoOut      = common.NewObjectOutput[fileInfoResponse]()
	fileExistsOut    = common.NewObjectOutput[fileExistsResponse]()
	fileDownloadOut  = common.NewObjectOutput[FileDownloadResult]()
	fileUploadOut    = common.NewObjectOutput[FileUploadResult]()
	fileMkdirOut     = common.NewObjectOutput[fileMakeDirectoryResponse]()
	fileMoveOut      = common.NewObjectOutput[fileMoveResponse]()
	workspaceOut     = common.NewObjectOutput[workspaceResponse]()
	workspaceListOut = common.NewObjectOutput[workspaceListResponse]()
	ingressURLOut    = common.NewObjectOutput[ingressURLResponse]()
	forkOut          = common.NewObjectOutput[forkResponse]()
	agentRunOut      = common.NewObjectOutput[AgentRunResult]()
	agentHistoryOut  = common.NewObjectOutput[AgentHistoryResult]()
	agentCancelOut   = common.NewObjectOutput[agentCancelResponse]()
)
