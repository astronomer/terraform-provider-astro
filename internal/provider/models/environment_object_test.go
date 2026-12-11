package models_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	platform_v1 "github.com/astronomer/terraform-provider-astro/internal/clients/platform_v1"
	"github.com/astronomer/terraform-provider-astro/internal/provider/models"
	"github.com/astronomer/terraform-provider-astro/internal/provider/schemas"
)

// TestUnit_EnvironmentObject_ReadFromResponse_AirflowVariable_Preserve covers
// the AIRFLOW_VARIABLE preserve / round-trip rules:
//   - Non-secret values: API echoes them; preserve is ignored.
//   - Secret values: API returns empty (the redaction sentinel) and the model
//     falls back to the preserved plan value so secrets survive refresh.
//   - With no preserve (e.g. import flow), the API value wins as-is.
func TestUnit_EnvironmentObject_ReadFromResponse_AirflowVariable_Preserve(t *testing.T) {
	tests := []struct {
		name        string
		apiValue    string
		apiIsSecret bool
		preserve    *models.EnvironmentObjectPreserve
		wantValue   string
	}{
		{
			name:        "non-secret value: API echoes the value, preserve ignored",
			apiValue:    "from_api",
			apiIsSecret: false,
			preserve:    &models.EnvironmentObjectPreserve{AirflowVariableValue: lo.ToPtr("from_preserve")},
			wantValue:   "from_api",
		},
		{
			name:        "secret value: API returns empty redaction sentinel, preserve restores it",
			apiValue:    "",
			apiIsSecret: true,
			preserve:    &models.EnvironmentObjectPreserve{AirflowVariableValue: lo.ToPtr("the_secret")},
			wantValue:   "the_secret",
		},
		{
			name:        "secret value with nil preserve (import path): value stays whatever API returned",
			apiValue:    "",
			apiIsSecret: true,
			preserve:    nil,
			wantValue:   "",
		},
		{
			name:        "non-secret value with nil preserve: API value wins",
			apiValue:    "from_api",
			apiIsSecret: false,
			preserve:    nil,
			wantValue:   "from_api",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			obj := newAirflowVariableAPIResponse(tc.apiValue, tc.apiIsSecret)
			var data models.EnvironmentObject
			diags := data.ReadFromResponse(context.Background(), obj, tc.preserve)
			require.False(t, diags.HasError(), "ReadFromResponse returned errors: %v", diags)
			assert.Equal(t, tc.wantValue, data.Value.ValueString())
			assert.Equal(t, tc.apiIsSecret, data.IsSecret.ValueBool())
		})
	}
}

