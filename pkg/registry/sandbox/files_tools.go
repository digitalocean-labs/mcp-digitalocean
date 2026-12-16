package sandbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"mcp-digitalocean/pkg/registry/common"
)

// maxInlineFileBytes caps file content carried through MCP arguments and
// results. The sandbox API transfers up to 50 GiB, which is far too large for
// JSON tool messages and for a model's context.
const maxInlineFileBytes = 1 << 20 // 1 MiB

// workspacePathNote is appended to every file path parameter: the API rejects
// paths outside the workspace with 403.
const workspacePathNote = " Must be inside the sandbox workspace (/workspace); a relative path is resolved from the workspace root."

// Uploads and downloads are staged through object storage: the API hands out
// presigned URLs and copies the bytes in or out of the sandbox in the
// background, so each tool polls the transfer until it finishes.
var (
	transferTimeout      = 2 * time.Minute
	transferPollInterval = 500 * time.Millisecond
)

// transferHTTPClient moves bytes to and from presigned object-storage URLs.
// It is not the godo client, so the DigitalOcean token is never sent there.
var transferHTTPClient = &http.Client{Timeout: 2 * time.Minute}

// waitTransfer polls a staged upload or download until it completes, fails,
// or is aborted, and returns an error unless it completed.
func (t *Tool) waitTransfer(ctx context.Context, path string) (fileTransferStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()

	for {
		var st fileTransferStatus
		if err := t.do(ctx, http.MethodGet, path, nil, &st); err != nil {
			return st, err
		}
		switch st.Status {
		case "completed":
			return st, nil
		case "failed", "aborted":
			msg := st.ErrorMessage
			if msg == "" {
				msg = "no reason given"
			}
			return st, fmt.Errorf("transfer %s: %s", st.Status, msg)
		}
		select {
		case <-ctx.Done():
			return st, fmt.Errorf("transfer still %s after %s: %w", st.Status, transferTimeout, ctx.Err())
		case <-time.After(transferPollInterval):
		}
	}
}

// cancelTransfer asks the API to stop a staged transfer that this tool gave up
// on. It is best effort: the transfer expires on its own if this fails.
func (t *Tool) cancelTransfer(id, kind, transferID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = t.do(ctx, http.MethodPost, sandboxPath(id, "files", kind, transferID, "cancel"), nil, nil)
}

// presignedRequest sends one request to a presigned object-storage URL.
func presignedRequest(ctx context.Context, method, rawURL string, body []byte) (*http.Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("transfer URL is not an HTTP URL")
	}
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, r)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = int64(len(body))
	}
	resp, err := transferHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("object storage answered %s", resp.Status)
	}
	return resp, nil
}

func (t *Tool) downloadFile(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	path, errRes := requireString(args, "Path")
	if errRes != nil {
		return errRes, nil
	}

	body := fileTransferStartRequest{Path: path, AsArchive: argBool(args, "AsArchive")}
	var started fileTransferStarted
	if err := t.do(ctx, http.MethodPost, sandboxPath(id, "files", "download"), body, &started); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to start download", err), nil
	}
	if started.TransferID == "" {
		return mcp.NewToolResultError("Failed to start download: the API returned no transfer_id"), nil
	}
	st, err := t.waitTransfer(ctx, sandboxPath(id, "files", "download", started.TransferID))
	if err != nil {
		t.cancelTransfer(id, "download", started.TransferID)
		return mcp.NewToolResultErrorFromErr("Failed to download file", err), nil
	}

	res := FileDownloadResult{Path: path, SizeBytes: int64(st.BytesWritten), SHA256: st.SHA256}
	if res.SizeBytes > maxInlineFileBytes {
		res.DownloadURL = st.DownloadURL
		res.ExpiresAt = st.ExpiresAt
		return fileDownloadOut.Result(res)
	}

	resp, err := presignedRequest(ctx, http.MethodGet, st.DownloadURL, nil)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to fetch downloaded file", err), nil
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxInlineFileBytes+1))
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to fetch downloaded file", err), nil
	}
	if len(payload) > maxInlineFileBytes {
		return mcp.NewToolResultError(fmt.Sprintf("%s is larger than the %d byte inline limit", path, maxInlineFileBytes)), nil
	}
	sum := sha256.Sum256(payload)
	if got := hex.EncodeToString(sum[:]); st.SHA256 != "" && got != st.SHA256 {
		return mcp.NewToolResultError("Downloaded file failed its SHA-256 check; the transfer is corrupt"), nil
	}
	res.SizeBytes = int64(len(payload))
	res.SHA256 = hex.EncodeToString(sum[:])
	if utf8.Valid(payload) {
		res.Encoding = "utf-8"
		res.Content = string(payload)
	} else {
		res.Encoding = "base64"
		res.Content = base64.StdEncoding.EncodeToString(payload)
	}
	return fileDownloadOut.Result(res)
}

