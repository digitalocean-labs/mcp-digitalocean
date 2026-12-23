# E2E Tests

This directory contains end-to-end (E2E) tests for the project. These tests are designed to validate the complete functionality of the system by simulating real-world scenarios without having
requiring setting up cursor or claude.

The tests will perform the following actions:

- Set up MCP Server with HTTP transport in a container.
- Run the integration tests using the provided DigitalOcean API token and URL.

Usage:

```bash
DIGITALOCEAN_API_TOKEN=your_token_here  DIGITALOCEAN_API_URL=https://api.digitalocean.com go test -v -tags=integration ./testing/...
```

Optional environment variables:

- `MCP_SERVER_URL` — use an existing MCP server instead of starting a testcontainer (e.g. `https://genai-custom-models.mcp.digitalocean.com/mcp` for custom-models-only E2E).
- `GENAI_EVALUATION_TEST_AGENT_WORKSPACE_NAME` — when set, enables `TestGenAIListEvaluationTestCases` in [e2e_genai_evaluation_test.go](e2e_genai_evaluation_test.go) against that agent workspace.

GenAI custom models Hugging Face commit resolution and import behavior are covered in [e2e_custom_models_test.go](e2e_custom_models_test.go) and [e2e_custom_models_huggingface_test.go](e2e_custom_models_huggingface_test.go).

MicroDroplet / MicroVM tools (`--services microvms`, REST `/v2/microvms`) are covered in [e2e_microdroplet_test.go](e2e_microdroplet_test.go). List/get/checkpoint-list run by default (skip when the token lacks access). Optional create→delete: set `MICROVM_E2E_OCI_REF` (and optionally `MICROVM_E2E_REGION`, default `nyc1`). Optional one-shot exec: set `MICROVM_E2E_EXEC=1` (requires `exec_pty` and at least one MicroVM).

Sandbox tools (`--services sandbox`, REST `/v2/sandboxes`) are covered in [e2e_sandbox_test.go](e2e_sandbox_test.go). Sandbox, snapshot, and template list, and get with an unknown ID, run by default (skip when the token's team does not have Sandboxes). Optional create, exec, text and binary file upload/exists/download, auto-delete timer, and preview URL, then delete; and snapshot, rollback, and fork: set `SANDBOX_E2E_TEMPLATE` and `SANDBOX_E2E_SIZE`, for example `coding-base` and `mars-2vcpu-4gb` (creates billable sandboxes and snapshots). Workspace list runs by default; workspace create, get, and delete run when `SANDBOX_E2E_WORKSPACE` is set. The agent test creates a sandbox with an opencode agent that must ask before each tool call, asks it to write a file, approves, and checks the file: set `SANDBOX_E2E_AGENT_SIZE` (creates a billable sandbox and uses inference). `SANDBOX_E2E_AGENT_HARNESS`, `SANDBOX_E2E_AGENT_MODEL`, and `SANDBOX_E2E_AGENT_TEMPLATE` override the defaults `opencode`, `openai-gpt-oss-120b`, and `coding-<harness>`.