// TestUnit_EnvironmentObject_ReadFromResponse_Connection_Preserve covers the
// CONNECTION preserve rules for fields the API doesn't echo back on GET:
// password, auth_type_id, and extra (with its byte-exact JSON preservation
// requirement to avoid map-key reorder permadiffs).
func TestUnit_EnvironmentObject_ReadFromResponse_Connection_Preserve(t *testing.T) {
	t.Run("password preserved when API returns nil; preserve wins", func(t *testing.T) {
		obj := newConnectionAPIResponse(connectionAPI{})
		preserve := &models.EnvironmentObjectPreserve{Password: lo.ToPtr("from_plan")}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, "from_plan", data.Password.ValueString())
	})

	t.Run("password from API (when API does echo it) wins over preserve", func(t *testing.T) {
		obj := newConnectionAPIResponse(connectionAPI{Password: lo.ToPtr("from_api")})
		preserve := &models.EnvironmentObjectPreserve{Password: lo.ToPtr("from_plan")}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, "from_api", data.Password.ValueString())
	})

	t.Run("password nil-preserve + nil-API: state is null", func(t *testing.T) {
		obj := newConnectionAPIResponse(connectionAPI{})
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, nil)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.True(t, data.Password.IsNull(), "expected null password, got %q", data.Password.ValueString())
	})

	t.Run("auth_type_id always uses preserved plan value (API is write-only)", func(t *testing.T) {
		// API never echoes auth_type_id, only the resolved nested
		// connection_auth_type object. preserve is the only source.
		obj := newConnectionAPIResponse(connectionAPI{})
		preserve := &models.EnvironmentObjectPreserve{AuthTypeId: lo.ToPtr("snowflake-password")}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, "snowflake-password", data.AuthTypeId.ValueString())
	})

	t.Run("extra: preserved plan JSON wins over API-marshalled JSON to avoid key reorder drift", func(t *testing.T) {
		// API returns extra as a map[string]interface{}. If we json.Marshal it,
		// key order is non-deterministic and would cause a permadiff against the
		// user's original `jsonencode({...})` byte string. The preserve fallback
		// keeps the user's exact string.
		apiExtra := map[string]interface{}{"sslmode": "require", "timeout": 30.0}
		obj := newConnectionAPIResponse(connectionAPI{Extra: &apiExtra})
		userExtra := `{"timeout":30,"sslmode":"require"}` // user wrote keys in this order
		preserve := &models.EnvironmentObjectPreserve{Extra: lo.ToPtr(userExtra)}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, userExtra, data.Extra.ValueString(),
			"preserve should win to keep byte-exact user JSON")
	})

	t.Run("extra: nil preserve, API returns extra: state shows API JSON", func(t *testing.T) {
		apiExtra := map[string]interface{}{"sslmode": "require"}
		obj := newConnectionAPIResponse(connectionAPI{Extra: &apiExtra})
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, nil)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, `{"sslmode":"require"}`, data.Extra.ValueString())
	})

	t.Run("extra: nil preserve, nil API: state is null", func(t *testing.T) {
		obj := newConnectionAPIResponse(connectionAPI{})
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, nil)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.True(t, data.Extra.IsNull())
	})
}

// TestUnit_EnvironmentObject_ReadFromResponse_MetricsExport_Preserve covers
// the METRICS_EXPORT preserve rules for fields the API doesn't echo back:
// password, basic_token, and auth_type.
func TestUnit_EnvironmentObject_ReadFromResponse_MetricsExport_Preserve(t *testing.T) {
	authToken := platform_v1.EnvironmentObjectMetricsExportAuthTypeAUTHTOKEN

	t.Run("basic_token preserved when API returns nil", func(t *testing.T) {
		obj := newMetricsExportAPIResponse(nil, nil, nil)
		preserve := &models.EnvironmentObjectPreserve{BasicToken: lo.ToPtr("token_from_plan")}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, "token_from_plan", data.BasicToken.ValueString())
	})

	t.Run("auth_type preserved when API returns nil (write-only API behavior)", func(t *testing.T) {
		obj := newMetricsExportAPIResponse(nil, nil, nil)
		preserve := &models.EnvironmentObjectPreserve{MetricsExportAuthType: lo.ToPtr("AUTH_TOKEN")}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, "AUTH_TOKEN", data.AuthType.ValueString())
	})

	t.Run("auth_type from API wins over preserve when both set", func(t *testing.T) {
		obj := newMetricsExportAPIResponse(&authToken, nil, nil)
		preserve := &models.EnvironmentObjectPreserve{MetricsExportAuthType: lo.ToPtr("BASIC")}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, "AUTH_TOKEN", data.AuthType.ValueString())
	})

	t.Run("all write-only fields with nil preserve: state is null", func(t *testing.T) {
		obj := newMetricsExportAPIResponse(nil, nil, nil)
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, nil)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.True(t, data.AuthType.IsNull())
		assert.True(t, data.BasicToken.IsNull())
		assert.True(t, data.Password.IsNull())
	})
}

