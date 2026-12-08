package resources_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	astronomerprovider "github.com/astronomer/terraform-provider-astro/internal/provider"
	"github.com/astronomer/terraform-provider-astro/internal/utils"
)

// The Deployment referenced by HOSTED_DEPLOYMENT_ID must have Dag deploys enabled.
// A non-Dag bundle is used for the lifecycle steps because Dag bundles also require Airflow 3.
func TestAcc_ResourceBundle(t *testing.T) {
	bundleName := fmt.Sprintf("%v-dbt", utils.GenerateTestResourceName(10))
	deploymentId := os.Getenv("HOSTED_DEPLOYMENT_ID")
	resourceVar := "astro_bundle.test"
	mountPath := fmt.Sprintf("/usr/local/airflow/%v", bundleName)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: astronomerprovider.TestAccProtoV6ProviderFactories,
		PreCheck:                 func() { astronomerprovider.TestAccPreCheck(t) },
		CheckDestroy:             testAccCheckBundleDestroyed(t),
		Steps: []resource.TestStep{
			// Dag bundle without a name — expect plan-time error
			{
				Config:      astronomerprovider.ProviderConfig(t, astronomerprovider.HOSTED) + bundleDagWithoutName(deploymentId),
				ExpectError: regexp.MustCompile(`name.*required`),
			},
			// Non-Dag bundle without a mount path — expect plan-time error
			{
				Config:      astronomerprovider.ProviderConfig(t, astronomerprovider.HOSTED) + bundleNonDagWithoutMountPath(deploymentId),
				ExpectError: regexp.MustCompile(`non_dag_mount_path.*required`),
			},
			// Invalid deployment_id (not a CUID) — expect plan-time error
			{
				Config:      astronomerprovider.ProviderConfig(t, astronomerprovider.HOSTED) + bundleNonDag("not-a-cuid", mountPath, "initial"),
				ExpectError: testAccCuidValidatorError(),
			},
			// Empty non_dag_bundle_type — expect plan-time error
			{
				Config:      astronomerprovider.ProviderConfig(t, astronomerprovider.HOSTED) + bundleNonDagEmptyType(deploymentId, mountPath),
				ExpectError: regexp.MustCompile(`non_dag_bundle_type`),
			},
			// Create
			{
				Config: astronomerprovider.ProviderConfig(t, astronomerprovider.HOSTED) + bundleNonDag(deploymentId, mountPath, "initial"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceVar, "id"),
					resource.TestCheckResourceAttr(resourceVar, "deployment_id", deploymentId),
					resource.TestCheckResourceAttr(resourceVar, "is_dag_bundle", "false"),
					resource.TestCheckResourceAttr(resourceVar, "non_dag_bundle_type", "dbt"),
					resource.TestCheckResourceAttr(resourceVar, "non_dag_mount_path", mountPath),
					resource.TestCheckResourceAttr(resourceVar, "description", "initial"),
					resource.TestCheckResourceAttr(resourceVar, "type", "DEPLOY"),
					resource.TestCheckResourceAttr(resourceVar, "is_default", "false"),
					resource.TestCheckResourceAttrSet(resourceVar, "created_at"),
					resource.TestCheckResourceAttrSet(resourceVar, "updated_at"),
				),
			},
			// Update description in place
			{
				Config: astronomerprovider.ProviderConfig(t, astronomerprovider.HOSTED) + bundleNonDag(deploymentId, mountPath, "updated"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceVar, "description", "updated"),
				),
			},
			// Import via <deployment_id>/<bundle_id>
			{
				ResourceName:      resourceVar,
				ImportState:       true,
				ImportStateIdFunc: testAccBundleImportStateIdFunc(resourceVar),
				ImportStateVerify: true,
			},
		},
	})
}

