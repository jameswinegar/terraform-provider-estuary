package sourceposthog

import (
	"reflect"
	"testing"

	"github.com/estuary/terraform-provider-estuary/internal/catalog"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/capture"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/capture/native"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/capture/posthog"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/common/endpoint"
	"github.com/estuary/terraform-provider-estuary/internal/resources/builder"
	"github.com/estuary/terraform-provider-estuary/internal/resources/resourcetest"
	"github.com/estuary/terraform-provider-estuary/internal/utils"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const posthogName string = "acmeCo/product/source-posthog"

// posthogLive is a PostHog capture as the dashboard publishes it: a sealed API key, explicit defaults, discovered
// bindings with their resource paths, one of them backfilled on a schedule, and a runtime shard flag.
const posthogLive string = `
	autoDiscover:
		addNewBindings: true
		evolveIncompatibleCollections: true
	endpoint:
		connector:
			image: ghcr.io/estuary/source-posthog:v1
			config:
				credentials:
					credentials_title: Private App Credentials
					access_token_sops: ENC[AES256_GCM,data:abc,type:str]
				organization_id: 00000000-0000-0000-0000-000000000001
				start_date: "2024-01-01T00:00:00Z"
				advanced:
					base_url: https://app.posthog.com
				sops:
					gcp_kms:
						- resource_id: projects/example/locations/us-central1/keyRings/example/cryptoKeys/example
							created_at: "2026-01-01T00:00:00Z"
							enc: <encrypted>
					lastmodified: "2026-01-01T00:00:00Z"
					mac: ENC[AES256_GCM,data:def,type:str]
					encrypted_suffix: _sops
					version: 3.9.1
	bindings:
		- resource:
				_meta:
					path: [Events]
				name: Events
				interval: PT5M
				schedule: ""
			target: acmeCo/product/Events
			backfill: 1
		- resource:
				_meta:
					path: [PersonDistinctIds]
				name: PersonDistinctIds
				interval: PT5M
				schedule: 0 0 * * 0
			target: acmeCo/product/PersonDistinctIds
	shards:
		flags:
			enable-runtime-v2: "true"
	expectPubId: "11:22:33:44:55:66:77:88"
`

var (
	events            capture.Binding[posthog.Resource] = capture.Binding[posthog.Resource]{Resource: posthog.Resource{Resource: native.Resource{Name: "Events", Interval: "PT5M"}}, Target: "acmeCo/product/Events"}
	personDistinctIDs capture.Binding[posthog.Resource] = capture.Binding[posthog.Resource]{Resource: posthog.Resource{Resource: native.Resource{Name: "PersonDistinctIds", Interval: "PT5M"}, Schedule: "0 0 * * 0"}, Target: "acmeCo/product/PersonDistinctIds"}
)

// posthogSpec returns the configuration matching posthogLive, with accessToken as its API key.
func posthogSpec(accessToken string, bindings ...capture.Binding[posthog.Resource]) builder.CaptureSpec[posthog.Config, posthog.Resource] {
	return builder.CaptureSpec[posthog.Config, posthog.Resource]{
		AutoDiscover: &capture.AutoDiscover{AddNewBindings: true, EvolveIncompatibleCollections: true},
		Endpoint: endpoint.ConnectorSpec[posthog.Config]{Connector: endpoint.Connector[posthog.Config]{Image: posthog.Image, Config: posthog.Config{
			Credentials:    posthog.Credentials{Title: native.CredentialsTitlePrivateApp, AccessToken: accessToken},
			OrganizationID: "00000000-0000-0000-0000-000000000001",
			StartDate:      "2024-01-01T00:00:00Z",
			Advanced:       &posthog.Advanced{BaseURL: "https://app.posthog.com"},
		}}},
		Bindings: bindings,
	}
}

func importPostHog(test *testing.T) (resourcetest.Entry[builder.CaptureSpec[posthog.Config, posthog.Resource]], tftypes.Value) {
	test.Helper()

	entry := resourcetest.NewCapture[posthog.Config, posthog.Resource](test, New, connector, posthogLive)

	return entry, entry.ImportState(test, posthogName, false)
}

func TestPostHogSamplesRoundTrip(test *testing.T) {
	resourcetest.AssertCaptureSamplesRoundTrip[posthog.Config, posthog.Resource](test, connector, "../../catalog/capture/posthog/testdata")
}

func TestPostHogImportPublishesNothing(test *testing.T) {
	entry, state := importPostHog(test)

	entry.AssertPlansNoChanges(test, "acmeCo/product", posthogSpec(""), state)

	entry.AssertAppliesWithoutPublishing(test, "acmeCo/product", posthogSpec("", events, personDistinctIDs), state)
}

func TestPostHogChangedBindingKeepsTheRest(test *testing.T) {
	entry, state := importPostHog(test)

	var changed capture.Binding[posthog.Resource] = personDistinctIDs

	changed.Resource.Schedule = "0 6 * * 0"

	published, _ := entry.Apply(test, "acmeCo/product", posthogSpec("", changed), state)

	want, err := utils.YAMLDocument(entry.Backend.Live)

	if err != nil {
		test.Fatal(err)
	}

	catalog.BindingResource(catalog.Bindings(want)[1])["schedule"] = "0 6 * * 0"

	if !reflect.DeepEqual(published, want) {
		test.Errorf("published = %v, want the live spec with only the schedule of PersonDistinctIds changed, %v", published, want)
	}
}

func TestPostHogRequiresItsKey(test *testing.T) {
	entry, state := importPostHog(test)

	var changed builder.CaptureSpec[posthog.Config, posthog.Resource] = posthogSpec("")

	changed.Endpoint.Connector.Config.StartDate = "2025-01-01T00:00:00Z"

	entry.AssertPlanFails(test, "acmeCo/product", changed, state, "Secrets missing from the configuration in ", "config.credentials.access_token")

	entry = resourcetest.NewCapture[posthog.Config, posthog.Resource](test, New, connector, "")

	entry.AssertPlanFails(test, "acmeCo/product", posthogSpec(""), tftypes.NewValue(state.Type(), nil), "Missing secret in ", "config.credentials.access_token")
}

func TestPostHogApplyPublishesAChangedEndpointWithItsKey(test *testing.T) {
	entry, state := importPostHog(test)

	var changed builder.CaptureSpec[posthog.Config, posthog.Resource] = posthogSpec("<api-key>")

	changed.Endpoint.Connector.Config.StartDate = "2025-01-01T00:00:00Z"

	published, _ := entry.Apply(test, "acmeCo/product", changed, state)

	var want map[string]any = map[string]any{
		"credentials":     map[string]any{"credentials_title": "Private App Credentials", "access_token": "<api-key>"},
		"organization_id": "00000000-0000-0000-0000-000000000001",
		"start_date":      "2025-01-01T00:00:00Z",
		"advanced":        map[string]any{"base_url": "https://app.posthog.com"},
	}

	if config := utils.Lookup(published, catalog.EndpointKey, catalog.ConnectorKey, catalog.ConfigKey); !reflect.DeepEqual(config, want) {
		test.Errorf("published config = %v, want the configured one, %v", config, want)
	}

	if bindings := catalog.Bindings(published); !reflect.DeepEqual(bindings, catalog.Bindings(entry.Backend.Live)) {
		test.Errorf("published bindings = %v, want the live ones", bindings)
	}
}

func TestPostHogSecretsAreWriteOnly(test *testing.T) {
	entry := resourcetest.NewCapture[posthog.Config, posthog.Resource](test, New, connector, "")

	entry.AssertWriteOnly(test, "product", posthogSpec("<api-key>"), resourcetest.ConfigPath("credentials", "access_token"))

	if path := resourcetest.ConfigPath("credentials", "credentials_title"); entry.WriteOnly(path) {
		test.Errorf("%s is a secret, want it readable in state", path)
	}
}
