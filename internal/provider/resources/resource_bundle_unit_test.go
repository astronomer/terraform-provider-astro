package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	platform_v1 "github.com/astronomer/terraform-provider-astro/internal/clients/platform_v1"
	"github.com/astronomer/terraform-provider-astro/internal/provider/models"
)

const bundleTestBody = `{
	"id": "bundle1",
	"isDagBundle": false,
	"isDefault": false,
	"deletionIsPending": false,
	"type": "DEPLOY",
	"nonDagBundleType": "dbt",
	"nonDagMountPath": "/usr/local/airflow/dbt",
	"dagBundleIds": ["dagbundle1"],
	"createdAt": "2026-01-02T03:04:05Z",
	"updatedAt": "2026-01-02T03:04:05Z"
}`

// bundleAPIRecorder captures the last request the fake API received. The HTTP handler runs on
// the server's goroutine, so access is guarded and handlers never call require/FailNow.
type bundleAPIRecorder struct {
	mu     sync.Mutex
	method string
	path   string
	body   map[string]any
}

func (r *bundleAPIRecorder) record(req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.method, r.path, r.body = req.Method, req.URL.Path, nil
	if raw, err := io.ReadAll(req.Body); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &r.body)
	}
}

// request returns the recorded "METHOD /path" and decoded JSON body.
func (r *bundleAPIRecorder) request() (string, map[string]any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.method + " " + r.path, r.body
}

// newBundleTestResource returns a bundleResource wired to a fake API served by handler.
func newBundleTestResource(t *testing.T, handler http.HandlerFunc) *bundleResource {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client, err := platform_v1.NewPlatformV1Client(server.URL, "token", "test")
	require.NoError(t, err)
	return &bundleResource{platformV1Client: client, organizationId: "org1"}
}

// respondJSON returns a handler that records each request and replies with status and body.
func respondJSON(rec *bundleAPIRecorder, status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		rec.record(req)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func apiErrorBody(status int) string {
	return fmt.Sprintf(`{"message":"err","requestId":"r1","statusCode":%d}`, status)
}

func bundleTestSchema(t *testing.T) rschema.Schema {
	t.Helper()
	var resp resource.SchemaResponse
	(&bundleResource{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)
	require.False(t, resp.Diagnostics.HasError())
	return resp.Schema
}

// baseBundleModel is a valid non-Dag bundle; tests tweak it as needed.
func baseBundleModel() models.Bundle {
	return models.Bundle{
		Id:                types.StringValue("bundle1"),
		DeploymentId:      types.StringValue("deployment1"),
		IsDagBundle:       types.BoolValue(false),
		Name:              types.StringNull(),
		Description:       types.StringValue("old"),
		NonDagBundleType:  types.StringValue("dbt"),
		NonDagMountPath:   types.StringValue("/usr/local/airflow/dbt"),
		DagBundleIds:      types.SetValueMust(types.StringType, []attr.Value{types.StringValue("dagbundle1")}),
		Type:              types.StringValue("DEPLOY"),
		IsDefault:         types.BoolValue(false),
		DeletionIsPending: types.BoolValue(false),
		CurrentVersion:    types.StringNull(),
		DesiredVersion:    types.StringNull(),
		LastDeployId:      types.StringNull(),
		CreatedAt:         types.StringValue("2026-01-02T03:04:05Z"),
		UpdatedAt:         types.StringValue("2026-01-02T03:04:05Z"),
	}
}

func bundleTestState(t *testing.T, data models.Bundle) tfsdk.State {
	t.Helper()
	state := tfsdk.State{Schema: bundleTestSchema(t)}
	require.False(t, state.Set(context.Background(), &data).HasError())
	return state
}

func TestUnit_BundleResource_ValidateConfig(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*models.Bundle)
		wantErr []string // attribute names expected in error diagnostics, in order
	}{
		{
			name:   "valid non-Dag bundle",
			mutate: func(b *models.Bundle) {},
		},
		{
			name: "valid Dag bundle",
			mutate: func(b *models.Bundle) {
				b.IsDagBundle = types.BoolValue(true)
				b.Name = types.StringValue("finance")
				b.NonDagBundleType = types.StringNull()
				b.NonDagMountPath = types.StringNull()
				b.DagBundleIds = types.SetNull(types.StringType)
			},
		},
		{
			name: "Dag bundle without name",
			mutate: func(b *models.Bundle) {
				b.IsDagBundle = types.BoolValue(true)
				b.NonDagBundleType = types.StringNull()
				b.NonDagMountPath = types.StringNull()
				b.DagBundleIds = types.SetNull(types.StringType)
			},
			wantErr: []string{"name"},
		},
		{
			name: "Dag bundle with non-Dag fields reports each in a stable order",
			mutate: func(b *models.Bundle) {
				b.IsDagBundle = types.BoolValue(true)
				b.Name = types.StringValue("finance")
			},
			wantErr: []string{"non_dag_mount_path", "non_dag_bundle_type", "dag_bundle_ids"},
		},
		{
			name: "non-Dag bundle without mount path",
			mutate: func(b *models.Bundle) {
				b.NonDagMountPath = types.StringNull()
			},
			wantErr: []string{"non_dag_mount_path"},
		},
		{
			name: "non-Dag bundle with name",
			mutate: func(b *models.Bundle) {
				b.Name = types.StringValue("finance")
			},
			wantErr: []string{"name"},
		},
		{
			name: "unknown is_dag_bundle skips validation",
			mutate: func(b *models.Bundle) {
				b.IsDagBundle = types.BoolUnknown()
				b.NonDagMountPath = types.StringNull()
			},
		},
		{
			name: "unknown name is treated as set",
			mutate: func(b *models.Bundle) {
				b.IsDagBundle = types.BoolValue(true)
				b.Name = types.StringUnknown()
				b.NonDagBundleType = types.StringNull()
				b.NonDagMountPath = types.StringNull()
				b.DagBundleIds = types.SetNull(types.StringType)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := baseBundleModel()
			tt.mutate(&data)
			state := bundleTestState(t, data)

			var resp resource.ValidateConfigResponse
			(&bundleResource{}).ValidateConfig(context.Background(), resource.ValidateConfigRequest{
				Config: tfsdk.Config{Schema: state.Schema, Raw: state.Raw},
			}, &resp)

			var got []string
			for _, d := range resp.Diagnostics.Errors() {
				dp, ok := d.(diag.DiagnosticWithPath)
				require.True(t, ok, "expected an attribute-scoped diagnostic: %s", d.Summary())
				got = append(got, dp.Path().String())
			}
			assert.Equal(t, tt.wantErr, got)
		})
	}
}

