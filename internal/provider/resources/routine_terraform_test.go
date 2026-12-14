package resources_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/astronomer/terraform-provider-astro/internal/clients/routines"
	"github.com/astronomer/terraform-provider-astro/internal/provider/models"
	"github.com/astronomer/terraform-provider-astro/internal/provider/resources"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	providerschema "github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// routineTestProvider is a provider with only the routine resource, handing it a client for the
// fake and the enable_beta_resources value under test.
type routineTestProvider struct {
	routinesClient *routines.ClientWithResponses
	beta           bool
}

func (p *routineTestProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "astro"
}
func (p *routineTestProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = providerschema.Schema{}
}
func (p *routineTestProvider) Configure(_ context.Context, _ provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	resp.ResourceData = models.ApiClientsModel{OrganizationId: "org", RoutinesClient: p.routinesClient, BetaResourcesEnabled: p.beta}
}
func (p *routineTestProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{resources.NewRoutineResource}
}
func (p *routineTestProvider) DataSources(context.Context) []func() datasource.DataSource { return nil }

// fakeRoutinesAPI keeps routines the way Core's labs routines endpoints do: a new routine is
// enabled, and an unset run limit reads back as Astro's default.
type fakeRoutinesAPI struct {
	mu       sync.Mutex
	routines map[string]routines.Routine
	nextId   int
}

var fakeDefaultRunLimit = routines.RoutineRunLimit{IsDefault: true, MaxRuns: 50, WindowHours: 24}

