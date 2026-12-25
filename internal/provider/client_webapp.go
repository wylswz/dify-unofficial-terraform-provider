// Copyright Dify Corp. 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/wylswz/dify-unofficial-terraform-provider/internal/difyapi"
)

// AppWebApp is the unified representation of a Dify app's WebApp (Site)
// configuration across app modes (workflow, advanced-chat, chat, agent-chat,
// completion).
type AppWebApp struct {
	Enabled                bool
	AppBaseURL             string
	AccessToken            *string
	URL                    *string
	Title                  *string
	Description            *string
	DefaultLanguage        *string
	Copyright              *string
	PrivacyPolicy          *string
	CustomDisclaimer       *string
	IconType               *string
	Icon                   *string
	IconBackground         *string
	ShowWorkflowSteps      *bool
	ChatColorTheme         *string
	ChatColorThemeInverted *bool
	InputPlaceholder       *string
	UseIconAsAnswerIcon    *bool
}

// AppWebAppPatch holds optional fields to update on a Dify app's WebApp.
// Nil fields are omitted from the PATCH request.
type AppWebAppPatch struct {
	Enabled                *bool
	Title                  *string
	Description            *string
	DefaultLanguage        *string
	Copyright              *string
	PrivacyPolicy          *string
	CustomDisclaimer       *string
	IconType               *string
	Icon                   *string
	IconBackground         *string
	ShowWorkflowSteps      *bool
	ChatColorTheme         *string
	ChatColorThemeInverted *bool
	InputPlaceholder       *string
	UseIconAsAnswerIcon    *bool
}

func (p AppWebAppPatch) isEmpty() bool {
	return p.Enabled == nil &&
		p.Title == nil &&
		p.Description == nil &&
		p.DefaultLanguage == nil &&
		p.Copyright == nil &&
		p.PrivacyPolicy == nil &&
		p.CustomDisclaimer == nil &&
		p.IconType == nil &&
		p.Icon == nil &&
		p.IconBackground == nil &&
		p.ShowWorkflowSteps == nil &&
		p.ChatColorTheme == nil &&
		p.ChatColorThemeInverted == nil &&
		p.InputPlaceholder == nil &&
		p.UseIconAsAnswerIcon == nil
}

// GetApp returns basic metadata for an app via GET /openapi/v1/apps/{app_id}.
func (c *DifyClient) GetApp(ctx context.Context, appID string) (*difyapi.AppDescribeInfo, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetAppDescribeApiWithResponse(ctx, appID, nil)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil || resp.JSON200.Info == nil {
		return nil, fmt.Errorf("unexpected empty body from GET /apps/%s", appID)
	}
	return resp.JSON200.Info, nil
}

// GetAppWebApp reads the WebApp settings for an app of the given mode.
func (c *DifyClient) GetAppWebApp(ctx context.Context, appID, mode string) (*AppWebApp, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	switch mode {
	case "workflow":
		resp, err := api.GetWorkflowWebAppApiWithResponse(ctx, appID)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return nil, fmt.Errorf("unexpected empty body from GET /apps/%s/webapp/workflow", appID)
		}
		return fromWorkflowWebApp(resp.JSON200), nil

	case "advanced-chat":
		resp, err := api.GetAdvancedChatWebAppApiWithResponse(ctx, appID)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return nil, fmt.Errorf("unexpected empty body from GET /apps/%s/webapp/advanced-chat", appID)
		}
		return fromAdvancedChatWebApp(resp.JSON200), nil

	case "chat":
		resp, err := api.GetChatWebAppApiWithResponse(ctx, appID)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return nil, fmt.Errorf("unexpected empty body from GET /apps/%s/webapp/chat", appID)
		}
		return fromChatWebApp(resp.JSON200), nil

	case "agent-chat":
		resp, err := api.GetAgentChatWebAppApiWithResponse(ctx, appID)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return nil, fmt.Errorf("unexpected empty body from GET /apps/%s/webapp/agent-chat", appID)
		}
		return fromChatWebApp(resp.JSON200), nil

	case "completion":
		resp, err := api.GetCompletionWebAppApiWithResponse(ctx, appID)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return nil, fmt.Errorf("unexpected empty body from GET /apps/%s/webapp/completion", appID)
		}
		return fromWebApp(resp.JSON200), nil

	default:
		return nil, fmt.Errorf("unsupported app mode for webapp: %q", mode)
	}
}

