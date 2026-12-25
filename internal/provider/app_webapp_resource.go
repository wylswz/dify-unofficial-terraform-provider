// Copyright Dify Corp. 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &AppWebAppResource{}
var _ resource.ResourceWithImportState = &AppWebAppResource{}

func NewAppWebAppResource() resource.Resource {
	return &AppWebAppResource{}
}

// AppWebAppResource manages the WebApp (Site) configuration of a Dify app
// via GET/PATCH /openapi/v1/apps/{app_id}/webapp/{mode}.
type AppWebAppResource struct {
	client *DifyClient
}

// AppWebAppResourceModel describes the resource data model.
type AppWebAppResourceModel struct {
	AppID                  types.String `tfsdk:"app_id"`
	Mode                   types.String `tfsdk:"mode"`
	Enabled                types.Bool   `tfsdk:"enabled"`
	Title                  types.String `tfsdk:"title"`
	Description            types.String `tfsdk:"description"`
	DefaultLanguage        types.String `tfsdk:"default_language"`
	Copyright              types.String `tfsdk:"copyright"`
	PrivacyPolicy          types.String `tfsdk:"privacy_policy"`
	CustomDisclaimer       types.String `tfsdk:"custom_disclaimer"`
	IconType               types.String `tfsdk:"icon_type"`
	Icon                   types.String `tfsdk:"icon"`
	IconBackground         types.String `tfsdk:"icon_background"`
	ShowWorkflowSteps      types.Bool   `tfsdk:"show_workflow_steps"`
	ChatColorTheme         types.String `tfsdk:"chat_color_theme"`
	ChatColorThemeInverted types.Bool   `tfsdk:"chat_color_theme_inverted"`
	InputPlaceholder       types.String `tfsdk:"input_placeholder"`
	UseIconAsAnswerIcon    types.Bool   `tfsdk:"use_icon_as_answer_icon"`
	AccessToken            types.String `tfsdk:"access_token"`
	AppBaseURL             types.String `tfsdk:"app_base_url"`
	URL                    types.String `tfsdk:"url"`
}

func (r *AppWebAppResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_app_webapp"
}

