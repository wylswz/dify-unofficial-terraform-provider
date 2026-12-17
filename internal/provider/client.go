// Copyright Dify Corp. 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/wylswz/dify-unofficial-terraform-provider/internal/difyapi"
)

// DifyClient is a thin HTTP client for the Dify user-scoped OpenAPI
// (`/openapi/v1`), authenticated with a Personal Access Token and backed by
// the generated internal/difyapi client.
type DifyClient struct {
	BaseURL     string
	Token       string
	WorkspaceID string
	HTTPClient  *http.Client

	// pluginPollInterval and pluginPollTimeout control how InstallPlugin waits
	// for an asynchronous plugin install task. They are fields so tests can
	// shrink the interval.
	pluginPollInterval time.Duration
	pluginPollTimeout  time.Duration

	// catalog is the X-Dify-Catalog fingerprint guarding /openapi/v1 requests.
	// It is refreshed from response headers and from GET /_version.
	mu      sync.Mutex
	catalog string
	api     *difyapi.ClientWithResponses

	// sleep waits between rate-limit retries; a field so tests can stub it.
	sleep func(ctx context.Context, d time.Duration) error
}

// NewDifyClient creates a new DifyClient from provider configuration.
func NewDifyClient(host, token, workspaceID string) *DifyClient {
	baseURL := strings.TrimRight(host, "/") + "/openapi/v1"
	c := &DifyClient{
		BaseURL:            baseURL,
		Token:              token,
		WorkspaceID:        workspaceID,
		HTTPClient:         &http.Client{},
		pluginPollInterval: 3 * time.Second,
		pluginPollTimeout:  10 * time.Minute,
		sleep:              sleepCtx,
	}
	return c
}

// apiClient returns the generated OpenAPI client bound to this DifyClient as
// its HttpRequestDoer so every generated call inherits bearer auth, catalog
// fingerprint management, and 412/429 retries.
func (c *DifyClient) apiClient() (*difyapi.ClientWithResponses, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.api != nil {
		return c.api, nil
	}
	client, err := difyapi.NewClientWithResponses(c.BaseURL, difyapi.WithHTTPClient(c))
	if err != nil {
		return nil, fmt.Errorf("failed to initialize generated OpenAPI client: %w", err)
	}
	c.api = client
	return c.api, nil
}

// Do implements difyapi.HttpRequestDoer. Every request sent through the
// generated OpenAPI client flows through here to receive the bearer token,
// X-Dify-Catalog fingerprint, 412 catalog_stale retry, and 429 Retry-After backoff.
func (c *DifyClient) Do(req *http.Request) (*http.Response, error) {
	ctx := req.Context()

	var bodyBytes []byte
	if req.Body != nil {
		data, err := io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("failed to read request body: %w", err)
		}
		bodyBytes = data
	}

	if err := c.ensureCatalog(ctx); err != nil {
		return nil, err
	}

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	sleepFn := c.sleep
	if sleepFn == nil {
		sleepFn = sleepCtx
	}

	const maxRateLimitRetries = 5

	catalogRetried := false
	rateLimitRetries := 0
	backoff := time.Second

	for {
		attempt := req.Clone(ctx)
		if len(bodyBytes) > 0 {
			attempt.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			attempt.ContentLength = int64(len(bodyBytes))
		} else {
			attempt.Body = nil
			attempt.ContentLength = 0
		}

		attempt.Header.Set("Authorization", "Bearer "+c.Token)
		if attempt.Header.Get("Accept") == "" {
			attempt.Header.Set("Accept", "application/json")
		}
		attempt.Header.Set("X-Dify-Catalog", c.getCatalog())

		resp, err := httpClient.Do(attempt)
		if err != nil {
			return nil, err
		}
		c.rememberCatalog(resp)

		if resp.StatusCode == http.StatusPreconditionFailed && !catalogRetried {
			data, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if readErr != nil {
				return nil, fmt.Errorf("failed to read response body: %w", readErr)
			}
			if isCatalogStale(data) {
				catalogRetried = true
				// rememberCatalog already stored the response's fingerprint;
				// refetch via /_version only when the header was absent.
				if resp.Header.Get("X-Dify-Catalog") == "" {
					if fp, fetchErr := c.fetchCatalog(ctx); fetchErr == nil {
						c.setCatalog(fp)
					}
				}
				continue
			}
			resp.Body = io.NopCloser(bytes.NewReader(data))
			return resp, nil
		}

		if resp.StatusCode == http.StatusTooManyRequests && rateLimitRetries < maxRateLimitRetries {
			rateLimitRetries++
			wait := rateLimitWait(resp, &backoff)
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if err := sleepFn(ctx, wait); err != nil {
				return nil, err
			}
			continue
		}

		return resp, nil
	}
}

// preservePathSlashes keeps `/` unescaped in Flask `<path:...>` parameters
// (such as `langgenius/openai/openai` for model/tool providers and plugin IDs)
// where oapi-codegen percent-encodes `/` as `%2F`.
func preservePathSlashes(_ context.Context, req *http.Request) error {
	if req.URL.RawPath != "" {
		req.URL.RawPath = strings.ReplaceAll(req.URL.RawPath, "%2F", "/")
		req.URL.RawPath = strings.ReplaceAll(req.URL.RawPath, "%2f", "/")
	}
	return nil
}

// rateLimitWait returns how long to wait before retrying a 429 response: the
// Retry-After header value in whole seconds when present and valid, otherwise
// exponential backoff (advanced through backoff, capped at 30s).
func rateLimitWait(resp *http.Response, backoff *time.Duration) time.Duration {
	if seconds, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	wait := *backoff
	*backoff *= 2
	if *backoff > 30*time.Second {
		*backoff = 30 * time.Second
	}
	return wait
}

