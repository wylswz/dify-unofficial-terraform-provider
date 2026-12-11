// Copyright Dify Corp. 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/wylswz/dify-unofficial-terraform-provider/internal/difyapi"
)

// ---------------------------------------------------------------------------
// API tool providers (workspaces/{ws}/api-tool-providers)
// ---------------------------------------------------------------------------

// APIToolProvider is an OpenAPI-schema-backed tool provider, keyed by name.
// Credentials come back masked; secret values are write-only.
type APIToolProvider struct {
	Name             string
	Icon             map[string]string
	SchemaType       string
	Schema           string
	Credentials      map[string]any
	PrivacyPolicy    *string
	CustomDisclaimer *string
	Labels           []string
	Tools            []string
	Description      *string
}

type apiToolProviderRequest struct {
	Name             string
	Icon             map[string]string
	Credentials      map[string]any
	SchemaType       string
	Schema           string
	PrivacyPolicy    *string
	CustomDisclaimer *string
	Labels           []string
}

func iconMapToToolEmojiIcon(m map[string]string) difyapi.ToolEmojiIcon {
	return difyapi.ToolEmojiIcon{
		Content:    m["content"],
		Background: m["background"],
	}
}

func toolEmojiIconToMap(icon difyapi.ToolEmojiIcon) map[string]string {
	out := map[string]string{"content": icon.Content}
	if icon.Background != "" {
		out["background"] = icon.Background
	}
	return out
}

func apiToolProviderFromResponse(r *difyapi.ApiToolProviderResponse) *APIToolProvider {
	return &APIToolProvider{
		Name:             r.Name,
		Icon:             toolEmojiIconToMap(r.Icon),
		SchemaType:       string(r.SchemaType),
		Schema:           r.Schema,
		Credentials:      r.Credentials,
		PrivacyPolicy:    r.PrivacyPolicy,
		CustomDisclaimer: r.CustomDisclaimer,
		Labels:           r.Labels,
		Tools:            r.Tools,
		Description:      r.Description,
	}
}

func apiToolProviderPayload(req apiToolProviderRequest) difyapi.ApiToolProviderPayload {
	var labels *[]string
	if len(req.Labels) > 0 {
		l := req.Labels
		labels = &l
	}
	return difyapi.ApiToolProviderPayload{
		Name:             req.Name,
		Icon:             iconMapToToolEmojiIcon(req.Icon),
		Credentials:      req.Credentials,
		SchemaType:       difyapi.ApiProviderSchemaType(req.SchemaType),
		Schema:           req.Schema,
		PrivacyPolicy:    req.PrivacyPolicy,
		CustomDisclaimer: req.CustomDisclaimer,
		Labels:           labels,
	}
}

// CreateAPIToolProvider adds an API tool provider (201 with the describe payload).
func (c *DifyClient) CreateAPIToolProvider(ctx context.Context, req apiToolProviderRequest) (*APIToolProvider, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PostApiToolProvidersApiWithResponse(ctx, c.WorkspaceID, apiToolProviderPayload(req))
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON201 == nil {
		return nil, fmt.Errorf("unexpected empty body from create API tool provider")
	}
	return apiToolProviderFromResponse(resp.JSON201), nil
}

// GetAPIToolProvider reads one API tool provider by name.
func (c *DifyClient) GetAPIToolProvider(ctx context.Context, name string) (*APIToolProvider, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetApiToolProviderApiWithResponse(ctx, c.WorkspaceID, name)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from GET API tool provider")
	}
	return apiToolProviderFromResponse(resp.JSON200), nil
}

// UpdateAPIToolProvider replaces an API tool provider. The request's Name may
// differ from providerName — that renames the provider.
func (c *DifyClient) UpdateAPIToolProvider(ctx context.Context, providerName string, req apiToolProviderRequest) (*APIToolProvider, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PutApiToolProviderApiWithResponse(ctx, c.WorkspaceID, providerName, apiToolProviderPayload(req))
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from PUT API tool provider")
	}
	return apiToolProviderFromResponse(resp.JSON200), nil
}

