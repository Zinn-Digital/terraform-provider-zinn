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
	_ resource.Resource                = &siteResource{}
	_ resource.ResourceWithImportState = &siteResource{}
)

type siteResource struct{ client *zinnapi.Client }

func newSiteResource() resource.Resource { return &siteResource{} }

type siteResModel struct {
	ID            types.String `tfsdk:"id"`
	ProductLine   types.String `tfsdk:"product_line"`
	PrimaryDomain types.String `tfsdk:"primary_domain"`
	Name          types.String `tfsdk:"name"`
	Region        types.String `tfsdk:"region"`
	PhpVersion    types.String `tfsdk:"php_version"`
	Application   types.String `tfsdk:"application"`
	Status        types.String `tfsdk:"status"`
}

func (r *siteResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_site"
}

func (r *siteResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "A hosted site. Creating one orders it and bills your organisation exactly like the " +
			"dashboard; provisioning finishes in the background (`status`). Destroying schedules deletion, which " +
			"the platform keeps recoverable for its grace period. Import with the site id.",
		Attributes: map[string]schema.Attribute{
			"id":             schema.StringAttribute{Computed: true, PlanModifiers: keep, MarkdownDescription: "Site id."},
			"product_line":   schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "Product line, e.g. `mainstream` (see `zinn_plans`)."},
			"primary_domain": schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "The site's primary domain."},
			"name":           schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: keep, MarkdownDescription: "Display name; renaming updates in place."},
			"region":         schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: append(replace, keep...), MarkdownDescription: "Hosting region slug (see `zinn_regions`)."},
			"php_version":    schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: append(replace, keep...), MarkdownDescription: "PHP version, where the product line has one."},
			"application":    schema.StringAttribute{Optional: true, PlanModifiers: replace, MarkdownDescription: "Application to install, e.g. `wordpress`."},
			"status":         schema.StringAttribute{Computed: true, MarkdownDescription: "Provisioning status reported by the platform."},
		},
	}
}

func (r *siteResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func optString(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

func siteFromAPI(m *siteResModel, s *zinnapi.Site) {
	m.ID = types.StringValue(s.ID)
	m.PrimaryDomain = types.StringValue(s.PrimaryDomain)
	m.Name = strPtr(s.Name)
	m.Region = strPtr(s.Region)
	m.PhpVersion = strPtr(s.PhpVersion)
	m.Status = types.StringValue(s.Status)
	if m.ProductLine.IsNull() || m.ProductLine.IsUnknown() {
		m.ProductLine = types.StringValue(s.ProductLine)
	}
}

func (r *siteResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan siteResModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || !needsKey(r.client, &resp.Diagnostics) {
		return
	}
	body := zinnapi.SiteCreate{
		ProductLine:   plan.ProductLine.ValueString(),
		PrimaryDomain: optString(plan.PrimaryDomain),
		Name:          optString(plan.Name),
		Region:        optString(plan.Region),
		PhpVersion:    optString(plan.PhpVersion),
		Application:   optString(plan.Application),
	}
	s, err := r.client.CreateSite(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Creating site failed", err.Error())
		return
	}
	siteFromAPI(&plan, s)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *siteResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state siteResModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !needsKey(r.client, &resp.Diagnostics) {
		return
	}
	s, err := r.client.Site(ctx, state.ID.ValueString())
	if zinnapi.NotFound(err) || (err == nil && s.DeletionState != nil && *s.DeletionState != "" && *s.DeletionState != "none") {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading site failed", err.Error())
		return
	}
	siteFromAPI(&state, s)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *siteResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state siteResModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !needsKey(r.client, &resp.Diagnostics) {
		return
	}
	if !plan.Name.IsUnknown() && !plan.Name.IsNull() {
		s, err := r.client.RenameSite(ctx, state.ID.ValueString(), zinnapi.SiteRename{Name: plan.Name.ValueString()})
		if err != nil {
			resp.Diagnostics.AddError("Renaming site failed", err.Error())
			return
		}
		siteFromAPI(&plan, s)
	}
	plan.ID = state.ID
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *siteResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state siteResModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !needsKey(r.client, &resp.Diagnostics) {
		return
	}
	if err := r.client.DeleteSite(ctx, state.ID.ValueString(), state.PrimaryDomain.ValueString()); err != nil {
		resp.Diagnostics.AddError("Deleting site failed", err.Error())
	}
}

func (r *siteResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}
