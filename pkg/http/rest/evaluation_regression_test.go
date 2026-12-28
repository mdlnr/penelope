package rest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/ottogroup/penelope/pkg/http/auth/model"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"github.com/stretchr/testify/require"
)

func evaluationServer(t *testing.T) *httptest.Server {
	t.Helper()
	httpMockHandler.Start()
	t.Cleanup(httpMockHandler.Stop)
	server := restAPIFactoryWithRealFactory(t, []model.ProjectRoleBinding{{Role: model.Owner, Project: defaultProjectID}},
		&mockBackupProvider{Backup: "gcp-project-backup"},
		&MockImpersonatedTokenConfigProvider{TargetPrincipal: "backup-project@local-test-prod.iam.gserviceaccount.com"}, mockSourceTokenProvider)
	t.Cleanup(server.Close)
	httpMockHandler.RegisterLocalServer(server.URL)
	return server
}

func evaluationInput() requestobjects.CreateRequest {
	return requestobjects.CreateRequest{
		Type: "bigquery", Strategy: "snapshot", Project: defaultProjectID,
		TargetOptions:          requestobjects.TargetOptions{Region: "europe-west1"},
		BigQueryOptions:        requestobjects.BigQueryOptions{Dataset: "demo_delete_me_backup_target", Table: []string{"bq_tables_storage_statistics"}},
		RecoveryPointObjective: 24, RecoveryTimeObjective: 24,
	}
}

func TestEvaluationRejectsInvalidDestinations(t *testing.T) {
	server := restAPIFactoryWithStubFactory()
	defer server.Close()
	for _, pair := range [][2]string{{"europe-west1", "typo"}, {"europe-west1", "EUROPE-WEST1"}, {"eu", "europe-west4"}, {"europe-west4", "EU"}} {
		req := evaluationInput()
		req.TargetOptions = requestobjects.TargetOptions{Region: pair[0], DualRegion: pair[1]}
		for _, endpoint := range []string{"/api/backups", "/api/backups/calculate", "/api/backups/compliance"} {
			res, body := post(t, server, endpoint, req)
			require.Equal(t, http.StatusBadRequest, res.StatusCode, "%v at %s: %s", pair, endpoint, body)
		}
	}
	for _, typ := range []string{"CloudStorage", "BigQuery"} {
		req := evaluationInput()
		req.Type = typ
		req.GCSOptions.Bucket = "source"
		req.BigQueryOptions.UseNativeTableSnapshots = true
		if typ == "BigQuery" {
			req.Strategy = "mirror"
		}
		for _, endpoint := range []string{"/api/backups", "/api/backups/calculate", "/api/backups/compliance"} {
			res, _ := post(t, server, endpoint, req)
			require.Equal(t, http.StatusBadRequest, res.StatusCode, typ+" at "+endpoint)
		}
	}
}

func TestNativeEstimateNeedsNoBucketOrBilling(t *testing.T) {
	server := evaluationServer(t)
	req := evaluationInput()
	req.TargetOptions = requestobjects.TargetOptions{}
	req.BigQueryOptions.UseNativeTableSnapshots = true
	res, body := post(t, server, "/api/backups/calculate", req)
	require.Equal(t, http.StatusOK, res.StatusCode, string(body))
	var result map[string]any
	require.NoError(t, json.Unmarshal(body, &result))
	require.Equal(t, []any{}, result["costs"])
	require.Contains(t, result["unavailable_reason"], "native BigQuery")
}

func TestNativeComplianceUsesSourceDatasetAndSkipsBucketPolicies(t *testing.T) {
	server := evaluationServer(t)
	req := evaluationInput()
	req.TargetOptions = requestobjects.TargetOptions{}
	req.BigQueryOptions.UseNativeTableSnapshots = true
	const pattern = "=~/v1/projects/gcp-project-backup/services"
	t.Cleanup(func() { httpmock.RegisterResponder("GET", pattern, nil) })
	for _, extra := range []bool{false, true} {
		httpmock.RegisterResponder("GET", pattern, func(r *http.Request) (*http.Response, error) {
			service := "bigquery.googleapis.com"
			page := make(map[string]any)
			if r.URL.Query().Get("pageToken") == "more" {
				service = "compute.googleapis.com"
			} else if extra {
				page["nextPageToken"] = "more"
			}
			page["services"] = []any{map[string]string{"name": "projects/123/services/" + service, "state": "ENABLED"}}
			return httpmock.NewJsonResponse(http.StatusOK, page)
		})
		res, body := post(t, server, "/api/backups/compliance", req)
		require.Equal(t, http.StatusOK, res.StatusCode, string(body))
		var result requestobjects.ComplianceResponse
		require.NoError(t, json.Unmarshal(body, &result))
		require.Len(t, result.Checks, 5)
		location, services, writer := result.Checks[0], result.Checks[3], result.Checks[4]
		require.Equal(t, "target.region", location.Field)
		require.False(t, location.Passed)
		require.Contains(t, location.Details, "source dataset location (EU)")
		require.Equal(t, !extra, services.Passed)
		if extra {
			require.Contains(t, services.Details, "compute.googleapis.com")
		}
		require.False(t, writer.Passed)
		require.Contains(t, writer.Details, "BigQuery dataset")
	}
}

