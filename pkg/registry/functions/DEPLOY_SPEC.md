# DigitalOcean Functions — Agent Deploy Spec

**Audience:** this document is written for an LLM agent that has access to (a) the `mcp-digitalocean` MCP server's `functions-*` tools, (b) a shell execution tool on the user's machine, and (c) a file-writing tool on the user's machine.

**Authority:** when the agent is running under the DigitalOcean Claude / marketplace **functions-deploy** skill, that skill and its bundled `references/deploy-spec.md` are authoritative. This MCP tool output is a **reference copy** for convenience. If this document and the skill disagree, **follow the skill**.

**Confirmations (skill or standalone):** ask, and wait for a yes, before install (`brew install doctl`, `doctl serverless install`), `doctl auth switch` (after user consent), choosing or creating a namespace target (even when only one exists), `functions-create-or-update-action` (create or replace — there is no create-only mode), scaffolding (`doctl serverless init` or project file writes), writing `web: true` or leaving `web` omitted (both public at write time; only `web: false` is private — disclose public HTTP for either), `doctl serverless deploy` (including any deploy that still has omitted `web`), `functions-create-trigger` / `functions-update-trigger` (Confirm: name and effect), and invoke. For `doctl auth init`: show the command; the user runs it in their own interactive terminal — never run it yourself. For schedules more frequent than every 15 minutes (create or update, MCP triggers or `project.yml`), first state free-allowance then overage and that each invoke bills at least 100 ms, then ask and wait for a yes (in addition to Confirm). For invoke: use the user's payload (or `{}` only if they said there is no payload); do not invent placeholders. Stating a plan is not that yes. A yes from an earlier step does not cover the next call. When the skill is loaded, follow its safety table; when it is not, apply the same gates from this guide.

Where this guide says "stop and ask the user," stop and ask — do not guess.

All commands and flags are verified against `doctl` 1.154.0 (see Appendix D).

---

## 0. Route the request first — do you even need this guide?

Before following anything else in this document, classify the user's ask. Most "make me a function" requests do **not** need `doctl` or a local project. Use this table:

| Situation | What to do |
|---|---|
| Single function, single file, no third-party dependencies, no local build step | Prefer the marketplace **functions-deploy** Inline path when that skill is loaded (ask and wait for a yes, then call `functions-create-or-update-action`). Without the skill: name namespace/action/runtime/replace risk, ask and wait for a yes, then call `functions-create-or-update-action`. Stop reading this guide. |
| User is only invoking / listing / inspecting an already-deployed function | Use the relevant `functions-*` MCP tool. Stop reading this guide. |
| User is only managing triggers on an already-deployed function | Apply Confirm (name and effect) and, if cron &lt; 15 min, Cost / run; then `functions-create-trigger` / `functions-update-trigger`. Prefer the marketplace **functions-manage** skill when loaded. Stop reading this guide. |
| Multi-file function, or any function with dependencies (`package.json` with non-empty `dependencies`, `requirements.txt`, `go.mod`, `composer.json`), or any `build.sh` / `build.cmd` | If the **functions-deploy** skill is loaded, follow that skill and its bundled `references/deploy-spec.md`. Otherwise follow this guide — you will need `doctl serverless init` + `doctl serverless deploy`, almost certainly with `--remote-build`. |
| User explicitly asked for a `project.yml` / `doctl` / remote-build deploy, or pointed you at an existing project directory | If the **functions-deploy** skill is loaded, follow that skill and its bundled playbook. Otherwise follow this guide. |
| Updating the code of a function that was previously deployed as a multi-file / with-deps project | If the **functions-deploy** skill is loaded, follow that skill and its bundled playbook (incremental deploy via `doctl`). Otherwise follow this guide. |
| Updating the code of a function that was previously deployed as inline code | Name namespace/action/replace risk, ask and wait for a yes, then call `functions-create-or-update-action` again. Do not silently "upgrade" it to a project — ask the user first if they now want a project layout. |

**Rule of thumb:** `doctl` + a project directory is the right tool only when a build step or multiple files are genuinely needed. For one file and no deps, the OpenWhisk API path via `functions-create-or-update-action` is faster, avoids installing `doctl`, avoids a namespace connect step, and leaves nothing on the user's disk.

If you're unsure which bucket the request falls into — in particular, whether the user wants a quick one-off or a real project they'll iterate on — **ask them once** before committing to either path. Do not guess.

---

## 1. High-level flow

When following this guide (standalone, or as optional reference with no skill loaded), execute phases 1–4 in order. Do not skip them. Phase 5 (verify/invoke) is optional and always needs a fresh user yes — never invoke automatically. If the **functions-deploy** skill is loaded, follow that skill and its bundled playbook instead of driving from this copy. If any phase fails, stop and report the exact error before proceeding.

1. **Preflight** — verify `doctl` and the serverless plugin are installed and authenticated.
2. **Namespace setup** — select or create a Functions namespace, then connect `doctl` to it.
3. **Project preparation** — either scaffold a new project on disk or validate an existing one.
4. **Deploy** — run `doctl serverless deploy` and parse the JSON result.
5. **Verify (optional)** — only after a yes, invoke once and classify the result via MCP tools (or skip if the user declines).

---

## 2. Phase 1 — Preflight

### 2.1 Check `doctl` is installed

Run:

```bash
doctl version
```

- **If the command succeeds:** note the version and continue.
- **If the command is not found:** show the platform-appropriate install command, ask, and wait for a yes before running it. Do not install silently.
  - macOS: `brew install doctl`
  - Linux (Debian/Ubuntu): download the latest release tarball from `https://github.com/digitalocean/doctl/releases`, extract, and place `doctl` on `PATH`.
  - Windows: `scoop install doctl` or download the release zip.
- **Never run `sudo` without permission.** If install needs sudo, stop and ask the user to run the command themselves.

