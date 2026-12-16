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

var _ datasource.DataSource = &TriggerProvidersDataSource{}

func NewTriggerProvidersDataSource() datasource.DataSource {
	return &TriggerProvidersDataSource{}
}

// TriggerProvidersDataSource lists installed trigger providers in the workspace.
type TriggerProvidersDataSource struct {
	client *DifyClient
}

// TriggerProviderItemModel describes a single trigger provider row.
type TriggerProviderItemModel struct {
	Provider                 types.String   `tfsdk:"provider_name"`
	Label                    types.String   `tfsdk:"label"`
	Description              types.String   `tfsdk:"description"`
	PluginID                 types.String   `tfsdk:"plugin_id"`
	PluginUniqueIdentifier   types.String   `tfsdk:"plugin_unique_identifier"`
	SupportedCreationMethods []types.String `tfsdk:"supported_creation_methods"`
	EventCount               types.Int64    `tfsdk:"event_count"`
}

// TriggerProvidersDataSourceModel describes the data source data model.
type TriggerProvidersDataSourceModel struct {
	TriggerProviders []TriggerProviderItemModel `tfsdk:"trigger_providers"`
}

func (d *TriggerProvidersDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_trigger_providers"
}

func (d *TriggerProvidersDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists installed plugin trigger providers in the workspace.",

		Attributes: map[string]schema.Attribute{
			"trigger_providers": schema.ListNestedAttribute{
				MarkdownDescription: "Installed trigger providers.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"provider_name": schema.StringAttribute{
							MarkdownDescription: "Trigger provider id (e.g. `langgenius/lark_trigger/lark_trigger`).",
							Computed:            true,
						},
						"label": schema.StringAttribute{
							MarkdownDescription: "Human-readable provider label.",
							Computed:            true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: "Provider description.",
							Computed:            true,
						},
						"plugin_id": schema.StringAttribute{
							MarkdownDescription: "Owning plugin ID.",
							Computed:            true,
						},
						"plugin_unique_identifier": schema.StringAttribute{
							MarkdownDescription: "Owning plugin unique identifier.",
							Computed:            true,
						},
						"supported_creation_methods": schema.ListAttribute{
							MarkdownDescription: "Supported subscription creation methods (e.g. `manual`, `apikey`, `oauth`).",
							ElementType:         types.StringType,
							Computed:            true,
						},
						"event_count": schema.Int64Attribute{
							MarkdownDescription: "Number of trigger events exposed by this provider.",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

func (d *TriggerProvidersDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *TriggerProvidersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data TriggerProvidersDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	providers, err := d.client.ListTriggerProviders(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to list trigger providers: %s", err))
		return
	}

	items := make([]TriggerProviderItemModel, 0, len(providers))
	for _, p := range providers {
		methods := make([]types.String, 0, len(p.SupportedCreationMethods))
		for _, m := range p.SupportedCreationMethods {
			methods = append(methods, types.StringValue(m))
		}
		items = append(items, TriggerProviderItemModel{
			Provider:                 types.StringValue(p.Provider),
			Label:                    types.StringValue(p.Label),
			Description:              types.StringValue(p.Description),
			PluginID:                 types.StringValue(p.PluginID),
			PluginUniqueIdentifier:   types.StringValue(p.PluginUniqueIdentifier),
			SupportedCreationMethods: methods,
			EventCount:               types.Int64Value(int64(p.EventCount)),
		})
	}
	data.TriggerProviders = items

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
