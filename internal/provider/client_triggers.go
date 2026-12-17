// Copyright Dify Corp. 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/wylswz/dify-unofficial-terraform-provider/internal/difyapi"
)

// ---------------------------------------------------------------------------
// Trigger providers & subscriptions (workspaces/{ws}/trigger-providers)
// ---------------------------------------------------------------------------

// TriggerProviderSummary is a row returned by ListTriggerProviders.
type TriggerProviderSummary struct {
	Provider                 string
	Label                    string
	Description              string
	PluginID                 string
	PluginUniqueIdentifier   string
	SupportedCreationMethods []string
	EventCount               int
}

// TriggerEventSummary describes an event exposed by a trigger provider.
type TriggerEventSummary struct {
	Name        string
	Label       string
	Description string
}

// TriggerSubscription represents a saved subscription for a trigger provider.
// Secret values in Properties and Credentials are masked by the server on read.
type TriggerSubscription struct {
	ID             string
	Name           string
	Provider       string
	Endpoint       string
	CredentialType string
	Credentials    map[string]any
	Parameters     map[string]any
	Properties     map[string]any
	WorkflowsInUse int
}

// TriggerProviderDetail is returned by DescribeTriggerProvider.
type TriggerProviderDetail struct {
	Provider                 string
	Label                    string
	Description              string
	PluginID                 string
	PluginUniqueIdentifier   string
	SupportedCreationMethods []string
	Events                   []TriggerEventSummary
	Subscriptions            []TriggerSubscription
}

// TriggerSubscriptionCreateRequest is the input for CreateTriggerSubscription.
type TriggerSubscriptionCreateRequest struct {
	Name           string
	CredentialType string
	Properties     map[string]any
	Parameters     map[string]any
	Credentials    map[string]any
	Verify         *bool
}

// TriggerSubscriptionUpdateRequest is the input for UpdateTriggerSubscription.
// Nil fields are omitted from the PATCH payload.
type TriggerSubscriptionUpdateRequest struct {
	Name        *string
	Properties  map[string]any
	Parameters  map[string]any
	Credentials map[string]any
}

func triggerSubscriptionFromRow(r difyapi.TriggerSubscriptionRow) TriggerSubscription {
	sub := TriggerSubscription{
		ID:             r.Id,
		Name:           r.Name,
		Provider:       r.Provider,
		Endpoint:       r.Endpoint,
		CredentialType: r.CredentialType,
	}
	if r.Credentials != nil {
		sub.Credentials = *r.Credentials
	}
	if r.Parameters != nil {
		sub.Parameters = *r.Parameters
	}
	if r.Properties != nil {
		sub.Properties = *r.Properties
	}
	if r.WorkflowsInUse != nil {
		sub.WorkflowsInUse = *r.WorkflowsInUse
	}
	return sub
}

func triggerProviderFromRow(r difyapi.TriggerProviderRow) TriggerProviderSummary {
	out := TriggerProviderSummary{
		Provider:    r.Provider,
		Label:       r.Label,
		Description: r.Description,
	}
	if r.PluginId != nil {
		out.PluginID = *r.PluginId
	}
	if r.PluginUniqueIdentifier != nil {
		out.PluginUniqueIdentifier = *r.PluginUniqueIdentifier
	}
	if r.SupportedCreationMethods != nil {
		out.SupportedCreationMethods = *r.SupportedCreationMethods
	}
	if r.EventCount != nil {
		out.EventCount = *r.EventCount
	}
	return out
}

// ListTriggerProviders returns all installed trigger providers in the workspace.
func (c *DifyClient) ListTriggerProviders(ctx context.Context) ([]TriggerProviderSummary, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	var all []TriggerProviderSummary
	limit := 100
	for page := 1; ; page++ {
		p := page
		resp, err := api.GetTriggerProvidersApiWithResponse(ctx, c.WorkspaceID, &difyapi.GetTriggerProvidersApiParams{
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
			return nil, fmt.Errorf("unexpected empty body from list trigger providers")
		}
		for _, row := range resp.JSON200.Data {
			all = append(all, triggerProviderFromRow(row))
		}
		if !resp.JSON200.HasMore || len(resp.JSON200.Data) == 0 {
			break
		}
	}
	return all, nil
}

// DescribeTriggerProvider fetches one trigger provider with its events and saved subscriptions.
func (c *DifyClient) DescribeTriggerProvider(ctx context.Context, provider string) (*TriggerProviderDetail, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetTriggerProviderApiWithResponse(ctx, c.WorkspaceID, provider, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from describe trigger provider")
	}

	r := resp.JSON200
	detail := &TriggerProviderDetail{
		Provider:    r.Provider,
		Label:       r.Label,
		Description: r.Description,
	}
	if r.PluginId != nil {
		detail.PluginID = *r.PluginId
	}
	if r.PluginUniqueIdentifier != nil {
		detail.PluginUniqueIdentifier = *r.PluginUniqueIdentifier
	}
	if r.SupportedCreationMethods != nil {
		detail.SupportedCreationMethods = *r.SupportedCreationMethods
	}
	if r.Events != nil {
		detail.Events = make([]TriggerEventSummary, 0, len(*r.Events))
		for _, ev := range *r.Events {
			detail.Events = append(detail.Events, TriggerEventSummary{
				Name:        ev.Name,
				Label:       ev.Label,
				Description: ev.Description,
			})
		}
	}
	if r.Subscriptions != nil {
		detail.Subscriptions = make([]TriggerSubscription, 0, len(*r.Subscriptions))
		for _, sub := range *r.Subscriptions {
			detail.Subscriptions = append(detail.Subscriptions, triggerSubscriptionFromRow(sub))
		}
	}
	return detail, nil
}

// ListTriggerSubscriptions lists all saved subscriptions for a trigger provider.
func (c *DifyClient) ListTriggerSubscriptions(ctx context.Context, provider string) ([]TriggerSubscription, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	var all []TriggerSubscription
	limit := 100
	for page := 1; ; page++ {
		p := page
		resp, err := api.GetTriggerProviderSubscriptionsApiWithResponse(ctx, c.WorkspaceID, provider, &difyapi.GetTriggerProviderSubscriptionsApiParams{
			Page:  &p,
			Limit: &limit,
		}, preservePathSlashes)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return nil, fmt.Errorf("unexpected empty body from list trigger subscriptions")
		}
		for _, row := range resp.JSON200.Data {
			all = append(all, triggerSubscriptionFromRow(row))
		}
		if !resp.JSON200.HasMore || len(resp.JSON200.Data) == 0 {
			break
		}
	}
	return all, nil
}