// sleepCtx waits for d or until ctx is done, returning the ctx error.
func sleepCtx(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// getCatalog returns the stored catalog fingerprint.
func (c *DifyClient) getCatalog() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.catalog
}

// setCatalog stores a catalog fingerprint.
func (c *DifyClient) setCatalog(fingerprint string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.catalog = fingerprint
}

// rememberCatalog stores the fingerprint carried by a response's
// X-Dify-Catalog header, when present.
func (c *DifyClient) rememberCatalog(resp *http.Response) {
	if fp := resp.Header.Get("X-Dify-Catalog"); fp != "" {
		c.setCatalog(fp)
	}
}

// ensureCatalog fetches the catalog fingerprint from /_version when none is
// stored yet.
func (c *DifyClient) ensureCatalog(ctx context.Context) error {
	if c.getCatalog() != "" {
		return nil
	}
	fingerprint, err := c.fetchCatalog(ctx)
	if err != nil {
		return err
	}
	c.setCatalog(fingerprint)
	return nil
}

// fetchCatalog retrieves the current catalog fingerprint via an
// unauthenticated GET {BaseURL}/_version.
func (c *DifyClient) fetchCatalog(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/_version", nil)
	if err != nil {
		return "", fmt.Errorf("failed to create catalog request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch catalog fingerprint: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)

	fingerprint := resp.Header.Get("X-Dify-Catalog")
	if fingerprint == "" {
		return "", fmt.Errorf("catalog fingerprint missing from /_version response (HTTP %d)", resp.StatusCode)
	}
	return fingerprint, nil
}

// isCatalogStale reports whether a response body is the 412 catalog_stale
// error shape.
func isCatalogStale(data []byte) bool {
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return false
	}
	return body.Code == "catalog_stale"
}

// APIError represents an HTTP error response from the Dify API.
// The API answers non-2xx with {"code", "message", "status", "hint"?, "details"?};
// Code and Message are empty when the body is not that shape.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
	Hint       string
	Body       string
}

func (e *APIError) Error() string {
	var b strings.Builder
	switch {
	case e.Code != "" && e.Message != "":
		fmt.Fprintf(&b, "API error (status %d, %s): %s", e.StatusCode, e.Code, e.Message)
	case e.Message != "":
		fmt.Fprintf(&b, "API error (status %d): %s", e.StatusCode, e.Message)
	default:
		fmt.Fprintf(&b, "API error (status %d): %s", e.StatusCode, e.Body)
	}
	if e.Hint != "" {
		fmt.Fprintf(&b, " (hint: %s)", e.Hint)
	}
	return b.String()
}

// apiErrorFromBody builds an APIError from a non-2xx response body.
func apiErrorFromBody(status int, body []byte) *APIError {
	apiErr := &APIError{StatusCode: status, Body: string(body)}
	var parsed difyapi.ErrorBody
	if err := json.Unmarshal(body, &parsed); err == nil && (parsed.Code != "" || parsed.Message != "") {
		apiErr.Code = parsed.Code
		apiErr.Message = parsed.Message
		if parsed.Hint != nil {
			apiErr.Hint = *parsed.Hint
		}
	}
	return apiErr
}

// checkStatus returns an *APIError when statusCode is outside 2xx.
func checkStatus(statusCode int, body []byte) error {
	if statusCode < 200 || statusCode >= 300 {
		return apiErrorFromBody(statusCode, body)
	}
	return nil
}

