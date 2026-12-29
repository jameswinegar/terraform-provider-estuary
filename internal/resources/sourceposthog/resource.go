package sourceposthog

import (
	"github.com/estuary/terraform-provider-estuary/internal/catalog/capture/posthog"
	"github.com/estuary/terraform-provider-estuary/internal/resources/builder"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

var connector builder.Connector = builder.Connector{
	TypeName:      "source_posthog",
	Image:         posthog.Image,
	ConnectorName: posthog.ConnectorName,
	Description:   "Captures the events, persons, sessions and other data of every project of a PostHog organization into Estuary collections.",
}

// New returns the estuary_source_posthog resource.
var New func() resource.Resource = builder.NewCapture[posthog.Config, posthog.Resource](connector)

// NewDataSource returns the estuary_source_posthog data source, reading the live bindings of a capture by name.
var NewDataSource func() datasource.DataSource = builder.NewCaptureDataSource[posthog.Config, posthog.Resource](connector)