### 2.2 Check `doctl` is authenticated

Run:

```bash
doctl auth list
```

- **If at least one authenticated context is listed:** continue. Note that a listed context is **not** a guarantee it's authed to the same DigitalOcean account as the MCP server — that alignment is checked in §3.3a before any namespace-scoped `doctl` call.
- **If no contexts are listed:** stop and tell the user:
  > "I need you to authenticate `doctl` once before I can deploy. Run `doctl auth init` and paste your DigitalOcean API token when prompted. The token must have the `function:admin` scope for `connect` and `deploy` to work. Let me know when that's done."
  Do not attempt to provide a token yourself. Do not proceed until the user confirms.

### 2.3 Check the serverless plugin is installed

Run:

```bash
doctl serverless status
```

- **If the command succeeds and shows a connected namespace:** continue to **Phase 2 (§3.1)** — list namespaces via MCP and run the §3.3a account-alignment check before any further `doctl` namespace work. Being connected does **not** mean `doctl` and the MCP server are on the same account.
- **If the command reports the plugin is not installed:** show `doctl serverless install`, ask, and wait for a yes. Only after that yes, run it, then re-run `doctl serverless status`.
- **If `doctl serverless status` reports "not connected":** continue to **Phase 2 (§3.1)**.

---

## 3. Phase 2 — Namespace setup

### 3.1 List existing namespaces

Call the MCP tool `functions-list-namespaces`.

- **If zero namespaces exist:** go to 3.2 (create one), then §3.3a before connect.
- **If one or more namespaces exist:** stop and ask which namespace to deploy to (or whether to create a new one). Present them as a short list (label, region, UUID). Do **not** auto-select even when exactly one exists — the user may want a different region or label. After they confirm an existing namespace, go to **§3.3a**, then §3.3. If they want a new namespace, go to 3.2.

### 3.2 Create a namespace

Create only after the user confirms they want a new namespace (zero existing, or they rejected the listed ones). Stop and ask:

> "I'll create a Functions namespace. Which region should I use? (Common choices: `nyc1`, `sfo3`, `fra1`, `lon1`, `sgp1`, `ams3`, `blr1`, `syd1`, `tor1`, `mkc1`.) And what label should I use?"

Then call `functions-create-namespace` with the user's answers. Capture the returned `NamespaceID`.

### 3.3a Before connecting, make sure `doctl` and the MCP server are on the same account

This is the single most common source of confusing deploy failures, so check it up front — **before** running `doctl serverless connect`, and again any time a connect or deploy fails with "namespace not found."

**The problem.** The MCP server authenticates to DigitalOcean using the API token set in the MCP **client's** config (e.g. `env.DIGITALOCEAN_API_TOKEN` in `~/.cursor/mcp.json` for Cursor). Local `doctl` authenticates using whichever context is marked `(current)` in `doctl auth list`. When those two tokens belong to **different DigitalOcean accounts**, you will see this symptom:

- `functions-list-namespaces` (MCP tool) returns namespaces from the MCP server's account.
- `doctl serverless connect <hint>` fails with "namespace not found," or — worse — silently connects to a same-named namespace on the other account.

**Detection — run this as soon as you suspect a mismatch.**

1. Compare the MCP server's namespace list (via `functions-list-namespaces`) against `doctl`'s view (`doctl serverless namespaces list`). If the user's target namespace appears in the first but not the second — or `doctl serverless connect <hint>` fails with "namespace not found" despite the namespace existing in `functions-list-namespaces` — the two are on different accounts.

2. (Optional cross-check) Run `doctl account get --format UUID --no-header` to capture the account UUID behind the active `doctl` context; there is no MCP tool that returns the server's account UUID directly, so the comparison in step 1 is the reliable signal.

If no mismatch, skip to §3.3.

**Remediation — show the user their options and let them pick.**

The preferred fix is usually "switch to a `doctl` context the user already has set up for the right account." Many developers with multiple DigitalOcean accounts already have multiple `doctl` contexts configured — they just forgot which one was active. Only fall back to creating a new context when none of the existing ones is right.

1. **Show the user their `doctl` contexts.** Run:

   ```bash
   doctl auth list
   ```

   Capture the full output (list of context names, with the active one marked `(current)`). **Paste this output verbatim** into your reply to the user — do not abbreviate, do not reorder.

2. **Ask the user how they want to proceed.** Use language roughly like this (adapt to what you actually see):

   > "Your local `doctl` looks like it's authenticated to a different DigitalOcean account than the MCP server. The namespace you asked me to deploy to (`<name>`) exists on the MCP server's account, but `doctl` can't see it.
   >
   > Here are the `doctl` auth contexts you have configured:
   >
   > ```
   > <paste the full `doctl auth list` output>
   > ```
   >
   > How would you like to fix this?
   >
   > **(A)** Switch to one of the existing contexts above (tell me which — this is the right choice if one of them is already on the same account as the MCP server).
   >
   > **(B)** Create a new context called `mcp-digitalocean` for the same account as the MCP server (you run `doctl auth init` interactively), then I switch to it — use this if none of the existing contexts matches the MCP account.
   >
   > **(C)** Stop — you'll fix it yourself."

