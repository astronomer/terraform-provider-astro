package schemas

import (
	"context"

	platform_v1 "github.com/astronomer/terraform-provider-astro/internal/clients/platform_v1"
	"github.com/astronomer/terraform-provider-astro/internal/provider/validators"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func ClusterResourceSchemaAttributes(ctx context.Context) map[string]resourceSchema.Attribute {
	return map[string]resourceSchema.Attribute{
		"id": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster identifier",
			Computed:            true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseStateForUnknown(),
			},
		},
		"name": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster name",
			Required:            true,
		},
		"cloud_provider": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster cloud provider - if changed, the cluster will be recreated. Allowed values: `AWS`, `GCP`, `AZURE`.",
			Required:            true,
			Validators: []validator.String{
				stringvalidator.OneOf(
					string(platform_v1.ClusterCloudProviderAWS),
					string(platform_v1.ClusterCloudProviderGCP),
					string(platform_v1.ClusterCloudProviderAZURE),
				),
			},
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.RequiresReplaceIfConfigured(),
			},
		},
		"db_instance_type": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster database instance type",
			Computed:            true,
		},
		"health_status": resourceSchema.SingleNestedAttribute{
			Attributes:          ClusterHealthStatusResourceAttributes(),
			MarkdownDescription: "Cluster health status",
			Computed:            true,
		},
		"region": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster region - if changed, the cluster will be recreated.",
			Required:            true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.RequiresReplaceIfConfigured(),
			},
		},
		"pod_subnet_range": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster pod subnet range - required for 'GCP' clusters. If changed, the cluster will be recreated. Not configurable for 'AZURE' clusters, where it is computed: Astronomer sets it when it moves a cluster to Cilium.",
			Optional:            true,
			Computed:            true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.RequiresReplaceIfConfigured(),
				stringplanmodifier.UseStateForUnknown(),
			},
		},
		"service_peering_range": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster service peering range - required for 'GCP' clusters. If changed, the cluster will be recreated.",
			Optional:            true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.RequiresReplaceIfConfigured(),
			},
		},
		"service_subnet_range": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster service subnet range - required for 'GCP' clusters. If changed, the cluster will be recreated. Not configurable for 'AZURE' clusters, where it is computed: Astronomer sets it when it moves a cluster to Cilium.",
			Optional:            true,
			Computed:            true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.RequiresReplaceIfConfigured(),
				stringplanmodifier.UseStateForUnknown(),
			},
		},
		"vpc_subnet_range": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster VPC subnet range. If changed, the cluster will be recreated.",
			Required:            true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.RequiresReplaceIfConfigured(),
			},
		},
		"secondary_vpc_cidr": resourceSchema.StringAttribute{
			MarkdownDescription: "Secondary CIDR for pod networking (AWS only, /16 to /20). Cannot be changed once set.",
			Optional:            true,
			Computed:            true,
		},
		"metadata": resourceSchema.SingleNestedAttribute{
			Attributes:          ClusterMetadataResourceAttributes(),
			Computed:            true,
			MarkdownDescription: "Cluster metadata",
			PlanModifiers: []planmodifier.Object{
				objectplanmodifier.UseStateForUnknown(),
			},
		},
		"status": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster status",
			Computed:            true,
		},
		"created_at": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster creation timestamp",
			Computed:            true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseStateForUnknown(),
			},
		},
		"updated_at": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster last updated timestamp",
			Computed:            true,
		},
		"type": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster type",
			Required:            true,
			Validators: []validator.String{
				stringvalidator.OneOf(
					string(platform_v1.ClusterTypeDEDICATED),
				),
			},
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.RequiresReplaceIfConfigured(),
			},
		},
		"tenant_id": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster tenant ID",
			Computed:            true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseStateForUnknown(),
			},
		},
		"provider_account": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster provider account",
			Computed:            true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseStateForUnknown(),
			},
		},
		"node_pools": resourceSchema.SetNestedAttribute{
			NestedObject: resourceSchema.NestedAttributeObject{
				Attributes: NodePoolResourceSchemaAttributes(),
			},
			MarkdownDescription: "Cluster node pools",
			Computed:            true,
			PlanModifiers: []planmodifier.Set{
				setplanmodifier.UseStateForUnknown(),
			},
		},
		"workspace_ids": resourceSchema.SetAttribute{
			ElementType:         types.StringType,
			MarkdownDescription: "Cluster workspace IDs",
			Required:            true,
			Validators: []validator.Set{
				setvalidator.ValueStringsAre(validators.IsCuid()),
			},
		},
		"is_limited": resourceSchema.BoolAttribute{
			MarkdownDescription: "Whether the cluster is limited",
			Computed:            true,
		},
		"is_dr_enabled": resourceSchema.BoolAttribute{
			MarkdownDescription: "Whether Disaster Recovery is enabled on the cluster. Supported for `AWS`, `GCP`, and `AZURE` clusters. For `AWS` and `GCP`, DR can only be enabled at cluster creation time; enabling DR on an existing `AWS` or `GCP` cluster requires the admin API. For `AZURE`, DR can be enabled or disabled on an existing cluster via this resource. Can be set to `false` to disable DR on an existing cluster for any provider.",
			Optional:            true,
			Computed:            true,
		},
		"dr_region": resourceSchema.StringAttribute{
			MarkdownDescription: "The secondary region for Disaster Recovery. Required when `is_dr_enabled` is true. Cannot be changed once set.",
			Optional:            true,
			Computed:            true,
		},
		"dr_vpc_subnet_range": resourceSchema.StringAttribute{
			MarkdownDescription: "The VPC subnet range for the Disaster Recovery region. Only valid when `is_dr_enabled` is true. Cannot be changed once set.",
			Optional:            true,
			Computed:            true,
		},
		"dr_secondary_vpc_cidr": resourceSchema.StringAttribute{
			MarkdownDescription: "Secondary CIDR for pod networking in the DR region (AWS only). Cannot be changed once set.",
			Optional:            true,
			Computed:            true,
		},
		"enable_replication_time_control": resourceSchema.BoolAttribute{
			MarkdownDescription: "Whether to enable Replication Time Control for Disaster Recovery task log replication. Only valid when `is_dr_enabled` is true. For `AZURE` clusters: if left unset, this is automatically enabled when `region` and `dr_region` are on the same continent, and left disabled otherwise. Explicitly setting this to `true` when `region` and `dr_region` are on different continents will fail at plan time. You may always explicitly set this to `false`, regardless of the region pair.",
			Optional:            true,
			Computed:            true,
		},
		"is_failed_over": resourceSchema.BoolAttribute{
			MarkdownDescription: "Whether the cluster is currently failed over to the DR region. Set to `true` to trigger failover; set to `false` to fail back.",
			Optional:            true,
			Computed:            true,
			PlanModifiers: []planmodifier.Bool{
				nullWhenDrDisabledBoolPlanModifier{},
			},
		},
		"is_private_network_egress_enabled": resourceSchema.BoolAttribute{
			MarkdownDescription: "Whether Private Network Egress mode is enabled, which disables public Internet connectivity from the cluster's Deployments and metrics exports. For `AWS` clusters only.",
			Optional:            true,
			Computed:            true,
		},
		"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
			Create: true,
			Update: true,
			Delete: true,
		}),
		"dr_pod_subnet_range": resourceSchema.StringAttribute{
			MarkdownDescription: "The disaster recovery subnet range for pods (GCP Only).",
			Optional:            true,
			Computed:            true,
		},
		"dr_service_peering_range": resourceSchema.StringAttribute{
			MarkdownDescription: "The disaster recovery service peering range (GCP Only).",
			Optional:            true,
			Computed:            true,
		},
		"dr_service_subnet_range": resourceSchema.StringAttribute{
			MarkdownDescription: "The disaster recovery service subnet range (GCP Only).",
			Optional:            true,
			Computed:            true,
		},
	}
}

func ClusterDataSourceSchemaAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"id": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster identifier",
			Required:            true,
			Validators:          []validator.String{validators.IsCuid()},
		},
		"name": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster name",
			Computed:            true,
		},
		"cloud_provider": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster cloud provider. Allowed values: `AWS`, `GCP`, `AZURE`.",
			Computed:            true,
		},
		"db_instance_type": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster database instance type",
			Computed:            true,
		},
		"health_status": datasourceSchema.SingleNestedAttribute{
			Attributes:          ClusterHealthStatusDataSourceAttributes(),
			MarkdownDescription: "Cluster health status",
			Computed:            true,
		},
		"region": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster region",
			Computed:            true,
		},
		"pod_subnet_range": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster pod subnet range",
			Computed:            true,
		},
		"service_peering_range": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster service peering range",
			Computed:            true,
		},
		"service_subnet_range": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster service subnet range",
			Computed:            true,
		},
		"vpc_subnet_range": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster VPC subnet range",
			Computed:            true,
		},
		"secondary_vpc_cidr": datasourceSchema.StringAttribute{
			MarkdownDescription: "Secondary CIDR for pod networking (AWS only)",
			Computed:            true,
		},
		"metadata": datasourceSchema.SingleNestedAttribute{
			Attributes:          ClusterMetadataDataSourceAttributes(),
			Computed:            true,
			MarkdownDescription: "Cluster metadata",
		},
		"status": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster status",
			Computed:            true,
		},
		"created_at": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster creation timestamp",
			Computed:            true,
		},
		"updated_at": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster last updated timestamp",
			Computed:            true,
		},
		"type": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster type",
			Computed:            true,
		},
		"tenant_id": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster tenant ID",
			Computed:            true,
		},
		"provider_account": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster provider account",
			Computed:            true,
		},
		"node_pools": datasourceSchema.SetNestedAttribute{
			NestedObject: datasourceSchema.NestedAttributeObject{
				Attributes: NodePoolDataSourceSchemaAttributes(),
			},

			MarkdownDescription: "Cluster node pools",
			Computed:            true,
		},
		"workspace_ids": datasourceSchema.SetAttribute{
			ElementType:         types.StringType,
			MarkdownDescription: "Cluster workspace IDs",
			Computed:            true,
		},
		"tags": datasourceSchema.SetNestedAttribute{
			NestedObject: datasourceSchema.NestedAttributeObject{
				Attributes: ClusterTagDataSourceAttributes(),
			},
			MarkdownDescription: "Cluster tags",
			Computed:            true,
		},
		"is_limited": datasourceSchema.BoolAttribute{
			MarkdownDescription: "Whether the cluster is limited",
			Computed:            true,
		},
		"is_dr_enabled": datasourceSchema.BoolAttribute{
			MarkdownDescription: "Whether Disaster Recovery is enabled on the cluster",
			Computed:            true,
		},
		"dr_region": datasourceSchema.StringAttribute{
			MarkdownDescription: "The secondary region for Disaster Recovery",
			Computed:            true,
		},
		"dr_vpc_subnet_range": datasourceSchema.StringAttribute{
			MarkdownDescription: "The VPC subnet range for the Disaster Recovery region",
			Computed:            true,
		},
		"dr_secondary_vpc_cidr": datasourceSchema.StringAttribute{
			MarkdownDescription: "Secondary CIDR for pod networking in the DR region (AWS only)",
			Computed:            true,
		},
		"enable_replication_time_control": datasourceSchema.BoolAttribute{
			MarkdownDescription: "Whether Replication Time Control is enabled for Disaster Recovery task log replication",
			Computed:            true,
		},
		"is_failed_over": datasourceSchema.BoolAttribute{
			MarkdownDescription: "Whether the cluster is currently failed over to the DR region",
			Computed:            true,
		},
		"is_private_network_egress_enabled": datasourceSchema.BoolAttribute{
			MarkdownDescription: "Whether Private Network Egress mode is enabled, which disables public Internet connectivity from the cluster's Deployments and metrics exports (AWS only)",
			Computed:            true,
		},
		"dr_pod_subnet_range": datasourceSchema.StringAttribute{
			MarkdownDescription: "The disaster recovery subnet range for pods (GCP Only).",
			Computed:            true,
		},
		"dr_service_peering_range": datasourceSchema.StringAttribute{
			MarkdownDescription: "The disaster recovery service peering range (GCP Only).",
			Computed:            true,
		},
		"dr_service_subnet_range": datasourceSchema.StringAttribute{
			MarkdownDescription: "The disaster recovery service subnet range (GCP Only).",
			Computed:            true,
		},
	}
}

func ClusterMetadataAttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"external_ips":    types.SetType{ElemType: types.StringType},
		"kube_dns_ip":     types.StringType,
		"oidc_issuer_url": types.StringType,
	}
}

func ClusterMetadataDataSourceAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"external_ips": datasourceSchema.SetAttribute{
			ElementType:         types.StringType,
			MarkdownDescription: "Cluster external IPs",
			Computed:            true,
		},
		"kube_dns_ip": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster kube DNS IP",
			Computed:            true,
		},
		"oidc_issuer_url": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster OIDC issuer URL",
			Computed:            true,
		},
	}
}

func ClusterMetadataResourceAttributes() map[string]resourceSchema.Attribute {
	return map[string]resourceSchema.Attribute{
		"external_ips": resourceSchema.SetAttribute{
			ElementType:         types.StringType,
			MarkdownDescription: "Cluster external IPs",
			Computed:            true,
		},
		"kube_dns_ip": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster kube DNS IP",
			Computed:            true,
		},
		"oidc_issuer_url": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster OIDC issuer URL",
			Computed:            true,
		},
	}
}

func ClusterTagAttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"key":   types.StringType,
		"value": types.StringType,
	}
}

func ClusterTagDataSourceAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"key": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster tag key",
			Computed:            true,
		},
		"value": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster tag value",
			Computed:            true,
		},
	}
}

func NodePoolAttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                 types.StringType,
		"name":               types.StringType,
		"cluster_id":         types.StringType,
		"cloud_provider":     types.StringType,
		"max_node_count":     types.Int64Type,
		"node_instance_type": types.StringType,
		"is_default":         types.BoolType,
		"supported_astro_machines": types.SetType{
			ElemType: types.StringType,
		},
		"created_at": types.StringType,
		"updated_at": types.StringType,
	}
}

func NodePoolResourceSchemaAttributes() map[string]resourceSchema.Attribute {
	return map[string]resourceSchema.Attribute{
		"id": resourceSchema.StringAttribute{
			MarkdownDescription: "Node pool identifier",
			Computed:            true,
		},
		"name": resourceSchema.StringAttribute{
			MarkdownDescription: "Node pool name",
			Computed:            true,
		},
		"cluster_id": resourceSchema.StringAttribute{
			MarkdownDescription: "Node pool cluster identifier",
			Computed:            true,
		},
		"cloud_provider": resourceSchema.StringAttribute{
			MarkdownDescription: "Node pool cloud provider. Allowed values: `AWS`, `GCP`, `AZURE`.",
			Computed:            true,
		},
		"max_node_count": resourceSchema.Int64Attribute{
			MarkdownDescription: "Node pool maximum node count",
			Computed:            true,
		},
		"node_instance_type": resourceSchema.StringAttribute{
			MarkdownDescription: "Node pool node instance type",
			Computed:            true,
		},
		"is_default": resourceSchema.BoolAttribute{
			MarkdownDescription: "Whether the node pool is the default node pool of the cluster",
			Computed:            true,
		},
		"supported_astro_machines": resourceSchema.SetAttribute{
			ElementType:         types.StringType,
			MarkdownDescription: "Node pool supported Astro machines",
			Computed:            true,
		},
		"created_at": resourceSchema.StringAttribute{
			MarkdownDescription: "Node pool creation timestamp",
			Computed:            true,
		},
		"updated_at": resourceSchema.StringAttribute{
			MarkdownDescription: "Node pool last updated timestamp",
			Computed:            true,
		},
	}
}

func NodePoolDataSourceSchemaAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"id": datasourceSchema.StringAttribute{
			MarkdownDescription: "Node pool identifier",
			Computed:            true,
		},
		"name": datasourceSchema.StringAttribute{
			MarkdownDescription: "Node pool name",
			Computed:            true,
		},
		"cluster_id": datasourceSchema.StringAttribute{
			MarkdownDescription: "Node pool cluster identifier",
			Computed:            true,
		},
		"cloud_provider": datasourceSchema.StringAttribute{
			MarkdownDescription: "Node pool cloud provider. Allowed values: `AWS`, `GCP`, `AZURE`.",
			Computed:            true,
		},
		"max_node_count": datasourceSchema.Int64Attribute{
			MarkdownDescription: "Node pool maximum node count",
			Computed:            true,
		},
		"node_instance_type": datasourceSchema.StringAttribute{
			MarkdownDescription: "Node pool node instance type",
			Computed:            true,
		},
		"is_default": datasourceSchema.BoolAttribute{
			MarkdownDescription: "Whether the node pool is the default node pool of the cluster",
			Computed:            true,
		},
		"supported_astro_machines": datasourceSchema.SetAttribute{
			ElementType:         types.StringType,
			MarkdownDescription: "Node pool supported Astro machines",
			Computed:            true,
		},
		"created_at": datasourceSchema.StringAttribute{
			MarkdownDescription: "Node pool creation timestamp",
			Computed:            true,
		},
		"updated_at": datasourceSchema.StringAttribute{
			MarkdownDescription: "Node pool last updated timestamp",
			Computed:            true,
		},
	}
}

func ClusterHealthStatusAttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"value": types.StringType,
		"details": types.SetType{
			ElemType: types.ObjectType{
				AttrTypes: ClusterHealthStatusDetailAttributeTypes(),
			},
		},
	}
}

func ClusterHealthStatusResourceAttributes() map[string]resourceSchema.Attribute {
	return map[string]resourceSchema.Attribute{
		"value": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster health status value",
			Computed:            true,
		},
		"details": resourceSchema.SetNestedAttribute{
			NestedObject: resourceSchema.NestedAttributeObject{
				Attributes: ClusterHealthStatusDetailResourceAttributes(),
			},
			MarkdownDescription: "Cluster health status details",
			Computed:            true,
		},
	}
}

func ClusterHealthStatusDataSourceAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"value": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster health status value",
			Computed:            true,
		},
		"details": datasourceSchema.SetNestedAttribute{
			NestedObject: datasourceSchema.NestedAttributeObject{
				Attributes: ClusterHealthStatusDetailDataSourceAttributes(),
			},
			MarkdownDescription: "Cluster health status details",
			Computed:            true,
		},
	}
}

func ClusterHealthStatusDetailAttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"code":        types.StringType,
		"description": types.StringType,
		"severity":    types.StringType,
	}
}

func ClusterHealthStatusDetailResourceAttributes() map[string]resourceSchema.Attribute {
	return map[string]resourceSchema.Attribute{
		"code": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster health status detail code",
			Computed:            true,
		},
		"description": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster health status detail description",
			Computed:            true,
		},
		"severity": resourceSchema.StringAttribute{
			MarkdownDescription: "Cluster health status detail severity",
			Computed:            true,
		},
	}
}

func ClusterHealthStatusDetailDataSourceAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"code": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster health status detail code",
			Computed:            true,
		},
		"description": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster health status detail description",
			Computed:            true,
		},
		"severity": datasourceSchema.StringAttribute{
			MarkdownDescription: "Cluster health status detail severity",
			Computed:            true,
		},
	}
}

// nullWhenDrDisabledBoolPlanModifier sets the planned value to null when is_dr_enabled
// is planned as false, and uses the state value when the config value is unknown
// (like UseStateForUnknown but DR-aware).
type nullWhenDrDisabledBoolPlanModifier struct{}

func (m nullWhenDrDisabledBoolPlanModifier) Description(_ context.Context) string {
	return "Sets value to null when DR is disabled, otherwise uses state for unknown."
}

func (m nullWhenDrDisabledBoolPlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m nullWhenDrDisabledBoolPlanModifier) PlanModifyBool(ctx context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	// Check if is_dr_enabled is being set to false in the plan
	var isDrEnabledPlan types.Bool
	diags := req.Plan.GetAttribute(ctx, path.Root("is_dr_enabled"), &isDrEnabledPlan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// If DR is being disabled, plan this attribute as null
	if !isDrEnabledPlan.IsNull() && !isDrEnabledPlan.IsUnknown() && !isDrEnabledPlan.ValueBool() {
		resp.PlanValue = types.BoolNull()
		return
	}

	// Otherwise, behave like UseStateForUnknown
	// Handle both unknown (computed) and null (not set in config) config values
	if !req.ConfigValue.IsUnknown() && !req.ConfigValue.IsNull() {
		return
	}
	if req.State.Raw.IsNull() {
		return
	}

	// If DR is being enabled on a cluster that previously had it disabled (e.g.
	// enabling DR on an existing Azure cluster via update), the prior state's
	// value is stale - it is null only because DR was off, not because that's
	// what this attribute will actually be once DR is on (the API will return a
	// real true/false). Reusing that stale null here would cause a "provider
	// produced inconsistent result after apply" error once the API responds
	// with a concrete value, so leave the plan unknown to be recomputed instead.
	var isDrEnabledState types.Bool
	diags = req.State.GetAttribute(ctx, path.Root("is_dr_enabled"), &isDrEnabledState)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	drNewlyEnabled := (isDrEnabledState.IsNull() || !isDrEnabledState.ValueBool()) &&
		!isDrEnabledPlan.IsNull() && !isDrEnabledPlan.IsUnknown() && isDrEnabledPlan.ValueBool()
	if drNewlyEnabled {
		return
	}

	resp.PlanValue = req.StateValue
}