// UpdateAppWebApp patches the WebApp settings for an app of the given mode.
func (c *DifyClient) UpdateAppWebApp(ctx context.Context, appID, mode string, patch AppWebAppPatch) (*AppWebApp, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	switch mode {
	case "workflow":
		body := difyapi.WorkflowWebAppPatch{
			Enabled:           patch.Enabled,
			Title:             patch.Title,
			Description:       patch.Description,
			DefaultLanguage:   patch.DefaultLanguage,
			Copyright:         patch.Copyright,
			PrivacyPolicy:     patch.PrivacyPolicy,
			CustomDisclaimer:  patch.CustomDisclaimer,
			Icon:              patch.Icon,
			IconBackground:    patch.IconBackground,
			ShowWorkflowSteps: patch.ShowWorkflowSteps,
		}
		if patch.IconType != nil {
			v := difyapi.WorkflowWebAppPatchIconType(*patch.IconType)
			body.IconType = &v
		}
		resp, err := api.PatchWorkflowWebAppApiWithResponse(ctx, appID, body)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return nil, fmt.Errorf("unexpected empty body from PATCH /apps/%s/webapp/workflow", appID)
		}
		return fromWorkflowWebApp(resp.JSON200), nil

	case "advanced-chat":
		body := difyapi.AdvancedChatWebAppPatch{
			Enabled:                patch.Enabled,
			Title:                  patch.Title,
			Description:            patch.Description,
			DefaultLanguage:        patch.DefaultLanguage,
			Copyright:              patch.Copyright,
			PrivacyPolicy:          patch.PrivacyPolicy,
			CustomDisclaimer:       patch.CustomDisclaimer,
			Icon:                   patch.Icon,
			IconBackground:         patch.IconBackground,
			ShowWorkflowSteps:      patch.ShowWorkflowSteps,
			ChatColorTheme:         patch.ChatColorTheme,
			ChatColorThemeInverted: patch.ChatColorThemeInverted,
			InputPlaceholder:       patch.InputPlaceholder,
			UseIconAsAnswerIcon:    patch.UseIconAsAnswerIcon,
		}
		if patch.IconType != nil {
			v := difyapi.AdvancedChatWebAppPatchIconType(*patch.IconType)
			body.IconType = &v
		}
		resp, err := api.PatchAdvancedChatWebAppApiWithResponse(ctx, appID, body)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return nil, fmt.Errorf("unexpected empty body from PATCH /apps/%s/webapp/advanced-chat", appID)
		}
		return fromAdvancedChatWebApp(resp.JSON200), nil

	case "chat", "agent-chat":
		body := difyapi.ChatWebAppPatch{
			Enabled:                patch.Enabled,
			Title:                  patch.Title,
			Description:            patch.Description,
			DefaultLanguage:        patch.DefaultLanguage,
			Copyright:              patch.Copyright,
			PrivacyPolicy:          patch.PrivacyPolicy,
			CustomDisclaimer:       patch.CustomDisclaimer,
			Icon:                   patch.Icon,
			IconBackground:         patch.IconBackground,
			ChatColorTheme:         patch.ChatColorTheme,
			ChatColorThemeInverted: patch.ChatColorThemeInverted,
			InputPlaceholder:       patch.InputPlaceholder,
			UseIconAsAnswerIcon:    patch.UseIconAsAnswerIcon,
		}
		if patch.IconType != nil {
			v := difyapi.ChatWebAppPatchIconType(*patch.IconType)
			body.IconType = &v
		}
		if mode == "chat" {
			resp, err := api.PatchChatWebAppApiWithResponse(ctx, appID, body)
			if err != nil {
				return nil, err
			}
			if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
				return nil, err
			}
			if resp.JSON200 == nil {
				return nil, fmt.Errorf("unexpected empty body from PATCH /apps/%s/webapp/chat", appID)
			}
			return fromChatWebApp(resp.JSON200), nil
		}
		resp, err := api.PatchAgentChatWebAppApiWithResponse(ctx, appID, body)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return nil, fmt.Errorf("unexpected empty body from PATCH /apps/%s/webapp/agent-chat", appID)
		}
		return fromChatWebApp(resp.JSON200), nil

	case "completion":
		body := difyapi.WebAppPatch{
			Enabled:          patch.Enabled,
			Title:            patch.Title,
			Description:      patch.Description,
			DefaultLanguage:  patch.DefaultLanguage,
			Copyright:        patch.Copyright,
			PrivacyPolicy:    patch.PrivacyPolicy,
			CustomDisclaimer: patch.CustomDisclaimer,
			Icon:             patch.Icon,
			IconBackground:   patch.IconBackground,
		}
		if patch.IconType != nil {
			v := difyapi.WebAppPatchIconType(*patch.IconType)
			body.IconType = &v
		}
		resp, err := api.PatchCompletionWebAppApiWithResponse(ctx, appID, body)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return nil, fmt.Errorf("unexpected empty body from PATCH /apps/%s/webapp/completion", appID)
		}
		return fromWebApp(resp.JSON200), nil

	default:
		return nil, fmt.Errorf("unsupported app mode for webapp: %q", mode)
	}
}