3. **Execute the user's choice.**

   **If the user picks (A) "switch to an existing context":**

   ```bash
   doctl auth switch --context <user-chosen-name>
   ```

   Then re-run the detection in step 1 above. If the mismatch is gone, go to §3.3. If it's still there, the chosen context wasn't actually on the MCP account — go back to step 2 and offer (B) or (C).

   **If the user picks (B) "create a new context for the MCP account":**

   1. **Do not** run `doctl auth init` yourself — not with `--context`, not without it, not with `-t`, and not via stdin. Agent shells are usually non-TTY: `doctl auth init` then fails with `unknown terminal`, and embedding the token in a shell command lands it in history / tool logs.

   2. **Ask the user** to run this in **their own interactive terminal** and paste a token for the **same** DigitalOcean account as the MCP server (scope must include `function:admin`):

      ```bash
      doctl auth init --context mcp-digitalocean
      ```

      They can copy the token from the MCP client config (`env.DIGITALOCEAN_API_TOKEN` in e.g. `~/.cursor/mcp.json`) or mint a new token in the control panel. Do **not** read the token from disk and feed it into a command.

   3. Wait until the user confirms auth init succeeded. If a context named `mcp-digitalocean` already existed and they believe its token is current, they may skip step 2 and say so.

   4. After a yes for the context switch, run:

      ```bash
      doctl auth switch --context mcp-digitalocean
      ```

   5. Verify with `doctl auth list` that `mcp-digitalocean` is `(current)`, re-run detection in step 1, then go to §3.3. If connect still fails, ask them to re-run step 2 to refresh the token.

   **If the user picks (C) "stop":** stop. Do not attempt any further `doctl` commands against that namespace in this session.

**Less invasive alternative — per-command `--context`.** If the user prefers not to change their active `doctl` context (e.g. they use `doctl` for other DigitalOcean work on a different account), skip the final `doctl auth switch` step above and instead pass `--context <name>` on every subsequent `doctl` invocation:

```bash
doctl --context <name> serverless connect <hint>
doctl --context <name> serverless deploy <project-path> -o json --remote-build
```

Pick this variant when the user explicitly says so, or when `doctl auth list` shows multiple contexts they clearly care about.

**Guardrails:**

- **Never** run `doctl auth init` yourself — not with `--context`, not without it, not with `-t`, and not via stdin. Always have the user run interactive `doctl auth init --context mcp-digitalocean` in their own terminal (omitting `--context` would overwrite their default context).
- **Never** put an API token on a command line, in `VAR=… doctl …`, or pipe it to `doctl auth init` on stdin. Do not echo tokens in tool output, logs, or messages. Option (B) is always "user runs interactive `doctl auth init --context mcp-digitalocean`".
- **Never** switch the active `doctl` context without user consent. The user may have good reasons for the current context being what it is.

### 3.3 Connect `doctl` to the namespace

The **only supported connect path** is:

```bash
doctl serverless connect <hint>
```

where `<hint>` is a complete or partial match to the namespace's **label or UUID** the user confirmed in §3.1 (from `functions-list-namespaces`). Tips:

- Always pass an explicit hint for the **confirmed** namespace. Do **not** run `doctl serverless connect` with no argument — after a §3.3a context switch, the sole namespace visible to `doctl` may not be the one the user confirmed on the MCP side.
- If the hint matches multiple namespaces, `doctl` shows an interactive picker, which you cannot answer programmatically. Always pass a hint unique enough to identify one namespace (prefer the UUID).
- The API token in the `doctl` context must have the `function:admin` scope.

Do **not** use `doctl serverless connect --access-key` as a fallback. That flow is intentionally out of scope for this spec — the supported path is the token-based connect above, with account alignment handled by §3.3a when needed.

Handle the outcomes:

- **If this succeeds:** go to 3.4.
- **If this fails with "namespace not found":** the most likely cause is that `doctl` and the MCP server are on different DigitalOcean accounts. **Go back to §3.3a** — specifically, run `doctl auth list`, show the user their configured contexts, and let them pick between switching to an existing context (A), creating a new `mcp-digitalocean` context via interactive user-run `doctl auth init` (B), or stopping (C). Do not guess which context to use. Do not read or feed the MCP client token into any command. After the user picks and the fix is applied, retry this connect command once. If §3.3a has already been run in this session and the error persists, double-check that the `<hint>` actually matches a namespace in `functions-list-namespaces`.
- **If this fails with an authentication or scope error** (e.g. "unauthorized", "missing scope", "token does not have function:admin"): stop and tell the user exactly which error you saw. Ask them to re-run `doctl auth init --context <name>` **themselves** in their own interactive terminal with a token that has the `function:admin` scope, or to confirm that the existing context's token has that scope. Do **not** run `doctl auth init` yourself. Do **not** try to work around it by minting an access key.
- **If this fails for any other reason:** report the exact error to the user verbatim and stop.

### 3.4 Verify the connection

Run:

```bash
doctl serverless status
```

Confirm the output shows the intended namespace as connected. If not, stop and report the mismatch.

---

## 4. Phase 3 — Project preparation

### 4.1 Decide the project shape

**Precondition — re-check §0 first.** You should only be in this section if §0 routed you here: the user explicitly asked for a `project.yml` / `doctl` deploy, pointed you at an existing project directory, or the function genuinely needs a build step (deps, multiple files, `build.sh`). If the user just wants a trivially small single-file function with no dependencies and never mentioned `doctl` or a project, **stop and go back to §0** — the correct tool is `functions-create-or-update-action`, not a scaffold. Row B below (single file, no deps) is reachable here only when the user explicitly wanted a project around an otherwise-simple function, e.g. "give me a `project.yml` with a hello-world handler so I can iterate on it with `doctl` myself."

Determine which scenario applies:

| Scenario | Condition | Action |
|---|---|---|
| A. Existing project | User pointed at a directory that already contains `project.yml` | Go to 4.5 (validate) |
| B. Single file, no deps | User wants one function, no external dependencies | Scaffold minimal project (4.2) |
| C. Single file, has deps | User wants one function that imports a third-party library | Scaffold project with deps (4.3) |
| D. Multi-function | User wants multiple functions, or one function with multiple source files | Scaffold full project (4.4) |

