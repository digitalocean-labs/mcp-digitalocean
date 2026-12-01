# DigitalOcean Insights Tools

This directory provides tool-based handlers for interacting with DigitalOcean insights-related features via the MCP
Server. All insight operations are exposed as tools that accept structured arguments—no resource URIs are used.
Pagination and filtering are supported where applicable.

## Insights v2 (preferred)

Uses `client.Insights` (`/v2/insights/...`).

- `insights-alert-rule-*`: get/list/create/update/delete (`NotificationChannels` required on create). See [Insights Alert Rules](#insights-alert-rules).
- `insights-notification-channel-*`: get/list/create/update/delete. See [Insights Notification Channels](#insights-notification-channels).
- `insights-alert-instance-*`: get/list. See [Insights Alert Instances](#insights-alert-instances).
- **insights-query**, **insights-query-range**, **insights-query-series**, **insights-query-labels**, **insights-query-label-values**
- **insights-logs-search** — search logs in a region (`From`/`To` required, max 7 days)
- **insights-spans-search** — search spans in a region (`From`/`To` required, max 7 days)
- **insights-traces-search** — search traces in a region (`From`/`To` required, max 7 days)
- **insights-trace-get** — get one trace and its spans (`Region` + `TraceID`)
- **insights-resource-get**, **insights-resource-list**, **insights-resource-update-signals** — per-resource metrics/logs/traces enablement
- `insights-dashboard-*`: get/list/create/update/delete, plus **insights-dashboard-get-schema** (see below)

### Dashboards

A dashboard is a [Perses](https://perses.dev) document. The API owns its shape; this server does not model it.

- **insights-dashboard-get-schema** — returns the JSON Schema (draft 2020-12) a `Spec` must satisfy. Call it before create/update; the schema is passed through from the API verbatim.
- **insights-dashboard-create** / **insights-dashboard-update** — take `Spec` as a string containing the JSON object itself (not a JSON-encoded string of it). The tool rejects anything that is not a JSON object before calling the API. `name` and `description` are derived server-side from `spec.display`; update replaces the whole spec. API errors: `409` duplicate `spec.display.name` within the team, `429` team dashboard limit or per-dashboard chart limit.
- **insights-dashboard-get** / **insights-dashboard-list** — results carry `spec` as a JSON-encoded string, exactly as the API emits it. `get` returns `404` for unknown, deleted, or other-team UUIDs. `list` takes `Page`, `PerPage` (max 200), `Sort` (`name` | `created_at` | `updated_at`; omitted = newest first) and `SortDirection` (`asc` | `desc`, only applied with `Sort`).
- **insights-dashboard-delete** — deletes by `UUID`.

## Deprecated v1

`alert-policy-*` still call Monitoring. Tool descriptions and a second result text block say DEPRECATED and point at `insights-alert-rule-*`. Uptime tools are unchanged (no v2 MCP yet).

## Supported Tools

### Insights Alert Rules

- **insights-alert-rule-get**
    - Get an Insights v2 alert rule.
    - Arguments:
        - `ID` (string, required): Alert rule ID.

- **insights-alert-rule-list**
    - List Insights v2 alert rules.
    - Arguments:
        - `Page` (number, default: 1): Page number.
        - `PerPage` (number, default: 20): Items per page.
        - `ResourceURN` (string): Filter by resource URN.

- **insights-alert-rule-create**
    - Create an Insights v2 alert rule.
    - Arguments:
        - `Name` (string, required): Alert rule name.
        - `Metric` (string, required): Dotted OpenTelemetry metric, for example `do.droplets.cpu_utilization`.
        - `Operator` (string, required): Threshold operator. One of `THRESHOLD_OPERATOR_EQUAL`, `THRESHOLD_OPERATOR_LESS_THAN`, `THRESHOLD_OPERATOR_LESS_THAN_OR_EQUAL`, `THRESHOLD_OPERATOR_GREATER_THAN`, `THRESHOLD_OPERATOR_GREATER_THAN_OR_EQUAL`, or `THRESHOLD_OPERATOR_NOT_EQUAL`.
        - `Warning` (number): Warning threshold.
        - `Critical` (number): Critical threshold.
        - `Window` (string): Evaluation window. One of `EVALUATION_WINDOW_1M`, `EVALUATION_WINDOW_5M`, `EVALUATION_WINDOW_10M`, `EVALUATION_WINDOW_15M`, `EVALUATION_WINDOW_30M`, or `EVALUATION_WINDOW_1H`.
        - `Status` (string): `ALERT_RULE_STATUS_ACTIVE` or `ALERT_RULE_STATUS_PAUSED`.
        - `ResourceURNs` (array of strings): Resource URNs to evaluate, for example `do:droplet:12345`.
        - `Tags` (array of strings): Resource tags.
        - `Filters` (array of objects): Label filters. Each object has `Field` (string), `Value` (string), and `Operator` (string, a `FILTER_OPERATOR_*` value).
        - `ReAlertDuration` (string): One of `RE_ALERT_DURATION_30M`, `RE_ALERT_DURATION_1H`, `RE_ALERT_DURATION_4H`, or `RE_ALERT_DURATION_NEVER`.
        - `NotificationChannels` (array of objects, required on create): Channel bindings. Each object has `NotificationChannelID` (string) and `NotifyOn` (array of strings: `SEVERITY_WARNING`, `SEVERITY_CRITICAL`, or both).

- **insights-alert-rule-update**
    - Update an Insights v2 alert rule.
    - Arguments:
        - `ID` (string, required): Alert rule ID.
        - `Name` (string, required): Alert rule name.
        - `Metric` (string, required): Dotted OpenTelemetry metric, for example `do.droplets.cpu_utilization`.
        - `Operator` (string, required): Threshold operator. One of `THRESHOLD_OPERATOR_EQUAL`, `THRESHOLD_OPERATOR_LESS_THAN`, `THRESHOLD_OPERATOR_LESS_THAN_OR_EQUAL`, `THRESHOLD_OPERATOR_GREATER_THAN`, `THRESHOLD_OPERATOR_GREATER_THAN_OR_EQUAL`, or `THRESHOLD_OPERATOR_NOT_EQUAL`.
        - `Warning` (number): Warning threshold.
        - `Critical` (number): Critical threshold.
        - `Window` (string): Evaluation window. One of `EVALUATION_WINDOW_1M`, `EVALUATION_WINDOW_5M`, `EVALUATION_WINDOW_10M`, `EVALUATION_WINDOW_15M`, `EVALUATION_WINDOW_30M`, or `EVALUATION_WINDOW_1H`.
        - `Status` (string): `ALERT_RULE_STATUS_ACTIVE` or `ALERT_RULE_STATUS_PAUSED`.
        - `ResourceURNs` (array of strings): Resource URNs to evaluate, for example `do:droplet:12345`.
        - `Tags` (array of strings): Resource tags.
        - `Filters` (array of objects): Label filters. Each object has `Field` (string), `Value` (string), and `Operator` (string, a `FILTER_OPERATOR_*` value).
        - `ReAlertDuration` (string): One of `RE_ALERT_DURATION_30M`, `RE_ALERT_DURATION_1H`, `RE_ALERT_DURATION_4H`, or `RE_ALERT_DURATION_NEVER`.
        - `NotificationChannels` (array of objects): Channel bindings. Each object has `NotificationChannelID` (string) and `NotifyOn` (array of strings: `SEVERITY_WARNING`, `SEVERITY_CRITICAL`, or both).

- **insights-alert-rule-delete**
    - Delete an Insights v2 alert rule.
    - Arguments:
        - `ID` (string, required): Alert rule ID.

### Insights Notification Channels

- **insights-notification-channel-get**
    - Get an Insights v2 notification channel. Secrets are masked.
    - Arguments:
        - `ID` (string, required): Notification channel ID.

- **insights-notification-channel-list**
    - List Insights v2 notification channels.
    - Arguments:
        - `Page` (number, default: 1): Page number.
        - `PerPage` (number, default: 20): Items per page.

- **insights-notification-channel-create**
    - Create an Insights v2 notification channel. Set exactly one of `EmailTo`, `SlackChannel`, or `WebhookURL`.
    - Arguments:
        - `Name` (string, required): Channel name.
        - `EmailTo` (string): Verified team member email addresses, separated by commas, spaces, or semicolons.
        - `SlackChannel` (string): Slack channel, for example `#alerts`.
        - `SlackWebhookURL` (string): Slack webhook URL. Write-only.
        - `WebhookURL` (string): HTTPS webhook URL.
        - `WebhookUsername` (string): Webhook basic auth username.
        - `WebhookPassword` (string): Webhook basic auth password. Write-only.
        - `WebhookBearerToken` (string): Webhook bearer token. Write-only. Don't set it together with basic auth.
        - `WebhookSignatureSecret` (string): HMAC signing secret. Write-only.

- **insights-notification-channel-update**
    - Update an Insights v2 notification channel. Leave `SlackWebhookURL` empty to keep the current secret.
    - Arguments:
        - `ID` (string, required): Notification channel ID.
        - `Name` (string, required): Channel name.
        - `EmailTo` (string): Verified team member email addresses, separated by commas, spaces, or semicolons.
        - `SlackChannel` (string): Slack channel, for example `#alerts`.
        - `SlackWebhookURL` (string): Slack webhook URL. Write-only.
        - `WebhookURL` (string): HTTPS webhook URL.
        - `WebhookUsername` (string): Webhook basic auth username.
        - `WebhookPassword` (string): Webhook basic auth password. Write-only.
        - `WebhookBearerToken` (string): Webhook bearer token. Write-only. Don't set it together with basic auth.
        - `WebhookSignatureSecret` (string): HMAC signing secret. Write-only.

- **insights-notification-channel-delete**
    - Delete an Insights v2 notification channel. Returns `409` if alert rules still reference it.
    - Arguments:
        - `ID` (string, required): Notification channel ID.

### Insights Alert Instances

- **insights-alert-instance-get**
    - Get a firing Insights v2 alert instance.
    - Arguments:
        - `ID` (string, required): Alert instance ID.

- **insights-alert-instance-list**
    - List Insights v2 alert instances, newest trigger first.
    - Arguments:
        - `Page` (number, default: 1): Page number.
        - `PerPage` (number, default: 20): Items per page.
        - `RuleID` (string): Filter by alert rule ID.
        - `ResourceURN` (string): Filter by resource URN.
        - `Status` (string): `active` or `resolved`.

### UptimeCheck

- **uptimecheck-get**
    - Get a specific uptimecheck by its ID.
    - Arguments:
        - `ID` (string, required): The uptimecheck ID.

- **uptimecheck-get-state**
    - Get a specific uptimecheck state by its ID.
    - Arguments:
        - `ID` (string, required): The uptimecheck ID.

- **uptimecheck-list**
    - List uptimechecks with pagination.
    - Arguments:
        - `Page` (number, default: 1): Page number.
        - `PerPage` (number, default: 30): Items per page.

- **uptimecheck-create**
    - Create a new uptimecheck.
    - Arguments:
        - `Name` (string, required): A human-friendly display name.
        - `Type` (string, required): ping, http, or https. The type of health check to perform.
        - `Target` (string, required): The endpoint to perform healthchecks on.
        - `Regions` (array of strings, required): Selected regions to perform healthchecks from. Values: "us_east", "us_west", "eu_west", "se_asia"
        - `Enabled` (bool, required): Whether the check is enabled/disabled.

- **uptimecheck-delete**
    - Delete a specific uptimecheck by its ID.
    - Arguments:
        - `ID` (string, required): The uptimecheck ID.

- **uptimecheck-update**
    - Update an existing uptimecheck by its ID.
    - Arguments:
        - `ID` (string, required): The uptimecheck ID.
        - `Name` (string): A human-friendly display name.
        - `Type` (string): ping, http, or https. The type of health check to perform.
        - `Target` (string): The endpoint to perform healthchecks on.
        - `Regions` (array of strings): Selected regions to perform healthchecks from. Values: "us_east", "us_west", "eu_west", "se_asia"
        - `Enabled` (bool): Whether the check is enabled/disabled.

### UptimeAlert

- **uptimecheck-alert-get**
    - Get uptime check alert information for the check id and alert id.
    - Arguments:
        - `CheckID` (string, required): The uptimecheck ID.
        - `AlertID` (string, required): The uptimecheck alert ID.
        -
- **uptimecheck-alert-list**
    - Get uptime check alert list for the check id.
    - Arguments:
        - `CheckID` (string, required): The uptimecheck ID.

- **uptimecheck-alert-create**
    - Create a new uptimecheck alert.
    - Arguments:
        - `CheckID` (string, required): The uptimecheck ID.
        - `Name` (string): A human-friendly display name.
        - `Type` (string) : The type of alert. values : "latency" "down" "down_global" "ssl_expiry"
        - `Threshold` (number): The threshold value for the alert. This is the value that will trigger the alert.
        - `Comparison` (string): The comparison operator used against the alert's threshold.
        - `Period` (string, required): Period of time the threshold must be exceeded to trigger the alert. values : "
          2m" "3m" "5m" "10m" "15m" "30m" "1h"
        - `Emails` (array of strings, required): Email addresses to notify when the alert is triggered.
        - `Slack` (array of objects, required): Slack notification configuration.
            - Each object should contain:
                - `Channel` (string, required): The Slack channel to post the alert.
                - `URL` (string, required): The Slack webhook URL for posting alerts.

- **uptimecheck-alert-update**
    - Create a new uptimecheck alert.
    - Arguments:
        - `CheckID` (string, required): The uptimecheck ID.
        - `AlertID` (string, required): The uptimecheck alert ID.
        - `Name` (string): A human-friendly display name.
        - `Type` (string) : The type of alert. values : "latency" "down" "down_global" "ssl_expiry"
        - `Threshold` (number): The threshold value for the alert. This is the value that will trigger the alert.
        - `Comparison` (string): The comparison operator used against the alert's threshold.
        - `Period` (string, required): Period of time the threshold must be exceeded to trigger the alert. values : "
          2m" "3m" "5m" "10m" "15m" "30m" "1h"
        - `Emails` (array of strings, required): Email addresses to notify when the alert is triggered.
        - `Slack` (array of objects, required): Slack notification configuration.
            - Each object should contain:
                - `Channel` (string, required): The Slack channel to post the alert.
                - `URL` (string, required): The Slack webhook URL for posting alerts.

### Alert Policy

- **alert-policy-get**
    - Get Alert Policy information by UUID.
    - Arguments:
        - `UUID` (string, required): UUID of the Alert Policy to retrieve.

- **alert-policy-list**
    - List all Alert Policies in your account with pagination.
    - Arguments:
        - `Page` (number, default: 1): Page number for pagination.
        - `PerPage` (number, default: 20): Number of items per page.

- **alert-policy-create**
    - Create a new Alert Policy.
    - Arguments:
        - `Type` (string, required): Type of the Alert Policy (e.g., 'v1/insights/droplet/cpu').
        - `Description` (string, required): Human-readable description of the alert policy.
        - `Compare` (string, required): Comparison operator ('GreaterThan' or 'LessThan').
        - `Value` (number, required): Threshold value for the alert.
        - `Window` (string, required): Time window for the alert ('5m', '10m', '30m', '1h').
        - `Entities` (array of strings): List of resource IDs to monitor.
        - `Tags` (array of strings): List of tags to monitor.
        - `Alerts` (object): Notification settings containing:
            - `Email` (array of strings): List of email addresses.
            - `Slack` (array of objects): List of Slack configurations with:
                - `Channel` (string): Slack channel.
                - `URL` (string): Slack webhook URL.
        - `Enabled` (boolean): Whether the alert policy is enabled.

- **alert-policy-update**
    - Update an existing Alert Policy.
    - Arguments:
        - Same as create, plus:
        - `UUID` (string, required): UUID of the Alert Policy to update.

- **alert-policy-delete**
    - Delete an Alert Policy permanently.
    - Arguments:
        - `UUID` (string, required): UUID of the Alert Policy to delete.

---

## Example Usage

- Get details for check ID 4de7ac8b-495b-4884-9a69-1050c6793cd6:
    - Tool: `uptimecheck-get`
    - Arguments: `{ "ID": "4de7ac8b-495b-4884-9a69-1050c6793cd6" }`

- Get state for check ID 4de7ac8b-495b-4884-9a69-1050c6793cd6:
    - Tool: `uptimecheck-get-state`
    - Arguments: `{ "ID": "4de7ac8b-495b-4884-9a69-1050c6793cd6" }`

- List uptimechecks (page 2, 50 per page):
    - Tool: `uptimecheck-list`
    - Arguments: `{ "Page": 2, "PerPage": 50 }`

- Create a new uptime check:
    - Tool: `uptimecheck-create`
    - Arguments:
      `{ "Name": "Landing page check", "type": "https", "target": "https://www.landingpage.com", "regions": ["us_east","eu_west"], "enabled": true}`

- Update a existing uptime check:
    - Tool: `uptimecheck-update`
    - Arguments:
      `{"ID": "4de7ac8b-495b-4884-9a69-1050c6793cd6"  "Name": "Landing page check", "type": "https", "target": "https://www.landingpage.com", "regions": ["us_east","eu_west"], "enabled": true}`

- Delete uptimecheck with ID 4de7ac8b-495b-4884-9a69-1050c6793cd6:
    - Tool: `uptimecheck-delete`
    - Arguments: `{ "ID": "4de7ac8b-495b-4884-9a69-1050c6793cd6" }`


- Get details for uptimecheck Alert by CheckId 4de7ac8b-495b-4884-9a69-1050c6793ci8 and Alert ID
  4de7ac8b-495b-4884-9a69-1050c6793cd6:
    - Tool: `uptimecheck-alert-get`
    - Arguments:
      `{ "CheckID":"4de7ac8b-495b-4884-9a69-1050c6793ci8" "AlertID": "4de7ac8b-495b-4884-9a69-1050c6793cd6" }`

- Create a new uptimecheck alert:
    - Tool: `uptimecheck-alert-create`
    - Arguments:
      `{ "CheckID":"4de7ac8b-495b-4884-9a69-1050c6793ci8" "name": "Landing page degraded performance" "type": "latency" "threshold": 300 "comparison": "greater_than" "email": ["bob@example.com"] "slack": [{"channel": "Production Alerts","url": "https://hooks.slack.com/services/T1234567/AAAAAAAA/ZZZZZZ" }] "period": "2m"}`

- Update a existing uptimecheck alert:
    - Tool: `uptimecheck-alert-update`
    - Arguments:
      `{ "CheckID":"4de7ac8b-495b-4884-9a69-1050c6793ci8"  "AlertID": "4de7ac8b-495b-4884-9a69-1050c6793cd6"  "name": "Landing page degraded performance" "type": "latency" "threshold": 300 "comparison": "greater_than"  "email": ["bob@example.com"] "slack": [{"channel": "Production Alerts","url": "https://hooks.slack.com/services/T1234567/AAAAAAAA/ZZZZZZ" }] "period": "2m"}`

- Delete uptimecheck Alert by CheckId 4de7ac8b-495b-4884-9a69-1050c6793ci8 and AlertID
  4de7ac8b-495b-4884-9a69-1050c6793cd6:
    - Tool: `uptimecheck-alert-delete`
    - Arguments:
      `{ "CheckID":"4de7ac8b-495b-4884-9a69-1050c6793ci8" "AlertID": "4de7ac8b-495b-4884-9a69-1050c6793cd6" }`

- List uptimechecks alerts (page 2, 50 per page):
    - Tool: `uptimecheck-alert-list`
    - Arguments: `{ "CheckID": "4de7ac8b-495b-4884-9a69-1050c6793cd6", "Page": 2, "PerPage": 50 }`

- Get details for Alert Policy with UUID 2dacd69e-44f3-409d-ab58-70df9cf64b92:
    - Tool: `alert-policy-get`
    - Arguments: `{ "UUID": "2dacd69e-44f3-409d-ab58-70df9cf64b92" }`

- List Alert Policies (page 2, 50 per page):
    - Tool: `alert-policy-list`
    - Arguments: `{ "Page": 2, "PerPage": 50 }`

- Create a new Alert Policy for CPU monitoring:
    - Tool: `alert-policy-create`
    - Arguments:
      ```json
      {
        "Type": "v1/insights/droplet/cpu",
        "Description": "Alert when CPU usage is high",
        "Compare": "GreaterThan",
        "Value": 80,
        "Window": "5m",
        "Entities": ["508599038", "509144791"],
        "Tags": ["production"],
        "Alerts": {
          "Email": ["ops@example.com"],
          "Slack": [
            {
              "Channel": "#alerts",
              "URL": "https://hooks.slack.com/services/T1234567/AAAAAAAA/ZZZZZZ"
            }
          ]
        },
        "Enabled": true
      }
      ```

- Update an existing Alert Policy:
    - Tool: `alert-policy-update`
    - Arguments:
      ```json
      {
        "UUID": "2dacd69e-44f3-409d-ab58-70df9cf64b92",
        "Type": "v1/insights/droplet/cpu",
        "Description": "Alert when CPU usage is very high",
        "Compare": "GreaterThan",
        "Value": 90,
        "Window": "5m",
        "Entities": ["508599038", "509144791", "509144792"],
        "Tags": ["production"],
        "Alerts": {
          "Email": ["ops@example.com", "admin@example.com"],
          "Slack": [
            {
              "Channel": "#alerts",
              "URL": "https://hooks.slack.com/services/T1234567/AAAAAAAA/ZZZZZZ"
            }
          ]
        },
        "Enabled": true
      }
      ```

- Delete Alert Policy with UUID 2dacd69e-44f3-409d-ab58-70df9cf64b92:
    - Tool: `alert-policy-delete`
    - Arguments: `{ "UUID": "2dacd69e-44f3-409d-ab58-70df9cf64b92" }`

---

## Notes

- All tools use argument-based input; do not use resource URIs.
- Pagination is supported for list endpoints via `Page` and `PerPage` arguments.
- All responses are returned as JSON-formatted text.
- Error handling is consistent: errors are returned in the tool result with an error flag and message.