// isNotFound reports whether err is a 404 APIError.
func isNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// isServiceAPIDisabled reports whether err is a 403 service_api_disabled APIError.
func isServiceAPIDisabled(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusForbidden &&
		apiErr.Code == "service_api_disabled"
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func optStrPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func intPtrToInt64Ptr(p *int) *int64 {
	if p == nil {
		return nil
	}
	v := int64(*p)
	return &v
}

// ---------------------------------------------------------------------------
// App DSL API
// ---------------------------------------------------------------------------

// AppImportRequest is the payload for POST /workspaces/{ws}/apps/imports.
type AppImportRequest struct {
	YAMLContent string
	Name        string
	Description string
	AppID       string
	DraftHash   string
}

// ImportWarning is one portable DSL reference that could not be restored.
type ImportWarning struct {
	Code    string
	Path    string
	Message string
	Details map[string]any
}

// ImportResult mirrors the Import shape returned by the DSL import endpoints.
type ImportResult struct {
	ID       string
	Status   string
	AppID    string
	AppMode  string
	Error    string
	Warnings []ImportWarning
}

const (
	importStatusPending = string(difyapi.ImportStatusPending)
	importStatusFailed  = string(difyapi.ImportStatusFailed)
)

func convertImportWarnings(ws *[]difyapi.DslImportWarning) []ImportWarning {
	if ws == nil {
		return nil
	}
	out := make([]ImportWarning, 0, len(*ws))
	for _, w := range *ws {
		var details map[string]any
		if w.Details != nil {
			details = *w.Details
		}
		out = append(out, ImportWarning{
			Code:    w.Code,
			Path:    w.Path,
			Message: w.Message,
			Details: details,
		})
	}
	return out
}

func importResultFromAppDslImportResponse(r *difyapi.AppDslImportResponse) *ImportResult {
	var mode string
	if r.AppMode != nil {
		mode = string(*r.AppMode)
	}
	return &ImportResult{
		ID:       r.Id,
		Status:   string(r.Status),
		AppID:    derefStr(r.AppId),
		AppMode:  mode,
		Error:    derefStr(r.Error),
		Warnings: convertImportWarnings(r.Warnings),
	}
}

func importResultFromImport(r *difyapi.Import) *ImportResult {
	var mode string
	if r.AppMode != nil {
		mode = string(*r.AppMode)
	}
	return &ImportResult{
		ID:       r.Id,
		Status:   string(r.Status),
		AppID:    derefStr(r.AppId),
		AppMode:  mode,
		Error:    derefStr(r.Error),
		Warnings: convertImportWarnings(r.Warnings),
	}
}

// ImportApp creates (AppID empty) or overwrites (AppID set) an app from DSL
// YAML, confirming the import when the server answers pending. Both completed
// and completed-with-warnings are success; failed is an error.
func (c *DifyClient) ImportApp(ctx context.Context, req AppImportRequest) (*ImportResult, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	payload := difyapi.PostAppDslImportApiJSONRequestBody{
		Mode:        difyapi.YamlContent,
		YamlContent: optStrPtr(req.YAMLContent),
		Name:        optStrPtr(req.Name),
		Description: optStrPtr(req.Description),
		AppId:       optStrPtr(req.AppID),
		DraftHash:   optStrPtr(req.DraftHash),
	}

	resp, err := api.PostAppDslImportApiWithResponse(ctx, c.WorkspaceID, payload)
	if err != nil {
		return nil, err
	}

	// HTTP 400 carries the Import shape when the import itself failed, and ErrorBody otherwise.
	if resp.StatusCode() == http.StatusBadRequest {
		var failed difyapi.Import
		if json.Unmarshal(resp.Body, &failed) == nil && string(failed.Status) == importStatusFailed {
			return nil, fmt.Errorf("DSL import failed: %s", derefStr(failed.Error))
		}
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}

	var result *ImportResult
	switch {
	case resp.JSON200 != nil:
		result = importResultFromAppDslImportResponse(resp.JSON200)
	case resp.JSON202 != nil:
		result = importResultFromAppDslImportResponse(resp.JSON202)
	default:
		var parsed difyapi.AppDslImportResponse
		if err := json.Unmarshal(resp.Body, &parsed); err != nil {
			return nil, fmt.Errorf("failed to unmarshal import response: %w (body: %s)", err, string(resp.Body))
		}
		result = importResultFromAppDslImportResponse(&parsed)
	}

	if result.Status == importStatusPending {
		result, err = c.confirmImport(ctx, result.ID)
		if err != nil {
			return nil, err
		}
	}

	if result.Status == importStatusFailed {
		return nil, fmt.Errorf("DSL import failed: %s", result.Error)
	}

	return result, nil
}

// confirmImport confirms a pending DSL import.
func (c *DifyClient) confirmImport(ctx context.Context, importID string) (*ImportResult, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PostAppDslImportConfirmApiWithResponse(ctx, c.WorkspaceID, importID)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode() == http.StatusBadRequest {
		var failed difyapi.Import
		if json.Unmarshal(resp.Body, &failed) == nil && string(failed.Status) == importStatusFailed {
			return nil, fmt.Errorf("DSL import failed: %s", derefStr(failed.Error))
		}
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}

	var result *ImportResult
	if resp.JSON200 != nil {
		result = importResultFromImport(resp.JSON200)
	} else {
		var parsed difyapi.Import
		if err := json.Unmarshal(resp.Body, &parsed); err != nil {
			return nil, fmt.Errorf("failed to unmarshal import confirm response: %w (body: %s)", err, string(resp.Body))
		}
		result = importResultFromImport(&parsed)
	}

	if result.Status == importStatusFailed {
		return nil, fmt.Errorf("DSL import confirmation failed: %s", result.Error)
	}

	return result, nil
}

// AppExport is the response of GET /apps/{app_id}/dsl.
type AppExport struct {
	Data      string
	DraftHash string
}

// ExportAppDSL exports an app's current draft DSL.
func (c *DifyClient) ExportAppDSL(ctx context.Context, appID string) (*AppExport, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetAppDslExportApiWithResponse(ctx, appID, nil)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from export app DSL")
	}
	return &AppExport{
		Data:      resp.JSON200.Data,
		DraftHash: derefStr(resp.JSON200.DraftHash),
	}, nil
}

// DeleteApp deletes an app; a 404 is reported as an APIError for the caller to ignore.
func (c *DifyClient) DeleteApp(ctx context.Context, appID string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.DeleteAppDescribeApiWithResponse(ctx, appID)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}

// AppListItem is one row of GET /apps.
type AppListItem struct {
	ID          string
	Name        string
	Description string
	Mode        string
	UpdatedAt   string
}

// AccountResponse mirrors GET /openapi/v1/account — the fields the provider
// needs for workspace resolution.
type AccountResponse struct {
	DefaultWorkspaceID string
}

// GetAccount returns the token owner's account info. The endpoint is
// unscoped (no workspace) and is reachable with a PAT.
func (c *DifyClient) GetAccount(ctx context.Context) (*AccountResponse, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetAccountApiWithResponse(ctx)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from GET /account")
	}
	return &AccountResponse{
		DefaultWorkspaceID: derefStr(resp.JSON200.DefaultWorkspaceId),
	}, nil
}

// WorkspaceDetail mirrors GET /openapi/v1/workspaces/{workspace_id}.
type WorkspaceDetail = difyapi.WorkspaceDetailResponse

// GetWorkspace reads workspace metadata by ID. Requires Dify >= 1.21.0 for PAT auth.
func (c *DifyClient) GetWorkspace(ctx context.Context, workspaceID string) (*WorkspaceDetail, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	id := workspaceID
	if id == "" {
		id = c.WorkspaceID
	}
	resp, err := api.GetWorkspaceByIdApiWithResponse(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from GET /workspaces/%s", id)
	}
	return resp.JSON200, nil
}

// ListApps returns apps whose name contains the given substring; an app id
// passed as name returns that one app.
func (c *DifyClient) ListApps(ctx context.Context, name string) ([]AppListItem, error) {
	return c.ListAppsFiltered(ctx, "", name)
}

