package resources

import (
	"context"
	"fmt"
	"net/http"

	"github.com/astronomer/terraform-provider-astro/internal/clients"
	"github.com/astronomer/terraform-provider-astro/internal/clients/routines"
	"github.com/astronomer/terraform-provider-astro/internal/provider/models"
	"github.com/astronomer/terraform-provider-astro/internal/provider/schemas"
	"github.com/astronomer/terraform-provider-astro/internal/utils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &routineResource{}
	_ resource.ResourceWithConfigure   = &routineResource{}
	_ resource.ResourceWithImportState = &routineResource{}
)

func NewRoutineResource() resource.Resource {
	return &routineResource{}
}

// routineResource manages one Astro routine, an AI agent that Astro runs on a schedule or on a Dag
// failure. It is a beta resource over the labs routines endpoints.
type routineResource struct {
	routinesClient *routines.ClientWithResponses
	organizationId string
}

func (r *routineResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_routine"
}

func (r *routineResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: betaResourceNotice +
			"Manage an Astro routine: an AI agent that Astro runs at the scope of a Workspace or a Deployment, on a " +
			"schedule or when a Dag fails. A `CUSTOM` routine runs your `instructions`; a `MANAGED` routine runs one " +
			"of Astronomer's agents, named in `managed_type`.\n\n" +
			"~> **Labs.** Routines are a Labs feature, turned on per organization. If they are not turned on for your " +
			"organization, every request fails with a \"not available\" error.\n\n" +
			"GitHub repository access is not managed here yet: a routine created by Terraform has none, and access set " +
			"in the Astro UI is left as it is.",
		Attributes: schemas.RoutineResourceSchemaAttributes(),
	}
}

func (r *routineResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	apiClients, ok := req.ProviderData.(models.ApiClientsModel)
	if !ok {
		utils.ResourceApiClientConfigureError(ctx, req, resp)
		return
	}
	if !requireBetaResources(apiClients, "astro_routine", &resp.Diagnostics) {
		return
	}
	r.routinesClient = apiClients.RoutinesClient
	r.organizationId = apiClients.OrganizationId
}

