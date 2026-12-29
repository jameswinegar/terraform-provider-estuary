package materializationmotherduck

import (
	"reflect"
	"testing"

	"github.com/estuary/terraform-provider-estuary/internal/catalog"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/common/endpoint"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/materialization"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/materialization/motherduck"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/spectest"
	"github.com/estuary/terraform-provider-estuary/internal/resources/builder"
	"github.com/estuary/terraform-provider-estuary/internal/resources/resourcetest"
	"github.com/estuary/terraform-provider-estuary/internal/utils"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const (
	samples        string = "../../catalog/materialization/motherduck/testdata"
	motherduckName string = "acmeCo/analytics/materialize-motherduck"
)

// motherduckLive is a MotherDuck materialization as the dashboard publishes it: sealed secrets, blank and false
// defaults, the deprecated source.targetNaming, a followed capture beside the collection of another one, and bindings
// with their resource paths, some of them backfilled.
const motherduckLive string = `
	source:
		capture: acmeCo/shop/source-postgres
		targetNaming: prefixNonDefaultSchema
		deltaUpdates: false
		fieldsRecommended: 1
	targetNaming:
		strategy: matchSourceStructure
	endpoint:
		connector:
			image: ghcr.io/estuary/materialize-motherduck:v4
			config:
				token_sops: ENC[AES256_GCM,data:abc,type:str]
				database: analytics
				schema: main
				hardDelete: false
				stagingBucket:
					stagingBucketType: GCS
					bucketGCS: acmeco-staging
					bucketPathGCS: ""
					credentialsJSON_sops: ENC[AES256_GCM,data:def,type:str]
					gcsHMACAccessID: GOOG1EXAMPLE
					gcsHMACSecret_sops: ENC[AES256_GCM,data:ghi,type:str]
				advanced:
					no_flow_document: true
				sops:
					kms: null
					gcp_kms:
						- resource_id: projects/example/locations/us-central1/keyRings/example/cryptoKeys/example
							created_at: "2026-01-01T00:00:00Z"
							enc: <encrypted>
					lastmodified: "2026-01-01T00:00:00Z"
					mac: ENC[AES256_GCM,data:jkl,type:str]
					encrypted_suffix: _sops
					version: 3.9.1
	bindings:
		- resource:
				_meta:
					path: [analytics, public, orders]
				schema: public
				table: orders
			source: acmeCo/shop/public/orders
			fields:
				recommended: 1
		- resource:
				_meta:
					path: [analytics, public, users]
				schema: public
				table: users
			source: acmeCo/shop/public/users
			fields:
				recommended: 1
			backfill: 2
		- resource:
				_meta:
					path: [analytics, product, events]
				schema: product
				table: events
			source: acmeCo/product/Events
			fields:
				recommended: 1
			backfill: 1
	shards:
		flags:
			enable-runtime-v2: "true"
	expectPubId: "11:22:33:44:55:66:77:88"
`

type motherduckSpec = builder.MaterializationSpec[motherduck.Config, motherduck.Resource]

func binding(schema string, table string, source string) motherduck.Binding {
	return motherduck.Binding{Resource: motherduck.Resource{Schema: schema, Table: table}, Source: materialization.BindingSource{Name: source}}
}

// importedSpec returns the configuration matching motherduckLive, without its secrets.
func importedSpec(bindings ...motherduck.Binding) motherduckSpec {
	var sourceCapture string = "acmeCo/shop/source-postgres"

	return motherduckSpec{
		Source:       &materialization.Source{Capture: &sourceCapture, FieldsRecommended: "1"},
		TargetNaming: &materialization.TargetNaming{Strategy: materialization.TargetNamingMatchSourceStructure},
		Endpoint: endpoint.ConnectorSpec[motherduck.Config]{Connector: endpoint.Connector[motherduck.Config]{Image: motherduck.Image, Config: motherduck.Config{
			Database:      "analytics",
			Schema:        "main",
			StagingBucket: motherduck.StagingBucket{Type: motherduck.StagingBucketTypeGCS, BucketGCS: "acmeco-staging", GCSHMACAccessID: "GOOG1EXAMPLE"},
			Advanced:      &motherduck.Advanced{NoFlowDocument: true},
		}}},
		Bindings: bindings,
	}
}

func importMotherDuck(test *testing.T) (resourcetest.Entry[motherduckSpec], tftypes.Value) {
	test.Helper()

	entry := resourcetest.NewMaterialization[motherduck.Config, motherduck.Resource](test, New, connector, motherduckLive)

	return entry, entry.ImportState(test, motherduckName, false)
}

func TestMotherDuckSamplesRoundTrip(test *testing.T) {
	resourcetest.AssertMaterializationSamplesRoundTrip[motherduck.Config, motherduck.Resource](test, connector, samples)
}

func TestMotherDuckImportPublishesNothing(test *testing.T) {
	entry, state := importMotherDuck(test)

	entry.AssertPlansNoChanges(test, "acmeCo/analytics", importedSpec(), state)

	entry.AssertAppliesWithoutPublishing(test, "acmeCo/analytics", importedSpec(
		binding("public", "orders", "acmeCo/shop/public/orders"),
		binding("public", "users", "acmeCo/shop/public/users"),
		binding("product", "events", "acmeCo/product/Events"),
	), state)
}

func TestMotherDuckChangedBindingKeepsTheRest(test *testing.T) {
	entry, state := importMotherDuck(test)

	var changed motherduck.Binding = binding("public", "orders", "acmeCo/shop/public/orders")

	changed.Priority = 5

	published, _ := entry.Apply(test, "acmeCo/analytics", importedSpec(changed), state)

	want, err := utils.YAMLDocument(entry.Backend.Live)

	if err != nil {
		test.Fatal(err)
	}

	first, _ := catalog.Bindings(want)[0].(map[string]any)
	first["priority"] = 5

	// An empty value no attribute shows is left out once something else publishes.
	delete(want["source"].(map[string]any), "deltaUpdates")

	if !reflect.DeepEqual(published, want) {
		test.Errorf("published = %v, want the live spec with only the priority of orders changed, %v", published, want)
	}
}

func TestMotherDuckChangedEndpointRequiresEverySecret(test *testing.T) {
	entry, state := importMotherDuck(test)

	var changed motherduckSpec = importedSpec()

	changed.Endpoint.Connector.Config.HardDelete = true

	for _, secret := range []string{"config.token", "config.staging_bucket.credentials_json", "config.staging_bucket.gcs_hmac_secret"} {
		entry.AssertPlanFails(test, "acmeCo/analytics", changed, state, "Secrets missing from the configuration in ", secret)
	}

	var config *motherduck.Config = &changed.Endpoint.Connector.Config

	config.Token = "<token>"
	config.StagingBucket.CredentialsJSON = "{}"

	entry.AssertPlanFails(test, "acmeCo/analytics", changed, state, "Secrets missing from the configuration in ", "config.staging_bucket.gcs_hmac_secret")

	config.StagingBucket.GCSHMACSecret = "<hmac-secret>"

	published, _ := entry.Apply(test, "acmeCo/analytics", changed, state)

	var want map[string]any = map[string]any{
		"token":      "<token>",
		"database":   "analytics",
		"schema":     "main",
		"hardDelete": true,
		"stagingBucket": map[string]any{
			"stagingBucketType": "GCS",
			"bucketGCS":         "acmeco-staging",
			"credentialsJSON":   "{}",
			"gcsHMACAccessID":   "GOOG1EXAMPLE",
			"gcsHMACSecret":     "<hmac-secret>",
		},
		"advanced": map[string]any{"no_flow_document": true},
	}

	if config := utils.Lookup(published, catalog.EndpointKey, catalog.ConnectorKey, catalog.ConfigKey); !reflect.DeepEqual(config, want) {
		test.Errorf("published config = %v, want the configured one, %v", config, want)
	}
}

// TestMotherDuckAnotherStagingBucket checks that moving to another kind of bucket asks only for the token, as the
// secrets of the previous bucket no longer apply.
func TestMotherDuckAnotherStagingBucket(test *testing.T) {
	entry, state := importMotherDuck(test)

	var changed motherduckSpec = importedSpec()

	changed.Endpoint.Connector.Config.StagingBucket = motherduck.StagingBucket{
		Type: motherduck.StagingBucketTypeS3, BucketS3: "acmeco-staging", AWSAccessKeyID: "AKIAIOSFODNN7EXAMPLE", AWSSecretAccessKey: "<secret-access-key>", Region: "us-east-1",
	}

	entry.AssertPlanFails(test, "acmeCo/analytics", changed, state, "Secrets missing from the configuration in ", "config.token")

	changed.Endpoint.Connector.Config.Token = "<token>"

	published, _ := entry.Apply(test, "acmeCo/analytics", changed, state)

	var want map[string]any = map[string]any{
		"stagingBucketType": "S3", "bucketS3": "acmeco-staging", "awsAccessKeyId": "AKIAIOSFODNN7EXAMPLE", "awsSecretAccessKey": "<secret-access-key>", "region": "us-east-1",
	}

	if bucket := utils.Lookup(published, catalog.EndpointKey, catalog.ConnectorKey, catalog.ConfigKey, "stagingBucket"); !reflect.DeepEqual(bucket, want) {
		test.Errorf("published stagingBucket = %v, want only the S3 one, %v", bucket, want)
	}
}

func TestMotherDuckCreationRequiresItsToken(test *testing.T) {
	_, state := importMotherDuck(test)

	entry := resourcetest.NewMaterialization[motherduck.Config, motherduck.Resource](test, New, connector, "")

	entry.AssertPlanFails(test, "acmeCo/analytics", importedSpec(), tftypes.NewValue(state.Type(), nil), "Missing secret in ", "config.token")
}

func TestMotherDuckSecretsAreWriteOnly(test *testing.T) {
	entry := resourcetest.NewMaterialization[motherduck.Config, motherduck.Resource](test, New, connector, "")

	var specs map[string]motherduckSpec = spectest.DecodeMaterializations[motherduckSpec](test, samples+"/variants.yaml")

	var token *tftypes.AttributePath = resourcetest.ConfigPath("token")

	entry.AssertWriteOnly(test, "gcs", specs["acmeCo/motherduck/gcs"], token,
		resourcetest.ConfigPath("staging_bucket", "credentials_json"), resourcetest.ConfigPath("staging_bucket", "gcs_hmac_secret"))
	entry.AssertWriteOnly(test, "s3", specs["acmeCo/motherduck/s3"], token, resourcetest.ConfigPath("staging_bucket", "aws_secret_access_key"))
	entry.AssertWriteOnly(test, "azure", specs["acmeCo/motherduck/azure"], token, resourcetest.ConfigPath("staging_bucket", "storage_account_key"))
}

func TestMotherDuckTablesMatchIgnoringCase(test *testing.T) {
	resourcetest.AssertTablesMatchIgnoringCase[motherduck.Config, motherduck.Resource](test, New, connector, samples)
	resourcetest.AssertTablesPairIgnoringCase[motherduck.Config, motherduck.Resource](test, New, connector, samples)
}
