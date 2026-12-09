package models_test

import (
	"context"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	platform_v1 "github.com/astronomer/terraform-provider-astro/internal/clients/platform_v1"
	"github.com/astronomer/terraform-provider-astro/internal/provider/models"
	"github.com/astronomer/terraform-provider-astro/internal/utils"
)

func TestUnit_Bundle_ReadFromResponse_DagBundle(t *testing.T) {
	createdAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	bundle := &platform_v1.Bundle{
		Id:                "bundle1",
		IsDagBundle:       true,
		IsDefault:         false,
		Name:              lo.ToPtr("finance"),
		Description:       lo.ToPtr("Finance team Dags"),
		Type:              platform_v1.BundleTypeDEPLOY,
		DeletionIsPending: false,
		CreatedAt:         createdAt,
		UpdatedAt:         createdAt,
	}

	var data models.Bundle
	diags := data.ReadFromResponse(context.Background(), bundle)
	require.False(t, diags.HasError())

	assert.Equal(t, "bundle1", data.Id.ValueString())
	assert.True(t, data.IsDagBundle.ValueBool())
	assert.Equal(t, "finance", data.Name.ValueString())
	assert.Equal(t, "Finance team Dags", data.Description.ValueString())
	assert.Equal(t, "DEPLOY", data.Type.ValueString())
	assert.Equal(t, "2026-01-02T03:04:05Z", data.CreatedAt.ValueString())
	// Fields that only appear for non-Dag bundles or after the first deploy stay null.
	assert.True(t, data.NonDagMountPath.IsNull())
	assert.True(t, data.NonDagBundleType.IsNull())
	assert.True(t, data.DagBundleIds.IsNull())
	assert.True(t, data.LastDeployId.IsNull())
	assert.True(t, data.CurrentVersion.IsNull())
}

func TestUnit_Bundle_ReadFromResponse_NonDagBundle(t *testing.T) {
	bundle := &platform_v1.Bundle{
		Id:               "bundle2",
		IsDagBundle:      false,
		NonDagBundleType: lo.ToPtr("dbt"),
		NonDagMountPath:  lo.ToPtr("/usr/local/airflow/dbt"),
		DagBundleIds:     &[]string{"bundle1"},
		Description:      lo.ToPtr(""),
		LastDeployId:     lo.ToPtr("deploy1"),
		Type:             platform_v1.BundleTypeDEPLOY,
	}

	var data models.Bundle
	diags := data.ReadFromResponse(context.Background(), bundle)
	require.False(t, diags.HasError())

	assert.False(t, data.IsDagBundle.ValueBool())
	assert.True(t, data.Name.IsNull())
	assert.Equal(t, "dbt", data.NonDagBundleType.ValueString())
	assert.Equal(t, "/usr/local/airflow/dbt", data.NonDagMountPath.ValueString())
	assert.Equal(t, "deploy1", data.LastDeployId.ValueString())
	// An empty description from the API is normalized to null.
	assert.True(t, data.Description.IsNull())

	ids, diags := utils.TypesSetToStringSlice(context.Background(), data.DagBundleIds)
	require.False(t, diags.HasError())
	assert.Equal(t, []string{"bundle1"}, ids)
}