func TestUnit_BundleResource_Create_SendsRequestAndPopulatesState(t *testing.T) {
	rec := &bundleAPIRecorder{}
	r := newBundleTestResource(t, respondJSON(rec, http.StatusOK, bundleTestBody))

	plan := baseBundleModel()
	plan.Id = types.StringUnknown()
	plan.Description = types.StringNull()
	plan.Type = types.StringUnknown()
	plan.IsDefault = types.BoolUnknown()
	plan.DeletionIsPending = types.BoolUnknown()
	plan.CurrentVersion = types.StringUnknown()
	plan.DesiredVersion = types.StringUnknown()
	plan.LastDeployId = types.StringUnknown()
	plan.CreatedAt = types.StringUnknown()
	plan.UpdatedAt = types.StringUnknown()
	planState := bundleTestState(t, plan)

	resp := resource.CreateResponse{State: tfsdk.State{Schema: planState.Schema}}
	r.Create(context.Background(), resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: planState.Schema, Raw: planState.Raw},
	}, &resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

	request, body := rec.request()
	assert.Equal(t, "POST /v1/organizations/org1/deployments/deployment1/bundles", request)
	assert.Equal(t, "DEPLOY", body["type"])
	assert.Equal(t, false, body["isDagBundle"])
	assert.Equal(t, "dbt", body["nonDagBundleType"])
	assert.Equal(t, "/usr/local/airflow/dbt", body["nonDagMountPath"])
	assert.Equal(t, []any{"dagbundle1"}, body["dagBundleIds"])
	assert.NotContains(t, body, "name")
	assert.NotContains(t, body, "description", "a null description must not be sent on create")

	var got models.Bundle
	require.False(t, resp.State.Get(context.Background(), &got).HasError())
	assert.Equal(t, "bundle1", got.Id.ValueString())
	assert.Equal(t, "deployment1", got.DeploymentId.ValueString())
}

func TestUnit_BundleResource_Read(t *testing.T) {
	read := func(t *testing.T, status int, body string) (resource.ReadResponse, string) {
		t.Helper()
		rec := &bundleAPIRecorder{}
		r := newBundleTestResource(t, respondJSON(rec, status, body))
		state := bundleTestState(t, baseBundleModel())

		resp := resource.ReadResponse{State: state}
		r.Read(context.Background(), resource.ReadRequest{State: state}, &resp)
		request, _ := rec.request()
		return resp, request
	}

	t.Run("404 removes the resource from state", func(t *testing.T) {
		resp, _ := read(t, http.StatusNotFound, apiErrorBody(http.StatusNotFound))
		assert.False(t, resp.Diagnostics.HasError())
		assert.True(t, resp.State.Raw.IsNull(), "state should be removed")
	})

	t.Run("server error surfaces as a diagnostic and keeps state", func(t *testing.T) {
		resp, _ := read(t, http.StatusInternalServerError, apiErrorBody(http.StatusInternalServerError))
		assert.True(t, resp.Diagnostics.HasError())
		assert.False(t, resp.State.Raw.IsNull())
	})

	t.Run("success refreshes state from the API", func(t *testing.T) {
		resp, request := read(t, http.StatusOK, bundleTestBody)
		require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

		assert.Equal(t, "GET /v1/organizations/org1/deployments/deployment1/bundles/bundle1", request)
		var got models.Bundle
		require.False(t, resp.State.Get(context.Background(), &got).HasError())
		// The API omitted description, so the refreshed state has none.
		assert.True(t, got.Description.IsNull())
	})
}