func TestUnit_EnvironmentObject_ReadFromResponse_MetricsExport_Headers(t *testing.T) {
	ctx := context.Background()
	depId := "cmq6m73on0hnl01ktk3xftlwf"
	depKey := models.LinkPreserveKey("DEPLOYMENT", depId)

	toStringMap := func(t *testing.T, m types.Map) map[string]string {
		if m.IsNull() {
			return nil
		}
		got := map[string]string{}
		require.False(t, m.ElementsAs(ctx, &got, false).HasError())
		return got
	}

	readObject := func(t *testing.T, api map[string]string, preserve *models.EnvironmentObjectPreserve) map[string]string {
		obj := newMetricsExportAPIResponse(nil, nil, nil)
		if api != nil {
			obj.MetricsExport.Headers = &api
		}
		var data models.EnvironmentObject
		require.False(t, data.ReadFromResponse(ctx, obj, preserve).HasError())
		return toStringMap(t, data.Headers)
	}

	readLinkOverride := func(t *testing.T, api map[string]string, preserve *models.EnvironmentObjectPreserve) map[string]string {
		obj := newMetricsExportAPIResponse(nil, nil, nil)
		overrides := &platform_v1.EnvironmentObjectMetricsExportOverrides{}
		if api != nil {
			overrides.Headers = &api
		}
		obj.Links = &[]platform_v1.EnvironmentObjectLink{{
			Scope:                  platform_v1.EnvironmentObjectLinkScopeDEPLOYMENT,
			ScopeEntityId:          depId,
			MetricsExportOverrides: overrides,
		}}
		var data models.EnvironmentObject
		require.False(t, data.ReadFromResponse(ctx, obj, preserve).HasError())
		ov := data.Links.Elements()[0].(types.Object).Attributes()["overrides"].(types.Object)
		return toStringMap(t, ov.Attributes()["headers"].(types.Map))
	}

	objectPreserve := func(prior map[string]string) *models.EnvironmentObjectPreserve {
		return &models.EnvironmentObjectPreserve{MetricsExportHeaders: prior}
	}
	linkPreserve := func(key string, prior map[string]string) *models.EnvironmentObjectPreserve {
		return &models.EnvironmentObjectPreserve{
			LinkOverrides: map[string]*models.EnvironmentObjectLinkOverridePreserve{key: {Headers: prior}},
		}
	}

	tests := []struct {
		name   string
		api    map[string]string
		object *models.EnvironmentObjectPreserve
		link   *models.EnvironmentObjectPreserve
		want   map[string]string
	}{
		{
			name:   "masked values restored from prior",
			api:    map[string]string{"Authorization": "", "X-Org": ""},
			object: objectPreserve(map[string]string{"Authorization": "Bearer t", "X-Org": "1"}),
			link:   linkPreserve(depKey, map[string]string{"Authorization": "Bearer t", "X-Org": "1"}),
			want:   map[string]string{"Authorization": "Bearer t", "X-Org": "1"},
		},
		{
			name:   "unmasked API value wins over prior",
			api:    map[string]string{"X-Org": "2"},
			object: objectPreserve(map[string]string{"X-Org": "1"}),
			link:   linkPreserve(depKey, map[string]string{"X-Org": "1"}),
			want:   map[string]string{"X-Org": "2"},
		},
		{
			name:   "header added outside Terraform stays blank",
			api:    map[string]string{"Authorization": "", "X-New": ""},
			object: objectPreserve(map[string]string{"Authorization": "Bearer t"}),
			link:   linkPreserve(depKey, map[string]string{"Authorization": "Bearer t"}),
			want:   map[string]string{"Authorization": "Bearer t", "X-New": ""},
		},
		{
			name:   "header removed outside Terraform is not restored",
			api:    map[string]string{"X-Org": ""},
			object: objectPreserve(map[string]string{"Authorization": "Bearer t", "X-Org": "1"}),
			link:   linkPreserve(depKey, map[string]string{"Authorization": "Bearer t", "X-Org": "1"}),
			want:   map[string]string{"X-Org": "1"},
		},
		{
			name:   "no headers from API stays null",
			object: objectPreserve(map[string]string{"Authorization": "Bearer t"}),
			link:   linkPreserve(depKey, map[string]string{"Authorization": "Bearer t"}),
		},
		{
			name:   "read after import keeps blanks",
			api:    map[string]string{"Authorization": ""},
			object: &models.EnvironmentObjectPreserve{},
			link:   &models.EnvironmentObjectPreserve{},
			want:   map[string]string{"Authorization": ""},
		},
		{
			name: "data source (no preserve) keeps blanks",
			api:  map[string]string{"Authorization": ""},
			want: map[string]string{"Authorization": ""},
		},
		{
			name:   "link preserve under another key is not used",
			api:    map[string]string{"Authorization": ""},
			object: &models.EnvironmentObjectPreserve{},
			link:   linkPreserve(models.LinkPreserveKey("DEPLOYMENT", "other"), map[string]string{"Authorization": "Bearer t"}),
			want:   map[string]string{"Authorization": ""},
		},
	}
	for _, tt := range tests {
		t.Run("object/"+tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, readObject(t, tt.api, tt.object))
		})
		t.Run("link override/"+tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, readLinkOverride(t, tt.api, tt.link))
		})
	}
}

