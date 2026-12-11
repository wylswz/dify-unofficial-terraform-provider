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

var _ datasource.DataSource = &AppsDataSource{}

func NewAppsDataSource() datasource.DataSource {
	return &AppsDataSource{}
}

// AppsDataSource lists Dify applications in the configured workspace.
type AppsDataSource struct {
	client *DifyClient
}

// AppListItemModel describes a single app row in the data source.
type AppListItemModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Mode        types.String `tfsdk:"mode"`
	Description types.String `tfsdk:"description"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

// AppsDataSourceModel describes the data source data model.
type AppsDataSourceModel struct {
	Mode types.String       `tfsdk:"mode"`
	Name types.String       `tfsdk:"name"`
	Apps []AppListItemModel `tfsdk:"apps"`
}

func (d *AppsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_apps"
}

func (d *AppsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists Dify applications in the configured workspace (`GET /openapi/v1/apps`), " +
			"optionally filtered by `mode` or `name` substring.",

		Attributes: map[string]schema.Attribute{
			"mode": schema.StringAttribute{
				MarkdownDescription: "Optional app mode filter (e.g. `workflow`, `advanced-chat`, `chat`, `agent-chat`, `completion`).",
				Optional:            true,
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Optional name substring filter.",
				Optional:            true,
			},
			"apps": schema.ListNestedAttribute{
				MarkdownDescription: "Matching applications in the workspace.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: "App ID.",
							Computed:            true,
						},
						"name": schema.StringAttribute{
							MarkdownDescription: "App name.",
							Computed:            true,
						},
						"mode": schema.StringAttribute{
							MarkdownDescription: "App mode.",
							Computed:            true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: "App description.",
							Computed:            true,
						},
						"updated_at": schema.StringAttribute{
							MarkdownDescription: "Last update timestamp.",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

func (d *AppsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *AppsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data AppsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apps, err := d.client.ListAppsFiltered(ctx, data.Mode.ValueString(), data.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to list apps: %s", err))
		return
	}

	items := make([]AppListItemModel, 0, len(apps))
	for _, a := range apps {
		items = append(items, AppListItemModel{
			ID:          types.StringValue(a.ID),
			Name:        types.StringValue(a.Name),
			Mode:        types.StringValue(a.Mode),
			Description: types.StringValue(a.Description),
			UpdatedAt:   types.StringValue(a.UpdatedAt),
		})
	}
	data.Apps = items

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
