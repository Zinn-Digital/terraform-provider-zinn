package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ---- zinn_servers -------------------------------------------------------------------------------
//
// Read-only on purpose (P4-171): ordering a server spends money and resizing or powering one is an
// operational act, so neither is a Terraform resource. The list is for wiring a server's id and
// state into other configuration; order one in the dashboard or with `orderComputeServer`.

type serversDataSource struct{ base }

func newServersDataSource() datasource.DataSource { return &serversDataSource{} }

type serverModel struct {
	ID         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
	Status     types.String `tfsdk:"status"`
	PowerState types.String `tfsdk:"power_state"`
	PlanCode   types.String `tfsdk:"plan_code"`
	Zone       types.String `tfsdk:"zone"`
	Provider   types.String `tfsdk:"provider_name"`
	Operable   types.Bool   `tfsdk:"operable"`
}

type serversModel struct {
	Servers []serverModel `tfsdk:"servers"`
}

func (d *serversDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_servers"
}

func (d *serversDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Every cloud server in the API key's organisation. Read-only: ordering a server spends money, so it is done in the dashboard or with the `orderComputeServer` API operation.",
		Attributes: map[string]schema.Attribute{
			"servers": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"id": str("Server id."), "name": str("Server name."),
					"status":        str("How far the order got (ours, not the machine's)."),
					"power_state":   str("What the machine is doing now."),
					"plan_code":     str("Plan code."),
					"zone":          str("Zone the server is in."),
					"provider_name": str("The platform the server runs on."),
					"operable":      schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether power and resize controls are available now."},
				}},
			},
		},
	}
}

func (d *serversDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	if !needsKey(d.client, &resp.Diagnostics) {
		return
	}
	servers, err := d.client.Servers(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Listing servers failed", err.Error())
		return
	}
	state := serversModel{Servers: []serverModel{}}
	for _, s := range servers {
		state.Servers = append(state.Servers, serverModel{
			ID: types.StringValue(s.ID), Name: types.StringValue(s.Name), Status: types.StringValue(s.Status),
			PowerState: types.StringValue(s.PowerState), PlanCode: types.StringValue(s.PlanCode),
			Zone: types.StringValue(s.Zone), Provider: types.StringValue(s.Provider), Operable: types.BoolValue(s.Operable),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