// GetTriggerSubscription fetches a single trigger subscription by provider and id.
func (c *DifyClient) GetTriggerSubscription(ctx context.Context, provider, subscriptionID string) (*TriggerSubscription, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetTriggerProviderSubscriptionApiWithResponse(ctx, c.WorkspaceID, provider, subscriptionID, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from get trigger subscription")
	}
	sub := triggerSubscriptionFromRow(*resp.JSON200)
	return &sub, nil
}

// CreateTriggerSubscription creates a manual (`unauthorized`) or API-key (`api-key`)
// trigger subscription using the corresponding upstream endpoint.
func (c *DifyClient) CreateTriggerSubscription(ctx context.Context, provider string, req TriggerSubscriptionCreateRequest) (*TriggerSubscription, error) {
	switch req.CredentialType {
	case "", "unauthorized":
		return c.createManualTriggerSubscription(ctx, provider, req)
	case "api-key":
		return c.createAPIKeyTriggerSubscription(ctx, provider, req)
	default:
		return nil, fmt.Errorf("unsupported trigger subscription credential_type %q: expected \"unauthorized\" or \"api-key\"", req.CredentialType)
	}
}

func (c *DifyClient) createManualTriggerSubscription(ctx context.Context, provider string, req TriggerSubscriptionCreateRequest) (*TriggerSubscription, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	payload := difyapi.TriggerSubscriptionCreatePayload{
		Name: req.Name,
	}
	if len(req.Properties) > 0 {
		props := req.Properties
		payload.Properties = &props
	}

	resp, err := api.PostTriggerProviderSubscriptionsApiWithResponse(ctx, c.WorkspaceID, provider, payload, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON201 == nil {
		return nil, fmt.Errorf("unexpected empty body from create trigger subscription")
	}
	sub := triggerSubscriptionFromRow(*resp.JSON201)
	return &sub, nil
}

func (c *DifyClient) createAPIKeyTriggerSubscription(ctx context.Context, provider string, req TriggerSubscriptionCreateRequest) (*TriggerSubscription, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	creds := req.Credentials
	if creds == nil {
		creds = map[string]any{}
	}
	payload := difyapi.TriggerApiKeySubscriptionCreatePayload{
		Name:        req.Name,
		Credentials: creds,
		Verify:      req.Verify,
	}
	if len(req.Parameters) > 0 {
		params := req.Parameters
		payload.Parameters = &params
	}

	resp, err := api.PostTriggerProviderApiKeySubscriptionsApiWithResponse(ctx, c.WorkspaceID, provider, payload, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON201 == nil {
		return nil, fmt.Errorf("unexpected empty body from create api-key trigger subscription")
	}
	sub := triggerSubscriptionFromRow(*resp.JSON201)
	return &sub, nil
}

// UpdateTriggerSubscription updates a trigger subscription's name, properties, parameters, or credentials.
func (c *DifyClient) UpdateTriggerSubscription(ctx context.Context, provider, subscriptionID string, req TriggerSubscriptionUpdateRequest) (*TriggerSubscription, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	payload := difyapi.TriggerSubscriptionUpdatePayload{
		Name: req.Name,
	}
	if req.Properties != nil {
		props := req.Properties
		payload.Properties = &props
	}
	if req.Parameters != nil {
		params := req.Parameters
		payload.Parameters = &params
	}
	if req.Credentials != nil {
		creds := req.Credentials
		payload.Credentials = &creds
	}

	resp, err := api.PatchTriggerProviderSubscriptionApiWithResponse(ctx, c.WorkspaceID, provider, subscriptionID, payload, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from update trigger subscription")
	}
	sub := triggerSubscriptionFromRow(*resp.JSON200)
	return &sub, nil
}

// DeleteTriggerSubscription deletes a trigger subscription by provider and id.
func (c *DifyClient) DeleteTriggerSubscription(ctx context.Context, provider, subscriptionID string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.DeleteTriggerProviderSubscriptionApiWithResponse(ctx, c.WorkspaceID, provider, subscriptionID, preservePathSlashes)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}