func TestUnit_EnvironmentObject_ReadFromResponse_MetricsExport_Datadog(t *testing.T) {
	site := platform_v1.EnvironmentObjectMetricsExportDataDogSiteDatadoghqEu

	t.Run("site comes from API, api key preserved from plan", func(t *testing.T) {
		obj := newDatadogMetricsExportAPIResponse(&site)
		preserve := &models.EnvironmentObjectPreserve{DataDogApiKey: lo.ToPtr("dd_key_from_plan")}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, "DATADOG", data.ExporterType.ValueString())
		assert.Equal(t, "datadoghq.eu", data.DataDogSite.ValueString())
		assert.Equal(t, "dd_key_from_plan", data.DataDogApiKey.ValueString())
		assert.True(t, data.AuthType.IsNull())
		assert.True(t, data.BasicToken.IsNull())
		assert.True(t, data.Password.IsNull())
	})

	t.Run("api key is null with nil preserve (import)", func(t *testing.T) {
		obj := newDatadogMetricsExportAPIResponse(&site)
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, nil)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, "datadoghq.eu", data.DataDogSite.ValueString())
		assert.True(t, data.DataDogApiKey.IsNull())
	})

	t.Run("empty site from API maps to null", func(t *testing.T) {
		empty := platform_v1.EnvironmentObjectMetricsExportDataDogSite("")
		obj := newDatadogMetricsExportAPIResponse(&empty)
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, nil)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.True(t, data.DataDogSite.IsNull())
	})

	t.Run("prometheus export leaves datadog fields null", func(t *testing.T) {
		obj := newMetricsExportAPIResponse(nil, nil, nil)
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, &models.EnvironmentObjectPreserve{})
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.True(t, data.DataDogSite.IsNull())
		assert.True(t, data.DataDogApiKey.IsNull())
	})

	t.Run("link override: site from API, api key preserved", func(t *testing.T) {
		depId := "cmq6m73on0hnl01ktk3xftlwf"
		overrideSite := platform_v1.EnvironmentObjectMetricsExportOverridesDataDogSiteUs5DatadoghqCom
		obj := newDatadogMetricsExportAPIResponse(&site)
		obj.Links = &[]platform_v1.EnvironmentObjectLink{{
			Scope:         platform_v1.EnvironmentObjectLinkScopeDEPLOYMENT,
			ScopeEntityId: depId,
			MetricsExportOverrides: &platform_v1.EnvironmentObjectMetricsExportOverrides{
				DataDogSite: &overrideSite,
			},
		}}
		preserve := &models.EnvironmentObjectPreserve{
			LinkOverrides: map[string]*models.EnvironmentObjectLinkOverridePreserve{
				models.LinkPreserveKey("DEPLOYMENT", depId): {DataDogApiKey: lo.ToPtr("override_dd_key")},
			},
		}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, "us5.datadoghq.com", overrideValueFromLinks(t, data.Links, "data_dog_site"))
		assert.Equal(t, "override_dd_key", overrideValueFromLinks(t, data.Links, "data_dog_api_key"))
	})
}

