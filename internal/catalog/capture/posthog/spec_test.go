package posthog

import (
	"reflect"
	"testing"

	"github.com/estuary/terraform-provider-estuary/internal/catalog/capture/native"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/spectest"
)

func TestSpec(test *testing.T) {
	spectest.RunCaptureSuite[Spec](test, spectest.Connector{Image: Image, Name: ConnectorName})
}

func TestSchemaConformance(test *testing.T) {
	spectest.AssertConformsToSchema[Config, native.SnapshotResource[Resource]](test)
}

func TestEnumTagsMatchLists(test *testing.T) {
	spectest.AssertEnumTags[Spec](test, []native.CredentialsTitle{native.CredentialsTitlePrivateApp})
}

func TestSampleVariants(test *testing.T) {
	var specs map[string]Spec = spectest.DecodeCaptures[Spec](test, "testdata/variants.yaml")

	expectations := map[string]struct {
		credentials Credentials
		resource    Resource
	}{
		"acmeCo/posthog/api-key": {
			credentials: Credentials{Title: native.CredentialsTitlePrivateApp, AccessToken: "<api-key>"},
			resource:    Resource{Resource: native.Resource{Name: "Events", Interval: "PT5M"}},
		},
		"acmeCo/posthog/imported": {
			credentials: Credentials{Title: native.CredentialsTitlePrivateApp},
			resource:    Resource{Resource: native.Resource{Name: "PersonDistinctIds", Interval: "PT5M"}, Schedule: "0 0 * * 0"},
		},
	}

	if len(specs) != len(expectations) {
		test.Fatalf("got %d captures, want %d", len(specs), len(expectations))
	}

	for name, expected := range expectations {
		test.Run(name, func(test *testing.T) {
			spec, found := specs[name]

			if !found {
				test.Fatal("capture missing from sample")
			}

			if credentials := spec.Endpoint.Connector.Config.Credentials; credentials != expected.credentials {
				test.Errorf("credentials = %+v, want %+v", credentials, expected.credentials)
			}

			if len(spec.Bindings) != 1 || spec.Bindings[0].Resource != expected.resource {
				test.Errorf("bindings = %+v, want one of resource %+v", spec.Bindings, expected.resource)
			}
		})
	}
}

func TestSampleFullSpec(test *testing.T) {
	var specs map[string]Spec = spectest.DecodeCaptures[Spec](test, "testdata/full.yaml")

	var spec Spec = specs["acmeCo/posthog/all-options"]

	var config Config = spec.Endpoint.Connector.Config

	expectedAdvanced := Advanced{BaseURL: "https://eu.posthog.com"}

	if spec.AutoDiscover == nil || !spec.AutoDiscover.AddNewBindings || !spec.AutoDiscover.EvolveIncompatibleCollections {
		test.Errorf("autoDiscover = %+v, want both options enabled", spec.AutoDiscover)
	}

	if config.StartDate != "2024-01-01T00:00:00Z" || config.OrganizationID != "00000000-0000-0000-0000-000000000001" {
		test.Errorf("start_date = %q, organization_id = %q", config.StartDate, config.OrganizationID)
	}

	if config.Advanced == nil || *config.Advanced != expectedAdvanced {
		test.Errorf("advanced = %+v, want %+v", config.Advanced, expectedAdvanced)
	}

	expectations := []Binding{
		{Resource: Resource{Resource: native.Resource{Name: "Events", Interval: "PT5M"}}, Target: "acmeCo/posthog/Events"},
		{Resource: Resource{Resource: native.Resource{Name: "PersonDistinctIds", Interval: "PT5M"}, Schedule: "0 0 * * 0"}, Target: "acmeCo/posthog/PersonDistinctIds", Backfill: 3},
		{Resource: Resource{Resource: native.Resource{Name: "Sessions"}}, Target: "acmeCo/posthog/Sessions", Disable: true},
	}

	if !reflect.DeepEqual(spec.Bindings, expectations) {
		test.Errorf("bindings = %+v, want %+v", spec.Bindings, expectations)
	}
}

func TestSamplesFollowConnectorRules(test *testing.T) {
	var keyed map[bool]bool = map[bool]bool{}

	for _, file := range spectest.SampleFiles(test) {
		var specs map[string]Spec = spectest.DecodeCaptures[Spec](test, file)

		for name, spec := range specs {
			var credentials Credentials = spec.Endpoint.Connector.Config.Credentials

			if credentials.Title != native.CredentialsTitlePrivateApp {
				test.Errorf("%s: credentials_title = %q, want the connector's only variant, %q", name, credentials.Title, native.CredentialsTitlePrivateApp)
			}

			keyed[credentials.AccessToken != ""] = true
		}
	}

	if !keyed[true] || !keyed[false] {
		test.Errorf("captures sampled with an access_token = %v, want one with and one leaving it out", keyed)
	}
}

func TestUnknownKeysAreRejected(test *testing.T) {
	documents := map[string]spectest.UnknownKey{
		"client_id belongs to OAuth credentials, which PostHog doesn't have": {
			Key: "client_id",
			Content: `
				captures:
					acmeCo/posthog/oauth:
						endpoint:
							connector:
								image: ghcr.io/estuary/source-posthog:v1
								config:
									credentials:
										credentials_title: Private App Credentials
										client_id: <client-id>
						bindings: []
			`,
		},
		"base_url is an advanced field": {
			Key: "base_url",
			Content: `
				captures:
					acmeCo/posthog/base-url:
						endpoint:
							connector:
								image: ghcr.io/estuary/source-posthog:v1
								config:
									credentials:
										credentials_title: Private App Credentials
									organization_id: 00000000-0000-0000-0000-000000000001
									base_url: https://eu.posthog.com
						bindings: []
			`,
		},
	}

	spectest.AssertUnknownCaptureKeys[Spec](test, documents)
}