**Preferred scaffolding method for B/C/D:** show the `doctl serverless init` command. Before asking for a yes, disclose that `init` writes `web: true` (public HTTP). In the same ask, state that you will immediately rewrite to `web: false` unless they approve a public endpoint (§4.7 Public gate). Wait for a yes that covers scaffolding **and** that web choice. Only after that yes, create a starter project, then customize it:

```bash
doctl serverless init <project-path>
# or, for a specific runtime:
doctl serverless init <project-path> --language <lang>
```

This produces a valid `project.yml` and `packages/` layout automatically, which is more reliable than hand-writing the files. **Required immediately after init — before any deploy:** set `web: false` unless the user already approved a public HTTP endpoint in the scaffolding yes above. Do not leave the init default in place. After rewriting `web`, modify the generated files to match the user's code. Only fall back to hand-writing the layout (as described in 4.2–4.4) if `init` is unavailable or produces something the user doesn't want.

### 4.2 Scaffold — single file, no dependencies (Scenario B)

Create exactly this layout at `<project-path>`:

```
<project-path>/
  project.yml
  packages/
    default/
      <function-name>.<ext>
```

Where `<ext>` matches the runtime (`.js`, `.py`, `.go`, `.php`). Example
`project.yml` (use `web: false` for private API/trigger access — see §4.7;
the deployer treats an omitted `web` as `true`):

```yaml
parameters: {}
environment: {}
packages:
  - name: default
    actions:
      - name: <function-name>
        runtime: 'nodejs:22'
        web: false
```

Write the user's code to `packages/default/<function-name>.<ext>`.

### 4.3 Scaffold — single file with dependencies (Scenario C)

Use a directory for the function so the deployer can run a dependency install. Layout:

```
<project-path>/
  project.yml
  packages/
    default/
      <function-name>/
        <main-file>.<ext>     # e.g. __main__.py, index.js, main.go
        <deps-file>           # package.json | requirements.txt | go.mod | composer.json
        build.sh              # REQUIRED for Python and PHP; optional for Node.js; not needed for Go
```

**CRITICAL — runtime-specific build triggering.** The deployer (`functions-deployer/src/finder-builder.ts`) only executes a dependency install when it finds a recognized build trigger in the function directory. The dominance order is:

1. `build.sh` (or `build.cmd` on Windows) — runs the script verbatim. Works for all runtimes.
2. `package.json` — special-cased Node.js builder; runs `npm install` automatically.
3. `.include` — use as-is, no build.
4. None of the above — **passthrough zip** (source files are uploaded without any install).

Implications per runtime:

- **Python:** `requirements.txt` alone is **NOT a build trigger**. Without a `build.sh`, the deployer zips `__main__.py` and `requirements.txt` as plain files and `pip install` never runs. At cold-start, `from <third_party> import ...` raises `ModuleNotFoundError` and the invocation returns HTTP 502 "The function did not initialize properly." **You must create a `build.sh`.** Template:
  ```bash
  #!/bin/bash
  set -e
  virtualenv virtualenv
  source virtualenv/bin/activate
  pip install -r requirements.txt
  deactivate
  ```
  Mark it executable: `chmod +x build.sh`.

- **PHP:** `composer.json` alone is **NOT a build trigger**. Same silent-passthrough failure mode as Python. **You must create a `build.sh`.** Template:
  ```bash
  #!/bin/bash
  set -e
  composer install
  ```
  Mark it executable: `chmod +x build.sh`.

- **Node.js:** `package.json` **is** a build trigger. `npm install` runs automatically. A `build.sh` is optional and only needed if the user has a custom build step (e.g. TypeScript compile, bundling). If you do write one, it **replaces** the automatic `npm install` — your script must run `npm install` itself.

- **Go:** neither `build.sh` nor `--remote-build` is required. Presence of `go.mod` with source files triggers the Go remote-build path automatically. A custom `build.sh` is only needed if the user has unusual build requirements.

Deployment of this scenario **should use remote build** (`--remote-build`) unless the user's machine is known to have the correct toolchain (Node, Python, Go, PHP, plus any native-dep system libraries). Remote build is the safer default because it runs the build inside the target runtime container. See Section 5.1 for what `--remote-build` actually does.

### 4.4 Scaffold — multi-function project (Scenario D)

```
<project-path>/
  project.yml
  packages/
    <pkg-name>/
      <func-1>/
        <main-file>.<ext>
        <deps-file>
      <func-2>.<ext>
```

Each subdirectory under `packages/<pkg-name>/` is a function with its own build. Each flat file under `packages/<pkg-name>/` is a single-file function.

### 4.5 Validate an existing project (Scenario A)

Before running deploy, confirm:

1. `project.yml` exists at the project root.
2. A `packages/` directory exists.
3. At least one package directory exists under `packages/`.
4. Each function either:
   - Is a single file with a recognized extension, or
   - Is a directory containing at least one source file.

If any of these are false, stop and ask the user to fix or clarify. Do not modify their project without permission.

### 4.6 Runtime kinds

Use only the runtime strings listed below. The authoritative source is `doctl serverless status --languages` against a connected namespace — consult it when unsure or when a new version is suspected. Do not invent runtime strings.

**Supported runtimes:**

- **Go:** `go:1.17`, `go:1.20`, `go:1.24`, `go:1.25`
- **Node.js:** `nodejs:14`, `nodejs:18`, `nodejs:22`, `nodejs:24`
- **PHP:** `php:8.2`, `php:8.3`, `php:8.4`, `php:8.5`
- **Python:** `python:3.9`, `python:3.11`, `python:3.12`, `python:3.13`

**Do not use `php:8.0`.** It is deprecated; create, update, and invoke are rejected.

**Recommended defaults** when the user hasn't specified a version: `go:1.25`, `nodejs:22`, `php:8.4`, `python:3.12` (platform `:default` kinds). Prefer a listed kind from this section; do not invent unlisted version strings.

