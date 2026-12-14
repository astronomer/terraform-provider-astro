package models

import (
	"context"

	"github.com/astronomer/terraform-provider-astro/internal/clients/routines"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// RoutineResource describes the astro_routine resource data model.
type RoutineResource struct {
	Id                     types.String    `tfsdk:"id"`
	Name                   types.String    `tfsdk:"name"`
	Description            types.String    `tfsdk:"description"`
	EntityType             types.String    `tfsdk:"entity_type"`
	EntityId               types.String    `tfsdk:"entity_id"`
	ManagedType            types.String    `tfsdk:"managed_type"`
	Kind                   types.String    `tfsdk:"kind"`
	Instructions           types.String    `tfsdk:"instructions"`
	RunAsRole              types.String    `tfsdk:"run_as_role"`
	RunTimeoutSeconds      types.Int64     `tfsdk:"run_timeout_seconds"`
	IsEnabled              types.Bool      `tfsdk:"is_enabled"`
	IsPreviousRunsEnabled  types.Bool      `tfsdk:"is_previous_runs_enabled"`
	NotificationChannelIds types.Set       `tfsdk:"notification_channel_ids"`
	McpConnectionIds       types.Set       `tfsdk:"mcp_connection_ids"`
	Trigger                *RoutineTrigger `tfsdk:"trigger"`
	WorkspaceId            types.String    `tfsdk:"workspace_id"`
	DeploymentId           types.String    `tfsdk:"deployment_id"`
}

type RoutineTrigger struct {
	Type       types.String       `tfsdk:"type"`
	Schedule   *RoutineSchedule   `tfsdk:"schedule"`
	DagFailure *RoutineDagFailure `tfsdk:"dag_failure"`
}

type RoutineSchedule struct {
	Cron     types.String `tfsdk:"cron"`
	Timezone types.String `tfsdk:"timezone"`
}

type RoutineDagFailure struct {
	PatternMatches []RoutinePatternMatch `tfsdk:"pattern_matches"`
	RunLimit       *RoutineRunLimit      `tfsdk:"run_limit"`
	DagRunLimit    *RoutineRunLimit      `tfsdk:"dag_run_limit"`
}

type RoutinePatternMatch struct {
	OperatorType types.String   `tfsdk:"operator_type"`
	Values       []types.String `tfsdk:"values"`
}

type RoutineRunLimit struct {
	MaxRuns     types.Int64 `tfsdk:"max_runs"`
	WindowHours types.Int64 `tfsdk:"window_hours"`
}

// ReadFromResponse fills the model from the API's routine, keeping the receiver's run limits as
// the guide to which ones the configuration manages.
func (data *RoutineResource) ReadFromResponse(ctx context.Context, routine *routines.Routine) diag.Diagnostics {
	var diags diag.Diagnostics
	data.Id = types.StringValue(routine.Id)
	data.Name = types.StringValue(routine.Name)
	data.Description = stringOrNull(routine.Description)
	data.EntityType = types.StringValue(string(routine.EntityType))
	data.EntityId = types.StringValue(routine.EntityId)
	data.ManagedType = types.StringNull()
	if routine.ManagedType != nil {
		data.ManagedType = types.StringValue(string(*routine.ManagedType))
	}
	data.Kind = types.StringValue(string(routine.Kind))
	data.Instructions = stringOrNull(routine.Instructions)
	data.RunAsRole = types.StringValue(routine.RunAsRole)
	data.RunTimeoutSeconds = types.Int64Value(int64(routine.RunTimeoutSeconds))
	data.IsEnabled = types.BoolValue(routine.IsEnabled)
	data.IsPreviousRunsEnabled = types.BoolValue(routine.IsPreviousRunsEnabled)

	channelIds := make([]string, 0, len(routine.NotificationChannels))
	for _, channel := range routine.NotificationChannels {
		channelIds = append(channelIds, channel.Id)
	}
	var d diag.Diagnostics
	data.NotificationChannelIds, d = types.SetValueFrom(ctx, types.StringType, channelIds)
	diags.Append(d...)
	mcpIds := make([]string, 0, len(routine.McpConnections))
	for _, connection := range routine.McpConnections {
		mcpIds = append(mcpIds, connection.Id)
	}
	data.McpConnectionIds, d = types.SetValueFrom(ctx, types.StringType, mcpIds)
	diags.Append(d...)

	data.Trigger = triggerFromResponse(routine.Trigger, data.Trigger)
	data.WorkspaceId = stringOrNull(routine.WorkspaceId)
	data.DeploymentId = stringOrNull(routine.DeploymentId)
	return diags
}

func triggerFromResponse(trigger routines.RoutineTrigger, prior *RoutineTrigger) *RoutineTrigger {
	out := &RoutineTrigger{Type: types.StringValue(string(trigger.Type))}
	if trigger.Schedule != nil {
		out.Schedule = &RoutineSchedule{
			Cron:     types.StringValue(trigger.Schedule.Cron),
			Timezone: types.StringValue(trigger.Schedule.Timezone),
		}
	}
	if trigger.DagFailure != nil {
		var priorFailure *RoutineDagFailure
		if prior != nil {
			priorFailure = prior.DagFailure
		}
		failure := &RoutineDagFailure{}
		for _, match := range trigger.DagFailure.PatternMatches {
			values := make([]types.String, 0, len(match.Values))
			for _, v := range match.Values {
				values = append(values, types.StringValue(v))
			}
			failure.PatternMatches = append(failure.PatternMatches, RoutinePatternMatch{
				OperatorType: types.StringValue(string(match.OperatorType)),
				Values:       values,
			})
		}
		failure.RunLimit = runLimitFromResponse(trigger.DagFailure.RunLimit, priorFailure != nil && priorFailure.RunLimit != nil)
		failure.DagRunLimit = runLimitFromResponse(trigger.DagFailure.DagRunLimit, priorFailure != nil && priorFailure.DagRunLimit != nil)
		out.DagFailure = failure
	}
	return out
}

// runLimitFromResponse leaves out a limit Astro chose by default, unless the configuration sets
// it: a configured limit that equals the default must not read back as unset.
func runLimitFromResponse(limit routines.RoutineRunLimit, configured bool) *RoutineRunLimit {
	if limit.IsDefault && !configured {
		return nil
	}
	return &RoutineRunLimit{MaxRuns: types.Int64Value(int64(limit.MaxRuns)), WindowHours: types.Int64Value(int64(limit.WindowHours))}
}

func stringOrNull(s *string) types.String {
	if s == nil || *s == "" {
		return types.StringNull()
	}
	return types.StringValue(*s)
}