func TestUnit_BundleResource_Update(t *testing.T) {
	update := func(t *testing.T, mutate func(*models.Bundle)) (string, map[string]any) {
		t.Helper()
		rec := &bundleAPIRecorder{}
		r := newBundleTestResource(t, respondJSON(rec, http.StatusOK, bundleTestBody))

		plan := baseBundleModel()
		mutate(&plan)
		planState := bundleTestState(t, plan)

		resp := resource.UpdateResponse{State: tfsdk.State{Schema: planState.Schema}}
		r.Update(context.Background(), resource.UpdateRequest{
			Plan: tfsdk.Plan{Schema: planState.Schema, Raw: planState.Raw},
		}, &resp)
		require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		return rec.request()
	}

	t.Run("removing description sends an empty string to clear it", func(t *testing.T) {
		request, body := update(t, func(b *models.Bundle) { b.Description = types.StringNull() })
		assert.Equal(t, "POST /v1/organizations/org1/deployments/deployment1/bundles/bundle1", request)
		assert.Contains(t, body, "description")
		assert.Equal(t, "", body["description"])
	})

	t.Run("changed description and dag_bundle_ids are sent", func(t *testing.T) {
		_, body := update(t, func(b *models.Bundle) {
			b.Description = types.StringValue("new")
			b.DagBundleIds = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("a"), types.StringValue("b")})
		})
		assert.Equal(t, "new", body["description"])
		assert.ElementsMatch(t, []any{"a", "b"}, body["dagBundleIds"])
	})

	t.Run("null dag_bundle_ids is not sent", func(t *testing.T) {
		_, body := update(t, func(b *models.Bundle) { b.DagBundleIds = types.SetNull(types.StringType) })
		assert.NotContains(t, body, "dagBundleIds")
	})
}

func TestUnit_BundleResource_Delete(t *testing.T) {
	deleteWithStatus := func(t *testing.T, status int) (resource.DeleteResponse, string) {
		t.Helper()
		body := ""
		if status >= http.StatusBadRequest {
			body = apiErrorBody(status)
		}
		rec := &bundleAPIRecorder{}
		r := newBundleTestResource(t, respondJSON(rec, status, body))
		state := bundleTestState(t, baseBundleModel())

		resp := resource.DeleteResponse{State: state}
		r.Delete(context.Background(), resource.DeleteRequest{State: state}, &resp)
		request, _ := rec.request()
		return resp, request
	}

	t.Run("success", func(t *testing.T) {
		resp, request := deleteWithStatus(t, http.StatusNoContent)
		assert.False(t, resp.Diagnostics.HasError())
		assert.Equal(t, "DELETE /v1/organizations/org1/deployments/deployment1/bundles/bundle1", request)
	})

	t.Run("404 is treated as already deleted", func(t *testing.T) {
		resp, _ := deleteWithStatus(t, http.StatusNotFound)
		assert.False(t, resp.Diagnostics.HasError())
	})

	t.Run("other errors surface as a diagnostic", func(t *testing.T) {
		resp, _ := deleteWithStatus(t, http.StatusForbidden)
		assert.True(t, resp.Diagnostics.HasError())
	})
}

func TestUnit_BundleResource_ImportState(t *testing.T) {
	importID := func(id string) resource.ImportStateResponse {
		resp := resource.ImportStateResponse{State: tfsdk.State{
			Schema: bundleTestSchema(t),
			Raw:    bundleTestState(t, baseBundleModel()).Raw,
		}}
		(&bundleResource{}).ImportState(context.Background(), resource.ImportStateRequest{ID: id}, &resp)
		return resp
	}

	t.Run("valid ID", func(t *testing.T) {
		resp := importID("deployment9/bundle9")
		require.False(t, resp.Diagnostics.HasError())
		var got models.Bundle
		require.False(t, resp.State.Get(context.Background(), &got).HasError())
		assert.Equal(t, "deployment9", got.DeploymentId.ValueString())
		assert.Equal(t, "bundle9", got.Id.ValueString())
	})

	for _, id := range []string{"bundle9", "/bundle9", "deployment9/"} {
		t.Run("invalid ID "+id, func(t *testing.T) {
			assert.True(t, importID(id).Diagnostics.HasError())
		})
	}
}

// An empty non_dag_bundle_type would be sent to the API, which omits it from the response,
// producing an inconsistent-result error on apply. It must be rejected at validation time.
func TestUnit_BundleSchema_NonDagBundleType_RejectsEmpty(t *testing.T) {
	attr, ok := bundleTestSchema(t).Attributes["non_dag_bundle_type"].(rschema.StringAttribute)
	require.True(t, ok)

	validate := func(value string) diag.Diagnostics {
		var resp validator.StringResponse
		for _, v := range attr.Validators {
			v.ValidateString(context.Background(), validator.StringRequest{
				Path:        path.Root("non_dag_bundle_type"),
				ConfigValue: types.StringValue(value),
			}, &resp)
		}
		return resp.Diagnostics
	}

	assert.True(t, validate("").HasError(), "empty string should be rejected")
	assert.False(t, validate("dbt").HasError())
	assert.False(t, validate(strings.Repeat("a", 64)).HasError())
	assert.True(t, validate(strings.Repeat("a", 65)).HasError())
}