func TestUnit_EnvironmentObject_ReadFromResponse_MetricsExport_Dynatrace(t *testing.T) {
	endpoint := "https://abc12345.live.dynatrace.com/api/v2/otlp/v1/metrics"

	t.Run("endpoint comes from API, token preserved from plan", func(t *testing.T) {
		obj := newDynatraceMetricsExportAPIResponse(endpoint)
		preserve := &models.EnvironmentObjectPreserve{DynatraceApiToken: lo.ToPtr("dt_token_from_plan")}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, "DYNATRACE", data.ExporterType.ValueString())
		assert.Equal(t, endpoint, data.Endpoint.ValueString())
		assert.Equal(t, "dt_token_from_plan", data.DynatraceApiToken.ValueString())
		assert.True(t, data.DataDogSite.IsNull())
		assert.True(t, data.DataDogApiKey.IsNull())
		assert.True(t, data.BasicToken.IsNull())
	})

	t.Run("masked token is null with nil preserve (import)", func(t *testing.T) {
		obj := newDynatraceMetricsExportAPIResponse(endpoint)
		obj.MetricsExport.DynatraceApiToken = lo.ToPtr("")
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, nil)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.True(t, data.DynatraceApiToken.IsNull())
	})

	t.Run("prometheus export leaves the token null", func(t *testing.T) {
		obj := newMetricsExportAPIResponse(nil, nil, nil)
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, &models.EnvironmentObjectPreserve{})
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.True(t, data.DynatraceApiToken.IsNull())
	})

	t.Run("link override: endpoint from API, token preserved", func(t *testing.T) {
		depId := "cmq6m73on0hnl01ktk3xftlwf"
		overrideEndpoint := "https://other.live.dynatrace.com/api/v2/otlp/v1/metrics"
		obj := newDynatraceMetricsExportAPIResponse(endpoint)
		obj.Links = &[]platform_v1.EnvironmentObjectLink{{
			Scope:         platform_v1.EnvironmentObjectLinkScopeDEPLOYMENT,
			ScopeEntityId: depId,
			MetricsExportOverrides: &platform_v1.EnvironmentObjectMetricsExportOverrides{
				Endpoint: &overrideEndpoint,
			},
		}}
		preserve := &models.EnvironmentObjectPreserve{
			LinkOverrides: map[string]*models.EnvironmentObjectLinkOverridePreserve{
				models.LinkPreserveKey("DEPLOYMENT", depId): {DynatraceApiToken: lo.ToPtr("override_dt_token")},
			},
		}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, overrideEndpoint, overrideValueFromLinks(t, data.Links, "endpoint"))
		assert.Equal(t, "override_dt_token", overrideValueFromLinks(t, data.Links, "dynatrace_api_token"))
	})
}

