package resources

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/astronomer/terraform-provider-astro/internal/clients"
	platform_v1 "github.com/astronomer/terraform-provider-astro/internal/clients/platform_v1"
	"github.com/astronomer/terraform-provider-astro/internal/provider/models"
	"github.com/astronomer/terraform-provider-astro/internal/provider/schemas"
	"github.com/astronomer/terraform-provider-astro/internal/utils"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/samber/lo"
)

var _ resource.Resource = &bundleResource{}
var _ resource.ResourceWithImportState = &bundleResource{}
var _ resource.ResourceWithConfigure = &bundleResource{}
var _ resource.ResourceWithValidateConfig = &bundleResource{}

func NewBundleResource() resource.Resource {
	return &bundleResource{}
}

type bundleResource struct {
	platformV1Client *platform_v1.ClientWithResponses
	organizationId   string
}

func (r *bundleResource) Metadata(
	ctx context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_bundle"
}

func (r *bundleResource) Schema(
	ctx context.Context,
	req resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Bundle resource. Manages a Dag bundle (requires Airflow 3) or a non-Dag bundle, such as a dbt project, on a Deployment with Dag deploys enabled. " +
			"A bundle has no version until its first deploy.",
		Attributes: schemas.BundleResourceSchemaAttributes(),
	}
}

func (r *bundleResource) Configure(
	ctx context.Context,
	req resource.ConfigureRequest,
	resp *resource.ConfigureResponse,
) {
	if req.ProviderData == nil {
		return
	}
	apiClients, ok := req.ProviderData.(models.ApiClientsModel)
	if !ok {
		utils.ResourceApiClientConfigureError(ctx, req, resp)
		return
	}
	r.platformV1Client = apiClients.PlatformV1Client
	r.organizationId = apiClients.OrganizationId
}

// ValidateConfig enforces the Dag / non-Dag field combinations documented by the API:
// Dag bundles need `name`; non-Dag bundles need `non_dag_mount_path`; every other
// bundle-kind-specific attribute is only valid for its own kind.
func (r *bundleResource) ValidateConfig(
	ctx context.Context,
	req resource.ValidateConfigRequest,
	resp *resource.ValidateConfigResponse,
) {
	var data models.Bundle
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() || data.IsDagBundle.IsUnknown() || data.IsDagBundle.IsNull() {
		return
	}

	requireAttr := func(attribute string, value attr.Value, kind string) {
		if value.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root(attribute),
				"Missing attribute",
				fmt.Sprintf("`%s` is required when `is_dag_bundle` is %s.", attribute, kind),
			)
		}
	}
	forbidAttr := func(attribute string, value attr.Value, kind string) {
		if !value.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root(attribute),
				"Invalid attribute",
				fmt.Sprintf("`%s` is only valid when `is_dag_bundle` is %s.", attribute, kind),
			)
		}
	}

	if data.IsDagBundle.ValueBool() {
		requireAttr("name", data.Name, "true")
		forbidAttr("non_dag_mount_path", data.NonDagMountPath, "false")
		forbidAttr("non_dag_bundle_type", data.NonDagBundleType, "false")
		forbidAttr("dag_bundle_ids", data.DagBundleIds, "false")
		return
	}

	requireAttr("non_dag_mount_path", data.NonDagMountPath, "false")
	forbidAttr("name", data.Name, "true")
}

