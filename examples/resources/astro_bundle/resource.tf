# A Dag bundle (requires Airflow 3 and Dag deploys enabled on the Deployment)
resource "astro_bundle" "finance" {
  deployment_id = "clhpichn8002m01mqa4ocs7g6"
  is_dag_bundle = true
  name          = "finance"
  description   = "Finance team Dags"
}

# A non-Dag bundle, such as a dbt project, mounted on the Airflow component pods
resource "astro_bundle" "dbt" {
  deployment_id       = "clhpichn8002m01mqa4ocs7g6"
  is_dag_bundle       = false
  non_dag_bundle_type = "dbt"
  non_dag_mount_path  = "/usr/local/airflow/dbt"
  dag_bundle_ids      = [astro_bundle.finance.id]
}

# Import an existing bundle
import {
  id = "clhpichn8002m01mqa4ocs7g6/clv9bundleid000000000000" # <deployment_id>/<bundle_id>
  to = astro_bundle.finance
}