// ListAppsFiltered lists all apps in the workspace matching optional mode and
// name filters, following server pagination.
func (c *DifyClient) ListAppsFiltered(ctx context.Context, mode, name string) ([]AppListItem, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	var all []AppListItem
	limit := 100
	var wsUUID *openapi_types.UUID
	var editors []difyapi.RequestEditorFn
	if c.WorkspaceID != "" {
		if parsed, parseErr := uuid.Parse(c.WorkspaceID); parseErr == nil {
			wsUUID = &parsed
		} else {
			wsID := c.WorkspaceID
			editors = append(editors, func(_ context.Context, req *http.Request) error {
				q := req.URL.Query()
				q.Set("workspace_id", wsID)
				req.URL.RawQuery = q.Encode()
				return nil
			})
		}
	}
	for page := 1; ; page++ {
		p := page
		params := &difyapi.GetAppListApiParams{
			WorkspaceId: wsUUID,
			Page:        &p,
			Limit:       &limit,
			Name:        optStrPtr(name),
		}
		if mode != "" {
			m := difyapi.GetAppListApiParamsMode(mode)
			params.Mode = &m
		}

		resp, err := api.GetAppListApiWithResponse(ctx, params, editors...)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return all, nil
		}
		for _, row := range resp.JSON200.Data {
			all = append(all, AppListItem{
				ID:          row.Id,
				Name:        row.Name,
				Description: derefStr(row.Description),
				Mode:        string(row.Mode),
				UpdatedAt:   derefStr(row.UpdatedAt),
			})
		}
		if !resp.JSON200.HasMore {
			return all, nil
		}
	}
}

// ---------------------------------------------------------------------------
// App Environment Variables API (/apps/{app_id}/env)
// ---------------------------------------------------------------------------

// AppEnvVariable is one environment variable row from GET /apps/{app_id}/env.
type AppEnvVariable struct {
	ID          string
	Name        string
	Description string
	ValueType   string
	Value       any
}

// AppEnvVariableSetRequest is the payload for PUT /apps/{app_id}/env/{env_id}.
type AppEnvVariableSetRequest struct {
	Name        string
	ValueType   string
	Value       any
	Description string
}

// ListAppEnvVariables lists environment variables on an app's draft workflow.
func (c *DifyClient) ListAppEnvVariables(ctx context.Context, appID string) ([]AppEnvVariable, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetAppEnvListApiWithResponse(ctx, appID)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, nil
	}
	out := make([]AppEnvVariable, 0, len(resp.JSON200.Data))
	for _, row := range resp.JSON200.Data {
		out = append(out, AppEnvVariable{
			ID:          row.Id,
			Name:        row.Name,
			Description: derefStr(row.Description),
			ValueType:   row.ValueType,
			Value:       row.Value,
		})
	}
	return out, nil
}

// SetAppEnvVariable adds or replaces one draft environment variable keyed by envID.
func (c *DifyClient) SetAppEnvVariable(ctx context.Context, appID, envID string, req AppEnvVariableSetRequest) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	desc := req.Description
	body := difyapi.PutAppEnvItemApiJSONRequestBody{
		Name:        req.Name,
		ValueType:   difyapi.EnvVariableValueType(req.ValueType),
		Value:       req.Value,
		Description: &desc,
	}
	resp, err := api.PutAppEnvItemApiWithResponse(ctx, appID, envID, body)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}

// DeleteAppEnvVariable removes one draft environment variable keyed by envID.
func (c *DifyClient) DeleteAppEnvVariable(ctx context.Context, appID, envID string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.DeleteAppEnvItemApiWithResponse(ctx, appID, envID)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}

// ---------------------------------------------------------------------------
// App API Key API
// ---------------------------------------------------------------------------

// AppAPIKey is one app API key row. created_at/last_used_at are unix seconds.
type AppAPIKey struct {
	ID         string
	Token      string
	CreatedAt  *int64
	LastUsedAt *int64
}

func appAPIKeyFromRow(r difyapi.AppApiKeyRow) AppAPIKey {
	return AppAPIKey{
		ID:         r.Id,
		Token:      r.Token,
		CreatedAt:  intPtrToInt64Ptr(r.CreatedAt),
		LastUsedAt: intPtrToInt64Ptr(r.LastUsedAt),
	}
}

// CreateAppAPIKey creates an API key for an app (201 with the full token).
func (c *DifyClient) CreateAppAPIKey(ctx context.Context, appID string) (*AppAPIKey, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PostAppApiKeysApiWithResponse(ctx, appID)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON201 == nil {
		return nil, fmt.Errorf("unexpected empty body from POST /apps/%s/api-keys", appID)
	}
	key := appAPIKeyFromRow(*resp.JSON201)
	return &key, nil
}

// ListAppAPIKeys lists API keys for an app.
func (c *DifyClient) ListAppAPIKeys(ctx context.Context, appID string) ([]AppAPIKey, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetAppApiKeysApiWithResponse(ctx, appID)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, nil
	}
	out := make([]AppAPIKey, 0, len(resp.JSON200.Data))
	for _, row := range resp.JSON200.Data {
		out = append(out, appAPIKeyFromRow(row))
	}
	return out, nil
}

// DeleteAppAPIKey deletes an app API key.
func (c *DifyClient) DeleteAppAPIKey(ctx context.Context, appID, keyID string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.DeleteAppApiKeyApiWithResponse(ctx, appID, keyID)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}

// ---------------------------------------------------------------------------
// Provider Credential API (model-providers and tool-providers)
// ---------------------------------------------------------------------------

// CredentialRef is one saved credential returned by describe endpoints (names only, no secrets).
type CredentialRef struct {
	ID   string
	Name *string
}

