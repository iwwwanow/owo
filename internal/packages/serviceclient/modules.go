package serviceclient

import (
	"context"

	"github.com/iwwwanow/owo/internal/packages/contracts"
)

// ModuleRouteResponse is the core server module runtime response.
type ModuleRouteResponse struct {
	Matched bool
	Status  int
	Headers map[string]string
	Body    []byte
}

// InvokeModuleRoute invokes one server module route through core.
func (c *Client) InvokeModuleRoute(ctx context.Context, method, path, query string, body []byte) (ModuleRouteResponse, error) {
	resp, err := c.Modules.InvokeRoute(ctx, &contracts.InvokeRouteRequest{
		Method: method,
		Path:   path,
		Query:  query,
		Body:   body,
	})
	if err != nil {
		return ModuleRouteResponse{}, err
	}
	return ModuleRouteResponse{
		Matched: resp.GetMatched(),
		Status:  int(resp.GetStatus()),
		Headers: resp.GetHeaders(),
		Body:    resp.GetBody(),
	}, nil
}

// GetModuleOpenAPI returns the OpenAPI 3.1 fragment for active server modules.
func (c *Client) GetModuleOpenAPI(ctx context.Context) ([]byte, error) {
	resp, err := c.Modules.GetOpenAPI(ctx, &contracts.GetOpenAPIRequest{})
	if err != nil {
		return nil, err
	}
	return resp.GetSpec(), nil
}
