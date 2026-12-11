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

var _ datasource.DataSource = &DatasetsDataSource{}

func NewDatasetsDataSource() datasource.DataSource {
	return &DatasetsDataSource{}
}

// DatasetsDataSource lists accessible knowledge bases (datasets) in the workspace.
type DatasetsDataSource struct {
	client *DifyClient
}

// DatasetListItemModel describes one dataset row in the data source.
type DatasetListItemModel struct {
	ID                     types.String `tfsdk:"id"`
	Name                   types.String `tfsdk:"name"`
	Description            types.String `tfsdk:"description"`
	IndexingTechnique      types.String `tfsdk:"indexing_technique"`
	Permission             types.String `tfsdk:"permission"`
	Provider               types.String `tfsdk:"provider_type"`
	EmbeddingModel         types.String `tfsdk:"embedding_model"`
	EmbeddingModelProvider types.String `tfsdk:"embedding_model_provider"`
}

// DatasetsDataSourceModel describes the data source data model.
type DatasetsDataSourceModel struct {
	Query    types.String           `tfsdk:"query"`
	Datasets []DatasetListItemModel `tfsdk:"datasets"`
}

func (d *DatasetsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_datasets"
}

func (d *DatasetsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists accessible knowledge bases (datasets) in the configured workspace " +
			"(`GET /openapi/v1/workspaces/{workspace_id}/datasets`), optionally filtered by a name substring.",

		Attributes: map[string]schema.Attribute{
			"query": schema.StringAttribute{
				MarkdownDescription: "Optional name substring filter.",
				Optional:            true,
			},
			"datasets": schema.ListNestedAttribute{
				MarkdownDescription: "Matching knowledge bases in the workspace.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: "Dataset ID.",
							Computed:            true,
						},
						"name": schema.StringAttribute{
							MarkdownDescription: "Dataset name.",
							Computed:            true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: "Dataset description.",
							Computed:            true,
						},
						"indexing_technique": schema.StringAttribute{
							MarkdownDescription: "Indexing technique (e.g. `high_quality`, `economy`).",
							Computed:            true,
						},
						"permission": schema.StringAttribute{
							MarkdownDescription: "Access permission (e.g. `only_me`, `all_team_members`).",
							Computed:            true,
						},
						"provider_type": schema.StringAttribute{
							MarkdownDescription: "Dataset provider type (e.g. `vendor`, `external`).",
							Computed:            true,
						},
						"embedding_model": schema.StringAttribute{
							MarkdownDescription: "Embedding model name.",
							Computed:            true,
						},
						"embedding_model_provider": schema.StringAttribute{
							MarkdownDescription: "Embedding model provider ID.",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

func (d *DatasetsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *DatasetsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data DatasetsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	datasets, err := d.client.ListDatasets(ctx, data.Query.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to list datasets: %s", err))
		return
	}

	items := make([]DatasetListItemModel, 0, len(datasets))
	for _, ds := range datasets {
		items = append(items, DatasetListItemModel{
			ID:                     types.StringValue(ds.ID),
			Name:                   types.StringValue(ds.Name),
			Description:            types.StringValue(ds.Description),
			IndexingTechnique:      types.StringValue(ds.IndexingTechnique),
			Permission:             types.StringValue(ds.Permission),
			Provider:               types.StringValue(ds.Provider),
			EmbeddingModel:         types.StringValue(ds.EmbeddingModel),
			EmbeddingModelProvider: types.StringValue(ds.EmbeddingModelProvider),
		})
	}
	data.Datasets = items

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