func TestNativeCreationDoesNotPersistUnusedBucketOptions(t *testing.T) {
	server := evaluationServer(t)
	req := evaluationInput()
	req.BigQueryOptions.UseNativeTableSnapshots = true
	req.TargetOptions.DualRegion = "europe-west4"
	res, body := post(t, server, buildBackupRequestPath(), req)
	require.Equal(t, http.StatusCreated, res.StatusCode, string(body))
	var created requestobjects.BackupResponse
	require.NoError(t, json.Unmarshal(body, &created))
	t.Cleanup(func() { require.NoError(t, deleteBackup(created.ID)) })
	require.Equal(t, "NotStarted", created.Status)
	res, raw := get(t, server, buildBackupRequestPath()+"/"+created.ID)
	require.Equal(t, http.StatusOK, res.StatusCode, raw)
	var stored requestobjects.BackupResponse
	require.NoError(t, json.Unmarshal([]byte(raw), &stored))
	require.True(t, stored.BigQueryOptions.UseNativeTableSnapshots)
	require.Equal(t, requestobjects.TargetOptions{}, stored.TargetOptions)
}

func TestDualRegionEstimateRequiresCompletePricing(t *testing.T) {
	server := evaluationServer(t)
	for _, pair := range [][2]string{{"europe-west4", "europe-north1"}, {"europe-west1", "europe-west10"}, {"europe-west12", "europe-west8"}} {
		req := evaluationInput()
		req.TargetOptions = requestobjects.TargetOptions{Region: pair[0], DualRegion: pair[1]}
		res, body := post(t, server, "/api/backups/calculate", req)
		require.Equal(t, http.StatusOK, res.StatusCode, string(body))
		var result requestobjects.CalculatedResponse
		require.NoError(t, json.Unmarshal(body, &result))
		require.Equal(t, []*requestobjects.Cost{}, result.Costs)
		require.Contains(t, result.UnavailableReason, "dual-region")
	}
}

func TestDualRegionCreateReadAndEstimate(t *testing.T) {
	server := evaluationServer(t)
	req := evaluationInput()
	req.TargetOptions.DualRegion = "EUROPE-WEST4"
	res, body := post(t, server, buildBackupRequestPath(), req)
	require.Equal(t, http.StatusCreated, res.StatusCode, string(body))
	var created requestobjects.BackupResponse
	require.NoError(t, json.Unmarshal(body, &created))
	t.Cleanup(func() { require.NoError(t, deleteBackup(created.ID)) })
	require.Equal(t, "europe-west4", created.TargetOptions.DualRegion)
	res, raw := get(t, server, buildBackupRequestPath()+"/"+created.ID)
	require.Equal(t, http.StatusOK, res.StatusCode, raw)
	var stored requestobjects.BackupResponse
	require.NoError(t, json.Unmarshal([]byte(raw), &stored))
	require.Equal(t, created.TargetOptions, stored.TargetOptions)
	// Only the two dual-region SKUs and the replication SKU are available.
	var skus []any
	for i, sku := range []string{"FDBF-9FEC-415F", "0548-E341-C883", "CB83-3C2D-160D"} {
		factor := float64(1 << 30)
		if i < 2 {
			factor *= 30 * 24 * 3600
		}
		skus = append(skus, map[string]any{"skuId": sku, "pricingInfo": []any{map[string]any{
			"pricingExpression": map[string]any{"baseUnitConversionFactor": factor,
				"tieredRates": []any{map[string]any{"unitPrice": map[string]any{"currencyCode": "EUR", "units": fmt.Sprint(i + 1)}}}},
		}}})
	}
	const pattern = "=~/v1/services/95FF-2EF5-5EA1/skus"
	httpmock.RegisterResponder("GET", pattern, httpmock.NewJsonResponderOrPanic(200, map[string]any{"skus": skus}))
	t.Cleanup(func() { httpmock.RegisterResponder("GET", pattern, nil) })
	res, body = post(t, server, "/api/backups/calculate", stored.CreateRequest)
	require.Equal(t, http.StatusOK, res.StatusCode, string(body))
	var estimate requestobjects.CalculatedResponse
	require.NoError(t, json.Unmarshal(body, &estimate))
	require.Len(t, estimate.Costs, 12)
	gib := float64(estimate.Costs[0].SizeInBytes) / (1 << 30)
	require.Positive(t, gib)
	require.InDelta(t, 6*gib, estimate.Costs[0].Cost, 1e-10)
	require.InDelta(t, 3*gib, estimate.Costs[1].Cost, 1e-10)
}
