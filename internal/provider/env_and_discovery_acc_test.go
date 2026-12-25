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
	"testing"
	"time"
)

// TestAccEnvAndDiscovery exercises dify_app_env_variable (string, number, and
// secret with server-side masking) alongside the Dify 1.21.0 discovery data
// sources (dify_workspace, dify_apps, dify_datasets) against a live Dify stack.
// Gated behind TF_ACC=1.
func TestAccEnvAndDiscovery(t *testing.T) {
	host, token := accEnv(t)

	cliConfig, scratch := buildProviderMirror(t)
	env := terraformEnv(cliConfig)
	ctx := context.Background()

	suffix := time.Now().UnixNano()
	appName := fmt.Sprintf("tfacc-env-app-%d", suffix)
	datasetName := fmt.Sprintf("tfacc-env-ds-%d", suffix)
	baseVars := []string{
		"-var=app_name=" + appName,
		"-var=dataset_name=" + datasetName,
	}

	dir := filepath.Join(scratch, "env_and_discovery")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	copyAccScenario(t, "env_and_discovery", dir)

	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		//nolint:errcheck // best-effort cleanup; failure is reported by the run.
		runTerraform(cleanCtx, dir, env, append([]string{"destroy", "-auto-approve", "-input=false"}, baseVars...)...)
	})

	mustTF(t, ctx, dir, env, "init", "-input=false")
	mustTF(t, ctx, dir, env, append([]string{"apply", "-auto-approve", "-input=false"}, baseVars...)...)

	// 1. Verify dify_workspace and dify_workspaces data sources.
	wsID := tfOutput(t, ctx, dir, env, "workspace_id")
	wsName := tfOutput(t, ctx, dir, env, "workspace_name")
	wsRole := tfOutput(t, ctx, dir, env, "workspace_role")
	if wsID == "" || wsName == "" || wsRole == "" {
		t.Fatalf("expected non-empty workspace outputs, got id=%q name=%q role=%q", wsID, wsName, wsRole)
	}
	var allWorkspaceIDs []string
	if err := json.Unmarshal([]byte(tfOutputJSON(t, ctx, dir, env, "all_workspace_ids")), &allWorkspaceIDs); err != nil {
		t.Fatalf("unmarshaling all_workspace_ids: %v", err)
	}
	if !slices.Contains(allWorkspaceIDs, wsID) {
		t.Fatalf("dify_workspaces did not include current workspace %q: %v", wsID, allWorkspaceIDs)
	}

	// 1b. Verify dify_app_webapp outputs.
	if got := tfOutput(t, ctx, dir, env, "webapp_mode"); got != "workflow" {
		t.Fatalf("expected webapp_mode=workflow, got %q", got)
	}
	if got := tfOutput(t, ctx, dir, env, "webapp_title"); got != "TF Acceptance WebApp" {
		t.Fatalf("expected webapp_title='TF Acceptance WebApp', got %q", got)
	}
	if got := tfOutput(t, ctx, dir, env, "webapp_access_token"); got == "" {
		t.Fatalf("expected non-empty webapp_access_token")
	}

	// 2. Verify dify_apps and dify_datasets data sources discovered the created assets.
	appID := tfOutput(t, ctx, dir, env, "app_id")
	datasetID := tfOutput(t, ctx, dir, env, "dataset_id")

	var discoveredAppIDs []string
	if err := json.Unmarshal([]byte(tfOutputJSON(t, ctx, dir, env, "discovered_app_ids")), &discoveredAppIDs); err != nil {
		t.Fatalf("unmarshaling discovered_app_ids: %v", err)
	}
	if !slices.Contains(discoveredAppIDs, appID) {
		t.Fatalf("dify_apps did not include created app %q: %v", appID, discoveredAppIDs)
	}

	var discoveredDatasetIDs []string
	if err := json.Unmarshal([]byte(tfOutputJSON(t, ctx, dir, env, "discovered_dataset_ids")), &discoveredDatasetIDs); err != nil {
		t.Fatalf("unmarshaling discovered_dataset_ids: %v", err)
	}
	if !slices.Contains(discoveredDatasetIDs, datasetID) {
		t.Fatalf("dify_datasets did not include created dataset %q: %v", datasetID, discoveredDatasetIDs)
	}

	// 3. No-op plan must be clean (proves secret masking does not trigger drift).
	res := runTerraform(ctx, dir, env, append([]string{"plan", "-detailed-exitcode", "-input=false"}, baseVars...)...)
	if res.Code != 0 {
		t.Fatalf("expected empty plan after apply (exit %d)\nstdout:\n%s\nstderr:\n%s",
			res.Code, res.Stdout, res.Stderr)
	}

	// 4. Verify env vars on the live server via API client.
	client := NewDifyClient(host, token, wsID)
	vars, err := client.ListAppEnvVariables(ctx, appID)
	if err != nil {
		t.Fatalf("ListAppEnvVariables failed: %v", err)
	}
	if len(vars) != 3 {
		t.Fatalf("expected 3 env variables on server, got %d: %+v", len(vars), vars)
	}

	// 5. Update string, number, secret, and webapp values in place.
	updatedVars := append(append([]string{}, baseVars...),
		"-var=str_value=updated-greeting",
		"-var=num_value=99",
		"-var=secret_value=sk-rotated-secret-value",
		"-var=webapp_title=TF Updated WebApp",
		"-var=webapp_enabled=false",
		"-var=webapp_show_steps=false",
	)
	mustTF(t, ctx, dir, env, append([]string{"apply", "-auto-approve", "-input=false"}, updatedVars...)...)

	res = runTerraform(ctx, dir, env, append([]string{"plan", "-detailed-exitcode", "-input=false"}, updatedVars...)...)
	if res.Code != 0 {
		t.Fatalf("expected empty plan after update (exit %d)\nstdout:\n%s\nstderr:\n%s",
			res.Code, res.Stdout, res.Stderr)
	}

	webappAfter, err := client.GetAppWebApp(ctx, appID, "workflow")
	if err != nil {
		t.Fatalf("GetAppWebApp after update failed: %v", err)
	}
	if webappAfter.Enabled || derefStr(webappAfter.Title) != "TF Updated WebApp" {
		t.Fatalf("unexpected webapp state after update: enabled=%v title=%q", webappAfter.Enabled, derefStr(webappAfter.Title))
	}
	if webappAfter.ShowWorkflowSteps == nil || *webappAfter.ShowWorkflowSteps {
		t.Fatalf("expected show_workflow_steps=false after update, got %v", webappAfter.ShowWorkflowSteps)
	}

	varsAfter, err := client.ListAppEnvVariables(ctx, appID)
	if err != nil {
		t.Fatalf("ListAppEnvVariables after update failed: %v", err)
	}
	byName := make(map[string]AppEnvVariable, len(varsAfter))
	for _, v := range varsAfter {
		byName[v.Name] = v
	}
	if formatEnvValue(byName["GREETING"].Value) != "updated-greeting" {
		t.Fatalf("expected GREETING=updated-greeting, got %#v", byName["GREETING"].Value)
	}
	if formatEnvValue(byName["MAX_RETRIES"].Value) != "99" {
		t.Fatalf("expected MAX_RETRIES=99, got %#v", byName["MAX_RETRIES"].Value)
	}

	// 6. Destroy cleanly.
	mustTF(t, ctx, dir, env, append([]string{"destroy", "-auto-approve", "-input=false"}, updatedVars...)...)
}
