// Copyright Dify Corp. 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestAccTriggerSubscription exercises dify_trigger_providers,
// dify_trigger_provider, and dify_trigger_subscription (create, read, no-op
// plan with masked secrets, in-place update, and destroy) against a live Dify
// stack with at least one trigger plugin installed.
//
// Gated behind TF_ACC=1. Set DIFY_ACC_TRIGGER_PROVIDER (e.g.
// `langgenius/zendesk_trigger/zendesk_trigger`) or let the test pick the first
// installed trigger provider that supports manual creation. Optional
// DIFY_ACC_TRIGGER_PROPERTIES_JSON overrides the properties map.
func TestAccTriggerSubscription(t *testing.T) {
	host, token := accEnv(t)

	ctx := context.Background()
	wsClient := NewDifyClient(host, token, "")
	wsID, err := resolveWorkspaceID(ctx, wsClient, os.Getenv("DIFY_WORKSPACE_ID"))
	if err != nil || wsID == "" {
		t.Fatalf("resolveWorkspaceID failed: id=%q err=%v", wsID, err)
	}
	client := NewDifyClient(host, token, wsID)

	providerName := os.Getenv("DIFY_ACC_TRIGGER_PROVIDER")
	if providerName == "" {
		providers, err := client.ListTriggerProviders(ctx)
		if err != nil {
			t.Fatalf("ListTriggerProviders failed: %v", err)
		}
		for _, p := range providers {
			if slices.ContainsFunc(p.SupportedCreationMethods, func(m string) bool {
				return strings.EqualFold(m, "manual")
			}) {
				providerName = p.Provider
				break
			}
		}
		if providerName == "" {
			t.Skip("no installed trigger provider supporting manual creation; set DIFY_ACC_TRIGGER_PROVIDER or install a trigger plugin")
		}
	}

	propsJSON := os.Getenv("DIFY_ACC_TRIGGER_PROPERTIES_JSON")
	if propsJSON == "" {
		propsJSON = `{}`
	}
	updatedPropsJSON := os.Getenv("DIFY_ACC_TRIGGER_UPDATED_PROPERTIES_JSON")
	if updatedPropsJSON == "" {
		updatedPropsJSON = propsJSON
	}

	cliConfig, scratch := buildProviderMirror(t)
	env := terraformEnv(cliConfig)

	suffix := time.Now().UnixNano()
	subName := fmt.Sprintf("tfacc-trigger-sub-%d", suffix)
	updatedSubName := fmt.Sprintf("tfacc-trigger-sub-updated-%d", suffix)

	dir := filepath.Join(scratch, "trigger_subscription")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	copyAccScenario(t, "trigger_subscription", dir)

	baseVars := []string{
		"-var=provider_name=" + providerName,
		"-var=subscription_name=" + subName,
		"-var=properties=" + propsJSON,
	}

	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		//nolint:errcheck // best-effort cleanup; failure is reported by the run.
		runTerraform(cleanCtx, dir, env, append([]string{"destroy", "-auto-approve", "-input=false"}, baseVars...)...)
	})

	mustTF(t, ctx, dir, env, "init", "-input=false")
	mustTF(t, ctx, dir, env, append([]string{"apply", "-auto-approve", "-input=false"}, baseVars...)...)

	// 1. Verify dify_trigger_providers discovered the provider.
	var providerNames []string
	if err := json.Unmarshal([]byte(tfOutputJSON(t, ctx, dir, env, "trigger_provider_names")), &providerNames); err != nil {
		t.Fatalf("unmarshaling trigger_provider_names: %v", err)
	}
	if !slices.Contains(providerNames, providerName) {
		t.Fatalf("dify_trigger_providers did not include %q: %v", providerName, providerNames)
	}

	// 2. Verify subscription outputs and dify_trigger_provider discovery.
	subID := tfOutput(t, ctx, dir, env, "subscription_id")
	endpoint := tfOutput(t, ctx, dir, env, "subscription_endpoint")
	credType := tfOutput(t, ctx, dir, env, "subscription_credential_type")
	if subID == "" || !strings.Contains(endpoint, "/triggers/") || credType != "unauthorized" {
		t.Fatalf("unexpected subscription outputs: id=%q endpoint=%q credential_type=%q", subID, endpoint, credType)
	}

	var discoveredSubIDs []string
	if err := json.Unmarshal([]byte(tfOutputJSON(t, ctx, dir, env, "provider_subscription_ids")), &discoveredSubIDs); err != nil {
		t.Fatalf("unmarshaling provider_subscription_ids: %v", err)
	}
	if !slices.Contains(discoveredSubIDs, subID) {
		t.Fatalf("dify_trigger_provider did not include created subscription %q: %v", subID, discoveredSubIDs)
	}

	// 3. No-op plan must be clean (masked secrets must not trigger drift).
	res := runTerraform(ctx, dir, env, append([]string{"plan", "-detailed-exitcode", "-input=false"}, baseVars...)...)
	if res.Code != 0 {
		t.Fatalf("expected empty plan after apply (exit %d)\nstdout:\n%s\nstderr:\n%s",
			res.Code, res.Stdout, res.Stderr)
	}

	// 4. Verify live server state via API client.
	live, err := client.GetTriggerSubscription(ctx, providerName, subID)
	if err != nil {
		t.Fatalf("GetTriggerSubscription failed: %v", err)
	}
	if live.Name != subName || live.Endpoint != endpoint {
		t.Fatalf("unexpected live subscription: %+v", live)
	}

	// 5. Update name (and properties if provided) in place.
	updatedVars := []string{
		"-var=provider_name=" + providerName,
		"-var=subscription_name=" + updatedSubName,
		"-var=properties=" + updatedPropsJSON,
	}
	mustTF(t, ctx, dir, env, append([]string{"apply", "-auto-approve", "-input=false"}, updatedVars...)...)

	res = runTerraform(ctx, dir, env, append([]string{"plan", "-detailed-exitcode", "-input=false"}, updatedVars...)...)
	if res.Code != 0 {
		t.Fatalf("expected empty plan after update (exit %d)\nstdout:\n%s\nstderr:\n%s",
			res.Code, res.Stdout, res.Stderr)
	}

	liveAfter, err := client.GetTriggerSubscription(ctx, providerName, subID)
	if err != nil {
		t.Fatalf("GetTriggerSubscription after update failed: %v", err)
	}
	if liveAfter.Name != updatedSubName {
		t.Fatalf("expected updated name %q, got %q", updatedSubName, liveAfter.Name)
	}

	// 6. Destroy cleanly and verify 404 on server.
	mustTF(t, ctx, dir, env, append([]string{"destroy", "-auto-approve", "-input=false"}, updatedVars...)...)
	if _, err := client.GetTriggerSubscription(ctx, providerName, subID); !isNotFound(err) {
		t.Fatalf("expected 404 after destroy, got: %v", err)
	}
}
