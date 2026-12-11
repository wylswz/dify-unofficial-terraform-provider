// Copyright Dify Corp. 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"crypto/rand"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &AppEnvVariableResource{}
var _ resource.ResourceWithImportState = &AppEnvVariableResource{}
var _ resource.ResourceWithValidateConfig = &AppEnvVariableResource{}

func NewAppEnvVariableResource() resource.Resource {
	return &AppEnvVariableResource{}
}

// AppEnvVariableResource manages a single draft environment variable on a
// workflow or advanced-chat Dify application.
type AppEnvVariableResource struct {
	client *DifyClient
}

// AppEnvVariableResourceModel describes the resource data model.
type AppEnvVariableResourceModel struct {
	ID          types.String `tfsdk:"id"`
	AppID       types.String `tfsdk:"app_id"`
	Name        types.String `tfsdk:"name"`
	ValueType   types.String `tfsdk:"value_type"`
	Value       types.String `tfsdk:"value"`
	Description types.String `tfsdk:"description"`
}

func (r *AppEnvVariableResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_app_env_variable"
}

func (r *AppEnvVariableResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an environment variable on a `workflow` or `advanced-chat` Dify application's draft " +
			"(`GET/PUT/DELETE /openapi/v1/apps/{app_id}/env/{env_id}`). " +
			"Use this to inject runtime configuration and secrets without hardcoding them in DSL YAML.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Environment variable UUID (generated on create and used to address the variable on update and delete).",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"app_id": schema.StringAttribute{
				MarkdownDescription: "ID of the workflow or advanced-chat app that owns the environment variable.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Variable name referenced by workflow nodes.",
				Required:            true,
			},
			"value_type": schema.StringAttribute{
				MarkdownDescription: "Value type: `string`, `number`, or `secret`.",
				Required:            true,
			},
			"value": schema.StringAttribute{
				MarkdownDescription: "Variable value as a string. For `number` variables, must be a valid numeric literal. " +
					"For `secret` variables, Dify masks non-empty values on read, so Terraform preserves the configured value in state.",
				Required:  true,
				Sensitive: true,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Optional description of what the variable is used for.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
			},
		},
	}
}

func (r *AppEnvVariableResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data AppEnvVariableResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if data.ValueType.IsNull() || data.ValueType.IsUnknown() {
		return
	}

	vt := data.ValueType.ValueString()
	switch vt {
	case "string", "number", "secret":
	default:
		resp.Diagnostics.AddAttributeError(
			path.Root("value_type"),
			"Invalid Environment Variable Value Type",
			fmt.Sprintf("value_type must be one of `string`, `number`, or `secret`; got %q.", vt),
		)
		return
	}

	if vt == "number" && !data.Value.IsNull() && !data.Value.IsUnknown() {
		if _, err := parseEnvNumberValue(data.Value.ValueString()); err != nil {
			resp.Diagnostics.AddAttributeError(
				path.Root("value"),
				"Invalid Numeric Environment Variable Value",
				fmt.Sprintf("value_type is `number`, but value %q is not a valid finite number.", data.Value.ValueString()),
			)
		}
	}
}

func (r *AppEnvVariableResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*DifyClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *DifyClient, got: %T.", req.ProviderData),
		)
		return
	}

	r.client = client
}

func (r *AppEnvVariableResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data AppEnvVariableResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	envID, err := newUUIDv4()
	if err != nil {
		resp.Diagnostics.AddError("UUID Error", fmt.Sprintf("Unable to generate environment variable ID: %s", err))
		return
	}

	payload, err := buildEnvSetRequest(data)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Value", err.Error())
		return
	}

	if err := r.client.SetAppEnvVariable(ctx, data.AppID.ValueString(), envID, payload); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create app environment variable: %s", err))
		return
	}

	data.ID = types.StringValue(envID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AppEnvVariableResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data AppEnvVariableResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	vars, err := r.client.ListAppEnvVariables(ctx, data.AppID.ValueString())
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read app environment variables: %s", err))
		return
	}

	var found *AppEnvVariable
	for i := range vars {
		if vars[i].ID == data.ID.ValueString() {
			found = &vars[i]
			break
		}
	}
	if found == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	data.Name = types.StringValue(found.Name)
	data.ValueType = types.StringValue(found.ValueType)
	data.Description = types.StringValue(found.Description)

	if found.ValueType == "secret" {
		// Dify returns masked secrets for non-empty values and "" for empty ones.
		// Preserve the configured secret in state when the server reports a non-empty value.
		if s, ok := found.Value.(string); ok && s == "" {
			data.Value = types.StringValue("")
		} else if data.Value.IsNull() {
			data.Value = types.StringValue(formatEnvValue(found.Value))
		}
	} else {
		data.Value = types.StringValue(formatEnvValue(found.Value))
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AppEnvVariableResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data AppEnvVariableResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload, err := buildEnvSetRequest(data)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Value", err.Error())
		return
	}

	if err := r.client.SetAppEnvVariable(ctx, data.AppID.ValueString(), data.ID.ValueString(), payload); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update app environment variable: %s", err))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AppEnvVariableResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data AppEnvVariableResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.DeleteAppEnvVariable(ctx, data.AppID.ValueString(), data.ID.ValueString()); err != nil && !isNotFound(err) {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete app environment variable: %s", err))
		return
	}
}

func (r *AppEnvVariableResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	appID, envID, ok := strings.Cut(req.ID, "/")
	if !ok || appID == "" || envID == "" || strings.Contains(envID, "/") {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("Expected `<app_id>/<env_id>`, got %q.", req.ID),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("app_id"), appID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), envID)...)
}

func buildEnvSetRequest(data AppEnvVariableResourceModel) (AppEnvVariableSetRequest, error) {
	vt := data.ValueType.ValueString()
	raw := data.Value.ValueString()
	var val any = raw
	if vt == "number" {
		num, err := parseEnvNumberValue(raw)
		if err != nil {
			return AppEnvVariableSetRequest{}, err
		}
		val = num
	}

	return AppEnvVariableSetRequest{
		Name:        data.Name.ValueString(),
		ValueType:   vt,
		Value:       val,
		Description: data.Description.ValueString(),
	}, nil
}

func parseEnvNumberValue(raw string) (any, error) {
	if i, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return i, nil
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, fmt.Errorf("invalid numeric value %q", raw)
	}
	return f, nil
}

func formatEnvValue(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(val, 10)
	default:
		return fmt.Sprintf("%v", val)
	}
}

// newUUIDv4 generates an RFC 4122 version 4 UUID using crypto/rand.
func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