func (r *AppWebAppResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the WebApp (Site) configuration of a Dify application " +
			"(`GET`/`PATCH /openapi/v1/apps/{app_id}/webapp/{mode}`), including enablement, " +
			"branding, language, and chat/workflow UI options. The app's mode is resolved " +
			"automatically from `app_id`. Because the WebApp record is owned by the app and " +
			"cannot be deleted independently, `terraform destroy` removes this resource from " +
			"state without modifying the app (set `enabled = false` to disable the WebApp).",

		Attributes: map[string]schema.Attribute{
			"app_id": schema.StringAttribute{
				MarkdownDescription: "ID of the Dify application whose WebApp settings are managed.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"mode": schema.StringAttribute{
				MarkdownDescription: "Application mode resolved from Dify (`workflow`, `advanced-chat`, `chat`, `agent-chat`, or `completion`).",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the WebApp is enabled.",
				Optional:            true,
				Computed:            true,
			},
			"title": schema.StringAttribute{
				MarkdownDescription: "WebApp page title.",
				Optional:            true,
				Computed:            true,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "WebApp page description.",
				Optional:            true,
				Computed:            true,
			},
			"default_language": schema.StringAttribute{
				MarkdownDescription: "Default UI language code (e.g. `en-US`, `zh-Hans`).",
				Optional:            true,
				Computed:            true,
			},
			"copyright": schema.StringAttribute{
				MarkdownDescription: "Footer copyright text.",
				Optional:            true,
				Computed:            true,
			},
			"privacy_policy": schema.StringAttribute{
				MarkdownDescription: "Privacy policy URL.",
				Optional:            true,
				Computed:            true,
			},
			"custom_disclaimer": schema.StringAttribute{
				MarkdownDescription: "Custom disclaimer text shown on the WebApp page.",
				Optional:            true,
				Computed:            true,
			},
			"icon_type": schema.StringAttribute{
				MarkdownDescription: "Icon type (`emoji`, `image`, or `link`).",
				Optional:            true,
				Computed:            true,
			},
			"icon": schema.StringAttribute{
				MarkdownDescription: "Emoji, file ID, or URL matching `icon_type`.",
				Optional:            true,
				Computed:            true,
			},
			"icon_background": schema.StringAttribute{
				MarkdownDescription: "Background color for an emoji icon (e.g. `#FFEAD5`).",
				Optional:            true,
				Computed:            true,
			},
			"show_workflow_steps": schema.BoolAttribute{
				MarkdownDescription: "Show individual workflow node steps to end users. Supported for `workflow` and `advanced-chat` apps.",
				Optional:            true,
				Computed:            true,
			},
			"chat_color_theme": schema.StringAttribute{
				MarkdownDescription: "Chat color theme hex code (e.g. `#1C64F2`). Supported for `chat`, `agent-chat`, and `advanced-chat` apps.",
				Optional:            true,
				Computed:            true,
			},
			"chat_color_theme_inverted": schema.BoolAttribute{
				MarkdownDescription: "Whether to invert the chat color theme. Supported for `chat`, `agent-chat`, and `advanced-chat` apps.",
				Optional:            true,
				Computed:            true,
			},
			"input_placeholder": schema.StringAttribute{
				MarkdownDescription: "Placeholder text for the chat input box. Supported for `chat`, `agent-chat`, and `advanced-chat` apps.",
				Optional:            true,
				Computed:            true,
			},
			"use_icon_as_answer_icon": schema.BoolAttribute{
				MarkdownDescription: "Whether to display the app icon on answers. Supported for `chat`, `agent-chat`, and `advanced-chat` apps.",
				Optional:            true,
				Computed:            true,
			},
			"access_token": schema.StringAttribute{
				MarkdownDescription: "Short public access code embedded in the WebApp URL.",
				Computed:            true,
			},
			"app_base_url": schema.StringAttribute{
				MarkdownDescription: "Base URL configured on the Dify server for WebApps.",
				Computed:            true,
			},
			"url": schema.StringAttribute{
				MarkdownDescription: "Full public URL of the WebApp.",
				Computed:            true,
			},
		},
	}
}

func (r *AppWebAppResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *AppWebAppResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan AppWebAppResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	app, err := r.client.GetApp(ctx, plan.AppID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read app %q to resolve mode: %s", plan.AppID.ValueString(), err))
		return
	}
	mode := app.Mode

	if err := validateWebAppModeAttrs(mode, &plan); err != nil {
		resp.Diagnostics.AddError("Invalid WebApp Attribute for App Mode", err.Error())
		return
	}

	patch := buildWebAppPatch(&plan)
	var result *AppWebApp
	if patch.isEmpty() {
		result, err = r.client.GetAppWebApp(ctx, plan.AppID.ValueString(), mode)
	} else {
		result, err = r.client.UpdateAppWebApp(ctx, plan.AppID.ValueString(), mode, patch)
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to configure app WebApp: %s", err))
		return
	}

	applyWebAppState(&plan, mode, result)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *AppWebAppResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state AppWebAppResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	mode := state.Mode.ValueString()
	if mode == "" {
		app, err := r.client.GetApp(ctx, state.AppID.ValueString())
		if err != nil {
			if isNotFound(err) {
				resp.State.RemoveResource(ctx)
				return
			}
			resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read app %q: %s", state.AppID.ValueString(), err))
			return
		}
		mode = app.Mode
	}

	result, err := r.client.GetAppWebApp(ctx, state.AppID.ValueString(), mode)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read app WebApp: %s", err))
		return
	}

	applyWebAppState(&state, mode, result)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *AppWebAppResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan AppWebAppResourceModel
	var state AppWebAppResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	mode := state.Mode.ValueString()
	if mode == "" {
		app, err := r.client.GetApp(ctx, plan.AppID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read app %q: %s", plan.AppID.ValueString(), err))
			return
		}
		mode = app.Mode
	}

	if err := validateWebAppModeAttrs(mode, &plan); err != nil {
		resp.Diagnostics.AddError("Invalid WebApp Attribute for App Mode", err.Error())
		return
	}

	patch := buildWebAppPatch(&plan)
	var result *AppWebApp
	var err error
	if patch.isEmpty() {
		result, err = r.client.GetAppWebApp(ctx, plan.AppID.ValueString(), mode)
	} else {
		result, err = r.client.UpdateAppWebApp(ctx, plan.AppID.ValueString(), mode, patch)
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update app WebApp: %s", err))
		return
	}

	applyWebAppState(&plan, mode, result)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *AppWebAppResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// WebApp site settings are owned by the app and cannot be deleted
	// independently; removing the resource only drops it from Terraform state.
}