// CredentialWriteResult mirrors CredentialWriteResponse {id, name, active}.
type CredentialWriteResult struct {
	ID     string
	Name   *string
	Active bool
}

func credWriteResultFromGenerated(r *difyapi.CredentialWriteResponse) *CredentialWriteResult {
	return &CredentialWriteResult{
		ID:     r.Id,
		Name:   r.Name,
		Active: r.Active,
	}
}

func credRefFromGenerated(r *difyapi.CredentialRef) *CredentialRef {
	if r == nil {
		return nil
	}
	return &CredentialRef{
		ID:   r.Id,
		Name: r.Name,
	}
}

func credRefsFromGenerated(rs []difyapi.CredentialRef) []CredentialRef {
	out := make([]CredentialRef, 0, len(rs))
	for _, r := range rs {
		out = append(out, CredentialRef{
			ID:   r.Id,
			Name: r.Name,
		})
	}
	return out
}

func credentialIDs(creds []CredentialRef) map[string]CredentialRef {
	out := make(map[string]CredentialRef, len(creds))
	for _, c := range creds {
		out[c.ID] = c
	}
	return out
}

// CustomModelRef is one custom model reported by describe.model_provider, with
// its active credential.
type CustomModelRef struct {
	Model            string
	ModelType        string
	ActiveCredential *CredentialRef
}

// providerDescribeResponse is the subset of GET /model-providers/{provider}
// and GET /tool-providers/{provider} the provider resources inspect.
type providerDescribeResponse struct {
	Provider          string
	Configured        bool
	Credentials       []CredentialRef
	ActiveCredential  *CredentialRef // model providers
	DefaultCredential *CredentialRef // tool providers
	CustomModels      []CustomModelRef
}

// activeCredentialID returns the id of the credential the provider currently uses
// (active_credential for model providers, default_credential for tool providers).
func activeCredentialID(d *providerDescribeResponse) string {
	if d.ActiveCredential != nil {
		return d.ActiveCredential.ID
	}
	if d.DefaultCredential != nil {
		return d.DefaultCredential.ID
	}
	return ""
}

// DescribeModelProvider returns the saved credentials of a model provider.
func (c *DifyClient) DescribeModelProvider(ctx context.Context, provider string) (*providerDescribeResponse, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetModelProviderApiWithResponse(ctx, c.WorkspaceID, provider, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from describe model provider")
	}

	customModels := make([]CustomModelRef, 0, len(resp.JSON200.CustomModels))
	for _, cm := range resp.JSON200.CustomModels {
		customModels = append(customModels, CustomModelRef{
			Model:            cm.Model,
			ModelType:        cm.ModelType,
			ActiveCredential: credRefFromGenerated(cm.ActiveCredential),
		})
	}

	return &providerDescribeResponse{
		Provider:         resp.JSON200.Provider,
		Configured:       resp.JSON200.Configured,
		Credentials:      credRefsFromGenerated(resp.JSON200.Credentials),
		ActiveCredential: credRefFromGenerated(resp.JSON200.ActiveCredential),
		CustomModels:     customModels,
	}, nil
}