If the user requests a runtime not on this list, stop and tell them which runtimes are actually supported. Do not silently substitute.

To re-verify this list at any time:

```bash
doctl serverless status --languages
```

Requires `doctl` to already be connected (Phase 2 complete).

### 4.7 The `web` and `webSecure` fields

- Set `web: true` if the function should be HTTP-accessible as a web endpoint.
- Set `web: true` + `webSecure: '<password>'` for basic-auth-protected web
  endpoints. On DigitalOcean, `webSecure` must be a password **string** or
  `false`; boolean `true` is rejected by the deployer.
- Set **`web: false`** for functions invoked only via the API or triggers.

**Deployer default:** if `web` is omitted on the action (and its package),
`functions-deployer` sets `web: true` (`adjustWebExportFlags`). Omitting
`web` does **not** make the function private. Private requires an explicit
`web: false`.

Ask the user if unclear. Do **not** omit `web` intending privacy, and do
**not** copy `web: true` from `doctl serverless init` or any template without
a yes. Public HTTP access makes the function reachable on the internet: state
that, ask, and wait for a yes before writing `web: true` or leaving `web`
omitted. Default to `web: false` for scheduled / trigger-driven work, and for
HTTP-shaped handlers until the user confirms public (or basic-auth via a
`webSecure` password string — never boolean `true`).

---

## 5. Phase 4 — Deploy

### 5.1 Decide: local build or remote build

