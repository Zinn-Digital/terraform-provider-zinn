package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/Zinn-Digital/terraform-provider-zinn/internal/zinnapi"
)

var (
	_ resource.Resource                = &domainResource{}
	_ resource.ResourceWithImportState = &domainResource{}
)

type domainResource struct{ client *zinnapi.Client }

func newDomainResource() resource.Resource { return &domainResource{} }

type domainResModel struct {
	ID              types.String `tfsdk:"id"`
	Fqdn            types.String `tfsdk:"fqdn"`
	OwnershipMode   types.String `tfsdk:"ownership_mode"`
	DelegationState types.String `tfsdk:"delegation_state"`
	Nameservers     types.List   `tfsdk:"nameservers"`
}

func (r *domainResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain"
}

func (r *domainResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "A domain you already own, connected to your organisation. Destroying the resource " +
			"disconnects it; it never deletes the registration. Import with the domain id.",
		Attributes: map[string]schema.Attribute{
			"id":               schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Domain id."},
			"fqdn":             schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, MarkdownDescription: "The domain name, e.g. `example.com`."},
			"ownership_mode":   schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "How the domain is held (connected or registered with us)."},
			"delegation_state": schema.StringAttribute{Computed: true, MarkdownDescription: "Whether the registrar delegation points at our name servers yet."},
			"nameservers":      schema.ListAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "Name servers to set at your registrar."},
		},
	}
}

func (r *domainResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func domainFromAPI(ctx context.Context, m *domainResModel, d *zinnapi.Domain) {
	m.ID = types.StringValue(d.ID)
	m.Fqdn = types.StringValue(d.Fqdn)
	m.OwnershipMode = types.StringValue(d.OwnershipMode)
	m.DelegationState = strPtr(d.DelegationState)
	ns, _ := types.ListValueFrom(ctx, types.StringType, d.Nameservers)
	m.Nameservers = ns
}

func (r *domainResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan domainResModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || !needsKey(r.client, &resp.Diagnostics) {
		return
	}
	d, err := r.client.ConnectDomain(ctx, zinnapi.DomainConnectRequest{Fqdn: plan.Fqdn.ValueString()})
	if err != nil {
		resp.Diagnostics.AddError("Connecting domain failed", err.Error())
		return
	}
	domainFromAPI(ctx, &plan, d)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *domainResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state domainResModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !needsKey(r.client, &resp.Diagnostics) {
		return
	}
	d, err := r.client.Domain(ctx, state.ID.ValueString())
	if zinnapi.NotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading domain failed", err.Error())
		return
	}
	domainFromAPI(ctx, &state, d)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update only runs for computed attributes; every configurable one forces a replacement.
func (r *domainResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan domainResModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *domainResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state domainResModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !needsKey(r.client, &resp.Diagnostics) {
		return
	}
	if err := r.client.DisconnectDomain(ctx, state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Disconnecting domain failed", err.Error())
	}
}

func (r *domainResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}