// CreateModelCredential saves a credential for a model provider (201).
func (c *DifyClient) CreateModelCredential(ctx context.Context, provider string, credentials map[string]any, name string) (*CredentialWriteResult, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PostModelProviderCredentialsApiWithResponse(ctx, c.WorkspaceID, provider, difyapi.PostModelProviderCredentialsApiJSONRequestBody{
		Credentials: credentials,
		Name:        optStrPtr(name),
	}, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON201 == nil {
		return nil, fmt.Errorf("unexpected empty body from create model provider credential")
	}
	return credWriteResultFromGenerated(resp.JSON201), nil
}

// UpdateModelCredential replaces a saved model provider credential (200).
func (c *DifyClient) UpdateModelCredential(ctx context.Context, provider, credentialID string, credentials map[string]any, name string) (*CredentialWriteResult, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PatchModelProviderCredentialApiWithResponse(ctx, c.WorkspaceID, provider, credentialID, difyapi.PatchModelProviderCredentialApiJSONRequestBody{
		Credentials: credentials,
		Name:        optStrPtr(name),
	}, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from update model provider credential")
	}
	return credWriteResultFromGenerated(resp.JSON200), nil
}

// DeleteModelCredential deletes a saved model provider credential.
func (c *DifyClient) DeleteModelCredential(ctx context.Context, provider, credentialID string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.DeleteModelProviderCredentialApiWithResponse(ctx, c.WorkspaceID, provider, credentialID, preservePathSlashes)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}

// DescribeToolProvider returns the saved credentials of a tool provider.
func (c *DifyClient) DescribeToolProvider(ctx context.Context, provider string) (*providerDescribeResponse, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetToolProviderApiWithResponse(ctx, c.WorkspaceID, provider, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from describe tool provider")
	}
	return &providerDescribeResponse{
		Provider:          resp.JSON200.Provider,
		Configured:        resp.JSON200.Configured,
		Credentials:       credRefsFromGenerated(resp.JSON200.Credentials),
		DefaultCredential: credRefFromGenerated(resp.JSON200.DefaultCredential),
	}, nil
}

// CreateToolCredential saves a credential for a tool provider (201).
func (c *DifyClient) CreateToolCredential(ctx context.Context, provider string, credentials map[string]any, name string) (*CredentialWriteResult, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PostToolProviderCredentialsApiWithResponse(ctx, c.WorkspaceID, provider, difyapi.PostToolProviderCredentialsApiJSONRequestBody{
		Credentials: credentials,
		Name:        optStrPtr(name),
	}, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON201 == nil {
		return nil, fmt.Errorf("unexpected empty body from create tool provider credential")
	}
	return credWriteResultFromGenerated(resp.JSON201), nil
}

// UpdateToolCredential replaces a saved tool provider credential (200).
func (c *DifyClient) UpdateToolCredential(ctx context.Context, provider, credentialID string, credentials map[string]any, name string) (*CredentialWriteResult, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PatchToolProviderCredentialApiWithResponse(ctx, c.WorkspaceID, provider, credentialID, difyapi.PatchToolProviderCredentialApiJSONRequestBody{
		Credentials: credentials,
		Name:        optStrPtr(name),
	}, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from update tool provider credential")
	}
	return credWriteResultFromGenerated(resp.JSON200), nil
}

// DeleteToolCredential deletes a saved tool provider credential.
func (c *DifyClient) DeleteToolCredential(ctx context.Context, provider, credentialID string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.DeleteToolProviderCredentialApiWithResponse(ctx, c.WorkspaceID, provider, credentialID, preservePathSlashes)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}

// ---------------------------------------------------------------------------
// Plugin API
// ---------------------------------------------------------------------------

// PluginTaskPlugin is one plugin row inside a plugin task.
type PluginTaskPlugin struct {
	PluginID   string
	Identifier string
	Status     string
	Message    string
}

// PluginTask is the response of GET /plugin-tasks/{task_id}.
type PluginTask struct {
	TaskID  string
	Status  string
	Plugins []PluginTaskPlugin
}

const (
	pluginTaskSuccess = string(difyapi.PluginInstallTaskStatusSuccess)
	pluginTaskFailed  = string(difyapi.PluginInstallTaskStatusFailed)
)

// pluginTask fetches the current state of a plugin install task.
func (c *DifyClient) pluginTask(ctx context.Context, taskID string) (*PluginTask, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetPluginTaskApiWithResponse(ctx, c.WorkspaceID, taskID)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from GET plugin task %s", taskID)
	}
	plugins := make([]PluginTaskPlugin, 0, len(resp.JSON200.Plugins))
	for _, p := range resp.JSON200.Plugins {
		plugins = append(plugins, PluginTaskPlugin{
			PluginID:   p.PluginId,
			Identifier: p.Identifier,
			Status:     string(p.Status),
			Message:    p.Message,
		})
	}
	return &PluginTask{
		TaskID:  resp.JSON200.TaskId,
		Status:  string(resp.JSON200.Status),
		Plugins: plugins,
	}, nil
}

// waitForPluginTask polls a plugin install task until it succeeds or fails.
func (c *DifyClient) waitForPluginTask(ctx context.Context, taskID string) error {
	deadline := time.Now().Add(c.pluginPollTimeout)
	for {
		task, err := c.pluginTask(ctx, taskID)
		if err != nil {
			return fmt.Errorf("failed to check plugin install task: %w", err)
		}

		switch task.Status {
		case pluginTaskSuccess:
			return nil
		case pluginTaskFailed:
			messages := make([]string, 0, len(task.Plugins))
			for _, p := range task.Plugins {
				if p.Message != "" {
					messages = append(messages, p.Message)
				}
			}
			if len(messages) == 0 {
				messages = append(messages, "unknown error")
			}
			return fmt.Errorf("plugin install task %s failed: %s", taskID, strings.Join(messages, "; "))
		}

		if !time.Now().Before(deadline) {
			return fmt.Errorf("plugin install task %s did not finish within %s", taskID, c.pluginPollTimeout)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.pluginPollInterval):
		}
	}
}

// InstallPlugin starts a marketplace plugin install and waits for the task to
// finish when the server reports the install is still in flight.
func (c *DifyClient) InstallPlugin(ctx context.Context, identifier string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.PostPluginInstallApiWithResponse(ctx, c.WorkspaceID, difyapi.PostPluginInstallApiJSONRequestBody{
		Identifiers: []string{identifier},
	})
	if err != nil {
		return err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return fmt.Errorf("unexpected empty body from install plugin")
	}

	if resp.JSON200.AllInstalled {
		return nil
	}
	return c.waitForPluginTask(ctx, resp.JSON200.TaskId)
}

// PluginInfo is one installed plugin row.
type PluginInfo struct {
	PluginID   string
	Identifier string
	Version    string
	Category   string
	Source     string
}

// ListPlugins lists plugins installed in the workspace.
func (c *DifyClient) ListPlugins(ctx context.Context) ([]PluginInfo, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetPluginsApiWithResponse(ctx, c.WorkspaceID, nil)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, nil
	}
	out := make([]PluginInfo, 0, len(resp.JSON200.Data))
	for _, p := range resp.JSON200.Data {
		out = append(out, PluginInfo{
			PluginID:   p.PluginId,
			Identifier: p.Identifier,
			Version:    p.Version,
			Category:   p.Category,
			Source:     p.Source,
		})
	}
	return out, nil
}

// UninstallPlugin uninstalls a plugin by plugin_id (e.g. langgenius/openai).
// plugin_id is a <path:plugin_id> route segment and is interpolated unescaped.
func (c *DifyClient) UninstallPlugin(ctx context.Context, pluginID string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.DeletePluginApiWithResponse(ctx, c.WorkspaceID, pluginID, preservePathSlashes)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}

// ---------------------------------------------------------------------------
// Models API (data source)
// ---------------------------------------------------------------------------

// ModelInfo is one model row of GET /workspaces/{ws}/models.
type ModelInfo struct {
	Provider  string
	Model     string
	ModelType string
	Status    string
}