// TestUnit_EnvironmentObject_ReadFromResponse_LinkOverridesPreserve covers the
// per-link override preserve path: secrets, JSON, and auth_type must survive
// when the API doesn't echo them back. Lookup is keyed by scope:scope_entity_id.
func TestUnit_EnvironmentObject_ReadFromResponse_LinkOverridesPreserve(t *testing.T) {
	deploymentScope := platform_v1.EnvironmentObjectLinkScopeDEPLOYMENT
	depId := "cmq6m73on0hnl01ktk3xftlwf"

	t.Run("airflow_variable link override: secret value falls back to preserve", func(t *testing.T) {
		obj := newAirflowVariableAPIResponse("ws_value", false)
		obj.Links = &[]platform_v1.EnvironmentObjectLink{{
			Scope:                    deploymentScope,
			ScopeEntityId:            depId,
			AirflowVariableOverrides: &platform_v1.EnvironmentObjectAirflowVariableOverrides{Value: ""},
		}}
		preserve := &models.EnvironmentObjectPreserve{
			LinkOverrides: map[string]*models.EnvironmentObjectLinkOverridePreserve{
				models.LinkPreserveKey("DEPLOYMENT", depId): {Value: lo.ToPtr("preserved_override")},
			},
		}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		got := overrideValueFromLinks(t, data.Links, "value")
		assert.Equal(t, "preserved_override", got)
	})

	secretLinkOverrideCases := []struct {
		name string
		obj  *platform_v1.EnvironmentObject
	}{
		{name: "airflow_variable", obj: newAirflowVariableAPIResponse("", true)},
		{name: "environment_variable", obj: newEnvironmentVariableAPIResponse("", true)},
	}
	for _, tc := range secretLinkOverrideCases {
		t.Run(tc.name+" secret link override: omitted overrides fall back to preserve", func(t *testing.T) {
			obj := tc.obj
			obj.Links = &[]platform_v1.EnvironmentObjectLink{{
				Scope:         deploymentScope,
				ScopeEntityId: depId,
			}}
			preserve := &models.EnvironmentObjectPreserve{
				LinkOverrides: map[string]*models.EnvironmentObjectLinkOverridePreserve{
					models.LinkPreserveKey("DEPLOYMENT", depId): {Value: lo.ToPtr("preserved_override")},
				},
			}
			var data models.EnvironmentObject
			diags := data.ReadFromResponse(context.Background(), obj, preserve)
			require.False(t, diags.HasError(), "diags: %v", diags)
			assert.Equal(t, "preserved_override", overrideValueFromLinks(t, data.Links, "value"))
		})
	}

	t.Run("non-secret link override: omitted overrides stay null", func(t *testing.T) {
		obj := newAirflowVariableAPIResponse("ws_value", false)
		obj.Links = &[]platform_v1.EnvironmentObjectLink{{
			Scope:         deploymentScope,
			ScopeEntityId: depId,
		}}
		preserve := &models.EnvironmentObjectPreserve{
			LinkOverrides: map[string]*models.EnvironmentObjectLinkOverridePreserve{
				models.LinkPreserveKey("DEPLOYMENT", depId): {Value: lo.ToPtr("preserved_override")},
			},
		}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		elems := data.Links.Elements()
		require.Len(t, elems, 1)
		overrides := elems[0].(types.Object).Attributes()["overrides"].(types.Object)
		assert.True(t, overrides.IsNull())
	})

	t.Run("metrics_export link override: auth_type + basic_token + password fall back to preserve", func(t *testing.T) {
		exporter := platform_v1.EnvironmentObjectMetricsExportAuthTypeAUTHTOKEN
		_ = exporter
		obj := newMetricsExportAPIResponse(nil, nil, nil)
		obj.Links = &[]platform_v1.EnvironmentObjectLink{{
			Scope:         deploymentScope,
			ScopeEntityId: depId,
			MetricsExportOverrides: &platform_v1.EnvironmentObjectMetricsExportOverrides{
				Endpoint: lo.ToPtr("https://override.example.com/api/v1/write"),
				// API does NOT echo auth_type, basic_token, password
			},
		}}
		preserve := &models.EnvironmentObjectPreserve{
			LinkOverrides: map[string]*models.EnvironmentObjectLinkOverridePreserve{
				models.LinkPreserveKey("DEPLOYMENT", depId): {
					AuthType:   lo.ToPtr("AUTH_TOKEN"),
					BasicToken: lo.ToPtr("override_token"),
					Password:   lo.ToPtr("override_password"),
				},
			},
		}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, "AUTH_TOKEN", overrideValueFromLinks(t, data.Links, "auth_type"))
		assert.Equal(t, "override_token", overrideValueFromLinks(t, data.Links, "basic_token"))
		assert.Equal(t, "override_password", overrideValueFromLinks(t, data.Links, "password"))
	})

	t.Run("connection link override: extra preserve keeps byte-exact JSON", func(t *testing.T) {
		obj := newConnectionAPIResponse(connectionAPI{})
		obj.Links = &[]platform_v1.EnvironmentObjectLink{{
			Scope:         deploymentScope,
			ScopeEntityId: depId,
			ConnectionOverrides: &platform_v1.EnvironmentObjectConnectionOverrides{
				Host: lo.ToPtr("override.example.com"),
			},
		}}
		userExtra := `{"sslmode":"prefer","timeout":15}`
		preserve := &models.EnvironmentObjectPreserve{
			LinkOverrides: map[string]*models.EnvironmentObjectLinkOverridePreserve{
				models.LinkPreserveKey("DEPLOYMENT", depId): {Extra: lo.ToPtr(userExtra)},
			},
		}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.Equal(t, userExtra, overrideValueFromLinks(t, data.Links, "extra"))
	})

	t.Run("preserve key mismatch: link present but key doesn't match → fields stay null/empty", func(t *testing.T) {
		obj := newAirflowVariableAPIResponse("ws_value", false)
		obj.Links = &[]platform_v1.EnvironmentObjectLink{{
			Scope:                    deploymentScope,
			ScopeEntityId:            depId,
			AirflowVariableOverrides: &platform_v1.EnvironmentObjectAirflowVariableOverrides{Value: ""},
		}}
		preserve := &models.EnvironmentObjectPreserve{
			LinkOverrides: map[string]*models.EnvironmentObjectLinkOverridePreserve{
				// Key for a different deployment — should not be consulted
				models.LinkPreserveKey("DEPLOYMENT", "different_deployment_id"): {Value: lo.ToPtr("wrong_match")},
			},
		}
		var data models.EnvironmentObject
		diags := data.ReadFromResponse(context.Background(), obj, preserve)
		require.False(t, diags.HasError(), "diags: %v", diags)
		// API echoed empty value, no preserve match → value is empty (not "wrong_match")
		assert.Equal(t, "", overrideValueFromLinks(t, data.Links, "value"))
	})
}