func (f *fakeRoutinesAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	const prefix = "/labs/v1/organizations/org/routines"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	id := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, prefix), "/")
	notFound := func() {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"message": "routine not found", "requestId": "test"})
	}
	switch {
	case id == "" && r.Method == http.MethodPost:
		var req routines.CreateRoutineRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.nextId++
		routine := routines.Routine{
			Id: fmt.Sprintf("routine%d", f.nextId), OrganizationId: "org", CreatedAt: time.Now(), UpdatedAt: time.Now(),
			Name: req.Name, Description: req.Description, EntityType: routines.RoutineEntityType(req.EntityType),
			EntityId: req.EntityId, WorkspaceId: new("ws"), Instructions: req.Instructions, RunAsRole: req.RunAsRole,
			IsEnabled: true, Kind: "CUSTOM", RunTimeoutSeconds: 600,
		}
		if req.ManagedType != nil {
			routine.Kind = "MANAGED"
			routine.ManagedType = new(routines.RoutineManagedType(*req.ManagedType))
		}
		if req.RunTimeoutSeconds != nil {
			routine.RunTimeoutSeconds = *req.RunTimeoutSeconds
		}
		if req.IsPreviousRunsEnabled != nil {
			routine.IsPreviousRunsEnabled = *req.IsPreviousRunsEnabled
		}
		routine.NotificationChannels, routine.McpConnections = channels(req.NotificationChannelIds), connections(req.McpConnectionIds)
		routine.Trigger = trigger(req.Trigger)
		routine.Warnings = &[]string{"the run-as role cannot read Deployment logs"}
		f.routines[routine.Id] = routine
		_ = json.NewEncoder(w).Encode(routine)
	case r.Method == http.MethodGet:
		routine, ok := f.routines[id]
		if !ok {
			notFound()
			return
		}
		routine.Warnings = nil
		_ = json.NewEncoder(w).Encode(routine)
	case r.Method == http.MethodPost:
		routine, ok := f.routines[id]
		if !ok {
			notFound()
			return
		}
		var req routines.UpdateRoutineRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Name != nil {
			routine.Name = *req.Name
		}
		if req.Description != nil {
			routine.Description = req.Description
		}
		if req.Instructions != nil {
			routine.Instructions = req.Instructions
		}
		if req.RunAsRole != nil {
			routine.RunAsRole = *req.RunAsRole
		}
		if req.RunTimeoutSeconds != nil {
			routine.RunTimeoutSeconds = *req.RunTimeoutSeconds
		}
		if req.IsEnabled != nil {
			routine.IsEnabled = *req.IsEnabled
		}
		if req.IsPreviousRunsEnabled != nil {
			routine.IsPreviousRunsEnabled = *req.IsPreviousRunsEnabled
		}
		if req.NotificationChannelIds != nil {
			routine.NotificationChannels = channels(req.NotificationChannelIds)
		}
		if req.McpConnectionIds != nil {
			routine.McpConnections = connections(req.McpConnectionIds)
		}
		if req.Trigger != nil {
			routine.Trigger = trigger(*req.Trigger)
		}
		f.routines[id] = routine
		_ = json.NewEncoder(w).Encode(routine)
	case r.Method == http.MethodDelete:
		if _, ok := f.routines[id]; !ok {
			notFound()
			return
		}
		delete(f.routines, id)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

func channels(ids *[]string) []routines.RoutineNotificationChannel {
	out := []routines.RoutineNotificationChannel{}
	if ids != nil {
		for _, id := range *ids {
			out = append(out, routines.RoutineNotificationChannel{Id: id, Name: id, Type: "SLACK"})
		}
	}
	return out
}

func connections(ids *[]string) []routines.RoutineMcpConnection {
	out := []routines.RoutineMcpConnection{}
	if ids != nil {
		for _, id := range *ids {
			out = append(out, routines.RoutineMcpConnection{Id: id, Name: id})
		}
	}
	return out
}

func trigger(req routines.RoutineTriggerRequest) routines.RoutineTrigger {
	out := routines.RoutineTrigger{Type: routines.RoutineTriggerType(req.Type)}
	if req.Schedule != nil {
		out.Schedule = &routines.RoutineScheduleTriggerSpec{Cron: req.Schedule.Cron, Timezone: req.Schedule.Timezone}
	}
	if req.DagFailure != nil {
		limit := func(l *routines.RoutineRunLimitRequest) routines.RoutineRunLimit {
			if l == nil {
				return fakeDefaultRunLimit
			}
			return routines.RoutineRunLimit{MaxRuns: l.MaxRuns, WindowHours: l.WindowHours}
		}
		failure := &routines.RoutineDagFailureTriggerSpec{RunLimit: limit(req.DagFailure.RunLimit), DagRunLimit: limit(req.DagFailure.DagRunLimit)}
		for _, m := range req.DagFailure.PatternMatches {
			failure.PatternMatches = append(failure.PatternMatches, routines.RoutinePatternMatch{
				EntityType: routines.RoutinePatternMatchEntityType(m.EntityType), OperatorType: routines.RoutinePatternMatchOperatorType(m.OperatorType), Values: m.Values,
			})
		}
		out.DagFailure = failure
	}
	return out
}

// TestUnit_ResourceRoutine_Terraform runs the real Terraform CLI against the fake: the beta gate,
// create, update, import and destroy. The testing library also fails any step whose plan after the
// apply is not empty, which checks that default run limits and defaults read back without a diff.
func TestUnit_ResourceRoutine_Terraform(t *testing.T) {
	// The test needs a Terraform binary on the PATH, which CI installs. Without one, the testing
	// library would try to download Terraform, so skip instead.
	if _, err := exec.LookPath("terraform"); err != nil {
		t.Skip("terraform is not on the PATH; skipping the test that runs the real Terraform CLI")
	}
	api := &fakeRoutinesAPI{routines: map[string]routines.Routine{}}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	client, err := routines.NewRoutinesClient(srv.URL, "token", "test")
	require.NoError(t, err)
	factories := func(beta bool) map[string]func() (tfprotov6.ProviderServer, error) {
		return map[string]func() (tfprotov6.ProviderServer, error){
			"astro": providerserver.NewProtocol6WithError(&routineTestProvider{routinesClient: client, beta: beta}),
		}
	}

	const name = "astro_routine.test"
	scheduled := `provider "astro" {}
resource "astro_routine" "test" {
  name                     = "Daily report"
  description              = "Morning summary"
  entity_type              = "WORKSPACE"
  entity_id                = "ws"
  managed_type             = "DAILY_OPS_REPORT"
  run_as_role              = "WORKSPACE_MEMBER"
  is_enabled               = false
  notification_channel_ids = ["chan1"]
  trigger = {
    type     = "SCHEDULE"
    schedule = { cron = "0 7 * * 1-5", timezone = "America/New_York" }
  }
}
`
	onFailure := `provider "astro" {}
resource "astro_routine" "test" {
  name                = "Daily report"
  entity_type         = "WORKSPACE"
  entity_id           = "ws"
  managed_type        = "DAILY_OPS_REPORT"
  run_as_role         = "WORKSPACE_MEMBER"
  run_timeout_seconds = 900
  instructions        = "Look at the logs first."
  trigger = {
    type = "DAG_FAILURE"
    dag_failure = {
      pattern_matches = [{ operator_type = "INCLUDES", values = ["etl_"] }]
      run_limit       = { max_runs = 50, window_hours = 24 }
    }
  }
}
`
	only := func() routines.Routine {
		require.Len(t, api.routines, 1)
		for _, r := range api.routines {
			return r
		}
		return routines.Routine{}
	}

	t.Run("refused without enable_beta_resources", func(t *testing.T) {
		tfresource.UnitTest(t, tfresource.TestCase{
			ProtoV6ProviderFactories: factories(false),
			Steps: []tfresource.TestStep{{
				Config:      scheduled,
				ExpectError: regexp.MustCompile(`(?s)Beta resource not enabled.*enable_beta_resources = true`),
			}},
		})
		assert.Empty(t, api.routines)
	})

	tfresource.UnitTest(t, tfresource.TestCase{
		ProtoV6ProviderFactories: factories(true),
		CheckDestroy: func(*terraform.State) error {
			assert.Empty(t, api.routines)
			return nil
		},
		Steps: []tfresource.TestStep{
			// Create: a disabled routine needs an update after the create, which has no isEnabled.
			{
				Config: scheduled,
				Check: tfresource.ComposeTestCheckFunc(
					tfresource.TestCheckResourceAttr(name, "kind", "MANAGED"),
					tfresource.TestCheckResourceAttr(name, "is_enabled", "false"),
					tfresource.TestCheckResourceAttr(name, "run_timeout_seconds", "600"),
					tfresource.TestCheckResourceAttr(name, "workspace_id", "ws"),
					tfresource.TestCheckResourceAttr(name, "mcp_connection_ids.#", "0"),
					func(*terraform.State) error {
						r := only()
						assert.False(t, r.IsEnabled)
						assert.Equal(t, "0 7 * * 1-5", r.Trigger.Schedule.Cron)
						assert.Equal(t, "chan1", r.NotificationChannels[0].Id)
						return nil
					},
				),
			},
			// Update: switch to a Dag failure trigger with one limit set; the other is Astro's
			// default and stays out of the state. Removing description and the channel clears them.
			{
				Config: onFailure,
				Check: tfresource.ComposeTestCheckFunc(
					tfresource.TestCheckResourceAttr(name, "is_enabled", "true"),
					tfresource.TestCheckResourceAttr(name, "trigger.dag_failure.run_limit.max_runs", "50"),
					tfresource.TestCheckNoResourceAttr(name, "trigger.dag_failure.dag_run_limit"),
					tfresource.TestCheckNoResourceAttr(name, "description"),
					func(*terraform.State) error {
						r := only()
						assert.Equal(t, 900, r.RunTimeoutSeconds)
						assert.Equal(t, "", *r.Description)
						assert.Empty(t, r.NotificationChannels)
						assert.Equal(t, []string{"etl_"}, r.Trigger.DagFailure.PatternMatches[0].Values)
						return nil
					},
				),
			},
			// Removing instructions clears them.
			{
				Config: strings.Replace(onFailure, `instructions        = "Look at the logs first."`, "", 1),
				Check: tfresource.ComposeTestCheckFunc(
					tfresource.TestCheckNoResourceAttr(name, "instructions"),
					func(*terraform.State) error {
						assert.Equal(t, "", *only().Instructions)
						return nil
					},
				),
			},
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}