// ListModels returns every model in the workspace, following pagination.
// provider and modelType are optional filters; empty means no filter.
func (c *DifyClient) ListModels(ctx context.Context, provider, modelType string) ([]ModelInfo, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	var all []ModelInfo
	limit := 100
	for page := 1; ; page++ {
		p := page
		params := &difyapi.GetModelsApiParams{
			Page:     &p,
			Limit:    &limit,
			Provider: optStrPtr(provider),
		}
		if modelType != "" {
			mt := difyapi.GetModelsApiParamsModelType(modelType)
			params.ModelType = &mt
		}

		resp, err := api.GetModelsApiWithResponse(ctx, c.WorkspaceID, params)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return all, nil
		}
		for _, m := range resp.JSON200.Data {
			all = append(all, ModelInfo{
				Provider:  m.Provider,
				Model:     m.Model,
				ModelType: m.ModelType,
				Status:    m.Status,
			})
		}
		if !resp.JSON200.HasMore {
			return all, nil
		}
	}
}

// ---------------------------------------------------------------------------
// App publish and Service API
// ---------------------------------------------------------------------------

// PublishResult is the response of POST /apps/{app_id}:publish.
type PublishResult struct {
	VersionID string
	CreatedAt int64
	Warning   *string
}

// PublishApp publishes the app's current draft as a new version and makes the
// app use it. markedName/markedComment optionally name the version.
func (c *DifyClient) PublishApp(ctx context.Context, appID, markedName, markedComment string) (*PublishResult, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	mn := markedName
	mc := markedComment
	resp, err := api.PostAppPublishApiWithResponse(ctx, appID, difyapi.PostAppPublishApiJSONRequestBody{
		MarkedName:    &mn,
		MarkedComment: &mc,
	})
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from publish app")
	}
	return &PublishResult{
		VersionID: resp.JSON200.VersionId,
		CreatedAt: int64(resp.JSON200.CreatedAt),
		Warning:   resp.JSON200.Warning,
	}, nil
}

// ServiceAPI is the response of the service-api describe/set endpoints
// (GET/PATCH /apps/{app_id}/service-api or /service-api/agent).
type ServiceAPI struct {
	Enabled bool
	BaseURL string
}

// GetServiceAPI reads whether the app's Service API is enabled.
func (c *DifyClient) GetServiceAPI(ctx context.Context, appID string, agent bool) (*ServiceAPI, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	if agent {
		resp, err := api.GetAgentServiceApiApiWithResponse(ctx, appID)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return nil, fmt.Errorf("unexpected empty body from GET agent service-api")
		}
		return &ServiceAPI{Enabled: resp.JSON200.Enabled, BaseURL: resp.JSON200.BaseUrl}, nil
	}

	resp, err := api.GetServiceApiApiWithResponse(ctx, appID)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from GET service-api")
	}
	return &ServiceAPI{Enabled: resp.JSON200.Enabled, BaseURL: resp.JSON200.BaseUrl}, nil
}

// SetServiceAPI turns the app's Service API on or off.
func (c *DifyClient) SetServiceAPI(ctx context.Context, appID string, agent, enabled bool) (*ServiceAPI, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	patch := difyapi.ServiceApiPatch{Enabled: enabled}
	if agent {
		resp, err := api.PatchAgentServiceApiApiWithResponse(ctx, appID, patch)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return nil, fmt.Errorf("unexpected empty body from PATCH agent service-api")
		}
		return &ServiceAPI{Enabled: resp.JSON200.Enabled, BaseURL: resp.JSON200.BaseUrl}, nil
	}

	resp, err := api.PatchServiceApiApiWithResponse(ctx, appID, patch)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from PATCH service-api")
	}
	return &ServiceAPI{Enabled: resp.JSON200.Enabled, BaseURL: resp.JSON200.BaseUrl}, nil
}

// ActivateModelProviderCredential makes a saved model provider credential the
// active one (POST {provider}/credentials/{credential_id}:activate).
func (c *DifyClient) ActivateModelProviderCredential(ctx context.Context, provider, credentialID string) (*CredentialWriteResult, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PostModelProviderCredentialActivateApiWithResponse(ctx, c.WorkspaceID, provider, credentialID, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from activate model provider credential")
	}
	return credWriteResultFromGenerated(resp.JSON200), nil
}

// ---------------------------------------------------------------------------
// Custom-model credentials (model-providers/{provider}/models/credentials)
// ---------------------------------------------------------------------------