func (t *Tool) uploadFile(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	path, errRes := requireString(args, "Path")
	if errRes != nil {
		return errRes, nil
	}

	// Content is used as given: trimming would change the file.
	text, hasText := args["Content"].(string)
	encoded, hasBase64 := args["ContentBase64"].(string)
	if hasText == hasBase64 {
		return mcp.NewToolResultError("Provide exactly one of Content (text) or ContentBase64"), nil
	}

	var data []byte
	if hasText {
		data = []byte(text)
	} else {
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return mcp.NewToolResultError("ContentBase64 must be valid base64"), nil
		}
		data = decoded
	}
	if len(data) > maxInlineFileBytes {
		return mcp.NewToolResultError(fmt.Sprintf("File content is %d bytes; the inline limit is %d bytes", len(data), maxInlineFileBytes)), nil
	}

	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	body := fileTransferStartRequest{
		Path:      path,
		IsArchive: argBool(args, "IsArchive"),
		SizeBytes: int64(len(data)),
		SHA256:    digest,
	}
	var started fileTransferStarted
	if err := t.do(ctx, http.MethodPost, sandboxPath(id, "files", "upload"), body, &started); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to start upload", err), nil
	}
	if started.TransferID == "" || len(started.PartURLs) == 0 {
		return mcp.NewToolResultError("Failed to start upload: the API returned no transfer_id or part URL"), nil
	}

	resp, err := presignedRequest(ctx, http.MethodPut, started.PartURLs[0].UploadURL, data)
	if err != nil {
		t.cancelTransfer(id, "upload", started.TransferID)
		return mcp.NewToolResultErrorFromErr("Failed to send file content", err), nil
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	transferPath := sandboxPath(id, "files", "upload", started.TransferID)
	if err := t.do(ctx, http.MethodPost, transferPath+"/commit", fileUploadCommitRequest{SHA256: digest}, nil); err != nil {
		t.cancelTransfer(id, "upload", started.TransferID)
		return mcp.NewToolResultErrorFromErr("Failed to commit upload", err), nil
	}
	st, err := t.waitTransfer(ctx, transferPath)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to upload file", err), nil
	}

	out := FileUploadResult{Path: path, BytesWritten: int64(st.BytesWritten), SHA256: st.SHA256}
	if out.SHA256 == "" {
		out.SHA256 = digest
	}
	return fileUploadOut.Result(out)
}

func (t *Tool) listFiles(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	path, errRes := requireString(args, "Path")
	if errRes != nil {
		return errRes, nil
	}

	q := url.Values{"path": {path}}
	if depth, ok := argInt(args, "Depth"); ok && depth > 0 {
		q.Set("depth", strconv.FormatInt(depth, 10))
	}

	var out fileListResponse
	if err := t.do(ctx, http.MethodGet, withQuery(sandboxPath(id, "files", "list"), q), nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to list files", err), nil
	}
	if out.Entries == nil {
		out.Entries = []FileEntry{}
	}
	return fileListOut.Result(out)
}

func (t *Tool) fileInfo(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	path, errRes := requireString(args, "Path")
	if errRes != nil {
		return errRes, nil
	}

	var out fileInfoResponse
	q := url.Values{"path": {path}}
	if err := t.do(ctx, http.MethodGet, withQuery(sandboxPath(id, "files", "info"), q), nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to get file information", err), nil
	}
	return fileInfoOut.Result(out)
}

func (t *Tool) fileExists(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	path, errRes := requireString(args, "Path")
	if errRes != nil {
		return errRes, nil
	}

	var out fileExistsResponse
	q := url.Values{"path": {path}}
	if err := t.do(ctx, http.MethodGet, withQuery(sandboxPath(id, "files", "exists"), q), nil, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to check file", err), nil
	}
	return fileExistsOut.Result(out)
}

func (t *Tool) makeDirectory(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	path, errRes := requireString(args, "Path")
	if errRes != nil {
		return errRes, nil
	}

	var out fileMakeDirectoryResponse
	if err := t.do(ctx, http.MethodPost, sandboxPath(id, "files", "make-directory"), fileMakeDirectoryRequest{Path: path}, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to create directory", err), nil
	}
	return fileMkdirOut.Result(out)
}

func (t *Tool) moveFile(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	source, errRes := requireString(args, "Source")
	if errRes != nil {
		return errRes, nil
	}
	destination, errRes := requireString(args, "Destination")
	if errRes != nil {
		return errRes, nil
	}

	var out fileMoveResponse
	body := fileMoveRequest{Source: source, Destination: destination}
	if err := t.do(ctx, http.MethodPost, sandboxPath(id, "files", "move"), body, &out); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to move file", err), nil
	}
	return fileMoveOut.Result(out)
}