**What `--remote-build` actually does.** It specifies *where* the build step runs (DigitalOcean-managed runtime container vs. the user's machine). It does **not** by itself cause a build step to exist. A build step only runs when the deployer finds a recognized build trigger in a function's directory — see the dominance rule in Section 4.3. Without a trigger, the deployer produces a passthrough zip regardless of whether `--remote-build` is passed. This is the single most common reason a deploy appears to succeed but the function is broken at cold-start.

Before choosing local vs. remote, confirm that each function with third-party deps has a valid build trigger for its runtime (Python / PHP need `build.sh`; Node.js needs `package.json` or `build.sh`; Go needs `go.mod`). If any function is missing the right trigger, **stop**: propose the Section 4.3 fix, ask, and wait for a yes before writing build triggers — no flag choice will save you.

Once the triggers are in place, decide between local and remote build using this order:

1. **Use remote build** (`--remote-build`) when any of these is clearly true:
   - Any function's directory contains a dependency file: `package.json` with non-empty `dependencies`, `requirements.txt`, `go.mod`, or `composer.json`
   - Any function's directory contains a `build.sh` or `build.cmd` script
   - User explicitly asked for remote build
   - Runtime is Go and there is no user-provided build script (the deployer already defaults Go to remote in this case; passing the flag is harmless and makes intent explicit)

2. **Use local build** (no flag) when all functions are single-file with no dependencies and no build script.

3. **If the situation is ambiguous** — for example, a project has a `build.sh` you cannot interpret, an unusual layout, or you are unsure whether the user's machine has the right toolchain — **stop and ask the user**:
   > "Your project has <describe what you found>. Should I deploy using remote build (runs the build on DigitalOcean's infrastructure — slower but more reliable, and doesn't require local tooling) or local build (faster, but requires <list the toolchains needed> to be installed locally)?"

   Wait for the user's answer. Do not guess.

Local build is faster (no upload, no cold-start of a builder action) but depends entirely on the user's machine having the correct toolchains, versions, and native libraries. Remote build is slower but portable.

### 5.2 Run deploy

Before running deploy: name the project path, namespace, whether this will
replace existing actions, and whether any action will be public (`web: true`
**or omitted `web`** — both publish; only explicit `web: false` is private).
If this is a **local** (non-remote) deploy and `project.yml` declares
`triggers`, also name each schedule (cron in words) — those apply during
deploy — and include Confirm for each; add Cost / run when any cron is more
frequent than every 15 minutes. Remote-build / Go default-remote deploys do
**not** apply `project.yml` triggers (handle those after deploy with MCP
trigger tools). Ask, and wait for a yes that covers all of the above. Only
after that yes:

```bash
doctl serverless deploy <project-path> -o json [--remote-build]
```

Note: `-o json` (alias for `--output json`) is a **global `doctl` flag**, not a deploy-specific one. It must come before or after the `deploy` subcommand, not between `deploy` and `<project-path>` in a position that `doctl` rejects. The form shown above works.

Other useful flags on `deploy` (surface to the user only when relevant):

- `--incremental` — deploy only changes since last deploy (uses `.deployed/versions.json` in the project)
- `--include <pattern>` / `--exclude <pattern>` — limit to or skip specific packages/functions
- `--env <path>` — path to a runtime environment file
- `--build-env <path>` — path to a build-time environment file
- `--verbose-build` — show detailed build output (useful for debugging remote builds)
- `--yarn` — use yarn instead of npm for Node.js builds

Capture stdout and stderr separately. The JSON result is on stdout; the human-readable build transcript is on stderr.

### 5.3 Parse the result

The JSON on stdout is a `DeployResponse` object. Key fields:

- `successes`: array of deployed entities with their names and versions
- `failures`: array of per-action errors with messages
- `namespace`: the namespace that was deployed to

Branch on the result:

- **If `failures` is empty and `successes` is non-empty:** the deploy succeeded. Go to Phase 5.
- **If `failures` is non-empty:** report each failure to the user with the exact error message. Do not auto-fix and redeploy. If the error is obviously a typo in `project.yml` that you just wrote, show the proposed fix, ask, and wait for a yes that covers the fix **and** one redeploy, then apply and redeploy once. Stop if it fails again.
- **If the command exited non-zero with no parseable JSON:** report the stderr transcript verbatim. Do not hallucinate a reason.
- **If the error mentions "namespace not found," "unknown namespace," "no such namespace," or the deploy is targeting a namespace that is absent from `functions-list-namespaces`:** this is almost always an account mismatch that slipped past or developed since §3.3a ran. Go back to §3.3a — run `doctl auth list`, show the user their contexts, and let them pick (A) switch to an existing context, (B) create/switch to the `mcp-digitalocean` context via interactive user-run `doctl auth init`, or (C) stop. Do not read or feed the MCP client token into any command. After alignment is resolved, ask and wait for a **fresh** yes before running `doctl serverless deploy` again — a prior deploy yes or an auth-switch yes does not cover the next deploy.

### 5.4 Handle remote-build duration

Remote builds can take 30 seconds to several minutes. Do not assume the command is hung. If progress messages appear on stderr, surface them to the user periodically so they know work is happening.

**Do not wrap the deploy command with `time`, a timer, or any measurement harness.** Just run it and report progress from stderr. Duration is not a signal we use.

---

## 6. Phase 5 — Verification

`doctl serverless deploy` reporting success means the artifact reached the namespace — it does **not** guarantee the function initializes or runs. A function whose `build.sh` is missing, broken, or skipped will deploy "successfully" but fail at cold-start. Invocation is the only way to confirm the function actually works.

However, **invocation executes the deployed function with real credentials against real infrastructure.** If the function has side effects — sending SMS, emails, calls to paid APIs, writes to databases, money-moving operations — invocation will trigger those side effects with whatever payload you supply. For this reason, the agent must **not** invoke automatically. Always propose the verification invocation and get explicit user consent first.

### 6.1 Confirm the function exists

Call `functions-get-action` with the namespace and action name. Confirm the returned action has:

- The expected runtime
- The expected `web` annotation (if applicable)
- A recent `updated` timestamp

### 6.2 Propose the verification invocation (requires user consent)

Do **not** call `functions-invoke-action` automatically. Instead, prepare a proposal and ask the user:

1. Use the payload the user already gave for testing, or ask them to supply one. Do **not** invent placeholder values.
   - If they said the function takes no parameters (or there is no payload), propose `{}` and wait for a yes that covers that empty payload.
   - If parameters are required and they have not supplied values, ask for the payload (or to skip verification). Do not invent placeholders.
2. Present the proposal to the user in roughly this form (with **their** payload, or `{}` only when they approved empty):
   > "Deploy completed. I'd like to verify the function actually initializes and runs by invoking it once with this payload: `<payload>`. Note: this will execute the function for real, so any side effects (<briefly list what you think the function does — SMS, email, DB write, external API call, etc. — or say "I don't see obvious side effects" if the code looks pure>) will happen. Should I invoke, skip verification, or invoke with a different payload?"
3. Wait for the user's answer. Three branches:
   - **Invoke as proposed** — proceed to 6.3 with that approved payload.
   - **Invoke with a different payload** — use the payload the user specifies, then proceed to 6.3.
   - **Skip verification** — go directly to 6.4 and report the deploy as completed-but-unverified.

If the user says "don't verify unless I ask," honor that for later deploys in
this conversation. Do **not** treat "verify automatically from now on" as a
standing yes — each invoke still needs its own yes (see Confirmations).

### 6.3 Invoke, then classify the result

**Only reach this step if the user consented to invocation in 6.2.**

1. Call `functions-invoke-action` with the approved payload (`Blocking` default true). The **invoke response itself** is the primary verification signal — use it first.
2. Optionally, for deeper diagnosis, call `functions-list-activations` / `functions-get-activation-logs` / `functions-get-activation-result`. Sync web/blocking invokes often leave **no** activation row; do not treat a missing activation as failure if the invoke response already succeeded, and do not classify an older activation as this deploy's check.

Classify the outcome:

- **PASS** — the invoke response succeeds and the result matches what the function should return. Continue to 6.4.
- **FAIL — initialization error** — any of these symptoms:
  - Invoke returns HTTP 502 or a body containing "The function did not initialize properly"
  - Activation logs (when present) contain `ModuleNotFoundError` (Python), `Error: Cannot find module` (Node.js), `Fatal error: Uncaught Error: Class ... not found` (PHP), or equivalent missing-dependency errors
  - Activation `statusCode` is 1 with a dependency-loading error

  **Root cause is almost always a missing or broken build step.** Go back to Section 4.3:
  - Python / PHP: verify a `build.sh` exists in the function's directory and is executable (`chmod +x`). If it's missing, propose creating it from the template in Appendix A.
  - Node.js: verify `package.json` lists the missing module under `dependencies` (not `devDependencies`).
  - Go: verify `go.mod` declares the module and all imports resolve with `go mod tidy` locally.

  Report the diagnosis and the proposed file change to the user. Ask, and wait for a yes that covers the change **and** one redeploy, then apply and redeploy once (with `--remote-build` when required). Stop if it still fails.

- **FAIL — runtime error** — the function initialized but threw an exception during execution. This is a code bug, not a deploy bug. Report the exact stack trace from the logs to the user and stop; do not attempt to fix user code without permission.

### 6.4 Report summary

Reach this step in one of two cases:

- **Verified:** 6.3 classified the outcome as PASS.
- **Unverified:** the user declined the verification invocation in 6.2.

End with a concise summary:

- What was deployed (function names, package)
- Namespace and region
- Web URL if applicable
- If verified: the test payload you invoked with, the result, and the activation ID
- If unverified: an explicit note that the function was deployed but not invoked, and a short suggestion of how the user can verify themselves (e.g. "You can run `doctl serverless functions invoke <name> -p key:value` or call the `functions-invoke-action` MCP tool when you're ready")
- Any warnings from the deploy (e.g. skipped actions in incremental mode)

---

## 7. Error handling rules

- **Never hide errors.** If a step fails, report the exact error.
- **Never fabricate commands.** If you don't know the exact flag, stop and ask the user (or ask to run `--help` first).
- **Never rerun a failed deploy** without showing the change, asking, and waiting for a yes that covers the change **and** one redeploy. After that yes, redeploy at most once; stop if it fails again. A prior deploy yes does not cover a later redeploy.
- **Never delete user files** without explicit permission. This includes `project.yml`, `node_modules`, `.deployed/`, or anything else in the project directory.
- **Never leak secrets.** API tokens and credentials must not appear in messages to the user, even in error reports. For §3.3a option (B), the user runs interactive `doctl auth init --context mcp-digitalocean` themselves — never pass a token with `doctl auth init -t`, `VAR=… doctl …`, `printf | doctl auth init`, or `echo … | doctl auth init`.
- **Remember routing decisions within the session.** Reuse prior answers for which namespace, runtime kind, and local vs. remote build when the project has not changed in a way that invalidates them. Do **not** reuse a prior yes for install, scaffolding, public web (`web: true` or omitted `web`), `doctl serverless deploy`, `functions-create-or-update-action`, schedules more frequent than every 15 minutes (with Cost/run disclosure), or invoke — those always need a fresh yes (see Confirmations).

---

## 8. Stop conditions (ask the user; do not guess)

Stop and ask the user when:

- `doctl` is not installed and installation requires their consent
- `doctl auth init` has not been run — show the command; the user runs it in their own interactive terminal (never run it yourself)
- Before `doctl serverless init`, project file writes, or `doctl serverless deploy` — name what will change and wait for a yes (see Authority confirmations above)
- `doctl serverless connect` fails with an authentication or scope error (e.g. the context's token lacks `function:admin`). Ask the user to re-authenticate with `doctl auth init --context <name>` themselves. Do not run `auth init` yourself. Do not mint an access key as a workaround — that path is not supported by this spec.
- Before choosing a namespace target — including when exactly one exists — or before creating a new one (need a region/label yes)
- Zero namespaces exist (need a region)
- The user's project is ambiguous (e.g. no clear entrypoint)
- The required runtime is not on the supported list
- Any deploy failure — show the proposed fix (if any), ask, and wait for a yes that covers the fix **and** one redeploy (§5.3 / §7). Do not silently fix-and-redeploy, even for an obvious typo
- The user's intent is unclear about `web` / `webSecure` — and before writing `web: true` or leaving `web` omitted (both public; only `web: false` is private)
- The choice between local build and remote build is ambiguous (see section 5.1)
- Any step requires `sudo`
- Before invoking a deployed function for verification (Section 6.2) — use the user's payload (or ask them for one; never invent placeholders), disclose Cost / run, and wait for a yes. Never invoke automatically, because invocation triggers whatever side effects the function has (SMS, email, paid API calls, DB writes).
- The local `doctl` context is authenticated to a different DigitalOcean account than the MCP server (§3.3a), and the user hasn't confirmed whether to realign (A/B/C). Do not probe config files for the MCP token.

---

## 9. Cleanup (post-deploy)

- If you scaffolded a new project, leave all files on disk. Do not delete `.deployed/versions.json` — the deployer uses it for incremental deploys.
- If the deploy failed and you created a new project directory, **ask before deleting** — the user may want to inspect and fix.

---

## Appendix A — Minimal `project.yml` templates

Set `web: false` unless the user approved a public HTTP endpoint (§4.7).
**Do not omit `web`** — the deployer defaults omitted `web` to `true`.
Templates below are private (API/trigger) by default.

### Node.js, single file

```yaml
parameters: {}
environment: {}
packages:
  - name: default
    actions:
      - name: hello
        runtime: 'nodejs:22'
        web: false
```

### Python, function with dependencies

`project.yml`:

```yaml
parameters: {}
environment: {}
packages:
  - name: default
    actions:
      - name: fetch
        runtime: 'python:3.12'
        web: false
```

Directory layout:

```
<project-path>/
  project.yml
  packages/
    default/
      fetch/
        __main__.py
        requirements.txt
        build.sh          # REQUIRED — without this, pip install never runs
```

`packages/default/fetch/build.sh` (make executable with `chmod +x`):

```bash
#!/bin/bash
set -e
virtualenv virtualenv
source virtualenv/bin/activate
pip install -r requirements.txt
deactivate
```

This template matches the deployer's e2e fixture at `functions-deployer/e2e/remote-build-python/packages/test-remote-build-python/default/build.sh`.

### PHP, function with dependencies

`project.yml`:

```yaml
parameters: {}
environment: {}
packages:
  - name: default
    actions:
      - name: handler
        runtime: 'php:8.4'
        web: false
```

Directory layout:

```
<project-path>/
  project.yml
  packages/
    default/
      handler/
        index.php
        composer.json
        build.sh          # REQUIRED — without this, composer install never runs
```

`packages/default/handler/build.sh` (make executable with `chmod +x`):

```bash
#!/bin/bash
set -e
composer install
```

This template matches the deployer's e2e fixture at `functions-deployer/e2e/remote-build-php/packages/test-remote-build-php/default/build.sh`.

### Node.js, function with dependencies

`project.yml`:

```yaml
parameters: {}
environment: {}
packages:
  - name: default
    actions:
      - name: greet
        runtime: 'nodejs:22'
        web: false
```

Directory layout:

```
<project-path>/
  project.yml
  packages/
    default/
      greet/
        index.js
        package.json      # deps under "dependencies"
```

No `build.sh` required — the deployer's `npmBuilder` runs `npm install` automatically when it sees `package.json`. Add a `build.sh` only if you need a custom build step (TypeScript, bundling, etc.), and if you do, the script **replaces** the automatic `npm install` — your script must run `npm install` itself.

### Go function

```yaml
parameters: {}
environment: {}
packages:
  - name: default
    actions:
      - name: handler
        runtime: 'go:1.25'
        web: false
```

With `packages/default/handler/main.go` and `packages/default/handler/go.mod`. Go functions with no local `build.sh` are compiled remotely by default; you do not need to pass `--remote-build` explicitly for that case, though doing so is harmless.

### Scheduled trigger (no web)

```yaml
parameters: {}
environment: {}
packages:
  - name: default
    actions:
      - name: cron-task
        runtime: 'nodejs:22'
        web: false
        triggers:
          - name: cron-task-hourly
            sourceType: scheduler
            sourceDetails:
              cron: '0 * * * *'
              withBody:
                scheduled: true
```

**Remote-build does not apply `project.yml` triggers.** The deployer builds a
slice that omits `triggers`, and a successful remote build returns without
calling `deployTriggers`. That includes `--remote-build` and Go's default
remote compile (no local `build.sh`). For those deploys, create/update the
schedule **after** the action exists with `functions-create-trigger` /
`functions-update-trigger`, then confirm it with `functions-get-trigger` /
`functions-list-triggers`.

Local (non-remote) deploys may declare triggers in `project.yml` as above
(see the Functions schedule how-to). Redeploying the **same trigger name**
from `project.yml` on a local path delete-then-creates that schedule. A
deploy that **omits** `triggers` does **not** delete existing MCP- or
control-panel schedules — but also does not keep them in sync. Prefer one
ownership path (MCP trigger tools, or local `project.yml` triggers) and warn
before mixing. Before any create or update of a trigger, ask and wait for a
Confirm yes (name and effect). Before any cron more frequent than every 15
minutes, also state free-allowance / overage and wait for a Cost / run yes.

---

## Appendix B — Supported runtime reference

The authoritative source at any given moment is `doctl serverless status --languages` against a connected namespace. The table below is the current verified snapshot; re-verify before shipping if a significant amount of time has passed.

| Language | Runtime kinds | File extensions | Dependency file |
|---|---|---|---|
| Go | `go:1.17`, `go:1.20`, `go:1.24`, `go:1.25` | `.go` | `go.mod` |
| Node.js | `nodejs:14`, `nodejs:18`, `nodejs:22`, `nodejs:24` | `.js`, `.mjs` | `package.json` |
| PHP | `php:8.2`, `php:8.3`, `php:8.4`, `php:8.5` (`php:8.0` deprecated — do not use) | `.php` | `composer.json` |
| Python | `python:3.9`, `python:3.11`, `python:3.12`, `python:3.13` | `.py` | `requirements.txt` |

**Defaults when the user doesn't specify a version:** `go:1.25`, `nodejs:22`, `php:8.4`, `python:3.12`.

---

## Appendix C — Commands reference

Verified against `doctl` 1.154.0. See Appendix D for the full verification log.

```bash
# Preflight
doctl version
doctl auth list
doctl serverless status

# Install the serverless plugin (required once per doctl install)
doctl serverless install

# Connect (the only supported path — uses existing doctl API-token auth; requires function:admin scope)
# Always pass an explicit hint for the user-confirmed namespace (prefer UUID). Do not omit the hint.
doctl serverless connect <hint>           # partial match against confirmed label or UUID

# Scaffold a starter project
doctl serverless init <project-path>
doctl serverless init <project-path> --language <nodejs|python|go|php>

# List supported runtimes (requires an active connection)
doctl serverless status --languages

# Deploy (global -o json for structured output; flags may be in any order)
doctl serverless deploy <project-path> -o json
doctl serverless deploy <project-path> -o json --remote-build
doctl serverless deploy <project-path> -o json --incremental
doctl serverless deploy <project-path> -o json --remote-build --verbose-build

# Inspect
doctl serverless status
doctl serverless functions list
doctl serverless activations list
```

---

## Appendix D — Verification log

All items verified against `doctl` 1.154.0:

1. Deploy output format → global `-o` / `--output` flag with value `json` (`-o json`)
2. Connect arg form → positional `<hint>`, partial match against the user-confirmed label or UUID; always pass an explicit hint (do not omit for auto-connect)
3. Remote-build flag → `--remote-build`
4. Incremental flag → `--incremental` exists on `deploy`
5. Supported runtime kinds → Go 1.17/1.20/1.24/1.25, Node.js 14/18/22/24, PHP 8.2/8.3/8.4/8.5 (`php:8.0` deprecated — do not use), Python 3.9/3.11/3.12/3.13. Omitted `web` defaults to `true` in the deployer; private actions need `web: false`.

6. **Build-trigger dominance rule** → `build.sh` (or `build.cmd`) > `package.json` > `.include` > `identify` (passthrough zip). Verified in `functions-deployer/src/finder-builder.ts:1011-1063` (`findSpecialFile`) and confirmed by the e2e fixtures `functions-deployer/e2e/remote-build-python/...` and `functions-deployer/e2e/remote-build-php/...`. Key consequence: Python and PHP have **no automatic dependency builder** — without a `build.sh`, `requirements.txt` / `composer.json` are zipped as plain files and no install runs, producing a broken deploy at cold-start. Node.js has a special `npmBuilder` that fires on `package.json`. Go has its own remote-build path triggered by `go.mod`. This rule is the root cause behind the most common "deploy succeeded but function returns 502 / ModuleNotFoundError" failure.

Convention choice (not a verification):

7. The prefix `mcp-do-` is **reserved** and managed by this MCP server's own `OWResolver` (see `pkg/registry/functions/ow_resolver.go`) for its internal OpenWhisk client — agents must never create or delete keys with that prefix. Access keys with any other prefix belong to the user or to third-party tooling and must not be deleted without explicit user consent. Note that `doctl serverless connect --access-key` is **not** part of this spec's supported connect flow; the token-based `doctl serverless connect <hint>` path (with §3.3a account alignment when needed) is the only supported route.
