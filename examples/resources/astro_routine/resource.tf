# astro_routine is a beta resource. Its schema and behavior can change in any release of the
# provider, so pin the provider version and turn beta resources on in the provider block.
provider "astro" {
  organization_id       = "cljzz64cc001n01mln1p12345"
  enable_beta_resources = true
}

# A managed routine that investigates the failures of the ETL Dags of a Deployment.
resource "astro_routine" "investigate_failures" {
  name         = "Investigate ETL failures"
  entity_type  = "DEPLOYMENT"
  entity_id    = "clm8qv74h000008mlf08scq7k"
  managed_type = "INVESTIGATE_DAG_FAILURES"
  run_as_role  = "DEPLOYMENT_ADMIN"
  instructions = "Check the upstream source tables before the task code."

  notification_channel_ids = ["clm8qv74h000008mlf08scq7m"]

  trigger = {
    type = "DAG_FAILURE"
    dag_failure = {
      pattern_matches = [{ operator_type = "INCLUDES", values = ["etl_"] }]
      run_limit       = { max_runs = 20, window_hours = 24 }
    }
  }
}

# A custom routine that runs every weekday morning at the scope of a Workspace.
resource "astro_routine" "morning_check" {
  name         = "Morning check"
  entity_type  = "WORKSPACE"
  entity_id    = "clm8qv74h000008mlf08scq7n"
  run_as_role  = "WORKSPACE_MEMBER"
  instructions = "List the Dags that failed overnight and the first error of each."

  trigger = {
    type     = "SCHEDULE"
    schedule = { cron = "0 7 * * 1-5", timezone = "America/New_York" }
  }
}
