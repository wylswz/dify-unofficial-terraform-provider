// Copyright Dify Corp. 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

func TestClientGetWorkspace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/openapi/v1/_version" {
			w.Header().Set("X-Dify-Catalog", "fp-1")
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != "/openapi/v1/workspaces/ws-123" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ws-123","name":"My Workspace","role":"owner","status":"normal","created_at":"2026-01-01T00:00:00Z"}`))
	}))
	defer srv.Close()

	client := NewDifyClient(srv.URL, "pat-test", "ws-123")
	ws, err := client.GetWorkspace(context.Background(), "")
	if err != nil {
		t.Fatalf("GetWorkspace failed: %v", err)
	}
	if ws.Id != "ws-123" || ws.Name != "My Workspace" || ws.Role != "owner" || ws.Status != "normal" {
		t.Fatalf("unexpected workspace: %+v", ws)
	}
	if ws.CreatedAt == nil || *ws.CreatedAt != "2026-01-01T00:00:00Z" {
		t.Fatalf("unexpected created_at: %v", ws.CreatedAt)
	}
}

func TestClientListAppsFilteredPagination(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/openapi/v1/_version" {
			w.Header().Set("X-Dify-Catalog", "fp-1")
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != "/openapi/v1/apps" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		q := r.URL.Query()
		if q.Get("workspace_id") != "ws-1" || q.Get("mode") != "workflow" || q.Get("name") != "demo" {
			t.Errorf("unexpected query: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		if q.Get("page") == "1" {
			_, _ = w.Write([]byte(`{"has_more":true,"data":[{"id":"a1","name":"demo-1","mode":"workflow"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"has_more":false,"data":[{"id":"a2","name":"demo-2","mode":"workflow"}]}`))
	}))
	defer srv.Close()

	client := NewDifyClient(srv.URL, "pat-test", "ws-1")
	apps, err := client.ListAppsFiltered(context.Background(), "workflow", "demo")
	if err != nil {
		t.Fatalf("ListAppsFiltered failed: %v", err)
	}
	if len(apps) != 2 || apps[0].ID != "a1" || apps[1].ID != "a2" {
		t.Fatalf("unexpected apps: %+v", apps)
	}
}

func TestClientListDatasetsWithQuery(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/openapi/v1/_version" {
			w.Header().Set("X-Dify-Catalog", "fp-1")
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != "/openapi/v1/workspaces/ws-1/datasets" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Query().Get("query") != "kb" {
			t.Errorf("expected query=kb, got %q", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"has_more":false,"data":[{"id":"ds-1","name":"kb-alpha","indexing_technique":"economy","permission":"only_me","provider":"vendor"}]}`))
	}))
	defer srv.Close()

	client := NewDifyClient(srv.URL, "pat-test", "ws-1")
	datasets, err := client.ListDatasets(context.Background(), "kb")
	if err != nil {
		t.Fatalf("ListDatasets failed: %v", err)
	}
	if len(datasets) != 1 || datasets[0].ID != "ds-1" || datasets[0].Name != "kb-alpha" {
		t.Fatalf("unexpected datasets: %+v", datasets)
	}
}

func TestClientAppEnvVariablesCRUD(t *testing.T) {
	var lastPut map[string]any
	deleted := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/openapi/v1/_version" {
			w.Header().Set("X-Dify-Catalog", "fp-1")
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/openapi/v1/apps/app-1/env/env-1":
			if err := json.NewDecoder(r.Body).Decode(&lastPut); err != nil {
				t.Errorf("decoding PUT body: %v", err)
			}
			_, _ = w.Write([]byte(`{"result":"success"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/openapi/v1/apps/app-1/env":
			_, _ = w.Write([]byte(`{"data":[{"id":"env-1","name":"MAX_RETRIES","value_type":"number","value":3,"description":"retry limit"}]}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/openapi/v1/apps/app-1/env/env-1":
			deleted = true
			_, _ = w.Write([]byte(`{"result":"success"}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewDifyClient(srv.URL, "pat-test", "ws-1")
	ctx := context.Background()

	if err := client.SetAppEnvVariable(ctx, "app-1", "env-1", AppEnvVariableSetRequest{
		Name:        "MAX_RETRIES",
		ValueType:   "number",
		Value:       int64(3),
		Description: "retry limit",
	}); err != nil {
		t.Fatalf("SetAppEnvVariable failed: %v", err)
	}
	if lastPut["name"] != "MAX_RETRIES" || lastPut["value_type"] != "number" || lastPut["value"] != float64(3) {
		t.Fatalf("unexpected PUT payload: %+v", lastPut)
	}

	vars, err := client.ListAppEnvVariables(ctx, "app-1")
	if err != nil {
		t.Fatalf("ListAppEnvVariables failed: %v", err)
	}
	if len(vars) != 1 || vars[0].ID != "env-1" || formatEnvValue(vars[0].Value) != "3" {
		t.Fatalf("unexpected env vars: %+v", vars)
	}

	if err := client.DeleteAppEnvVariable(ctx, "app-1", "env-1"); err != nil {
		t.Fatalf("DeleteAppEnvVariable failed: %v", err)
	}
	if !deleted {
		t.Fatal("expected DELETE call to be executed")
	}
}

func TestEnvVariableHelpers(t *testing.T) {
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	id, err := newUUIDv4()
	if err != nil {
		t.Fatalf("newUUIDv4 failed: %v", err)
	}
	if !uuidRe.MatchString(id) {
		t.Fatalf("invalid UUID v4: %q", id)
	}

	if v, err := parseEnvNumberValue("42"); err != nil || v != int64(42) {
		t.Fatalf("parseEnvNumberValue(42) = (%#v, %v)", v, err)
	}
	if v, err := parseEnvNumberValue("3.14"); err != nil || v != float64(3.14) {
		t.Fatalf("parseEnvNumberValue(3.14) = (%#v, %v)", v, err)
	}
	for _, bad := range []string{"", "abc", "NaN", "Inf"} {
		if _, err := parseEnvNumberValue(bad); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}