func (r *bundleResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var data models.Bundle
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	isDag := data.IsDagBundle.ValueBool()
	createReq := platform_v1.CreateBundleRequest{
		Type:             platform_v1.DEPLOY,
		IsDagBundle:      &isDag,
		Name:             data.Name.ValueStringPointer(),
		Description:      data.Description.ValueStringPointer(),
		NonDagBundleType: data.NonDagBundleType.ValueStringPointer(),
		NonDagMountPath:  data.NonDagMountPath.ValueStringPointer(),
	}
	dagBundleIds, diags := dagBundleIdsFromSet(ctx, data.DagBundleIds)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}
	createReq.DagBundleIds = dagBundleIds

	createResp, err := r.platformV1Client.CreateBundleWithResponse(ctx, r.organizationId, data.DeploymentId.ValueString(), createReq)
	if err != nil {
		tflog.Error(ctx, "failed to create bundle", map[string]interface{}{"error": err})
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create bundle, got error: %s", err))
		return
	}
	_, diagnostic := clients.NormalizeAPIResponseWithBody(ctx, createResp.HTTPResponse, createResp.Body, createResp.JSON200, "create bundle")
	if diagnostic != nil {
		resp.Diagnostics.Append(diagnostic)
		return
	}

	resp.Diagnostics.Append(data.ReadFromResponse(ctx, createResp.JSON200)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Trace(ctx, fmt.Sprintf("created a bundle resource: %v", data.Id.ValueString()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *bundleResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var data models.Bundle
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	getResp, err := r.platformV1Client.GetBundleWithResponse(ctx, r.organizationId, data.DeploymentId.ValueString(), data.Id.ValueString())
	if err != nil {
		tflog.Error(ctx, "failed to get bundle", map[string]interface{}{"error": err})
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to get bundle, got error: %s", err))
		return
	}
	statusCode, diagnostic := clients.NormalizeAPIResponseWithBody(ctx, getResp.HTTPResponse, getResp.Body, getResp.JSON200, "read bundle")
	if statusCode == http.StatusNotFound || (getResp.JSON200 != nil && getResp.JSON200.DeletionIsPending) {
		resp.State.RemoveResource(ctx)
		return
	}
	if diagnostic != nil {
		resp.Diagnostics.Append(diagnostic)
		return
	}

	resp.Diagnostics.Append(data.ReadFromResponse(ctx, getResp.JSON200)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Trace(ctx, fmt.Sprintf("read a bundle resource: %v", data.Id.ValueString()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *bundleResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	var data models.Bundle
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Only description and dag_bundle_ids are mutable; everything else RequiresReplace.
	// A null description in the plan means it was removed, so send an empty string to clear it.
	updateReq := platform_v1.UpdateBundleRequest{
		Description: lo.ToPtr(data.Description.ValueString()),
	}
	dagBundleIds, diags := dagBundleIdsFromSet(ctx, data.DagBundleIds)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}
	updateReq.DagBundleIds = dagBundleIds

	updateResp, err := r.platformV1Client.UpdateBundleWithResponse(ctx, r.organizationId, data.DeploymentId.ValueString(), data.Id.ValueString(), updateReq)
	if err != nil {
		tflog.Error(ctx, "failed to update bundle", map[string]interface{}{"error": err})
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update bundle, got error: %s", err))
		return
	}
	_, diagnostic := clients.NormalizeAPIResponseWithBody(ctx, updateResp.HTTPResponse, updateResp.Body, updateResp.JSON200, "update bundle")
	if diagnostic != nil {
		resp.Diagnostics.Append(diagnostic)
		return
	}

	resp.Diagnostics.Append(data.ReadFromResponse(ctx, updateResp.JSON200)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Trace(ctx, fmt.Sprintf("updated a bundle resource: %v", data.Id.ValueString()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *bundleResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	var data models.Bundle
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	delResp, err := r.platformV1Client.DeleteBundleWithResponse(ctx, r.organizationId, data.DeploymentId.ValueString(), data.Id.ValueString())
	if err != nil {
		tflog.Error(ctx, "failed to delete bundle", map[string]interface{}{"error": err})
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete bundle, got error: %s", err))
		return
	}
	statusCode, diagnostic := clients.NormalizeAPIError(ctx, delResp.HTTPResponse, delResp.Body)
	if statusCode != http.StatusNotFound && diagnostic != nil {
		resp.Diagnostics.Append(diagnostic)
		return
	}

	tflog.Trace(ctx, fmt.Sprintf("deleted a bundle resource: %v", data.Id.ValueString()))
}

// dagBundleIdsFromSet converts the dag_bundle_ids attribute into the API's optional list.
// A null or unknown set yields nil so the field is omitted from the request.
func dagBundleIdsFromSet(ctx context.Context, set types.Set) (*[]string, diag.Diagnostics) {
	if set.IsNull() || set.IsUnknown() {
		return nil, nil
	}
	ids, diags := utils.TypesSetToStringSlice(ctx, set)
	if diags.HasError() {
		return nil, diags
	}
	return &ids, nil
}

func (r *bundleResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	// Import ID format: <deployment_id>/<bundle_id>
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "Import ID must be in the format `<deployment_id>/<bundle_id>`")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("deployment_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}
