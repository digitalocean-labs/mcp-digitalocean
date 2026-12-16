package account

import (
	"context"
	"fmt"
	"net/url"

	"github.com/digitalocean/godo"
)

// doBillingRequest sends a JSON request to path through the godo client and
// decodes the response into out. It's for billing endpoints godo doesn't wrap yet.
func doBillingRequest(ctx context.Context, client *godo.Client, method, path string, query url.Values, body, out any) error {
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	req, err := client.NewRequest(ctx, method, path, body)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	_, err = client.Do(ctx, req, out)
	return err
}
