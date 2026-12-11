package zinnapi

import (
	"context"
	"net/http"
)

// Server is the part of a compute server the provider reads.
type Server struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	PowerState string `json:"power_state"`
	PlanCode   string `json:"plan_code"`
	Zone       string `json:"zone"`
	Provider   string `json:"provider"`
	Operable   bool   `json:"operable"`
}

// Servers lists the compute servers the key can see (the list is not paged).
func (c *Client) Servers(ctx context.Context) ([]Server, error) {
	var out struct {
		Data []Server `json:"data"`
	}
	err := c.Do(ctx, http.MethodGet, "/v1/compute/servers", nil, nil, &out)
	return out.Data, err
}