// DeleteAPIToolProvider deletes an API tool provider by name.
func (c *DifyClient) DeleteAPIToolProvider(ctx context.Context, name string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.DeleteApiToolProviderApiWithResponse(ctx, c.WorkspaceID, name)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}

// ---------------------------------------------------------------------------
// MCP providers (workspaces/{ws}/mcp-providers)
// ---------------------------------------------------------------------------

// MCPConfiguration carries the connection settings of an MCP provider.
type MCPConfiguration struct {
	Timeout        float64
	SSEReadTimeout float64
}

// MCPProvider is a remote MCP server registered in the workspace. Secret
// fields (server_url, masked_headers, authentication) come back masked.
type MCPProvider struct {
	ID                    string
	Name                  string
	Icon                  json.RawMessage
	ServerURL             *string
	ServerIdentifier      *string
	MaskedHeaders         map[string]string
	Authentication        json.RawMessage
	IsTeamAuthorization   bool
	IsDynamicRegistration bool
	Configuration         *MCPConfiguration
	IdentityMode          string
	UpdatedAt             int64
	Tools                 []string
}

type mcpProviderRequest struct {
	ServerURL        string
	Name             string
	Icon             string
	IconType         string
	IconBackground   string
	ServerIdentifier string
	Configuration    *MCPConfiguration
	Headers          map[string]string
}

func mcpProviderFromResponse(r *difyapi.McpProviderResponse) *MCPProvider {
	out := &MCPProvider{
		ID:                    r.Id,
		Name:                  r.Name,
		ServerURL:             r.ServerUrl,
		ServerIdentifier:      r.ServerIdentifier,
		IsTeamAuthorization:   r.IsTeamAuthorization,
		IsDynamicRegistration: r.IsDynamicRegistration,
		IdentityMode:          r.IdentityMode,
		UpdatedAt:             int64(r.UpdatedAt),
		Tools:                 r.Tools,
	}
	if b, err := r.Icon.MarshalJSON(); err == nil {
		out.Icon = b
	}
	if r.MaskedHeaders != nil {
		out.MaskedHeaders = *r.MaskedHeaders
	}
	if r.Authentication != nil {
		if b, err := json.Marshal(r.Authentication); err == nil {
			out.Authentication = b
		}
	}
	if r.Configuration != nil {
		cfg := &MCPConfiguration{}
		if r.Configuration.Timeout != nil {
			cfg.Timeout = float64(*r.Configuration.Timeout)
		}
		if r.Configuration.SseReadTimeout != nil {
			cfg.SSEReadTimeout = float64(*r.Configuration.SseReadTimeout)
		}
		out.Configuration = cfg
	}
	return out
}

func mcpProviderPayload(req mcpProviderRequest) difyapi.McpProviderPayload {
	body := difyapi.McpProviderPayload{
		ServerUrl:        req.ServerURL,
		Name:             req.Name,
		Icon:             req.Icon,
		IconType:         req.IconType,
		IconBackground:   optStrPtr(req.IconBackground),
		ServerIdentifier: req.ServerIdentifier,
	}
	if req.Configuration != nil {
		t := float32(req.Configuration.Timeout)
		st := float32(req.Configuration.SSEReadTimeout)
		body.Configuration = &difyapi.MCPConfiguration{
			Timeout:        &t,
			SseReadTimeout: &st,
		}
	}
	if len(req.Headers) > 0 {
		h := req.Headers
		body.Headers = &h
	}
	return body
}

// CreateMCPProvider registers an MCP provider (201). The server stores it with
// identity forwarding off and makes a best-effort connection to fetch tools.
func (c *DifyClient) CreateMCPProvider(ctx context.Context, req mcpProviderRequest) (*MCPProvider, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PostMcpProvidersApiWithResponse(ctx, c.WorkspaceID, mcpProviderPayload(req))
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON201 == nil {
		return nil, fmt.Errorf("unexpected empty body from create MCP provider")
	}
	return mcpProviderFromResponse(resp.JSON201), nil
}