func fromWorkflowWebApp(w *difyapi.WorkflowWebApp) *AppWebApp {
	return &AppWebApp{
		Enabled:           w.Enabled,
		AppBaseURL:        w.AppBaseUrl,
		AccessToken:       w.AccessToken,
		URL:               w.Url,
		Title:             w.Title,
		Description:       w.Description,
		DefaultLanguage:   w.DefaultLanguage,
		Copyright:         w.Copyright,
		PrivacyPolicy:     w.PrivacyPolicy,
		CustomDisclaimer:  w.CustomDisclaimer,
		IconType:          w.IconType,
		Icon:              w.Icon,
		IconBackground:    w.IconBackground,
		ShowWorkflowSteps: w.ShowWorkflowSteps,
	}
}

func fromAdvancedChatWebApp(w *difyapi.AdvancedChatWebApp) *AppWebApp {
	return &AppWebApp{
		Enabled:                w.Enabled,
		AppBaseURL:             w.AppBaseUrl,
		AccessToken:            w.AccessToken,
		URL:                    w.Url,
		Title:                  w.Title,
		Description:            w.Description,
		DefaultLanguage:        w.DefaultLanguage,
		Copyright:              w.Copyright,
		PrivacyPolicy:          w.PrivacyPolicy,
		CustomDisclaimer:       w.CustomDisclaimer,
		IconType:               w.IconType,
		Icon:                   w.Icon,
		IconBackground:         w.IconBackground,
		ShowWorkflowSteps:      w.ShowWorkflowSteps,
		ChatColorTheme:         w.ChatColorTheme,
		ChatColorThemeInverted: w.ChatColorThemeInverted,
		InputPlaceholder:       w.InputPlaceholder,
		UseIconAsAnswerIcon:    w.UseIconAsAnswerIcon,
	}
}

func fromChatWebApp(w *difyapi.ChatWebApp) *AppWebApp {
	return &AppWebApp{
		Enabled:                w.Enabled,
		AppBaseURL:             w.AppBaseUrl,
		AccessToken:            w.AccessToken,
		URL:                    w.Url,
		Title:                  w.Title,
		Description:            w.Description,
		DefaultLanguage:        w.DefaultLanguage,
		Copyright:              w.Copyright,
		PrivacyPolicy:          w.PrivacyPolicy,
		CustomDisclaimer:       w.CustomDisclaimer,
		IconType:               w.IconType,
		Icon:                   w.Icon,
		IconBackground:         w.IconBackground,
		ChatColorTheme:         w.ChatColorTheme,
		ChatColorThemeInverted: w.ChatColorThemeInverted,
		InputPlaceholder:       w.InputPlaceholder,
		UseIconAsAnswerIcon:    w.UseIconAsAnswerIcon,
	}
}

func fromWebApp(w *difyapi.WebApp) *AppWebApp {
	return &AppWebApp{
		Enabled:          w.Enabled,
		AppBaseURL:       w.AppBaseUrl,
		AccessToken:      w.AccessToken,
		URL:              w.Url,
		Title:            w.Title,
		Description:      w.Description,
		DefaultLanguage:  w.DefaultLanguage,
		Copyright:        w.Copyright,
		PrivacyPolicy:    w.PrivacyPolicy,
		CustomDisclaimer: w.CustomDisclaimer,
		IconType:         w.IconType,
		Icon:             w.Icon,
		IconBackground:   w.IconBackground,
	}
}

// ListWorkspaces lists all workspaces accessible to the authenticated token,
// following server pagination.
func (c *DifyClient) ListWorkspaces(ctx context.Context) ([]difyapi.WorkspaceSummaryResponse, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	var all []difyapi.WorkspaceSummaryResponse
	limit := 100
	for page := 1; ; page++ {
		p := page
		resp, err := api.GetWorkspacesApiWithResponse(ctx, &difyapi.GetWorkspacesApiParams{
			Page:  &p,
			Limit: &limit,
		})
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return nil, fmt.Errorf("unexpected empty body from GET /workspaces")
		}
		all = append(all, resp.JSON200.Data...)
		if !resp.JSON200.HasMore || len(resp.JSON200.Data) == 0 {
			break
		}
	}
	return all, nil
}

// ListMarketplacePlugins searches the Dify Marketplace via
// GET /openapi/v1/workspaces/{workspace_id}/marketplace/plugins.
func (c *DifyClient) ListMarketplacePlugins(ctx context.Context, query, category string, page, limit int) (*difyapi.MarketplacePluginListResponse, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	params := &difyapi.GetMarketplacePluginsApiParams{
		Query: optStrPtr(query),
	}
	if category != "" {
		cat := difyapi.GetMarketplacePluginsApiParamsCategory(category)
		params.Category = &cat
	}
	if page > 0 {
		p := page
		params.Page = &p
	}
	if limit > 0 {
		l := limit
		params.Limit = &l
	}

	resp, err := api.GetMarketplacePluginsApiWithResponse(ctx, c.WorkspaceID, params)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from GET /workspaces/%s/marketplace/plugins", c.WorkspaceID)
	}
	return resp.JSON200, nil
}
