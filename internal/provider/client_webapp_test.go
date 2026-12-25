// Copyright Dify Corp. 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestClientAppWebAppWorkflowAndChat(t *testing.T) {
	var seenMethods []string
	var lastPatch map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/openapi/v1/_version" {
			w.Header().Set("X-Dify-Catalog", "fp-webapp")
			w.WriteHeader(http.StatusOK)
			return
		}
		seenMethods = append(seenMethods, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/openapi/v1/apps/app-wf/webapp/workflow":
			_, _ = w.Write([]byte(`{
				"enabled": true,
				"app_base_url": "https://dify.example.com",
				"access_token": "tok-wf",
				"url": "https://dify.example.com/workflow/tok-wf",
				"title": "My Workflow",
				"description": "Runs daily",
				"default_language": "en-US",
				"show_workflow_steps": true
			}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/openapi/v1/apps/app-wf/webapp/workflow":
			if err := json.NewDecoder(r.Body).Decode(&lastPatch); err != nil {
				t.Fatalf("decode patch: %v", err)
			}
			_, _ = w.Write([]byte(`{
				"enabled": false,
				"app_base_url": "https://dify.example.com",
				"access_token": "tok-wf",
				"url": "https://dify.example.com/workflow/tok-wf",
				"title": "Updated Workflow",
				"default_language": "en-US",
				"show_workflow_steps": false
			}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/openapi/v1/apps/app-ac/webapp/advanced-chat":
			if err := json.NewDecoder(r.Body).Decode(&lastPatch); err != nil {
				t.Fatalf("decode patch: %v", err)
			}
			_, _ = w.Write([]byte(`{
				"enabled": true,
				"app_base_url": "https://dify.example.com",
				"access_token": "tok-ac",
				"url": "https://dify.example.com/chat/tok-ac",
				"title": "Support Bot",
				"chat_color_theme": "#1C64F2",
				"chat_color_theme_inverted": true,
				"input_placeholder": "Ask me anything",
				"show_workflow_steps": false,
				"use_icon_as_answer_icon": true
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewDifyClient(srv.URL, "pat-test", "ws-1")
	ctx := context.Background()

	got, err := client.GetAppWebApp(ctx, "app-wf", "workflow")
	if err != nil {
		t.Fatalf("GetAppWebApp failed: %v", err)
	}
	if !got.Enabled || derefStr(got.Title) != "My Workflow" || derefStr(got.URL) != "https://dify.example.com/workflow/tok-wf" {
		t.Fatalf("unexpected GetAppWebApp response: %+v", got)
	}
	if got.ShowWorkflowSteps == nil || !*got.ShowWorkflowSteps {
		t.Fatalf("expected show_workflow_steps=true, got %v", got.ShowWorkflowSteps)
	}

	disabled := false
	title := "Updated Workflow"
	updated, err := client.UpdateAppWebApp(ctx, "app-wf", "workflow", AppWebAppPatch{
		Enabled:           &disabled,
		Title:             &title,
		ShowWorkflowSteps: &disabled,
	})
	if err != nil {
		t.Fatalf("UpdateAppWebApp(workflow) failed: %v", err)
	}
	if updated.Enabled || derefStr(updated.Title) != "Updated Workflow" {
		t.Fatalf("unexpected UpdateAppWebApp response: %+v", updated)
	}
	if lastPatch["title"] != "Updated Workflow" || lastPatch["enabled"] != false {
		t.Fatalf("unexpected workflow patch body: %#v", lastPatch)
	}

	color := "#1C64F2"
	inverted := true
	placeholder := "Ask me anything"
	acUpdated, err := client.UpdateAppWebApp(ctx, "app-ac", "advanced-chat", AppWebAppPatch{
		ChatColorTheme:         &color,
		ChatColorThemeInverted: &inverted,
		InputPlaceholder:       &placeholder,
	})
	if err != nil {
		t.Fatalf("UpdateAppWebApp(advanced-chat) failed: %v", err)
	}
	if derefStr(acUpdated.ChatColorTheme) != "#1C64F2" || derefStr(acUpdated.InputPlaceholder) != "Ask me anything" {
		t.Fatalf("unexpected advanced-chat response: %+v", acUpdated)
	}

	if _, err := client.GetAppWebApp(ctx, "app-x", "unknown"); err == nil {
		t.Fatalf("expected error for unsupported mode")
	}
	if len(seenMethods) != 3 {
		t.Fatalf("expected 3 webapp requests, got %v", seenMethods)
	}
}

func TestValidateWebAppModeAttrs(t *testing.T) {
	chatModel := &AppWebAppResourceModel{
		ChatColorTheme: types.StringValue("#1C64F2"),
	}
	if err := validateWebAppModeAttrs("workflow", chatModel); err == nil || !strings.Contains(err.Error(), "chat_color_theme") {
		t.Fatalf("expected chat_color_theme error for workflow mode, got %v", err)
	}
	if err := validateWebAppModeAttrs("advanced-chat", chatModel); err != nil {
		t.Fatalf("expected chat_color_theme allowed for advanced-chat, got %v", err)
	}

	stepsModel := &AppWebAppResourceModel{
		ShowWorkflowSteps: types.BoolValue(true),
	}
	if err := validateWebAppModeAttrs("completion", stepsModel); err == nil || !strings.Contains(err.Error(), "show_workflow_steps") {
		t.Fatalf("expected show_workflow_steps error for completion mode, got %v", err)
	}
	if err := validateWebAppModeAttrs("workflow", stepsModel); err != nil {
		t.Fatalf("expected show_workflow_steps allowed for workflow, got %v", err)
	}
}

func TestClientListWorkspacesPagination(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/openapi/v1/_version" {
			w.Header().Set("X-Dify-Catalog", "fp-ws")
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.URL.Path != "/openapi/v1/workspaces" {
			http.NotFound(w, r)
			return
		}
		switch r.URL.Query().Get("page") {
		case "1":
			_, _ = w.Write([]byte(`{
				"data": [{"id": "ws-1", "name": "Primary", "role": "owner", "status": "normal"}],
				"page": 1, "limit": 100, "total": 2, "has_more": true
			}`))
		case "2":
			_, _ = w.Write([]byte(`{
				"data": [{"id": "ws-2", "name": "Staging", "role": "admin", "status": "normal"}],
				"page": 2, "limit": 100, "total": 2, "has_more": false
			}`))
		default:
			t.Fatalf("unexpected page %q", r.URL.Query().Get("page"))
		}
	}))
	defer srv.Close()

	client := NewDifyClient(srv.URL, "pat-test", "ws-1")
	items, err := client.ListWorkspaces(context.Background())
	if err != nil {
		t.Fatalf("ListWorkspaces failed: %v", err)
	}
	if len(items) != 2 || items[0].Id != "ws-1" || items[1].Id != "ws-2" {
		t.Fatalf("unexpected workspaces: %+v", items)
	}
}

func TestClientListMarketplacePlugins(t *testing.T) {
	var seenQuery, seenCategory, seenPage, seenLimit string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/openapi/v1/_version" {
			w.Header().Set("X-Dify-Catalog", "fp-mp")
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.URL.Path != "/openapi/v1/workspaces/ws-1/marketplace/plugins" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		seenQuery = q.Get("query")
		seenCategory = q.Get("category")
		seenPage = q.Get("page")
		seenLimit = q.Get("limit")
		_, _ = w.Write([]byte(`{
			"data": [{
				"identifier": "langgenius/openai:0.3.8@abc123",
				"plugin_id": "langgenius/openai",
				"version": "0.3.8",
				"category": "model",
				"label": "OpenAI",
				"brief": "OpenAI models",
				"authorized_category": "langgenius",
				"install_count": 42000,
				"installed": true,
				"installed_version": "0.3.8"
			}],
			"page": 1, "limit": 5, "total": 1, "has_more": false
		}`))
	}))
	defer srv.Close()

	client := NewDifyClient(srv.URL, "pat-test", "ws-1")
	resp, err := client.ListMarketplacePlugins(context.Background(), "openai", "model", 1, 5)
	if err != nil {
		t.Fatalf("ListMarketplacePlugins failed: %v", err)
	}
	if seenQuery != "openai" || seenCategory != "model" || seenPage != "1" || seenLimit != "5" {
		t.Fatalf("unexpected query params: query=%q category=%q page=%q limit=%q", seenQuery, seenCategory, seenPage, seenLimit)
	}
	if resp.Total != 1 || len(resp.Data) != 1 || resp.Data[0].Identifier != "langgenius/openai:0.3.8@abc123" {
		t.Fatalf("unexpected marketplace response: %+v", resp)
	}
}