// GetMCPProvider reads one MCP provider by id.
func (c *DifyClient) GetMCPProvider(ctx context.Context, providerID string) (*MCPProvider, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetMcpProviderApiWithResponse(ctx, c.WorkspaceID, providerID)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from GET MCP provider")
	}
	return mcpProviderFromResponse(resp.JSON200), nil
}

// UpdateMCPProvider replaces an MCP provider; it keeps its identity mode.
func (c *DifyClient) UpdateMCPProvider(ctx context.Context, providerID string, req mcpProviderRequest) (*MCPProvider, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PutMcpProviderApiWithResponse(ctx, c.WorkspaceID, providerID, mcpProviderPayload(req))
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from PUT MCP provider")
	}
	return mcpProviderFromResponse(resp.JSON200), nil
}

// DeleteMCPProvider deletes an MCP provider by id.
func (c *DifyClient) DeleteMCPProvider(ctx context.Context, providerID string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.DeleteMcpProviderApiWithResponse(ctx, c.WorkspaceID, providerID)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}

// RefreshMCPProvider re-fetches the provider's tools from its server.
func (c *DifyClient) RefreshMCPProvider(ctx context.Context, providerID string) (*MCPProvider, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PostMcpProviderRefreshApiWithResponse(ctx, c.WorkspaceID, providerID)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from refresh MCP provider")
	}
	return mcpProviderFromResponse(resp.JSON200), nil
}

// ---------------------------------------------------------------------------
// Workflow tools (workspaces/{ws}/workflow-tools)
// ---------------------------------------------------------------------------

// WorkflowToolParameter is one parameter of a workflow tool.
type WorkflowToolParameter struct {
	Name        string
	Description string
	Form        string
}

// WorkflowTool is a workflow app published as a tool provider.
type WorkflowTool struct {
	Name           string
	Label          string
	WorkflowToolID string
	WorkflowAppID  string
	Icon           map[string]string
	Description    string
	Parameters     []WorkflowToolParameter
	OutputSchema   map[string]any
	Synced         bool
	PrivacyPolicy  *string
}

type workflowToolRequest struct {
	WorkflowAppID string
	Name          string
	Label         string
	Icon          map[string]string
	Description   string
	Parameters    []WorkflowToolParameter
	PrivacyPolicy *string
	Labels        []string
}

func workflowToolParamsToGenerated(ps []WorkflowToolParameter) *[]difyapi.WorkflowToolParameterConfiguration {
	out := make([]difyapi.WorkflowToolParameterConfiguration, 0, len(ps))
	for _, p := range ps {
		out = append(out, difyapi.WorkflowToolParameterConfiguration{
			Name:        p.Name,
			Description: p.Description,
			Form:        difyapi.ToolParameterForm(p.Form),
		})
	}
	return &out
}

func workflowToolFromResponse(r *difyapi.WorkflowToolResponse) *WorkflowTool {
	params := make([]WorkflowToolParameter, 0, len(r.Parameters))
	for _, p := range r.Parameters {
		params = append(params, WorkflowToolParameter{
			Name:        p.Name,
			Description: p.Description,
			Form:        string(p.Form),
		})
	}
	return &WorkflowTool{
		Name:           r.Name,
		Label:          r.Label,
		WorkflowToolID: r.WorkflowToolId,
		WorkflowAppID:  r.WorkflowAppId,
		Icon:           toolEmojiIconToMap(r.Icon),
		Description:    r.Description,
		Parameters:     params,
		OutputSchema:   r.OutputSchema,
		Synced:         r.Synced,
		PrivacyPolicy:  r.PrivacyPolicy,
	}
}

