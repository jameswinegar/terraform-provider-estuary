package posthog

import (
	"github.com/estuary/terraform-provider-estuary/internal/catalog/capture"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/capture/native"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/common/endpoint"
)

// Image is the PostHog connector image.
const Image string = "ghcr.io/estuary/source-posthog:v1"

// ConnectorName is the catalog name suffix of the connector's tasks, as the dashboard names them.
const ConnectorName string = "source-posthog"

// Credentials is the PostHog authentication, whose only variant is native.CredentialsTitlePrivateApp. AccessToken is
// optional so that an import can leave it out.
type Credentials struct {
	Title       native.CredentialsTitle `yaml:"credentials_title" secret:"false" enum:"Private App Credentials" description:"Authentication method, which must be 'Private App Credentials', the only one the connector has."`
	AccessToken string                  `yaml:"access_token,omitempty" required:"create" description:"PostHog personal API key (e.g., 'phx_...'). The connector requires it; an imported capture can leave it out to keep the key Estuary holds. Write-only."`
}

// Advanced holds the advanced endpoint options.
type Advanced struct {
	BaseURL string `yaml:"base_url,omitempty" credentials:"forbidden" description:"URL of the PostHog instance: 'https://app.posthog.com' (default) for US Cloud, 'https://eu.posthog.com' for EU Cloud, or the URL of a self-hosted one."`
}

// Config is the source-posthog connector configuration.
type Config struct {
	Credentials    Credentials `yaml:"credentials" description:"How the connector authenticates with PostHog."`
	OrganizationID string      `yaml:"organization_id" description:"UUID of the PostHog organization, whose projects are all captured."`
	StartDate      string      `yaml:"start_date,omitempty" description:"Captures only the data generated at or after this UTC time, as YYYY-MM-DDTHH:MM:SSZ. Defaults to 30 days before the present."`
	Advanced       *Advanced   `yaml:"advanced,omitempty" description:"Options for advanced users, rarely needed."`
}

// Resource identifies the captured PostHog stream, its polling interval and its scheduled backfill.
type Resource = native.ScheduledResource

// Binding maps a captured PostHog stream to the collection it is captured into.
type Binding = capture.Binding[Resource]

// EndpointSpec wraps the connector under the "connector" key, as in endpoint.connector.
type EndpointSpec = endpoint.ConnectorSpec[Config]

// Spec is a full PostHog capture entry, keyed by its catalog name in a catalog spec.
type Spec = capture.Spec[EndpointSpec, Resource]
