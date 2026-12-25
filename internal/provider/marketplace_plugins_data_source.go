// Copyright Dify Corp. 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &MarketplacePluginsDataSource{}

func NewMarketplacePluginsDataSource() datasource.DataSource {
	return &MarketplacePluginsDataSource{}
}

// MarketplacePluginsDataSource searches the Dify Marketplace for installable
// plugins via GET /openapi/v1/workspaces/{workspace_id}/marketplace/plugins.
type MarketplacePluginsDataSource struct {
	client *DifyClient
}

// MarketplacePluginItemModel describes a single marketplace plugin entry.
type MarketplacePluginItemModel struct {
	Identifier         types.String `tfsdk:"identifier"`
	PluginID           types.String `tfsdk:"plugin_id"`
	Version            types.String `tfsdk:"version"`
	Category           types.String `tfsdk:"category"`
	Label              types.String `tfsdk:"label"`
	Brief              types.String `tfsdk:"brief"`
	AuthorizedCategory types.String `tfsdk:"authorized_category"`
	InstallCount       types.Int64  `tfsdk:"install_count"`
	Installed          types.Bool   `tfsdk:"installed"`
	InstalledVersion   types.String `tfsdk:"installed_version"`
}

// MarketplacePluginsDataSourceModel describes the data source data model.
type MarketplacePluginsDataSourceModel struct {
	Query    types.String                 `tfsdk:"query"`
	Category types.String                 `tfsdk:"category"`
	Page     types.Int64                  `tfsdk:"page"`
	Limit    types.Int64                  `tfsdk:"limit"`
	Total    types.Int64                  `tfsdk:"total"`
	HasMore  types.Bool                   `tfsdk:"has_more"`
	Plugins  []MarketplacePluginItemModel `tfsdk:"plugins"`
}

func (d *MarketplacePluginsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_marketplace_plugins"
}

func (d *MarketplacePluginsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Searches the Dify Marketplace for plugins to install " +
			"(`GET /openapi/v1/workspaces/{workspace_id}/marketplace/plugins`). " +
			"Each entry exposes its versioned `identifier` suitable for passing to " +
			"`dify_plugin_install.plugin_unique_identifier`.",

		Attributes: map[string]schema.Attribute{
			"query": schema.StringAttribute{
				MarkdownDescription: "Optional search keywords; when omitted, returns the most installed plugins.",
				Optional:            true,
			},
			"category": schema.StringAttribute{
				MarkdownDescription: "Optional category filter (e.g. `model`, `tool`, `agent-strategy`, `extension`, `datasource`, `trigger`).",
				Optional:            true,
			},
			"page": schema.Int64Attribute{
				MarkdownDescription: "Page number (1-indexed). Defaults to `1`.",
				Optional:            true,
			},
			"limit": schema.Int64Attribute{
				MarkdownDescription: "Maximum number of results to return per page. Defaults to `20`.",
				Optional:            true,
			},
			"total": schema.Int64Attribute{
				MarkdownDescription: "Total number of matching plugins reported by the marketplace.",
				Computed:            true,
			},
			"has_more": schema.BoolAttribute{
				MarkdownDescription: "Whether more pages are available.",
				Computed:            true,
			},
			"plugins": schema.ListNestedAttribute{
				MarkdownDescription: "Matching marketplace plugins.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"identifier": schema.StringAttribute{
							MarkdownDescription: "Latest versioned unique identifier (pass to `dify_plugin_install.plugin_unique_identifier`).",
							Computed:            true,
						},
						"plugin_id": schema.StringAttribute{
							MarkdownDescription: "Unversioned plugin ID (e.g. `langgenius/openai`).",
							Computed:            true,
						},
						"version": schema.StringAttribute{
							MarkdownDescription: "Latest available version.",
							Computed:            true,
						},
						"category": schema.StringAttribute{
							MarkdownDescription: "Plugin category.",
							Computed:            true,
						},
						"label": schema.StringAttribute{
							MarkdownDescription: "Display label.",
							Computed:            true,
						},
						"brief": schema.StringAttribute{
							MarkdownDescription: "Short description.",
							Computed:            true,
						},
						"authorized_category": schema.StringAttribute{
							MarkdownDescription: "Publisher trust tier (`langgenius`, `partner`, or `community`).",
							Computed:            true,
						},
						"install_count": schema.Int64Attribute{
							MarkdownDescription: "Marketplace install count.",
							Computed:            true,
						},
						"installed": schema.BoolAttribute{
							MarkdownDescription: "Whether this plugin is already installed in the workspace.",
							Computed:            true,
						},
						"installed_version": schema.StringAttribute{
							MarkdownDescription: "Installed version in this workspace, when `installed` is `true`.",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

func (d *MarketplacePluginsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*DifyClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *DifyClient, got: %T.", req.ProviderData),
		)
		return
	}

	d.client = client
}

func (d *MarketplacePluginsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data MarketplacePluginsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	page := 0
	if !data.Page.IsNull() && !data.Page.IsUnknown() {
		page = int(data.Page.ValueInt64())
	}
	limit := 0
	if !data.Limit.IsNull() && !data.Limit.IsUnknown() {
		limit = int(data.Limit.ValueInt64())
	}

	result, err := d.client.ListMarketplacePlugins(ctx, data.Query.ValueString(), data.Category.ValueString(), page, limit)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to search marketplace plugins: %s", err))
		return
	}

	data.Total = types.Int64Value(int64(result.Total))
	data.HasMore = types.BoolValue(result.HasMore)
	data.Plugins = make([]MarketplacePluginItemModel, 0, len(result.Data))
	for _, p := range result.Data {
		data.Plugins = append(data.Plugins, MarketplacePluginItemModel{
			Identifier:         types.StringValue(p.Identifier),
			PluginID:           types.StringValue(p.PluginId),
			Version:            types.StringValue(p.Version),
			Category:           types.StringValue(p.Category),
			Label:              types.StringPointerValue(p.Label),
			Brief:              types.StringPointerValue(p.Brief),
			AuthorizedCategory: types.StringPointerValue(p.AuthorizedCategory),
			InstallCount:       types.Int64Value(int64(p.InstallCount)),
			Installed:          types.BoolValue(p.Installed),
			InstalledVersion:   types.StringPointerValue(p.InstalledVersion),
		})
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
