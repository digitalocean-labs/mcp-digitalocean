package account

import (
	"github.com/digitalocean/godo"

	"mcp-digitalocean/pkg/registry/common"
)

// Output contracts for this package's tools. Each var is used twice — Schema()
// at registration, Result() in the handler — so the declared outputSchema and
// the emitted structuredContent cannot disagree. Collections go under the
// plural resource name, single resources under the singular one.
//
// key-delete and billing-spend-alert-delete stay text-only: a confirmation
// message has no payload. Responses that already pair several top-level fields
// (wallets, deposit pages, cost dimensions, bandwidth usage, and catalog
// responses with their terms) are published as-is.
var (
	accountOut        = common.NewOutput[*godo.Account]("account")
	actionOut         = common.NewOutput[*godo.Action]("action")
	actionsOut        = common.NewOutput[[]godo.Action]("actions")
	balanceOut        = common.NewOutput[*godo.Balance]("balance")
	billingHistoryOut = common.NewOutput[*godo.BillingHistory]("billing_history")
	invoiceOut        = common.NewOutput[*godo.Invoice]("invoice")
	invoiceListOut    = common.NewOutput[*godo.InvoiceList]("invoices")
	keyOut            = common.NewOutput[*godo.Key]("key")
	keysOut           = common.NewOutput[[]godo.Key]("keys")

	walletsOut               = common.NewObjectOutput[*Wallets]()
	walletAutoReloadOut      = common.NewOutput[*WalletAutoReload]("auto_reload")
	walletDepositsOut        = common.NewObjectOutput[*WalletDepositList]()
	walletDepositOut         = common.NewOutput[*WalletDeposit]("deposit")
	walletDepositPreviewOut  = common.NewOutput[*WalletDepositPreview]("deposit_preview")
	billingCostsOut          = common.NewOutput[[]BillingCostPeriod]("periods")
	billingCostDimensionsOut = common.NewObjectOutput[*BillingCostDimensions]()
	invoicePreviewOut        = common.NewOutput[*InvoicePreview]("invoice_preview")
	billingStandingOut       = common.NewOutput[*BillingStanding]("standing")
	bandwidthUsageOut        = common.NewObjectOutput[*BandwidthUsage]()
	paymentMethodsOut        = common.NewOutput[[]PaymentMethod]("payment_methods")
	spendAlertOut            = common.NewOutput[*SpendAlert]("spend_alert")
	spendAlertsOut           = common.NewOutput[[]SpendAlert]("spend_alerts")

	catalogProductGroupsOut = common.NewObjectOutput[*CatalogProductGroups]()
	catalogSkusOut          = common.NewObjectOutput[*CatalogSkuList]()
	catalogProductsOut      = common.NewObjectOutput[*CatalogProducts]()
)