func (r *AppWebAppResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("app_id"), req, resp)
}

func validateWebAppModeAttrs(mode string, m *AppWebAppResourceModel) error {
	supportsSteps := mode == "workflow" || mode == "advanced-chat"
	supportsChat := mode == "chat" || mode == "agent-chat" || mode == "advanced-chat"

	if !supportsSteps && !m.ShowWorkflowSteps.IsNull() && !m.ShowWorkflowSteps.IsUnknown() {
		return fmt.Errorf("show_workflow_steps is only supported for workflow and advanced-chat apps (app mode is %q)", mode)
	}
	if !supportsChat {
		if !m.ChatColorTheme.IsNull() && !m.ChatColorTheme.IsUnknown() {
			return fmt.Errorf("chat_color_theme is only supported for chat, agent-chat, and advanced-chat apps (app mode is %q)", mode)
		}
		if !m.ChatColorThemeInverted.IsNull() && !m.ChatColorThemeInverted.IsUnknown() {
			return fmt.Errorf("chat_color_theme_inverted is only supported for chat, agent-chat, and advanced-chat apps (app mode is %q)", mode)
		}
		if !m.InputPlaceholder.IsNull() && !m.InputPlaceholder.IsUnknown() {
			return fmt.Errorf("input_placeholder is only supported for chat, agent-chat, and advanced-chat apps (app mode is %q)", mode)
		}
		if !m.UseIconAsAnswerIcon.IsNull() && !m.UseIconAsAnswerIcon.IsUnknown() {
			return fmt.Errorf("use_icon_as_answer_icon is only supported for chat, agent-chat, and advanced-chat apps (app mode is %q)", mode)
		}
	}
	return nil
}

