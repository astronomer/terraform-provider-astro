package schemas

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

// is_private_network_egress_enabled must be Optional so AWS clusters can turn Private Network
// Egress on, and Computed so a cluster that never sets it still records what the API reports.
func TestClusterResourceSchemaAttributes_IsPrivateNetworkEgressEnabledIsOptionalAndComputed(t *testing.T) {
	attributes := ClusterResourceSchemaAttributes(context.Background())

	egress, ok := attributes["is_private_network_egress_enabled"]
	assert.True(t, ok, "is_private_network_egress_enabled should exist in the cluster resource schema")
	assert.True(t, egress.IsOptional(), "is_private_network_egress_enabled should be Optional")
	assert.True(t, egress.IsComputed(), "is_private_network_egress_enabled should be Computed so omitting it does not conflict with the API value")
}

// Azure configs can't set these, but the API reports them once a cluster moves to Cilium. Without
// Computed, every plan after that would try to null them.
func TestClusterResourceSchemaAttributes_PrimarySubnetRangesAreOptionalAndComputed(t *testing.T) {
	attributes := ClusterResourceSchemaAttributes(context.Background())

	for _, name := range []string{"pod_subnet_range", "service_subnet_range"} {
		attr, ok := attributes[name]
		assert.True(t, ok, "%s should exist in the cluster resource schema", name)
		assert.True(t, attr.IsOptional(), "%s should be Optional", name)
		assert.True(t, attr.IsComputed(), "%s should be Computed so an API-assigned value does not plan a diff", name)
	}
}

func TestClusterDataSourceSchemaAttributes_IsPrivateNetworkEgressEnabledIsComputed(t *testing.T) {
	attributes := ClusterDataSourceSchemaAttributes()

	egress, ok := attributes["is_private_network_egress_enabled"]
	assert.True(t, ok, "is_private_network_egress_enabled should exist in the cluster data source schema")
	assert.True(t, egress.IsComputed(), "is_private_network_egress_enabled should be Computed")
}

// The astro_clusters data source builds each element from ClustersElementAttributeTypes, so an
// attribute missing there makes the whole data source fail at runtime.
func TestClustersElementAttributeTypesMatchClusterDataSourceSchema(t *testing.T) {
	elementAttributeTypes := ClustersElementAttributeTypes()

	_, ok := elementAttributeTypes["is_private_network_egress_enabled"]
	assert.True(t, ok, "is_private_network_egress_enabled should exist in ClustersElementAttributeTypes")

	for name := range ClusterDataSourceSchemaAttributes() {
		_, ok := elementAttributeTypes[name]
		assert.True(t, ok, "cluster data source attribute %q is missing from ClustersElementAttributeTypes", name)
	}
	assert.Len(t, elementAttributeTypes, len(ClusterDataSourceSchemaAttributes()))
}
