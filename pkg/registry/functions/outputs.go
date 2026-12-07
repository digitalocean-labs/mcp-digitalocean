package functions

import (
	"time"

	"github.com/digitalocean/godo"

	"mcp-digitalocean/pkg/registry/common"
)

// namespaceOutput projects godo.FunctionsNamespace without the data-plane Key
// credential so routine namespace reads and creates do not expose secrets into
// agent context or advertise them in the declared output schema.
type namespaceOutput struct {
	ApiHost   string    `json:"api_host,omitempty"`
	Namespace string    `json:"namespace,omitempty"`
	CreatedAt time.Time `json:"created_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	Label     string    `json:"label,omitempty"`
	Region    string    `json:"region,omitempty"`
	UUID      string    `json:"uuid,omitempty"`
}

func newNamespaceOutput(ns *godo.FunctionsNamespace) *namespaceOutput {
	if ns == nil {
		return nil
	}
	return &namespaceOutput{
		ApiHost:   ns.ApiHost,
		Namespace: ns.Namespace,
		CreatedAt: ns.CreatedAt,
		UpdatedAt: ns.UpdatedAt,
		Label:     ns.Label,
		Region:    ns.Region,
		UUID:      ns.UUID,
	}
}

func newNamespaceListOutput(namespaces []godo.FunctionsNamespace) []namespaceOutput {
	if namespaces == nil {
		return nil
	}
	out := make([]namespaceOutput, len(namespaces))
	for i := range namespaces {
		out[i] = *newNamespaceOutput(&namespaces[i])
	}
	return out
}

// Output contracts for this package's tools; see the marketplace package for
// the convention.
//
// Every payload here is either a bare godo resource or an array of them, so
// each one carries an envelope to satisfy MCP's object-root requirement.
// namespaceOut is shared by the get and create tools, and triggerOut by the
// get, create and update tools, because each group returns the same resource
// shape.
//
// The delete tools (namespace, access key, trigger, action, package) stay
// text-only: each returns a fixed success message rather than a resource, so an
// output schema would describe nothing. functions-deployment-guide likewise
// stays text-only — it returns the embedded DEPLOY_SPEC.md markdown.
//
// The OpenWhisk data-plane tools (actions, packages and activations) describe
// their responses with the models in openwhisk_models.go, but emit them with
// ResultRaw rather than Result. Those handlers deliberately never decode the
// response — they forward the bytes OpenWhisk returned — and decoding them
// into a Go type just to re-encode it would drop any field the model does not
// declare. ResultRaw keeps the passthrough intact while still declaring a
// schema, which holds because the generated schema requires nothing and
// permits additional properties.
//
// actionOut, packageOut and activationOut are each shared across that
// resource's tools, since the list view OpenWhisk returns is a subset of the
// detail view and validates against the same schema.
//
// functions-invoke-action is the one data-plane tool whose response is not a
// single shape. It answers with a full activation when blocking, with just an
// activation id when not, and with the invoked function's own return value
// when Result is set. invokeOut carries the first two under activation and the
// third under result, because that return value is user-defined and may reuse
// a key the activation model types differently, or not be an object at all.
var (
	namespaceListOut = common.NewOutput[[]namespaceOutput]("namespaces")
	namespaceOut     = common.NewOutput[*namespaceOutput]("namespace")
	accessKeyListOut = common.NewOutput[[]godo.FunctionsAccessKey]("access_keys")
	accessKeyOut     = common.NewOutput[*godo.FunctionsAccessKey]("access_key")
	triggerListOut   = common.NewOutput[[]godo.FunctionsTrigger]("triggers")
	triggerOut       = common.NewOutput[*godo.FunctionsTrigger]("trigger")

	actionListOut       = common.NewOutput[[]owAction]("actions")
	actionOut           = common.NewOutput[*owAction]("action")
	packageListOut      = common.NewOutput[[]owPackage]("packages")
	packageOut          = common.NewOutput[*owPackage]("package")
	activationListOut   = common.NewOutput[[]owActivation]("activations")
	activationOut       = common.NewOutput[*owActivation]("activation")
	activationLogsOut   = common.NewObjectOutput[owActivationLogs]()
	activationResultOut = common.NewObjectOutput[owActivationResult]()
	invokeOut           = common.NewObjectOutput[owInvokeOutput]()
)