func (t *Tool) removeFile(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, errRes := requireString(args, "SandboxID")
	if errRes != nil {
		return errRes, nil
	}
	path, errRes := requireString(args, "Path")
	if errRes != nil {
		return errRes, nil
	}

	if err := t.do(ctx, http.MethodPost, sandboxPath(id, "files", "remove"), fileRemoveRequest{Path: path}, nil); err != nil {
		return mcp.NewToolResultErrorFromErr("Failed to remove file", err), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Removed %s from sandbox %s.", path, id)), nil
}

// fileTools returns the sandbox file tools.
func (t *Tool) fileTools() []server.ServerTool {
	return []server.ServerTool{
		{
			Handler: t.listFiles,
			Tool: mcp.NewTool("sandbox-file-list",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				fileListOut.Schema(),
				mcp.WithDescription("List the files in a sandbox directory. Depth controls how many levels to descend. Requires the sandbox:read scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithString("Path", mcp.Required(), mcp.Description("Directory to list, e.g. /workspace."+workspacePathNote)),
				mcp.WithNumber("Depth", mcp.Description("How many levels to list: 1 (the default) lists the directory's own entries, 2 also lists its subdirectories' entries. Symlinks are listed, not followed.")),
			),
		},
		{
			Handler: t.fileInfo,
			Tool: mcp.NewTool("sandbox-file-info",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				fileInfoOut.Schema(),
				mcp.WithDescription("Get the name, type, size, mode, owner, and modification time of a file in a sandbox. Requires the sandbox:read scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithString("Path", mcp.Required(), mcp.Description("File path, e.g. /workspace/hello.txt."+workspacePathNote)),
			),
		},
		{
			Handler: t.fileExists,
			Tool: mcp.NewTool("sandbox-file-exists",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				fileExistsOut.Schema(),
				mcp.WithDescription("Check whether a path exists in a sandbox. Requires the sandbox:read scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithString("Path", mcp.Required(), mcp.Description("Path to check."+workspacePathNote)),
			),
		},
		{
			Handler: t.downloadFile,
			Tool: mcp.NewTool("sandbox-file-download",
				common.WithHints(common.HintsRead),
				common.WithRisk(common.RiskLow),
				fileDownloadOut.Schema(),
				mcp.WithDescription("Read a file from a sandbox and return its contents. Text is returned as UTF-8; binary is returned base64-encoded (see encoding). The SHA-256 of the content is verified before it is returned. For a file over 1 MiB no content is returned; instead download_url is a presigned HTTPS link to the file, valid until expires_at, that needs no token. Set AsArchive to fetch a directory as a tar archive. A paused sandbox resumes for the export. Requires the sandbox:update and sandbox:read scopes."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithString("Path", mcp.Required(), mcp.Description("File path, e.g. /workspace/hello.txt."+workspacePathNote)),
				mcp.WithBoolean("AsArchive", mcp.Description("Return a directory as a tar archive")),
			),
		},
		{
			Handler: t.uploadFile,
			Tool: mcp.NewTool("sandbox-file-upload",
				common.WithHints(common.HintsOverwrite),
				common.WithRisk(common.RiskMedium),
				fileUploadOut.Schema(),
				mcp.WithDescription("Write a file into a sandbox, replacing any existing file at Path. Provide the content as Content (text) or ContentBase64 (binary), not both. Content is limited to 1 MiB. Set IsArchive to extract a tar archive at Path instead. The sandbox verifies the content's SHA-256 before the tool returns. Requires the sandbox:update and sandbox:read scopes."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithString("Path", mcp.Required(), mcp.Description("Destination path, e.g. /workspace/hello.txt."+workspacePathNote)),
				mcp.WithString("Content", mcp.Description("Text content to write, used exactly as given")),
				mcp.WithString("ContentBase64", mcp.Description("Base64-encoded binary content to write")),
				mcp.WithBoolean("IsArchive", mcp.Description("Treat the content as a tar archive and extract it at Path")),
			),
		},
		{
			Handler: t.makeDirectory,
			Tool: mcp.NewTool("sandbox-file-make-directory",
				common.WithHints(common.HintsAction),
				common.WithRisk(common.RiskLow),
				fileMkdirOut.Schema(),
				mcp.WithDescription("Create a directory in a sandbox. Requires the sandbox:update scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithString("Path", mcp.Required(), mcp.Description("Directory path to create."+workspacePathNote)),
			),
		},
		{
			Handler: t.moveFile,
			Tool: mcp.NewTool("sandbox-file-move",
				common.WithHints(common.HintsAction),
				common.WithRisk(common.RiskMedium),
				fileMoveOut.Schema(),
				mcp.WithDescription("Move or rename a file or directory in a sandbox. Requires the sandbox:update scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithString("Source", mcp.Required(), mcp.Description("Current path."+workspacePathNote)),
				mcp.WithString("Destination", mcp.Required(), mcp.Description("New path. Missing parent directories are created, and a file already there is replaced."+workspacePathNote)),
			),
		},
		{
			Handler: t.removeFile,
			Tool: mcp.NewTool("sandbox-file-remove",
				common.WithHints(common.HintsDelete),
				common.WithRisk(common.RiskHigh),
				mcp.WithDescription("Delete a file or directory in a sandbox. Destructive. Requires the sandbox:update scope."),
				mcp.WithString("SandboxID", mcp.Required(), mcp.Description("The sandbox ID")),
				mcp.WithString("Path", mcp.Required(), mcp.Description("Path to delete."+workspacePathNote)),
			),
		},
	}
}
