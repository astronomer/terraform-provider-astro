package models

import (
	"context"
	"time"

	"github.com/astronomer/terraform-provider-astro/internal/clients/platform_v1"
	"github.com/astronomer/terraform-provider-astro/internal/utils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Bundle describes the bundle resource.
type Bundle struct {
	Id                types.String `tfsdk:"id"`
	DeploymentId      types.String `tfsdk:"deployment_id"`
	IsDagBundle       types.Bool   `tfsdk:"is_dag_bundle"`
	Name              types.String `tfsdk:"name"`
	Description       types.String `tfsdk:"description"`
	NonDagBundleType  types.String `tfsdk:"non_dag_bundle_type"`
	NonDagMountPath   types.String `tfsdk:"non_dag_mount_path"`
	DagBundleIds      types.Set    `tfsdk:"dag_bundle_ids"`
	Type              types.String `tfsdk:"type"`
	IsDefault         types.Bool   `tfsdk:"is_default"`
	DeletionIsPending types.Bool   `tfsdk:"deletion_is_pending"`
	CurrentVersion    types.String `tfsdk:"current_version"`
	DesiredVersion    types.String `tfsdk:"desired_version"`
	LastDeployId      types.String `tfsdk:"last_deploy_id"`
	CreatedAt         types.String `tfsdk:"created_at"`
	UpdatedAt         types.String `tfsdk:"updated_at"`
}

// ReadFromResponse populates the model from an API Bundle. DeploymentId is not part of
// the response and is left untouched.
func (data *Bundle) ReadFromResponse(ctx context.Context, bundle *platform_v1.Bundle) diag.Diagnostics {
	var diags diag.Diagnostics
	data.Id = types.StringValue(bundle.Id)
	data.IsDagBundle = types.BoolValue(bundle.IsDagBundle)
	data.Name = types.StringPointerValue(bundle.Name)
	// The API may return an empty description once it has been cleared; treat it as unset.
	if bundle.Description != nil && *bundle.Description == "" {
		data.Description = types.StringNull()
	} else {
		data.Description = types.StringPointerValue(bundle.Description)
	}
	data.NonDagBundleType = types.StringPointerValue(bundle.NonDagBundleType)
	data.NonDagMountPath = types.StringPointerValue(bundle.NonDagMountPath)
	data.Type = types.StringValue(string(bundle.Type))
	data.IsDefault = types.BoolValue(bundle.IsDefault)
	data.DeletionIsPending = types.BoolValue(bundle.DeletionIsPending)
	data.CurrentVersion = types.StringPointerValue(bundle.CurrentVersion)
	data.DesiredVersion = types.StringPointerValue(bundle.DesiredVersion)
	data.LastDeployId = types.StringPointerValue(bundle.LastDeployId)
	data.CreatedAt = types.StringValue(bundle.CreatedAt.Format(time.RFC3339))
	data.UpdatedAt = types.StringValue(bundle.UpdatedAt.Format(time.RFC3339))

	// Dag bundles have no dag_bundle_ids, which the API omits rather than returns empty.
	data.DagBundleIds = types.SetNull(types.StringType)
	if bundle.DagBundleIds != nil {
		var d diag.Diagnostics
		data.DagBundleIds, d = utils.StringSet(bundle.DagBundleIds)
		diags.Append(d...)
	}
	return diags
}
