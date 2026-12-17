# Sandbox

Tools for the DigitalOcean Sandboxes API (`/v2/sandboxes`). Covers sandbox lifecycle (including fork, rollback, auto-delete timers, and preview URLs), snapshots, templates and template builds, persistent workspaces, one-shot command execution, long-running commands, file transfer, and the managed coding agent a sandbox can run.

API source: [specification/resources/sandboxes](https://github.com/digitalocean/openapi/tree/main/specification/resources/sandboxes) in digitalocean/openapi.

Enable with `--services sandbox`.

## Scopes

| Area      | Scopes                                                                 |
|-----------|------------------------------------------------------------------------|
| Sandboxes | `sandbox:read`, `sandbox:create`, `sandbox:update`, `sandbox:delete`   |
| Templates | `sandbox_templates:read`, `sandbox_templates:create`, `sandbox_templates:update`, `sandbox_templates:delete` |
| Workspaces | `sandbox_workspaces:read`, `sandbox_workspaces:create`, `sandbox_workspaces:delete` |

Starting, signalling, and writing to commands, exec, and file changes (make directory, move, remove) need `sandbox:update`. So do pause, resume, update, rollback, snapshot create and delete, and the agent's approve and cancel. File upload and download, and the agent's run, need both `sandbox:update` (to start the transfer or the run) and `sandbox:read` (to poll it or read its events). Fork needs `sandbox:read`, `sandbox:update`, and `sandbox:create`. Listing commands, listing files and reading their metadata, preview URLs, and agent wait and history need `sandbox:read`.

## Tools

### Sandboxes

| Tool | Description |
|------|-------------|
| `sandbox-list` | List sandboxes, optionally filtered by `State`. Paginated with `PageSize` and `PageToken`. |
| `sandbox-create` | Create a sandbox from a `Template` and `SizeSlug`. Optional: `AllowInternetAccess`, `EnvVars`, `RestoreFromSnapshotID`, the egress allowlist `AllowHosts`, `AllowIPs`, `VPCUUID`, `SubnetUUID`, a managed coding `Agent`, a persistent `WorkspaceID`, `IngressPorts`, bucket `Mounts`, and an auto-delete `MaxTimeoutSeconds`. |
| `sandbox-get` | Get a sandbox by `SandboxID`. |
| `sandbox-update` | Set the auto-delete timer: the sandbox is deleted `MaxTimeoutSeconds` from now. |
| `sandbox-fork` | Start 1 to 4 new sandboxes (`Count`) from a sandbox's current state. Returns one sandbox or error per fork. Optional `IdempotencyKey`. |
| `sandbox-rollback` | Restore a sandbox to one of its own snapshots (`SnapshotID`). Destructive. Optional `IdempotencyKey`. |
| `sandbox-ingress-get` | Get, and on the first call publish, the HTTPS preview URL for one of the sandbox's `IngressPorts`. |
| `sandbox-delete` | Delete a sandbox. Destructive. |
| `sandbox-pause` | Pause a sandbox. |
| `sandbox-resume` | Resume a paused sandbox. |

### Snapshots

| Tool | Description |
|------|-------------|
| `sandbox-snapshot-create` | Snapshot a sandbox. |
| `sandbox-snapshot-list` | List snapshots, optionally for one `SandboxID`. |
| `sandbox-snapshot-get` | Get a snapshot by `SnapshotID`. |
| `sandbox-snapshot-delete` | Delete a snapshot by `SnapshotID`. |

### Templates

| Tool | Description |
|------|-------------|
| `sandbox-template-list` | List templates. |
| `sandbox-template-get` | Get a template by `TemplateID`. |
| `sandbox-template-create` | Create a template from `Name`, `BaseTemplate` and `SourceOCIRef`. |
| `sandbox-template-update` | Update a template. Needs at least one of `BaseTemplate` or `SourceOCIRef`. |
| `sandbox-template-delete` | Delete a template. Destructive. |
| `sandbox-template-build-list` | List builds for a template. |
| `sandbox-template-build-get` | Get one build by `TemplateID` and `BuildID`. |

### Workspaces

| Tool | Description |
|------|-------------|
| `sandbox-workspace-create` | Create a persistent workspace of `SizeLimitGiB` (1 to 100), optionally with a `Name`. Optional `IdempotencyKey`. |
| `sandbox-workspace-list` | List workspaces, optionally filtered by `State`. Paginated with `PageSize` and `PageToken`. |
| `sandbox-workspace-get` | Get a workspace by `WorkspaceID`. |
| `sandbox-workspace-delete` | Delete a workspace that is not attached to a sandbox. Destructive. |

### Commands

| Tool | Description |
|------|-------------|
| `sandbox-command-list` | List long-running commands in a sandbox. |
| `sandbox-command-start` | Start a long-running command (`Cmd`, optional `Args`, `Cwd`, `EnvVars`, `Stdin`, `TimeoutSeconds`). Returns its PID. |
| `sandbox-command-signal` | Send `SIGTERM` or `SIGKILL` to a command PID. |
| `sandbox-command-stdin` | Write base64 `Data` to a command's stdin, or close it with `EOF`. |
| `sandbox-exec-start` | Run a one-shot command (`Argv`) and wait for it to exit. Returns exit code, stdout and stderr. |

### Files

| Tool | Description |
|------|-------------|
| `sandbox-file-list` | List entries under `Path`, optionally to `Depth`. |
| `sandbox-file-info` | Get metadata for one `Path`. |
| `sandbox-file-exists` | Check whether `Path` exists. |
| `sandbox-file-download` | Read a file. Returns UTF-8 text, or base64 for binary content, after checking its SHA-256. A file over 1 MiB comes back as a presigned `download_url` instead. |
| `sandbox-file-upload` | Write a file from `Content` (text) or `ContentBase64`, up to 1 MiB. The sandbox verifies its SHA-256. |
| `sandbox-file-make-directory` | Create a directory. |
| `sandbox-file-move` | Move or rename `Source` to `Destination`. |
| `sandbox-file-remove` | Remove a file or directory. Destructive. |

### Agent

For a sandbox created with `Agent`.

| Tool | Description |
|------|-------------|
| `sandbox-agent-run` | Send a prompt (`Text`) and wait up to `TimeoutSeconds` (default 120, max 600) for the run. Returns `status`, the answer `output`, tool-call and approval `events`, and `last_event_id`. |
| `sandbox-agent-wait` | Keep waiting for a run (`RunID`), optionally only for events after `After`. Same result as `sandbox-agent-run`. |
| `sandbox-agent-approve` | Answer an approval request (`RequestID`) with `Decision` `approve`, `reject`, or `defer`, and an optional `Reason`. A request takes one decision; the first wins, so `defer` is final too. |
| `sandbox-agent-cancel` | Stop the run in flight, or only `RunID`. |
| `sandbox-agent-history` | Read the transcript, oldest first, a page of up to `Limit` events after `After`. |

## Limits and behavior

- **Create from a snapshot.** `RestoreFromSnapshotID` needs a `SNAPSHOT_STATE_COMPLETE` snapshot, a `SizeSlug` equal to the source sandbox's, and no `EnvVars`. A snapshot holds the boot disk and memory, not the workspace data disk.
- **Network allowlist.** `AllowHosts`, `AllowIPs`, and `VPCUUID` restrict egress and are sent as the request's `network` object. They are set at create time only and are not returned by `sandbox-get`. The tool rejects, before calling the API, `SubnetUUID` without `VPCUUID`, `AllowInternetAccess` false together with an allowlist, and `EnvVars` together with `RestoreFromSnapshotID`.
- **Create combinations.** `RestoreFromSnapshotID` cannot be combined with `Agent`, `WorkspaceID`, or `Mounts`, and `Agent` cannot be combined with `Mounts`, `IngressPorts`, or `MaxTimeoutSeconds`; the tool rejects these before calling the API, as the API would. An agent sandbox gets the default preview ports; set its auto-delete timer with `sandbox-update` once it is running. The tool also checks `MaxTimeoutSeconds` (60 to 86400), `IngressPorts` (at most 5, each 1024 to 65535), and that `Agent` has a `harness`.
- **Long-running command output.** `sandbox-command-start` does not return output; the API exposes it only on the streaming attach endpoint, which is not a tool. Redirect it to a file through a shell and read it with `sandbox-file-download`.

- **File transfer is staged.** The API moves file bytes through presigned object-storage URLs, not through its own request bodies. Upload starts a transfer with the size and SHA-256, PUTs the bytes to the part URL, commits, and polls until the sandbox has written the file. Download starts an export, polls until it completes, then GETs the presigned URL and checks the SHA-256 the API reports. Each tool waits up to 2 minutes and cancels a transfer it gives up on. Presigned URLs are fetched with a plain HTTP client, so the DigitalOcean token is never sent to object storage, and only `http` and `https` URLs are followed.
- **1 MiB inline cap.** Content travels through MCP messages, so uploads over 1 MiB (`maxInlineFileBytes`) fail before any request is sent. A download over 1 MiB returns `size_bytes`, `sha256`, and a `download_url` valid until `expires_at` instead of the content. Binary content goes through as base64.
- **Agent runs.** `sandbox-agent-run` opens the agent event stream before sending the prompt, so no event is missed, and keeps only the events of its own run. It stops at `run.completed` (`completed`, with `usage`), at `run.failed` (`failed`, with `error`), at an unanswered approval request once the replayed history is read (`waiting_for_approval`, with `approval`), or at the timeout (`running`). The run continues after the tool stops waiting; `sandbox-agent-wait` with `After` set to `last_event_id` picks up from there. Reasoning tokens are left out of `output`, which is capped at 1 MiB. `events` keeps the newest 100 events, without tokens, logs, and usage records, and cuts any event's `data` over 2000 bytes to a preview.
- **Exec output is capped.** Stdout and stderr are each capped at 1 MiB. Truncation is flagged in `stdout_truncated` and `stderr_truncated`.
- **Exec stream parsing.** `sandbox-exec-start` sends `Accept: application/json` and reads one `{"result":...}` or `{"error":...}` envelope per line, as the spec documents. With `Accept: text/event-stream` the API sends SSE frames with a different payload shape instead, so the tool does not ask for them. A stream that ends without an exit event, or that carries an `error` envelope, is a tool error.
- **int64 fields.** The API sends some int64 values as JSON strings (for example `size`, `size_bytes`, `bytes_written`, `duration_ms`). The output schema declares them as integers, and the tests check that real responses match the schema.

## Not included

These operations are in the API but are not exposed as tools:

- **Streaming command attach.** It needs a long-lived stream, which the MCP request/response model does not provide.
- **Exec resize and stdin.** These need an open PTY session for the life of the process.

The `harness-runtime` service also has sandbox-adjacent tools, such as `harness-runtime-list-sandbox-sizes` and `harness-runtime-list-templates`. They use a different API. Use `sandbox-*` tools for the public Sandboxes API.

## Testing

```sh
go test ./pkg/registry/sandbox/
```

The tests run against an in-process HTTP server and need no token. `structured_output_test.go` runs each output-bearing tool through a real `MCPServer` with output-schema validation on. `sandbox_annotations_test.go` pins each tool's annotations and risk.

Live end-to-end tests are in `testing/e2e_sandbox_test.go`. The list and get tests skip when the token's team does not have Sandboxes. The tests that create billable resources run only when their variables are set: `TestSandboxLifecycle` and `TestSandboxForkAndRollback` with `SANDBOX_E2E_TEMPLATE` and `SANDBOX_E2E_SIZE`, `TestSandboxWorkspaceLifecycle` with `SANDBOX_E2E_WORKSPACE`, and `TestSandboxAgentRun` with `SANDBOX_E2E_AGENT_SIZE`. See [testing/README.md](../../../testing/README.md).
