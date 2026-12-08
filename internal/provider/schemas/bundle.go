package schemas

import (
	"regexp"

	"github.com/astronomer/terraform-provider-astro/internal/provider/validators"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func BundleResourceSchemaAttributes() map[string]resourceSchema.Attribute {
	return map[string]resourceSchema.Attribute{
		"id": resourceSchema.StringAttribute{
			MarkdownDescription: "Bundle identifier",
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"deployment_id": resourceSchema.StringAttribute{
			MarkdownDescription: "The ID of the Deployment the bundle belongs to. The Deployment must have Dag deploys enabled.",
			Required:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Validators:          []validator.String{validators.IsCuid()},
		},
		"is_dag_bundle": resourceSchema.BoolAttribute{
			MarkdownDescription: "Whether to create a Dag bundle (requires `name`; requires Airflow 3) or a non-Dag bundle, such as a dbt project (requires `non_dag_mount_path`).",
			Required:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
		},
		"name": resourceSchema.StringAttribute{
			MarkdownDescription: "The bundle's name. Required for, and only valid for, Dag bundles. Lowercase letters, numbers, dashes, and underscores, up to 32 characters; may not be `main`.",
			Optional:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Validators: []validator.String{
				stringvalidator.LengthAtMost(32),
				stringvalidator.RegexMatches(regexp.MustCompile(`^[a-z0-9_-]+$`), "must contain only lowercase letters, numbers, dashes, and underscores"),
				stringvalidator.NoneOf("main"),
			},
		},
		"description": resourceSchema.StringAttribute{
			MarkdownDescription: "The bundle's description. Up to 500 characters.",
			Optional:            true,
			Validators:          []validator.String{stringvalidator.LengthBetween(1, 500)},
		},
		"non_dag_bundle_type": resourceSchema.StringAttribute{
			MarkdownDescription: "The kind of files the bundle contains, such as `dbt`. Only valid for non-Dag bundles.",
			Optional:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Validators:          []validator.String{stringvalidator.LengthBetween(1, 64)},
		},
		"non_dag_mount_path": resourceSchema.StringAttribute{
			MarkdownDescription: "The absolute path where Astro mounts the bundle on the Airflow component pods, such as `/usr/local/airflow/dbt`. Required for, and only valid for, non-Dag bundles.",
			Optional:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Validators: []validator.String{
				stringvalidator.LengthAtMost(256),
				stringvalidator.RegexMatches(regexp.MustCompile(`^/`), "must be an absolute path"),
			},
		},
		"dag_bundle_ids": resourceSchema.SetAttribute{
			MarkdownDescription: "The IDs of the Dag bundles that Astro serves this bundle alongside. Only valid for non-Dag bundles; defaults to the Deployment's default Dag bundle.",
			Optional:            true,
			Computed:            true,
			ElementType:         types.StringType,
			PlanModifiers:       []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
			Validators:          []validator.Set{setvalidator.SizeBetween(1, 1000)},
		},
		"type": resourceSchema.StringAttribute{
			MarkdownDescription: "The bundle's type. Always `DEPLOY`.",
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"is_default": resourceSchema.BoolAttribute{
			MarkdownDescription: "Whether the bundle is the Deployment's default Dag bundle.",
			Computed:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"deletion_is_pending": resourceSchema.BoolAttribute{
			MarkdownDescription: "Whether the bundle has been deleted but is still on the Deployment.",
			Computed:            true,
		},
		"current_version": resourceSchema.StringAttribute{
			MarkdownDescription: "The bundle version most recently reported as running on the Deployment.",
			Computed:            true,
		},
		"desired_version": resourceSchema.StringAttribute{
			MarkdownDescription: "The bundle version the Deployment is configured to run.",
			Computed:            true,
		},
		"last_deploy_id": resourceSchema.StringAttribute{
			MarkdownDescription: "The ID of the deploy that last changed the bundle. Set only after the bundle's first deploy.",
			Computed:            true,
		},
		"created_at": resourceSchema.StringAttribute{
			MarkdownDescription: "Bundle creation timestamp",
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"updated_at": resourceSchema.StringAttribute{
			MarkdownDescription: "Bundle last updated timestamp",
			Computed:            true,
		},
	}
}