// CreateWorkflowTool publishes a workflow app as a tool (201). The app must
// have a published workflow — see dify_app.publish.
func (c *DifyClient) CreateWorkflowTool(ctx context.Context, req workflowToolRequest) (*WorkflowTool, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	var labels *[]string
	if len(req.Labels) > 0 {
		l := req.Labels
		labels = &l
	}
	resp, err := api.PostWorkflowToolsApiWithResponse(ctx, c.WorkspaceID, difyapi.PostWorkflowToolsApiJSONRequestBody{
		WorkflowAppId: req.WorkflowAppID,
		Name:          req.Name,
		Label:         req.Label,
		Icon:          iconMapToToolEmojiIcon(req.Icon),
		Description:   req.Description,
		Parameters:    workflowToolParamsToGenerated(req.Parameters),
		PrivacyPolicy: req.PrivacyPolicy,
		Labels:        labels,
	})
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON201 == nil {
		return nil, fmt.Errorf("unexpected empty body from create workflow tool")
	}
	return workflowToolFromResponse(resp.JSON201), nil
}

// GetWorkflowTool reads one workflow tool by id.
func (c *DifyClient) GetWorkflowTool(ctx context.Context, workflowToolID string) (*WorkflowTool, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetWorkflowToolApiWithResponse(ctx, c.WorkspaceID, workflowToolID)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from GET workflow tool")
	}
	return workflowToolFromResponse(resp.JSON200), nil
}

// UpdateWorkflowTool replaces a workflow tool; it keeps backing the same app.
func (c *DifyClient) UpdateWorkflowTool(ctx context.Context, workflowToolID string, req workflowToolRequest) (*WorkflowTool, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	var labels *[]string
	if len(req.Labels) > 0 {
		l := req.Labels
		labels = &l
	}
	resp, err := api.PutWorkflowToolApiWithResponse(ctx, c.WorkspaceID, workflowToolID, difyapi.PutWorkflowToolApiJSONRequestBody{
		Name:          req.Name,
		Label:         req.Label,
		Icon:          iconMapToToolEmojiIcon(req.Icon),
		Description:   req.Description,
		Parameters:    workflowToolParamsToGenerated(req.Parameters),
		PrivacyPolicy: req.PrivacyPolicy,
		Labels:        labels,
	})
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from PUT workflow tool")
	}
	return workflowToolFromResponse(resp.JSON200), nil
}

// DeleteWorkflowTool unpublishes a workflow tool by id.
func (c *DifyClient) DeleteWorkflowTool(ctx context.Context, workflowToolID string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.DeleteWorkflowToolApiWithResponse(ctx, c.WorkspaceID, workflowToolID)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}

// ---------------------------------------------------------------------------
// Tools API (data source)
// ---------------------------------------------------------------------------

// ToolInfo is one row of GET /workspaces/{ws}/tools. NodeData carries the
// server-provided workflow tool-node template (provider_id, provider_name,
// plugin_unique_identifier, tool_parameters, ...) verbatim.
type ToolInfo struct {
	Provider      string
	ProviderType  string
	ProviderLabel *string
	Configured    bool
	Name          string
	Label         string
	Description   *string
	NodeData      json.RawMessage
}

// ListTools returns every tool in the workspace, following pagination.
// provider and query are optional filters; empty means no filter.
func (c *DifyClient) ListTools(ctx context.Context, provider, query string) ([]ToolInfo, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	var all []ToolInfo
	limit := 100
	for page := 1; ; page++ {
		p := page
		resp, err := api.GetToolsApiWithResponse(ctx, c.WorkspaceID, &difyapi.GetToolsApiParams{
			Page:     &p,
			Limit:    &limit,
			Provider: optStrPtr(provider),
			Query:    optStrPtr(query),
		})
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return all, nil
		}
		for _, t := range resp.JSON200.Data {
			var nodeData json.RawMessage
			if b, err := json.Marshal(t.NodeData); err == nil {
				nodeData = b
			}
			all = append(all, ToolInfo{
				Provider:      t.Provider,
				ProviderType:  t.ProviderType,
				ProviderLabel: t.ProviderLabel,
				Configured:    t.Configured,
				Name:          t.Name,
				Label:         t.Label,
				Description:   t.Description,
				NodeData:      nodeData,
			})
		}
		if !resp.JSON200.HasMore {
			return all, nil
		}
	}
}