// CreateModelScopedCredential saves a credential for one model of a provider
// (201). The first credential of a model not yet set up becomes its active one.
func (c *DifyClient) CreateModelScopedCredential(ctx context.Context, provider, model, modelType string, credentials map[string]any, name string) (*CredentialWriteResult, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PostModelCredentialsApiWithResponse(ctx, c.WorkspaceID, provider, difyapi.PostModelCredentialsApiJSONRequestBody{
		Model:       model,
		ModelType:   difyapi.ModelType(modelType),
		Credentials: credentials,
		Name:        optStrPtr(name),
	}, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON201 == nil {
		return nil, fmt.Errorf("unexpected empty body from create model credential")
	}
	return credWriteResultFromGenerated(resp.JSON201), nil
}

// UpdateModelScopedCredential replaces a saved credential of one model (200).
func (c *DifyClient) UpdateModelScopedCredential(ctx context.Context, provider, model, modelType, credentialID string, credentials map[string]any, name string) (*CredentialWriteResult, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PatchModelCredentialApiWithResponse(ctx, c.WorkspaceID, provider, credentialID, difyapi.PatchModelCredentialApiJSONRequestBody{
		Model:       model,
		ModelType:   difyapi.ModelType(modelType),
		Credentials: credentials,
		Name:        optStrPtr(name),
	}, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from update model credential")
	}
	return credWriteResultFromGenerated(resp.JSON200), nil
}

// DeleteModelScopedCredential deletes a saved credential of one model;
// model and model_type travel as required query parameters.
func (c *DifyClient) DeleteModelScopedCredential(ctx context.Context, provider, model, modelType, credentialID string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.DeleteModelCredentialApiWithResponse(ctx, c.WorkspaceID, provider, credentialID, &difyapi.DeleteModelCredentialApiParams{
		Model:     model,
		ModelType: difyapi.DeleteModelCredentialApiParamsModelType(modelType),
	}, preservePathSlashes)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}

// ActivateModelScopedCredential makes a saved credential the active one for
// one model (POST {provider}/models/credentials/{credential_id}:activate).
func (c *DifyClient) ActivateModelScopedCredential(ctx context.Context, provider, model, modelType, credentialID string) (*CredentialWriteResult, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PostModelCredentialActivateApiWithResponse(ctx, c.WorkspaceID, provider, credentialID, difyapi.PostModelCredentialActivateApiJSONRequestBody{
		Model:     model,
		ModelType: difyapi.ModelType(modelType),
	}, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from activate model credential")
	}
	return credWriteResultFromGenerated(resp.JSON200), nil
}

// ---------------------------------------------------------------------------
// Default models (workspaces/{ws}/default-models/{model_type})
// ---------------------------------------------------------------------------

// DefaultModel is the response of the default-model describe/set endpoints.
type DefaultModel = difyapi.DefaultModelResponse

// GetDefaultModel reads the workspace's default model of one model type;
// Provider and Model are nil while no default is set.
func (c *DifyClient) GetDefaultModel(ctx context.Context, modelType string) (*DefaultModel, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetDefaultModelApiWithResponse(ctx, c.WorkspaceID, modelType)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from GET default model")
	}
	return resp.JSON200, nil
}

// SetDefaultModel sets the workspace's default model of one model type.
func (c *DifyClient) SetDefaultModel(ctx context.Context, modelType, provider, model string) (*DefaultModel, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.PutDefaultModelApiWithResponse(ctx, c.WorkspaceID, modelType, difyapi.PutDefaultModelApiJSONRequestBody{
		Provider: provider,
		Model:    model,
	})
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from PUT default model")
	}
	return resp.JSON200, nil
}

// ---------------------------------------------------------------------------
// Model settings (model-providers/{provider}/models/settings)
// ---------------------------------------------------------------------------

// LoadBalancingEntry is one stored load-balancing entry of a model.
type LoadBalancingEntry struct {
	ID           string
	Name         string
	CredentialID *string
	Enabled      bool
	Inherit      bool
}

// ModelSettings is the response of the model-settings describe/set endpoints.
type ModelSettings struct {
	Model         string
	ModelType     string
	ConfigFrom    string
	Enabled       bool
	LoadBalancing struct {
		Enabled bool
		Entries []LoadBalancingEntry
	}
}

// LoadBalancingEntryRequest is one desired load-balancing entry; a nil
// CredentialID names the entry that reuses the active credential.
type LoadBalancingEntryRequest struct {
	CredentialID *string
	Enabled      bool
}

func modelSettingsFromGenerated(r *difyapi.ModelSettingsResponse) *ModelSettings {
	out := &ModelSettings{
		Model:      r.Model,
		ModelType:  string(r.ModelType),
		ConfigFrom: string(r.ConfigFrom),
		Enabled:    r.Enabled,
	}
	out.LoadBalancing.Enabled = r.LoadBalancing.Enabled
	out.LoadBalancing.Entries = make([]LoadBalancingEntry, 0, len(r.LoadBalancing.Entries))
	for _, e := range r.LoadBalancing.Entries {
		out.LoadBalancing.Entries = append(out.LoadBalancing.Entries, LoadBalancingEntry{
			ID:           e.Id,
			Name:         e.Name,
			CredentialID: e.CredentialId,
			Enabled:      e.Enabled,
			Inherit:      e.Inherit,
		})
	}
	return out
}

// GetModelSettings reads a model's enablement and load-balancing settings.
// configFrom selects which credential table the entries reference
// ("predefined-model" or "custom-model").
func (c *DifyClient) GetModelSettings(ctx context.Context, provider, model, modelType, configFrom string) (*ModelSettings, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetModelSettingsApiWithResponse(ctx, c.WorkspaceID, provider, &difyapi.GetModelSettingsApiParams{
		Model:      model,
		ModelType:  difyapi.GetModelSettingsApiParamsModelType(modelType),
		ConfigFrom: difyapi.GetModelSettingsApiParamsConfigFrom(configFrom),
	}, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from GET model settings")
	}
	return modelSettingsFromGenerated(resp.JSON200), nil
}

// SetModelSettings replaces a model's enablement and load-balancing settings;
// entries are declarative — stored entries not listed are deleted.
func (c *DifyClient) SetModelSettings(ctx context.Context, provider, model, modelType, configFrom string, enabled, lbEnabled bool, entries []LoadBalancingEntryRequest) (*ModelSettings, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	genEntries := make([]difyapi.LoadBalancingEntryPayload, 0, len(entries))
	for _, e := range entries {
		genEntries = append(genEntries, difyapi.LoadBalancingEntryPayload{
			CredentialId: e.CredentialID,
			Enabled:      e.Enabled,
		})
	}

	resp, err := api.PutModelSettingsApiWithResponse(ctx, c.WorkspaceID, provider, difyapi.PutModelSettingsApiJSONRequestBody{
		Model:      model,
		ModelType:  difyapi.ModelType(modelType),
		ConfigFrom: difyapi.ModelConfigFrom(configFrom),
		Enabled:    enabled,
		LoadBalancing: difyapi.LoadBalancingPayload{
			Enabled: lbEnabled,
			Entries: genEntries,
		},
	}, preservePathSlashes)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from PUT model settings")
	}
	return modelSettingsFromGenerated(resp.JSON200), nil
}