// Requires a Deployment with Dag deploys enabled that runs Airflow 3 (Dag bundles are Airflow 3 only).
// Skipped unless HOSTED_AIRFLOW3_DEPLOYMENT_ID is set.
func TestAcc_ResourceBundle_DagBundleIds(t *testing.T) {
	deploymentId := os.Getenv("HOSTED_AIRFLOW3_DEPLOYMENT_ID")
	if deploymentId == "" {
		t.Skip("HOSTED_AIRFLOW3_DEPLOYMENT_ID is not set")
	}
	prefix := utils.GenerateTestResourceName(10)
	dagBundleA := fmt.Sprintf("%v-a", prefix)
	dagBundleB := fmt.Sprintf("%v-b", prefix)
	mountPath := fmt.Sprintf("/usr/local/airflow/%v", prefix)
	nonDagVar := "astro_bundle.nondag"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: astronomerprovider.TestAccProtoV6ProviderFactories,
		PreCheck:                 func() { astronomerprovider.TestAccPreCheck(t) },
		CheckDestroy:             testAccCheckBundleDestroyed(t),
		Steps: []resource.TestStep{
			// Create two Dag bundles and a non-Dag bundle served alongside the first
			{
				Config: astronomerprovider.ProviderConfig(t, astronomerprovider.HOSTED) +
					bundleWithDagBundleIds(deploymentId, dagBundleA, dagBundleB, mountPath, "a"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("astro_bundle.dag_a", "is_dag_bundle", "true"),
					resource.TestCheckResourceAttr("astro_bundle.dag_a", "name", dagBundleA),
					resource.TestCheckResourceAttr(nonDagVar, "dag_bundle_ids.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(nonDagVar, "dag_bundle_ids.*", "astro_bundle.dag_a", "id"),
				),
			},
			// Change the set in place to point at the other Dag bundle
			{
				Config: astronomerprovider.ProviderConfig(t, astronomerprovider.HOSTED) +
					bundleWithDagBundleIds(deploymentId, dagBundleA, dagBundleB, mountPath, "b"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(nonDagVar, "dag_bundle_ids.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(nonDagVar, "dag_bundle_ids.*", "astro_bundle.dag_b", "id"),
				),
			},
		},
	})
}

func bundleWithDagBundleIds(deploymentId, nameA, nameB, mountPath, target string) string {
	return fmt.Sprintf(`
resource "astro_bundle" "dag_a" {
	deployment_id = "%[1]v"
	is_dag_bundle = true
	name          = "%[2]v"
}

resource "astro_bundle" "dag_b" {
	deployment_id = "%[1]v"
	is_dag_bundle = true
	name          = "%[3]v"
}

resource "astro_bundle" "nondag" {
	deployment_id       = "%[1]v"
	is_dag_bundle       = false
	non_dag_bundle_type = "dbt"
	non_dag_mount_path  = "%[4]v"
	dag_bundle_ids      = [astro_bundle.dag_%[5]v.id]
}`, deploymentId, nameA, nameB, mountPath, target)
}

func bundleDagWithoutName(deploymentId string) string {
	return fmt.Sprintf(`
resource "astro_bundle" "test" {
	deployment_id = "%v"
	is_dag_bundle = true
}`, deploymentId)
}

func bundleNonDagWithoutMountPath(deploymentId string) string {
	return fmt.Sprintf(`
resource "astro_bundle" "test" {
	deployment_id = "%v"
	is_dag_bundle = false
}`, deploymentId)
}

func bundleNonDag(deploymentId, mountPath, description string) string {
	return fmt.Sprintf(`
resource "astro_bundle" "test" {
	deployment_id       = "%v"
	is_dag_bundle       = false
	non_dag_bundle_type = "dbt"
	non_dag_mount_path  = "%v"
	description         = "%v"
}`, deploymentId, mountPath, description)
}

func bundleNonDagEmptyType(deploymentId, mountPath string) string {
	return fmt.Sprintf(`
resource "astro_bundle" "test" {
	deployment_id       = "%v"
	is_dag_bundle       = false
	non_dag_bundle_type = ""
	non_dag_mount_path  = "%v"
}`, deploymentId, mountPath)
}

func testAccBundleImportStateIdFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("resource %s not found in state", resourceName)
		}
		return fmt.Sprintf("%s/%s", rs.Primary.Attributes["deployment_id"], rs.Primary.ID), nil
	}
}

// testAccCheckBundleDestroyed verifies every astro_bundle in state is gone from the API.
// A bundle that is deleted but still being removed from the Deployment (deletionIsPending) counts as gone.
func testAccCheckBundleDestroyed(t *testing.T) resource.TestCheckFunc {
	t.Helper()
	return func(s *terraform.State) error {
		client, err := utils.GetTestPlatformV1Client(true)
		if err != nil {
			return fmt.Errorf("failed to get test platform client: %v", err)
		}

		for _, rs := range s.RootModule().Resources {
			if rs.Type != "astro_bundle" {
				continue
			}
			resp, err := client.GetBundleWithResponse(
				context.Background(),
				os.Getenv("HOSTED_ORGANIZATION_ID"),
				rs.Primary.Attributes["deployment_id"],
				rs.Primary.ID,
			)
			if err != nil {
				return fmt.Errorf("failed to get bundle %s: %v", rs.Primary.ID, err)
			}
			if resp.StatusCode() == http.StatusNotFound {
				continue
			}
			if resp.JSON200 == nil {
				return fmt.Errorf("unexpected response getting bundle %s: status %d", rs.Primary.ID, resp.StatusCode())
			}
			if !resp.JSON200.DeletionIsPending {
				return fmt.Errorf("bundle %s still exists", rs.Primary.ID)
			}
		}
		return nil
	}
}
