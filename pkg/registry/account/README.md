## DigitalOcean Account Tools

This directory provides tool-based handlers for interacting with DigitalOcean account-related features via the MCP Server. All account operations are exposed as tools that accept structured arguments—no resource URIs are used. Pagination and filtering are supported where applicable.

## Supported Tools

### Actions

- **action-get**
  - Get a specific action by its ID.
  - Arguments:
    - `ID` (number, required): The action ID.

- **action-list**
  - List actions with pagination.
  - Arguments:
    - `Page` (number, default: 1): Page number.
    - `PerPage` (number, default: 30): Items per page.

### Balance

- **balance-get**
  - Get balance information for the user account.
  - Arguments: _none_

### Billing

- **billing-history-list**
  - List billing history with pagination.
  - Arguments:
    - `Page` (number, default: 1): Page number.
    - `PerPage` (number, default: 30): Items per page.

- **billing-standing-get**
  - Check whether the account is in good billing standing, and how much to pay if it's past due.
  - Arguments: _none_

- **billing-bandwidth-usage-get**
  - Get pooled Droplet bandwidth quota and usage for the current and previous billing periods.
  - Arguments: _none_

- **billing-payment-method-list**
  - List the account's payment methods.
  - Arguments: _none_

### Costs

- **billing-cost-list**
  - List the account's costs for a date range, broken down by a dimension.
  - Arguments:
    - `StartDate` (string, required): First day of the range, `YYYY-MM-DD`. Data starts on `2025-12-01`.
    - `EndDate` (string, required): Last day of the range, inclusive, `YYYY-MM-DD`.
    - `Granularity` (string, default: `monthly`): `daily`, `weekly`, `monthly`, or `yearly`. `daily` covers at most 31 days.
    - `GroupBy` (string, default: `product`): `product`, `tag`, `project`, `model`, `token_type`, or `model_access_key`.
    - `Filter` (array of strings): Only return items matching these `GroupBy` values, up to 10.

- **billing-cost-dimension-list**
  - List the values of a dimension that had costs in a date range, for use as `Filter` on `billing-cost-list`.
  - Arguments:
    - `Type` (string, required): `products`, `tags`, `projects`, `models`, `token_types`, or `model_access_keys`.
    - `StartDate` (string, required): First day of the range, `YYYY-MM-DD`.
    - `EndDate` (string, required): Last day of the range, inclusive, `YYYY-MM-DD`.

### Wallets

All wallet tools accept `WalletType` (string, default: `agents_and_inference`), currently the only wallet type.

- **billing-wallet-list**
  - List the account's prepaid balance, trial credit, and product wallets with their automatic reload settings.
  - Arguments: _none_

- **billing-wallet-auto-reload-update**
  - Change a wallet's automatic reload settings. Only the fields sent are changed. High risk: enabling it authorizes automatic charges.
  - Arguments (at least one required):
    - `Enabled` (boolean): Turns automatic reload on or off.
    - `Amount` (string): Amount to deposit when automatic reload triggers, in USD. Must match an available credit pack.
    - `Threshold` (string): Wallet balance, in USD, at or below which automatic reload triggers.

- **billing-wallet-deposit-list**
  - List a wallet's deposits, including automatic reloads, newest first.
  - Arguments:
    - `Page` (number, default: 1): Page number.
    - `PerPage` (number, default: 25): Items per page.

- **billing-wallet-deposit-preview**
  - Preview the tax and total a deposit would be charged. Nothing is charged.
  - Arguments:
    - `Amount` (string, required): Deposit amount in USD, in $5 increments.

- **billing-wallet-deposit-create**
  - Buy credit for a wallet. The default payment method is charged immediately. High risk.
  - Arguments:
    - `Amount` (string, required): Deposit amount in USD, in $5 increments.
    - `IdempotencyKey` (string): Up to 176 bytes. Retrying with the same key returns the original deposit instead of charging again.

### Spend Alerts

- **billing-spend-alert-list**
  - List the account's spend alerts.
  - Arguments: _none_

- **billing-spend-alert-get**
  - Get a spend alert by ID.
  - Arguments:
    - `SpendAlertID` (string, required): The spend alert ID.

- **billing-spend-alert-create**
  - Create a spend alert covering all spend on the account.
  - Arguments:
    - `Name` (string, required): Up to 255 characters.
    - `ThresholdAmount` (string, required): Spend amount the milestones are measured against, in USD.
    - `MilestonesPercentages` (array of integers, required): 1 to 10 unique percentages of `ThresholdAmount`, each from 1 to 100.

- **billing-spend-alert-update**
  - Replace every field of a spend alert. Takes `SpendAlertID` plus the same arguments as `billing-spend-alert-create`.

- **billing-spend-alert-delete**
  - Delete a spend alert.
  - Arguments:
    - `SpendAlertID` (string, required): The spend alert ID.

### Product Catalog

The public product catalog (Public Preview) lists what DigitalOcean sells and its current global prices in USD, excluding taxes. Every response includes the `terms` that apply to its prices.