func buildWebAppPatch(m *AppWebAppResourceModel) AppWebAppPatch {
	var p AppWebAppPatch
	if !m.Enabled.IsNull() && !m.Enabled.IsUnknown() {
		v := m.Enabled.ValueBool()
		p.Enabled = &v
	}
	if !m.Title.IsNull() && !m.Title.IsUnknown() {
		v := m.Title.ValueString()
		p.Title = &v
	}
	if !m.Description.IsNull() && !m.Description.IsUnknown() {
		v := m.Description.ValueString()
		p.Description = &v
	}
	if !m.DefaultLanguage.IsNull() && !m.DefaultLanguage.IsUnknown() {
		v := m.DefaultLanguage.ValueString()
		p.DefaultLanguage = &v
	}
	if !m.Copyright.IsNull() && !m.Copyright.IsUnknown() {
		v := m.Copyright.ValueString()
		p.Copyright = &v
	}
	if !m.PrivacyPolicy.IsNull() && !m.PrivacyPolicy.IsUnknown() {
		v := m.PrivacyPolicy.ValueString()
		p.PrivacyPolicy = &v
	}
	if !m.CustomDisclaimer.IsNull() && !m.CustomDisclaimer.IsUnknown() {
		v := m.CustomDisclaimer.ValueString()
		p.CustomDisclaimer = &v
	}
	if !m.IconType.IsNull() && !m.IconType.IsUnknown() {
		v := m.IconType.ValueString()
		p.IconType = &v
	}
	if !m.Icon.IsNull() && !m.Icon.IsUnknown() {
		v := m.Icon.ValueString()
		p.Icon = &v
	}
	if !m.IconBackground.IsNull() && !m.IconBackground.IsUnknown() {
		v := m.IconBackground.ValueString()
		p.IconBackground = &v
	}
	if !m.ShowWorkflowSteps.IsNull() && !m.ShowWorkflowSteps.IsUnknown() {
		v := m.ShowWorkflowSteps.ValueBool()
		p.ShowWorkflowSteps = &v
	}
	if !m.ChatColorTheme.IsNull() && !m.ChatColorTheme.IsUnknown() {
		v := m.ChatColorTheme.ValueString()
		p.ChatColorTheme = &v
	}
	if !m.ChatColorThemeInverted.IsNull() && !m.ChatColorThemeInverted.IsUnknown() {
		v := m.ChatColorThemeInverted.ValueBool()
		p.ChatColorThemeInverted = &v
	}
	if !m.InputPlaceholder.IsNull() && !m.InputPlaceholder.IsUnknown() {
		v := m.InputPlaceholder.ValueString()
		p.InputPlaceholder = &v
	}
	if !m.UseIconAsAnswerIcon.IsNull() && !m.UseIconAsAnswerIcon.IsUnknown() {
		v := m.UseIconAsAnswerIcon.ValueBool()
		p.UseIconAsAnswerIcon = &v
	}
	return p
}

func applyWebAppState(m *AppWebAppResourceModel, mode string, w *AppWebApp) {
	m.Mode = types.StringValue(mode)
	m.Enabled = types.BoolValue(w.Enabled)
	m.Title = stringPtrOrPreservedEmpty(w.Title, m.Title)
	m.Description = stringPtrOrPreservedEmpty(w.Description, m.Description)
	m.DefaultLanguage = stringPtrOrPreservedEmpty(w.DefaultLanguage, m.DefaultLanguage)
	m.Copyright = stringPtrOrPreservedEmpty(w.Copyright, m.Copyright)
	m.PrivacyPolicy = stringPtrOrPreservedEmpty(w.PrivacyPolicy, m.PrivacyPolicy)
	m.CustomDisclaimer = stringPtrOrPreservedEmpty(w.CustomDisclaimer, m.CustomDisclaimer)
	m.IconType = stringPtrOrPreservedEmpty(w.IconType, m.IconType)
	m.Icon = stringPtrOrPreservedEmpty(w.Icon, m.Icon)
	m.IconBackground = stringPtrOrPreservedEmpty(w.IconBackground, m.IconBackground)
	m.ShowWorkflowSteps = types.BoolPointerValue(w.ShowWorkflowSteps)
	m.ChatColorTheme = stringPtrOrPreservedEmpty(w.ChatColorTheme, m.ChatColorTheme)
	m.ChatColorThemeInverted = types.BoolPointerValue(w.ChatColorThemeInverted)
	m.InputPlaceholder = stringPtrOrPreservedEmpty(w.InputPlaceholder, m.InputPlaceholder)
	m.UseIconAsAnswerIcon = types.BoolPointerValue(w.UseIconAsAnswerIcon)
	m.AccessToken = types.StringPointerValue(w.AccessToken)
	m.AppBaseURL = types.StringValue(w.AppBaseURL)
	m.URL = types.StringPointerValue(w.URL)
}

func stringPtrOrPreservedEmpty(v *string, prev types.String) types.String {
	if v != nil {
		return types.StringValue(*v)
	}
	if !prev.IsNull() && !prev.IsUnknown() && prev.ValueString() == "" {
		return types.StringValue("")
	}
	return types.StringNull()
}
