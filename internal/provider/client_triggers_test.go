// Copyright Dify Corp. 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientTriggerProvidersAndSubscriptionsCRUD(t *testing.T) {
	const providerID = "langgenius/lark_trigger/lark_trigger"

	var lastCreate map[string]any
	var lastPatch map[string]any
	deleted := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/openapi/v1/_version" {
			w.Header().Set("X-Dify-Catalog", "fp-1")
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/openapi/v1/workspaces/ws-1/trigger-providers":
			if r.URL.Query().Get("page") == "1" {
				_, _ = w.Write([]byte(`{"has_more":true,"page":1,"limit":100,"total":2,"data":[{"provider":"` + providerID + `","label":"Lark Trigger","description":"Lark events","plugin_id":"langgenius/lark_trigger","plugin_unique_identifier":"langgenius/lark_trigger:0.1.0@abc","supported_creation_methods":["manual"],"event_count":3}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"has_more":false,"page":2,"limit":100,"total":2,"data":[{"provider":"langgenius/zendesk_trigger/zendesk_trigger","label":"Zendesk Trigger","description":"Zendesk events","supported_creation_methods":["manual","apikey"],"event_count":5}]}`))

		case r.Method == http.MethodGet && r.URL.Path == "/openapi/v1/workspaces/ws-1/trigger-providers/"+providerID:
			_, _ = w.Write([]byte(`{"provider":"` + providerID + `","label":"Lark Trigger","description":"Lark events","plugin_id":"langgenius/lark_trigger","supported_creation_methods":["manual"],"events":[{"name":"message_received","label":"Message Received","description":"Triggered on message"}],"subscriptions":[{"id":"sub-1","name":"CE Bot","provider":"` + providerID + `","endpoint":"https://dify.local/triggers/plugin/ep-1","credential_type":"unauthorized","workflows_in_use":1}]}`))

		case r.Method == http.MethodPost && r.URL.Path == "/openapi/v1/workspaces/ws-1/trigger-providers/"+providerID+"/subscriptions":
			if err := json.NewDecoder(r.Body).Decode(&lastCreate); err != nil {
				t.Errorf("decoding POST body: %v", err)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"sub-1","name":"CE Bot","provider":"` + providerID + `","endpoint":"https://dify.local/triggers/plugin/ep-1","credential_type":"unauthorized","properties":{"lark_app_id":"cli_123","lark_app_secret":"***"},"workflows_in_use":0}`))

		case r.Method == http.MethodGet && r.URL.Path == "/openapi/v1/workspaces/ws-1/trigger-providers/"+providerID+"/subscriptions":
			_, _ = w.Write([]byte(`{"has_more":false,"page":1,"limit":100,"total":1,"data":[{"id":"sub-1","name":"CE Bot","provider":"` + providerID + `","endpoint":"https://dify.local/triggers/plugin/ep-1","credential_type":"unauthorized","workflows_in_use":0}]}`))

		case r.Method == http.MethodGet && r.URL.Path == "/openapi/v1/workspaces/ws-1/trigger-providers/"+providerID+"/subscriptions/sub-1":
			if deleted {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":"trigger_subscription_not_found","message":"not found"}`))
				return
			}
			_, _ = w.Write([]byte(`{"id":"sub-1","name":"CE Bot v2","provider":"` + providerID + `","endpoint":"https://dify.local/triggers/plugin/ep-1","credential_type":"unauthorized","workflows_in_use":2}`))

		case r.Method == http.MethodPatch && r.URL.Path == "/openapi/v1/workspaces/ws-1/trigger-providers/"+providerID+"/subscriptions/sub-1":
			if err := json.NewDecoder(r.Body).Decode(&lastPatch); err != nil {
				t.Errorf("decoding PATCH body: %v", err)
			}
			_, _ = w.Write([]byte(`{"id":"sub-1","name":"CE Bot v2","provider":"` + providerID + `","endpoint":"https://dify.local/triggers/plugin/ep-1","credential_type":"unauthorized","workflows_in_use":2}`))

		case r.Method == http.MethodDelete && r.URL.Path == "/openapi/v1/workspaces/ws-1/trigger-providers/"+providerID+"/subscriptions/sub-1":
			deleted = true
			_, _ = w.Write([]byte(`{"result":"success"}`))

		default:
			t.Errorf("unexpected request: %s %s (rawPath=%q)", r.Method, r.URL.Path, r.URL.RawPath)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewDifyClient(srv.URL, "pat-test", "ws-1")
	ctx := context.Background()

	providers, err := client.ListTriggerProviders(ctx)
	if err != nil {
		t.Fatalf("ListTriggerProviders failed: %v", err)
	}
	if len(providers) != 2 || providers[0].Provider != providerID || providers[0].EventCount != 3 {
		t.Fatalf("unexpected providers: %+v", providers)
	}

	detail, err := client.DescribeTriggerProvider(ctx, providerID)
	if err != nil {
		t.Fatalf("DescribeTriggerProvider failed: %v", err)
	}
	if detail.Provider != providerID || len(detail.Events) != 1 || len(detail.Subscriptions) != 1 {
		t.Fatalf("unexpected detail: %+v", detail)
	}

	verify := true
	created, err := client.CreateTriggerSubscription(ctx, providerID, TriggerSubscriptionCreateRequest{
		Name:           "CE Bot",
		CredentialType: "unauthorized",
		Properties:     map[string]any{"lark_app_id": "cli_123", "lark_app_secret": "sec_456"},
		Verify:         &verify,
	})
	if err != nil {
		t.Fatalf("CreateTriggerSubscription failed: %v", err)
	}
	if created.ID != "sub-1" || created.Endpoint != "https://dify.local/triggers/plugin/ep-1" {
		t.Fatalf("unexpected created subscription: %+v", created)
	}
	if lastCreate["name"] != "CE Bot" || lastCreate["credential_type"] != "unauthorized" {
		t.Fatalf("unexpected POST payload: %+v", lastCreate)
	}

	subs, err := client.ListTriggerSubscriptions(ctx, providerID)
	if err != nil {
		t.Fatalf("ListTriggerSubscriptions failed: %v", err)
	}
	if len(subs) != 1 || subs[0].ID != "sub-1" {
		t.Fatalf("unexpected subscriptions: %+v", subs)
	}

	newName := "CE Bot v2"
	updated, err := client.UpdateTriggerSubscription(ctx, providerID, "sub-1", TriggerSubscriptionUpdateRequest{
		Name:       &newName,
		Properties: map[string]any{"lark_verification_token": "tok_new"},
	})
	if err != nil {
		t.Fatalf("UpdateTriggerSubscription failed: %v", err)
	}
	if updated.Name != "CE Bot v2" || updated.WorkflowsInUse != 2 {
		t.Fatalf("unexpected updated subscription: %+v", updated)
	}
	if lastPatch["name"] != "CE Bot v2" {
		t.Fatalf("unexpected PATCH payload: %+v", lastPatch)
	}
	if _, hasCreds := lastPatch["credentials"]; hasCreds {
		t.Fatalf("expected omitted credentials in PATCH, got: %+v", lastPatch)
	}

	got, err := client.GetTriggerSubscription(ctx, providerID, "sub-1")
	if err != nil {
		t.Fatalf("GetTriggerSubscription failed: %v", err)
	}
	if got.Name != "CE Bot v2" {
		t.Fatalf("unexpected fetched subscription: %+v", got)
	}

	if err := client.DeleteTriggerSubscription(ctx, providerID, "sub-1"); err != nil {
		t.Fatalf("DeleteTriggerSubscription failed: %v", err)
	}
	if _, err := client.GetTriggerSubscription(ctx, providerID, "sub-1"); !isNotFound(err) {
		t.Fatalf("expected isNotFound after delete, got: %v", err)
	}
}