- **catalog-product-group-list**
  - List the product groups, such as Droplets, in tree order, with the attributes each group's SKUs can be filtered by.
  - Arguments: _none_

- **catalog-sku-list**
  - Search the SKUs in a product group and its child groups, or the whole catalog, with their attributes and current prices.
  - Arguments:
    - `GroupID` (string): A group `id` from `catalog-product-group-list`, such as `droplets`. Omit to search the whole catalog.
    - `Filter` (array of strings): Attribute filters a SKU must all match, up to 20, such as `vcpu>=16` or `gpu_model=nvidia_h100`. Operators are `=`, `>`, `>=`, `<` and `<=`.
    - `MaxMonthlyPrice` (string): Only return prices whose `monthly_cap` is at or below this amount.
    - `Skus` (array of strings): Only return these SKUs, formatted as `1-XX-XXXXX-XXXXX`, up to 100.
    - `PageSize` (number, default: 20): SKUs per page, 1 to 100.
    - `PageToken` (string): The `next_page_token` from the previous response.

- **catalog-product-get**
  - Get the full pricing of one SKU, including minimum and maximum amounts and usage, allowances, and attributes.
  - Arguments:
    - `Sku` (string, required): The SKU, formatted as `1-XX-XXXXX-XXXXX`.

### Invoices

- **invoice-list**
  - List invoices with pagination.
  - Arguments:
    - `Page` (number, default: 1): Page number.
    - `PerPage` (number, default: 30): Items per page.

- **invoice-preview-get**
  - Get a preview of this month's invoice so far. Limited to 10 requests per hour per account.
  - Arguments: _none_

- **get-invoice**
  - Get the line items of a specific invoice.
  - Arguments:
    - `InvoiceUUID` (string, required): The UUID of the invoice.
    - `Page` (number, default: 1): Page number.
    - `PerPage` (number, default: 30): Items per page.

### SSH Keys

- **key-create**
  - Create a new SSH key.
  - Arguments:
    - `Name` (string, required): Name of the SSH key.
    - `PublicKey` (string, required): Public key content.

- **key-delete**
  - Delete an SSH key.
  - Arguments:
    - `ID` (number, required): The SSH key ID.

- **key-get**
  - Get a specific SSH key by ID.
  - Arguments:
    - `ID` (number, required): The SSH key ID.

- **key-list**
  - List SSH keys with pagination.
  - Arguments:
    - `Page` (number, default: 1): Page number.
    - `PerPage` (number, default: 30): Items per page.

### Account Info

- **account-get-information**
  - Get information about the current account.
  - Arguments: _none_

---

## Example Usage

- Get details for action ID 123456:
  - Tool: `action-get`
  - Arguments: `{ "ID": 123456 }`

- List actions (page 2, 50 per page):
  - Tool: `action-list`
  - Arguments: `{ "Page": 2, "PerPage": 50 }`

- Get current account balance:
  - Tool: `balance-get`
  - Arguments: `{}`

- List billing history (first page, 10 items per page):
  - Tool: `billing-history-list`
  - Arguments: `{ "Page": 1, "PerPage": 10 }`

- List invoices (default pagination):
  - Tool: `invoice-list`
  - Arguments: `{}`

- Show November costs by project:
  - Tool: `billing-cost-list`
  - Arguments: `{ "StartDate": "2026-11-01", "EndDate": "2026-11-30", "GroupBy": "project" }`

- Preview, then make, a $50 wallet deposit:
  - Tool: `billing-wallet-deposit-preview`, then `billing-wallet-deposit-create`
  - Arguments: `{ "Amount": "50.00" }`, then `{ "Amount": "50.00", "IdempotencyKey": "deposit-2026-12-15-1" }`

- Alert at 50%, 90%, and 100% of a $250 budget:
  - Tool: `billing-spend-alert-create`
  - Arguments: `{ "Name": "Monthly budget", "ThresholdAmount": "250.00", "MilestonesPercentages": [50, 90, 100] }`

- Find Droplets with at least 16 vCPUs for $900 a month or less:
  - Tool: `catalog-sku-list`
  - Arguments: `{ "GroupID": "droplets", "Filter": ["vcpu>=16"], "MaxMonthlyPrice": "900" }`

- Create a new SSH key:
  - Tool: `key-create`
  - Arguments: `{ "Name": "my-key", "PublicKey": "ssh-rsa AAAA..." }`

- Delete SSH key with ID 98765:
  - Tool: `key-delete`
  - Arguments: `{ "ID": 98765 }`

- Get SSH key by ID:
  - Tool: `key-get`
  - Arguments: `{ "ID": 12345 }`

- List SSH keys (page 3, 20 per page):
  - Tool: `key-list`
  - Arguments: `{ "Page": 3, "PerPage": 20 }`

- Get current account information:
  - Tool: `account-get-information`
  - Arguments: `{}`

---

## Notes

- All tools use argument-based input; do not use resource URIs.
- Pagination is supported for list endpoints via `Page` and `PerPage` arguments.
- All responses are returned as JSON-formatted text.
- Error handling is consistent: errors are returned in the tool result with an error flag and message.