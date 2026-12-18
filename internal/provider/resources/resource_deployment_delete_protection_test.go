package resources

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"

	"github.com/astronomer/terraform-provider-astro/internal/provider/models"
)

func TestUnit_ValidateHybridConfig_DeleteProtection(t *testing.T) {
	const summary = "is_delete_protected is not allowed for 'HYBRID' deployment"
	hasSummary := func(data *models.DeploymentResource) bool {
		for _, d := range validateHybridConfig(context.Background(), data) {
			if d.Summary() == summary {
				return true
			}
		}
		return false
	}

	assert.True(t, hasSummary(&models.DeploymentResource{IsDeleteProtected: types.BoolValue(true)}))
	assert.False(t, hasSummary(&models.DeploymentResource{IsDeleteProtected: types.BoolValue(false)}))
	assert.False(t, hasSummary(&models.DeploymentResource{IsDeleteProtected: types.BoolNull()}))
}