// --- helpers ---

type connectionAPI struct {
	Host     *string
	Port     *int
	Login    *string
	Schema   *string
	Password *string
	Extra    *map[string]interface{}
}

func newAirflowVariableAPIResponse(value string, isSecret bool) *platform_v1.EnvironmentObject {
	id := "cm6envobjid000airflow"
	scope := platform_v1.EnvironmentObjectScopeWORKSPACE
	return &platform_v1.EnvironmentObject{
		Id:            &id,
		ObjectKey:     "k",
		ObjectType:    platform_v1.EnvironmentObjectObjectTypeAIRFLOWVARIABLE,
		Scope:         scope,
		ScopeEntityId: "ws_id",
		AirflowVariable: &platform_v1.EnvironmentObjectAirflowVariable{
			Value:    value,
			IsSecret: isSecret,
		},
	}
}

func newEnvironmentVariableAPIResponse(value string, isSecret bool) *platform_v1.EnvironmentObject {
	id := "cm6envobjid000envvar"
	scope := platform_v1.EnvironmentObjectScopeWORKSPACE
	return &platform_v1.EnvironmentObject{
		Id:            &id,
		ObjectKey:     "k",
		ObjectType:    platform_v1.EnvironmentObjectObjectTypeENVIRONMENTVARIABLE,
		Scope:         scope,
		ScopeEntityId: "ws_id",
		EnvironmentVariable: &platform_v1.EnvironmentObjectEnvironmentVariable{
			Value:    value,
			IsSecret: isSecret,
		},
	}
}

func newConnectionAPIResponse(c connectionAPI) *platform_v1.EnvironmentObject {
	id := "cm6envobjid000conn"
	scope := platform_v1.EnvironmentObjectScopeWORKSPACE
	return &platform_v1.EnvironmentObject{
		Id:            &id,
		ObjectKey:     "k",
		ObjectType:    platform_v1.EnvironmentObjectObjectTypeCONNECTION,
		Scope:         scope,
		ScopeEntityId: "ws_id",
		Connection: &platform_v1.EnvironmentObjectConnection{
			Type:     "postgres",
			Host:     c.Host,
			Port:     c.Port,
			Login:    c.Login,
			Schema:   c.Schema,
			Password: c.Password,
			Extra:    c.Extra,
		},
	}
}

