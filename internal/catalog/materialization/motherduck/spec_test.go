package motherduck

import (
	"encoding/json"
	"testing"

	"github.com/estuary/terraform-provider-estuary/internal/catalog/materialization"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/spectest"
)

func TestSpec(test *testing.T) {
	spectest.RunMaterializationSuite[Spec](test, spectest.Connector{Image: Image, Name: ConnectorName})
}

func TestSchemaConformance(test *testing.T) {
	spectest.AssertConformsToSchema[Config, Resource](test)
}

func TestEnumTagsMatchLists(test *testing.T) {
	spectest.AssertEnumTags[Spec](test, StagingBucketTypes, materialization.OnIncompatibleSchemaChanges, materialization.TargetNamingStrategies)
}

func TestSampleStagingBuckets(test *testing.T) {
	var specs map[string]Spec = spectest.DecodeMaterializations[Spec](test, "testdata/variants.yaml")

	expectations := map[string]StagingBucket{
		"acmeCo/motherduck/s3": {
			Type: StagingBucketTypeS3, BucketS3: "acmeco-staging", AWSAccessKeyID: "AKIAIOSFODNN7EXAMPLE", AWSSecretAccessKey: "<secret-access-key>",
			Region: "us-east-1", BucketPathS3: "estuary/analytics",
		},
		"acmeCo/motherduck/r2": {
			Type: StagingBucketTypeS3, BucketS3: "acmeco-staging", AWSAccessKeyID: "AKIAIOSFODNN7EXAMPLE", AWSSecretAccessKey: "<secret-access-key>",
			Region: "auto", Endpoint: "https://0123456789abcdef.r2.cloudflarestorage.com",
		},
		"acmeCo/motherduck/gcs": {
			Type: StagingBucketTypeGCS, BucketGCS: "acmeco-staging", CredentialsJSON: `{"type":"service_account","private_key":"<key>"}`,
			GCSHMACAccessID: "GOOG1EXAMPLE", GCSHMACSecret: "<hmac-secret>",
		},
		"acmeCo/motherduck/azure": {
			Type: StagingBucketTypeAzure, StorageAccountName: "acmecostaging", StorageAccountKey: "<storage-account-key>",
			ContainerName: "staging", BucketPathAzure: "estuary/analytics",
		},
		"acmeCo/motherduck/imported": {Type: StagingBucketTypeGCS, BucketGCS: "acmeco-staging", GCSHMACAccessID: "GOOG1EXAMPLE"},
	}

	if len(specs) != len(expectations) {
		test.Fatalf("got %d materializations, want %d", len(specs), len(expectations))
	}

	for name, expected := range expectations {
		var config Config = specs[name].Endpoint.Connector.Config

		if config.StagingBucket != expected {
			test.Errorf("%s: stagingBucket = %+v, want %+v", name, config.StagingBucket, expected)
		}

		if imported := name == "acmeCo/motherduck/imported"; (config.Token == "") != imported {
			test.Errorf("%s: token set = %v, want only the imported sample to leave it out", name, config.Token != "")
		}
	}
}

func TestSampleFullSpec(test *testing.T) {
	var spec Spec = spectest.DecodeMaterializations[Spec](test, "testdata/full.yaml")["acmeCo/analytics/materialize-motherduck"]

	var config Config = spec.Endpoint.Connector.Config

	expectedSchedule := materialization.SyncSchedule{SyncFrequency: "15m", Timezone: "America/New_York", FastSyncStartTime: "09:00", FastSyncStopTime: "17:00", FastSyncEnabledDays: "M-F"}

	if config.Database != "analytics" || config.Schema != "main" || !config.HardDelete {
		test.Errorf("database = %q, schema = %q, hardDelete = %v", config.Database, config.Schema, config.HardDelete)
	}

	if config.StagingBucket.Type != StagingBucketTypeGCS || config.StagingBucket.BucketPathGCS != "estuary/analytics" || !json.Valid([]byte(config.StagingBucket.CredentialsJSON)) {
		test.Errorf("stagingBucket = %+v, want a GCS bucket with a path and a JSON key", config.StagingBucket)
	}

	if config.SyncSchedule == nil || *config.SyncSchedule != expectedSchedule {
		test.Errorf("syncSchedule = %+v, want %+v", config.SyncSchedule, expectedSchedule)
	}

	if config.Advanced == nil || *config.Advanced != (Advanced{NoFlowDocument: true, FeatureFlags: "example_flag"}) {
		test.Errorf("advanced = %+v, want both options set", config.Advanced)
	}

	spectest.AssertMaterializationResources(test, spec.Bindings, []Resource{
		{Table: "orders"},
		{Table: "events", Schema: "history", DeltaUpdates: true},
		{Table: "users", Schema: "raw_public"},
	})
}

func TestUnknownKeysAreRejected(test *testing.T) {
	documents := map[string]spectest.UnknownKey{
		"bucket is the staging bucket key of other connectors": {
			Key: "bucket",
			Content: `
				materializations:
					acmeCo/motherduck/bucket:
						endpoint:
							connector:
								image: ghcr.io/estuary/materialize-motherduck:v4
								config:
									database: analytics
									schema: main
									stagingBucket:
										stagingBucketType: S3
										bucket: acmeco-staging
						bindings: []
			`,
		},
		"dbt_job_trigger isn't supported by MotherDuck": {
			Key: "dbt_job_trigger",
			Content: `
				materializations:
					acmeCo/motherduck/dbt:
						endpoint:
							connector:
								image: ghcr.io/estuary/materialize-motherduck:v4
								config:
									database: analytics
									schema: main
									stagingBucket:
										stagingBucketType: S3
									dbt_job_trigger:
										job_id: "1"
						bindings: []
			`,
		},
	}

	spectest.AssertUnknownMaterializationKeys[Spec](test, documents)
}
