package resources

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	platform_v1 "github.com/astronomer/terraform-provider-astro/internal/clients/platform_v1"
)

func TestUnit_BuildPreserve_MetricsExportHeaders(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name    string
		headers types.Map
		want    map[string]string
	}{
		{
			name:    "configured",
			headers: types.MapValueMust(types.StringType, map[string]attr.Value{"Authorization": types.StringValue("Bearer t")}),
			want:    map[string]string{"Authorization": "Bearer t"},
		},
		{
			name:    "null element skipped",
			headers: types.MapValueMust(types.StringType, map[string]attr.Value{"A": types.StringNull(), "B": types.StringValue("x")}),
			want:    map[string]string{"B": "x"},
		},
		{
			name:    "null",
			headers: types.MapNull(types.StringType),
		},
		{
			name:    "unknown",
			headers: types.MapUnknown(types.StringType),
		},
	}
	for _, tt := range tests {
		t.Run("object/"+tt.name, func(t *testing.T) {
			data := newMetricsExportModel("PROMETHEUS")
			data.Headers = tt.headers
			preserve, diags := buildPreserveFromModel(ctx, &data)
			require.False(t, diags.HasError(), "diags: %v", diags)
			if tt.want == nil {
				assert.Nil(t, preserve.MetricsExportHeaders)
				return
			}
			assert.Equal(t, tt.want, preserve.MetricsExportHeaders)
		})
		t.Run("link override/"+tt.name, func(t *testing.T) {
			lop, diags := extractLinkOverridePreserve(ctx, newOverrides(map[string]attr.Value{"headers": tt.headers}))
			require.False(t, diags.HasError(), "diags: %v", diags)
			if tt.want == nil {
				assert.Nil(t, lop.Headers)
				return
			}
			assert.Equal(t, tt.want, lop.Headers)
		})
	}
}

func TestUnit_EnvironmentObject_MetricsExport_MaskedHeadersRoundTrip(t *testing.T) {
	ctx := context.Background()
	configured := types.MapValueMust(types.StringType, map[string]attr.Value{"Authorization": types.StringValue("Bearer t")})
	plan := newMetricsExportModel("PROMETHEUS")
	plan.Headers = configured
	plan.Links = newLinks(t, newOverrides(map[string]attr.Value{"headers": configured}))
	preserve, diags := buildPreserveFromModel(ctx, &plan)
	require.False(t, diags.HasError(), "diags: %v", diags)

	id := "cm6envobjid000metric"
	masked := map[string]string{"Authorization": ""}
	resp := &platform_v1.EnvironmentObject{
		Id:            &id,
		ObjectKey:     "k",
		ObjectType:    platform_v1.EnvironmentObjectObjectTypeMETRICSEXPORT,
		Scope:         platform_v1.EnvironmentObjectScopeWORKSPACE,
		ScopeEntityId: "ws_id",
		MetricsExport: &platform_v1.EnvironmentObjectMetricsExport{
			Endpoint:     "https://prom.example.com/api/v1/write",
			ExporterType: platform_v1.EnvironmentObjectMetricsExportExporterTypePROMETHEUS,
			Headers:      &masked,
		},
		Links: &[]platform_v1.EnvironmentObjectLink{{
			Scope:                  platform_v1.EnvironmentObjectLinkScopeDEPLOYMENT,
			ScopeEntityId:          "clx44jyu001m201m5dzsbexqr",
			MetricsExportOverrides: &platform_v1.EnvironmentObjectMetricsExportOverrides{Headers: &masked},
		}},
	}

	diags = plan.ReadFromResponse(ctx, resp, preserve)
	require.False(t, diags.HasError(), "diags: %v", diags)
	assert.Equal(t, configured, plan.Headers)
	overrides := plan.Links.Elements()[0].(types.Object).Attributes()["overrides"].(types.Object)
	assert.Equal(t, configured, overrides.Attributes()["headers"])
}
