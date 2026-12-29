package materializationmotherduck

import (
	"github.com/estuary/terraform-provider-estuary/internal/catalog/materialization/motherduck"
	"github.com/estuary/terraform-provider-estuary/internal/resources/builder"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

var connector builder.Connector = builder.Connector{
	TypeName:      "materialization_motherduck",
	Image:         motherduck.Image,
	ConnectorName: motherduck.ConnectorName,
	Description:   "Materializes Estuary collections into MotherDuck tables, staging the data in an Amazon S3, Google Cloud Storage or Azure Blob Storage bucket.",
}

// New returns the estuary_materialization_motherduck resource.
var New func() resource.Resource = builder.NewMaterialization[motherduck.Config, motherduck.Resource](connector)