func (r *routineResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data models.RoutineResource
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, diags := createRoutineRequest(ctx, data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.routinesClient.LabsCreateRoutineWithResponse(ctx, r.organizationId, body)
	if err != nil {
		tflog.Error(ctx, "failed to create routine", map[string]interface{}{"error": err})
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create routine, got error: %s", err))
		return
	}
	if _, diagnostic := clients.NormalizeAPIResponseWithBody(ctx, created.HTTPResponse, created.Body, created.JSON200, "create routine"); diagnostic != nil {
		resp.Diagnostics.Append(diagnostic)
		return
	}
	routine := created.JSON200
	addRoutineWarnings(routine, &resp.Diagnostics)

	// The create request has no isEnabled, so a routine planned as disabled is disabled with an update.
	if routine.IsEnabled != data.IsEnabled.ValueBool() {
		updated, diags := r.update(ctx, routine.Id, routines.UpdateRoutineRequest{IsEnabled: data.IsEnabled.ValueBoolPointer()})
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			// Keep the routine in the state, so the next apply updates it instead of creating another.
			resp.Diagnostics.Append(data.ReadFromResponse(ctx, routine)...)
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
		routine = updated
	}

	resp.Diagnostics.Append(data.ReadFromResponse(ctx, routine)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Trace(ctx, fmt.Sprintf("created a routine resource: %v", data.Id.ValueString()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *routineResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data models.RoutineResource
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	got, err := r.routinesClient.LabsGetRoutineWithResponse(ctx, r.organizationId, data.Id.ValueString())
	if err != nil {
		tflog.Error(ctx, "failed to get routine", map[string]interface{}{"error": err})
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to get routine, got error: %s", err))
		return
	}
	statusCode, diagnostic := clients.NormalizeAPIResponseWithBody(ctx, got.HTTPResponse, got.Body, got.JSON200, "read routine")
	if statusCode == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}
	if diagnostic != nil {
		resp.Diagnostics.Append(diagnostic)
		return
	}
	resp.Diagnostics.Append(data.ReadFromResponse(ctx, got.JSON200)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *routineResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data models.RoutineResource
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, diags := updateRoutineRequest(ctx, data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	routine, diags := r.update(ctx, data.Id.ValueString(), body)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(data.ReadFromResponse(ctx, routine)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Trace(ctx, fmt.Sprintf("updated a routine resource: %v", data.Id.ValueString()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *routineResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data models.RoutineResource
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	deleted, err := r.routinesClient.LabsDeleteRoutineWithResponse(ctx, r.organizationId, data.Id.ValueString())
	if err != nil {
		tflog.Error(ctx, "failed to delete routine", map[string]interface{}{"error": err})
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete routine, got error: %s", err))
		return
	}
	statusCode, diagnostic := clients.NormalizeAPIError(ctx, deleted.HTTPResponse, deleted.Body)
	if statusCode != http.StatusNotFound && diagnostic != nil {
		resp.Diagnostics.Append(diagnostic)
		return
	}
	tflog.Trace(ctx, fmt.Sprintf("deleted a routine resource: %v", data.Id.ValueString()))
}

func (r *routineResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *routineResource) update(ctx context.Context, id string, body routines.UpdateRoutineRequest) (*routines.Routine, diag.Diagnostics) {
	var diags diag.Diagnostics
	updated, err := r.routinesClient.LabsUpdateRoutineWithResponse(ctx, r.organizationId, id, body)
	if err != nil {
		tflog.Error(ctx, "failed to update routine", map[string]interface{}{"error": err})
		diags.AddError("Client Error", fmt.Sprintf("Unable to update routine, got error: %s", err))
		return nil, diags
	}
	if _, diagnostic := clients.NormalizeAPIResponseWithBody(ctx, updated.HTTPResponse, updated.Body, updated.JSON200, "update routine"); diagnostic != nil {
		diags.Append(diagnostic)
		return nil, diags
	}
	addRoutineWarnings(updated.JSON200, &diags)
	return updated.JSON200, diags
}

// addRoutineWarnings shows what the API says the routine's runs will miss with their run-as role.
func addRoutineWarnings(routine *routines.Routine, diags *diag.Diagnostics) {
	if routine.Warnings == nil {
		return
	}
	for _, warning := range *routine.Warnings {
		diags.AddWarning(fmt.Sprintf("Routine %q", routine.Name), warning)
	}
}

func createRoutineRequest(ctx context.Context, data models.RoutineResource) (routines.CreateRoutineRequest, diag.Diagnostics) {
	channelIds, diags := utils.TypesSetToStringSlice(ctx, data.NotificationChannelIds)
	mcpIds, d := utils.TypesSetToStringSlice(ctx, data.McpConnectionIds)
	diags.Append(d...)
	body := routines.CreateRoutineRequest{
		Name:                   data.Name.ValueString(),
		Description:            data.Description.ValueStringPointer(),
		EntityType:             routines.CreateRoutineRequestEntityType(data.EntityType.ValueString()),
		EntityId:               data.EntityId.ValueString(),
		Instructions:           data.Instructions.ValueStringPointer(),
		RunAsRole:              data.RunAsRole.ValueString(),
		RunTimeoutSeconds:      intPointer(data.RunTimeoutSeconds),
		IsPreviousRunsEnabled:  data.IsPreviousRunsEnabled.ValueBoolPointer(),
		NotificationChannelIds: &channelIds,
		McpConnectionIds:       &mcpIds,
		Trigger:                triggerRequest(data.Trigger),
	}
	if !data.ManagedType.IsNull() {
		managedType := routines.CreateRoutineRequestManagedType(data.ManagedType.ValueString())
		body.ManagedType = &managedType
	}
	return body, diags
}

// updateRoutineRequest sends every managed field, so the routine ends up as planned whatever was
// changed outside Terraform. GitHub access is left out, which keeps it as it is.
func updateRoutineRequest(ctx context.Context, data models.RoutineResource) (routines.UpdateRoutineRequest, diag.Diagnostics) {
	channelIds, diags := utils.TypesSetToStringSlice(ctx, data.NotificationChannelIds)
	mcpIds, d := utils.TypesSetToStringSlice(ctx, data.McpConnectionIds)
	diags.Append(d...)
	// An empty string removes the description or instructions; a nil one would keep it.
	description, instructions := data.Description.ValueString(), data.Instructions.ValueString()
	trigger := triggerRequest(data.Trigger)
	return routines.UpdateRoutineRequest{
		Name:                   data.Name.ValueStringPointer(),
		Description:            &description,
		Instructions:           &instructions,
		RunAsRole:              data.RunAsRole.ValueStringPointer(),
		RunTimeoutSeconds:      intPointer(data.RunTimeoutSeconds),
		IsEnabled:              data.IsEnabled.ValueBoolPointer(),
		IsPreviousRunsEnabled:  data.IsPreviousRunsEnabled.ValueBoolPointer(),
		NotificationChannelIds: &channelIds,
		McpConnectionIds:       &mcpIds,
		Trigger:                &trigger,
	}, diags
}

func triggerRequest(trigger *models.RoutineTrigger) routines.RoutineTriggerRequest {
	out := routines.RoutineTriggerRequest{Type: routines.RoutineTriggerRequestType(trigger.Type.ValueString())}
	if trigger.Schedule != nil {
		out.Schedule = &routines.RoutineScheduleTriggerSpecRequest{
			Cron:     trigger.Schedule.Cron.ValueString(),
			Timezone: trigger.Schedule.Timezone.ValueString(),
		}
	}
	if trigger.DagFailure != nil {
		failure := &routines.RoutineDagFailureTriggerSpecRequest{
			PatternMatches: []routines.RoutinePatternMatchRequest{},
			RunLimit:       runLimitRequest(trigger.DagFailure.RunLimit),
			DagRunLimit:    runLimitRequest(trigger.DagFailure.DagRunLimit),
		}
		for _, match := range trigger.DagFailure.PatternMatches {
			values := make([]string, 0, len(match.Values))
			for _, v := range match.Values {
				values = append(values, v.ValueString())
			}
			failure.PatternMatches = append(failure.PatternMatches, routines.RoutinePatternMatchRequest{
				EntityType:   routines.RoutinePatternMatchRequestEntityTypeDAGID,
				OperatorType: routines.RoutinePatternMatchRequestOperatorType(match.OperatorType.ValueString()),
				Values:       values,
			})
		}
		out.DagFailure = failure
	}
	return out
}

func runLimitRequest(limit *models.RoutineRunLimit) *routines.RoutineRunLimitRequest {
	if limit == nil {
		return nil
	}
	return &routines.RoutineRunLimitRequest{MaxRuns: int(limit.MaxRuns.ValueInt64()), WindowHours: int(limit.WindowHours.ValueInt64())}
}

func intPointer(v types.Int64) *int {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	return new(int(v.ValueInt64()))
}
