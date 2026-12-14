package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// RoutineResourceSchemaAttributes returns the attributes for the astro_routine resource.
func RoutineResourceSchemaAttributes() map[string]resourceSchema.Attribute {
	computedString := func(description string) resourceSchema.StringAttribute {
		return resourceSchema.StringAttribute{
			MarkdownDescription: description,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		}
	}
	runLimit := func(description string) resourceSchema.SingleNestedAttribute {
		return resourceSchema.SingleNestedAttribute{
			MarkdownDescription: description + " When left out, Astro's default applies.",
			Optional:            true,
			Attributes: map[string]resourceSchema.Attribute{
				"max_runs": resourceSchema.Int64Attribute{
					MarkdownDescription: "The most runs allowed in any window. A routine runs at most 1,000 times a day.",
					Required:            true,
					Validators:          []validator.Int64{int64validator.Between(1, 1000)},
				},
				"window_hours": resourceSchema.Int64Attribute{
					MarkdownDescription: "The length of the window, in hours.",
					Required:            true,
					Validators:          []validator.Int64{int64validator.Between(1, 168)},
				},
			},
		}
	}
	idSet := func(description string) resourceSchema.SetAttribute {
		return resourceSchema.SetAttribute{
			MarkdownDescription: description,
			ElementType:         types.StringType,
			Optional:            true,
			Computed:            true,
			Default:             setdefault.StaticValue(types.SetValueMust(types.StringType, nil)),
			Validators:          []validator.Set{setvalidator.SizeAtMost(10)},
		}
	}

	return map[string]resourceSchema.Attribute{
		"id": computedString("The routine's ID."),
		"name": resourceSchema.StringAttribute{
			MarkdownDescription: "The routine's name. It starts with a letter or a number.",
			Required:            true,
			Validators:          []validator.String{stringvalidator.LengthBetween(1, 64)},
		},
		"description": resourceSchema.StringAttribute{
			MarkdownDescription: "The routine's description.",
			Optional:            true,
			Validators:          []validator.String{stringvalidator.LengthBetween(1, 1024)},
		},
		"entity_type": resourceSchema.StringAttribute{
			MarkdownDescription: "The scope the routine runs at: `WORKSPACE` or `DEPLOYMENT`. Changing it replaces the routine.",
			Required:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Validators:          []validator.String{stringvalidator.OneOf("WORKSPACE", "DEPLOYMENT")},
		},
		"entity_id": resourceSchema.StringAttribute{
			MarkdownDescription: "The ID of the Workspace or Deployment the routine runs at. Changing it replaces the routine.",
			Required:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"managed_type": resourceSchema.StringAttribute{
			MarkdownDescription: "The Astronomer agent the routine runs, which makes it a `MANAGED` routine: " +
				"`INVESTIGATE_DAG_FAILURES`, which needs a `DAG_FAILURE` trigger, or `DAILY_OPS_REPORT`, which needs a " +
				"`SCHEDULE` trigger. Leave it out for a `CUSTOM` routine, which runs `instructions`. Changing it replaces the routine.",
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Validators:    []validator.String{stringvalidator.OneOf("INVESTIGATE_DAG_FAILURES", "DAILY_OPS_REPORT")},
		},
		"kind": computedString("`MANAGED` when `managed_type` is set, `CUSTOM` otherwise."),
		"instructions": resourceSchema.StringAttribute{
			MarkdownDescription: "The whole prompt of a `CUSTOM` routine, or your guidance for a `MANAGED` one. Required for a `CUSTOM` routine.",
			Optional:            true,
			Validators:          []validator.String{stringvalidator.LengthBetween(1, 20000)},
		},
		"run_as_role": resourceSchema.StringAttribute{
			MarkdownDescription: "The role every run's token carries, such as `DEPLOYMENT_ADMIN`. You must be allowed " +
				"to assign that role at the routine's scope.",
			Required:   true,
			Validators: []validator.String{stringvalidator.LengthBetween(1, 51)},
		},
		"run_timeout_seconds": resourceSchema.Int64Attribute{
			MarkdownDescription: "The limit of one run, in seconds, from `60` to `1800`. Default is `600`.",
			Optional:            true,
			Computed:            true,
			Default:             int64default.StaticInt64(600),
			Validators:          []validator.Int64{int64validator.Between(60, 1800)},
		},
		"is_enabled": resourceSchema.BoolAttribute{
			MarkdownDescription: "Whether the routine's trigger starts runs. Default is `true`.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(true),
		},
		"is_previous_runs_enabled": resourceSchema.BoolAttribute{
			MarkdownDescription: "Whether each run is given the routine's latest completed runs to start from. Default is `false`.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
		},
		"notification_channel_ids": idSet("The IDs of the notification channels that receive the routine's results. " +
			"Only `EMAIL` and `SLACK` channels are accepted. At most 10. Default is none."),
		"mcp_connection_ids": idSet("The IDs of the organization's MCP connections the routine's runs may call. At most 10. Default is none."),
		"trigger": resourceSchema.SingleNestedAttribute{
			MarkdownDescription: "What starts the routine's runs.",
			Required:            true,
			Attributes: map[string]resourceSchema.Attribute{
				"type": resourceSchema.StringAttribute{
					MarkdownDescription: "`SCHEDULE`, which needs `schedule`, or `DAG_FAILURE`, which needs `dag_failure`.",
					Required:            true,
					Validators:          []validator.String{stringvalidator.OneOf("SCHEDULE", "DAG_FAILURE")},
				},
				"schedule": resourceSchema.SingleNestedAttribute{
					MarkdownDescription: "The schedule of a `SCHEDULE` trigger.",
					Optional:            true,
					Attributes: map[string]resourceSchema.Attribute{
						"cron": resourceSchema.StringAttribute{
							MarkdownDescription: "A five-field cron expression, due at most once every 15 minutes.",
							Required:            true,
						},
						"timezone": resourceSchema.StringAttribute{
							MarkdownDescription: "The IANA timezone the cron expression is read in, such as `America/New_York` or `UTC`.",
							Required:            true,
						},
					},
				},
				"dag_failure": resourceSchema.SingleNestedAttribute{
					MarkdownDescription: "The Dags whose failures start a run, for a `DAG_FAILURE` trigger.",
					Optional:            true,
					Attributes: map[string]resourceSchema.Attribute{
						"pattern_matches": resourceSchema.ListNestedAttribute{
							MarkdownDescription: "The patterns a failed Dag's ID must match. A failure must match every entry, " +
								"so list alternatives as values of one entry.",
							Required:   true,
							Validators: []validator.List{listvalidator.SizeBetween(1, 10)},
							NestedObject: resourceSchema.NestedAttributeObject{
								Attributes: map[string]resourceSchema.Attribute{
									"operator_type": resourceSchema.StringAttribute{
										MarkdownDescription: "`IS` and `IS_NOT` compare the whole Dag ID. `INCLUDES` and `EXCLUDES` match a part of it.",
										Required:            true,
										Validators:          []validator.String{stringvalidator.OneOf("IS", "IS_NOT", "INCLUDES", "EXCLUDES")},
									},
									"values": resourceSchema.ListAttribute{
										MarkdownDescription: "The Dag IDs or parts of Dag IDs, in exact letter case. `IS` with the single value `*` matches every Dag.",
										ElementType:         types.StringType,
										Required:            true,
										Validators:          []validator.List{listvalidator.SizeBetween(1, 100)},
									},
								},
							},
						},
						"run_limit":     runLimit("The most runs the trigger starts across all Dags in a window."),
						"dag_run_limit": runLimit("The most runs the trigger starts for any one Dag in a window."),
					},
				},
			},
		},
		"workspace_id":  computedString("The ID of the Workspace the routine belongs to."),
		"deployment_id": computedString("The ID of the Deployment the routine belongs to. Empty for a Workspace routine."),
	}
}
