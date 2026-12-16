package account

import (
	"net/url"

	"github.com/digitalocean/godo"
)

// godo does not wrap these billing endpoints yet, so the tools below call them
// through doBillingRequest with the types defined here.
const (
	walletsPath           = "v2/billing/my/wallets"
	billingCostsPath      = "v2/billing/my/costs"
	invoicePreviewPath    = "v2/billing/my/invoices/preview"
	billingStandingPath   = "v2/billing/my/standing"
	bandwidthUsagePath    = "v2/billing/my/bandwidth_usage"
	paymentMethodsPath    = "v2/billing/my/payment_methods"
	spendAlertsPath       = "v2/billing/my/spend_alerts"
	defaultWalletType     = "agents_and_inference"
	defaultDepositsPage   = 1
	defaultDepositPerPage = 25
)

// TrialCredit is the trial and promotional credit on the account.
type TrialCredit struct {
	Balance   string `json:"balance,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
}

// WalletAutoReload holds a wallet's automatic reload settings.
type WalletAutoReload struct {
	Enabled   bool   `json:"enabled"`
	Amount    string `json:"amount,omitempty"`
	Threshold string `json:"threshold,omitempty"`
}

// Wallet is a product wallet that holds prepaid credit for specific products.
type Wallet struct {
	Type            string            `json:"type"`
	Balance         string            `json:"balance,omitempty"`
	BlockedProducts []string          `json:"blocked_products,omitempty"`
	AutoReload      *WalletAutoReload `json:"auto_reload,omitempty"`
}

// Wallets is the response of GET /v2/billing/my/wallets.
type Wallets struct {
	AccountPrepaidBalance string       `json:"account_prepaid_balance,omitempty"`
	TrialCredit           *TrialCredit `json:"trial_credit,omitempty"`
	Wallets               []Wallet     `json:"wallets"`
}

// WalletDeposit is a deposit into a wallet, made manually or by automatic reload.
type WalletDeposit struct {
	ID          string `json:"id"`
	Amount      string `json:"amount,omitempty"`
	TaxAmount   string `json:"tax_amount,omitempty"`
	TotalAmount string `json:"total_amount,omitempty"`
	Status      string `json:"status,omitempty"`
	Source      string `json:"source,omitempty"`
	CreatedAt   string `json:"created_at,omitempty"`
	CompletedAt string `json:"completed_at,omitempty"`
}

// WalletDepositList is the response of GET /v2/billing/my/wallets/{wallet_type}/deposits.
type WalletDepositList struct {
	Deposits []WalletDeposit `json:"deposits"`
	Links    *godo.Links     `json:"links,omitempty"`
	Meta     *godo.Meta      `json:"meta,omitempty"`
}

// WalletDepositPreview is what a deposit would cost, including tax.
type WalletDepositPreview struct {
	Amount      string `json:"amount,omitempty"`
	TaxAmount   string `json:"tax_amount,omitempty"`
	TotalAmount string `json:"total_amount,omitempty"`
}

// BillingCostItem is the cost of one group_by value within a period.
type BillingCostItem struct {
	Name          string `json:"name"`
	Gross         string `json:"gross,omitempty"`
	Discount      string `json:"discount,omitempty"`
	Credit        string `json:"credit,omitempty"`
	Net           string `json:"net,omitempty"`
	ResourceCount int    `json:"resource_count,omitempty"`
}

// BillingCostPeriod is the costs for one period, broken down by group_by.
type BillingCostPeriod struct {
	PeriodStart string            `json:"period_start"`
	PeriodEnd   string            `json:"period_end"`
	Status      string            `json:"status,omitempty"`
	GrossTotal  string            `json:"gross_total,omitempty"`
	NetTotal    string            `json:"net_total,omitempty"`
	Items       []BillingCostItem `json:"items,omitempty"`
}

// BillingCosts is the response of GET /v2/billing/my/costs.
type BillingCosts struct {
	Periods []BillingCostPeriod `json:"periods"`
}

// BillingCostDimensions is the response of GET /v2/billing/my/costs/dimensions/{type}.
type BillingCostDimensions struct {
	Type   string   `json:"type"`
	Values []string `json:"values"`
}

// InvoicePreviewItem is one line item in an invoice preview section.
type InvoicePreviewItem struct {
	Name   string `json:"name"`
	Amount string `json:"amount,omitempty"`
	Count  string `json:"count,omitempty"`
}

// InvoicePreviewSection is one section of the invoice preview, with its line items.
type InvoicePreviewSection struct {
	Name   string               `json:"name"`
	Amount string               `json:"amount,omitempty"`
	Items  []InvoicePreviewItem `json:"items,omitempty"`
}

// InvoicePreviewAddress is the billing address on the invoice preview.
type InvoicePreviewAddress struct {
	AddressLine1    string `json:"address_line1,omitempty"`
	AddressLine2    string `json:"address_line2,omitempty"`
	City            string `json:"city,omitempty"`
	Region          string `json:"region,omitempty"`
	PostalCode      string `json:"postal_code,omitempty"`
	CountryIso2Code string `json:"country_iso2_code,omitempty"`
}

// InvoicePreview is the month-to-date invoice preview.
type InvoicePreview struct {
	InvoiceUUID           string                 `json:"invoice_uuid,omitempty"`
	BillingPeriod         string                 `json:"billing_period,omitempty"`
	IssueDate             string                 `json:"issue_date,omitempty"`
	InvoiceGeneratedAt    string                 `json:"invoice_generated_at,omitempty"`
	DueDate               string                 `json:"due_date,omitempty"`
	Amount                string                 `json:"amount,omitempty"`
	UsageTotal            string                 `json:"usage_total,omitempty"`
	UserName              string                 `json:"user_name,omitempty"`
	UserEmail             string                 `json:"user_email,omitempty"`
	UserCompany           string                 `json:"user_company,omitempty"`
	UserBillingAddress    *InvoicePreviewAddress `json:"user_billing_address,omitempty"`
	ProductCharges        *InvoicePreviewSection `json:"product_charges,omitempty"`
	Overages              *InvoicePreviewSection `json:"overages,omitempty"`
	Credits               *InvoicePreviewSection `json:"credits,omitempty"`
	Discounts             *InvoicePreviewSection `json:"discounts,omitempty"`
	CreditsAndAdjustments *InvoicePreviewSection `json:"credits_and_adjustments,omitempty"`
	Taxes                 *InvoicePreviewSection `json:"taxes,omitempty"`
}

// BillingStanding is whether the account is in good standing.
type BillingStanding struct {
	Status             string `json:"status"`
	Message            string `json:"message,omitempty"`
	MinPaymentRequired string `json:"min_payment_required,omitempty"`
	HasPaymentMethod   bool   `json:"has_payment_method"`
}

type billingStandingResponse struct {
	Standing *BillingStanding `json:"standing"`
}

// BandwidthUsagePeriod is Droplet bandwidth usage for one billing period.
type BandwidthUsagePeriod struct {
	QuotaGB          string `json:"quota_gb,omitempty"`
	ProjectedQuotaGB string `json:"projected_quota_gb,omitempty"`
	UsageGB          string `json:"usage_gb,omitempty"`
	AsOf             string `json:"as_of,omitempty"`
	UpdatedAt        string `json:"updated_at,omitempty"`
}

// BandwidthUsage is the response of GET /v2/billing/my/bandwidth_usage.
type BandwidthUsage struct {
	Current  *BandwidthUsagePeriod `json:"current,omitempty"`
	Previous *BandwidthUsagePeriod `json:"previous,omitempty"`
}

// PaymentMethodAddress is the billing address on a payment method.
type PaymentMethodAddress struct {
	Name         string `json:"name,omitempty"`
	AddressLine1 string `json:"address_line_1,omitempty"`
	AddressLine2 string `json:"address_line_2,omitempty"`
	City         string `json:"city,omitempty"`
	Region       string `json:"region,omitempty"`
	Country      string `json:"country,omitempty"`
	PostalCode   string `json:"postal_code,omitempty"`
}

// PaymentMethod is a payment method on the account.
type PaymentMethod struct {
	ID                  string                `json:"id"`
	Description         string                `json:"description,omitempty"`
	Type                string                `json:"type,omitempty"`
	ExpirationDate      string                `json:"expiration_date,omitempty"`
	IsDefault           bool                  `json:"is_default,omitempty"`
	Details             map[string]string     `json:"details,omitempty"`
	Address             *PaymentMethodAddress `json:"address,omitempty"`
	Currency            string                `json:"currency,omitempty"`
	SupportedCurrencies []string              `json:"supported_currencies,omitempty"`
}

type paymentMethodsResponse struct {
	PaymentMethods []PaymentMethod `json:"payment_methods"`
}

// SpendAlertScope is what spend a spend alert covers.
type SpendAlertScope struct {
	Type               string `json:"type"`
	ModelAccessKeyUUID string `json:"model_access_key_uuid,omitempty"`
	ModelAccessKeyName string `json:"model_access_key_name,omitempty"`
}

// SpendAlert notifies when spend reaches milestones of a threshold amount.
type SpendAlert struct {
	ID                    string           `json:"id"`
	Name                  string           `json:"name"`
	ThresholdAmount       string           `json:"threshold_amount"`
	MilestonesPercentages []int            `json:"milestones_percentages"`
	Scope                 *SpendAlertScope `json:"scope,omitempty"`
	PauseRequestsEnabled  bool             `json:"pause_requests_enabled,omitempty"`
	CreatedAt             string           `json:"created_at,omitempty"`
	UpdatedAt             string           `json:"updated_at,omitempty"`
}

type spendAlertResponse struct {
	SpendAlert *SpendAlert `json:"spend_alert"`
}

type spendAlertsResponse struct {
	SpendAlerts []SpendAlert `json:"spend_alerts"`
}

// walletPath returns the path of the wallet named by the WalletType argument.
func walletPath(args map[string]any) string {
	walletType, _ := args["WalletType"].(string)
	if walletType == "" {
		walletType = defaultWalletType
	}
	return walletsPath + "/" + url.PathEscape(walletType)
}
