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

var _ datasource.DataSource = &WorkspacesDataSource{}

func NewWorkspacesDataSource() datasource.DataSource {
	return &WorkspacesDataSource{}
}

// WorkspacesDataSource lists all workspaces accessible to the authenticated token.
type WorkspacesDataSource struct {
	client *DifyClient
}

// WorkspaceListItemModel describes a single workspace row.
type WorkspaceListItemModel struct {
	ID     types.String `tfsdk:"id"`
	Name   types.String `tfsdk:"name"`
	Role   types.String `tfsdk:"role"`
	Status types.String `tfsdk:"status"`
}

// WorkspacesDataSourceModel describes the data source data model.
type WorkspacesDataSourceModel struct {
	Workspaces []WorkspaceListItemModel `tfsdk:"workspaces"`
}

func (d *WorkspacesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_workspaces"
}

func (d *WorkspacesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists all Dify workspaces accessible to the configured Personal Access Token " +
			"(`GET /openapi/v1/workspaces`).",

		Attributes: map[string]schema.Attribute{
			"workspaces": schema.ListNestedAttribute{
				MarkdownDescription: "Accessible workspaces.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: "Workspace ID.",
							Computed:            true,
						},
						"name": schema.StringAttribute{
							MarkdownDescription: "Workspace name.",
							Computed:            true,
						},
						"role": schema.StringAttribute{
							MarkdownDescription: "Role of the authenticated account in this workspace.",
							Computed:            true,
						},
						"status": schema.StringAttribute{
							MarkdownDescription: "Workspace status (e.g. `normal`).",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

func (d *WorkspacesDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *WorkspacesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data WorkspacesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	items, err := d.client.ListWorkspaces(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to list workspaces: %s", err))
		return
	}

	data.Workspaces = make([]WorkspaceListItemModel, 0, len(items))
	for _, ws := range items {
		data.Workspaces = append(data.Workspaces, WorkspaceListItemModel{
			ID:     types.StringValue(ws.Id),
			Name:   types.StringValue(ws.Name),
			Role:   types.StringValue(ws.Role),
			Status: types.StringValue(ws.Status),
		})
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