func newMetricsExportAPIResponse(
	authType *platform_v1.EnvironmentObjectMetricsExportAuthType,
	username *string,
	basicToken *string,
) *platform_v1.EnvironmentObject {
	id := "cm6envobjid000metric"
	scope := platform_v1.EnvironmentObjectScopeWORKSPACE
	return &platform_v1.EnvironmentObject{
		Id:            &id,
		ObjectKey:     "k",
		ObjectType:    platform_v1.EnvironmentObjectObjectTypeMETRICSEXPORT,
		Scope:         scope,
		ScopeEntityId: "ws_id",
		MetricsExport: &platform_v1.EnvironmentObjectMetricsExport{
			Endpoint:     "https://prom.example.com/api/v1/write",
			ExporterType: platform_v1.EnvironmentObjectMetricsExportExporterTypePROMETHEUS,
			AuthType:     authType,
			Username:     username,
			BasicToken:   basicToken,
		},
	}
}

func newDatadogMetricsExportAPIResponse(site *platform_v1.EnvironmentObjectMetricsExportDataDogSite) *platform_v1.EnvironmentObject {
	id := "cm6envobjid000datadog"
	return &platform_v1.EnvironmentObject{
		Id:            &id,
		ObjectKey:     "k",
		ObjectType:    platform_v1.EnvironmentObjectObjectTypeMETRICSEXPORT,
		Scope:         platform_v1.EnvironmentObjectScopeWORKSPACE,
		ScopeEntityId: "ws_id",
		MetricsExport: &platform_v1.EnvironmentObjectMetricsExport{
			ExporterType: platform_v1.EnvironmentObjectMetricsExportExporterTypeDATADOG,
			DataDogSite:  site,
		},
	}
}

func newDynatraceMetricsExportAPIResponse(endpoint string) *platform_v1.EnvironmentObject {
	id := "cm6envobjid00dynatrace"
	return &platform_v1.EnvironmentObject{
		Id:            &id,
		ObjectKey:     "k",
		ObjectType:    platform_v1.EnvironmentObjectObjectTypeMETRICSEXPORT,
		Scope:         platform_v1.EnvironmentObjectScopeWORKSPACE,
		ScopeEntityId: "ws_id",
		MetricsExport: &platform_v1.EnvironmentObjectMetricsExport{
			Endpoint:     endpoint,
			ExporterType: platform_v1.EnvironmentObjectMetricsExportExporterTypeDYNATRACE,
		},
	}
}

// overrideValueFromLinks pulls a string attribute out of the first link's
// overrides nested object. Fails the test if the structure isn't as expected.
func overrideValueFromLinks(t *testing.T, links types.Set, attrName string) string {
	t.Helper()
	require.False(t, links.IsNull() || links.IsUnknown(), "links is null/unknown")
	elems := links.Elements()
	require.Len(t, elems, 1, "expected exactly 1 link")
	linkObj, ok := elems[0].(types.Object)
	require.True(t, ok, "link element is not types.Object")
	linkAttrs := linkObj.Attributes()
	overrides, ok := linkAttrs["overrides"].(types.Object)
	require.True(t, ok, "overrides is not types.Object")
	overrideAttrs := overrides.Attributes()
	val, ok := overrideAttrs[attrName]
	require.True(t, ok, "overrides[%s] not present", attrName)
	// String, Int, etc. — we only need string assertions for the cases above.
	if sv, ok := val.(types.String); ok {
		return sv.ValueString()
	}
	t.Fatalf("overrides[%s] is not types.String, got %T", attrName, val)
	return ""
}

// silence unused (in case the value extractor isn't needed in some compile mode)
var _ = attr.Value(types.StringNull())
var _ = schemas.EnvironmentObjectsElementAttributeTypes
