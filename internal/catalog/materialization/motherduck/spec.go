package motherduck

import (
	"github.com/estuary/terraform-provider-estuary/internal/catalog/common/endpoint"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/materialization"
)

// Image is the MotherDuck connector image.
const Image string = "ghcr.io/estuary/materialize-motherduck:v4"

// ConnectorName is the catalog name suffix of the connector's tasks, as the dashboard names them.
const ConnectorName string = "materialize-motherduck"

// StagingBucketType is the object storage the connector stages data in.
type StagingBucketType string

const (
	StagingBucketTypeS3    StagingBucketType = "S3"
	StagingBucketTypeGCS   StagingBucketType = "GCS"
	StagingBucketTypeAzure StagingBucketType = "Azure"
)

// StagingBucketTypes lists every supported staging bucket type, useful for schema validators.
var StagingBucketTypes = []StagingBucketType{
	StagingBucketTypeS3,
	StagingBucketTypeGCS,
	StagingBucketTypeAzure,
}

// StagingBucket is the bucket or container data is staged in before MotherDuck loads it. Type selects the fields used.
type StagingBucket struct {
	Type               StagingBucketType `yaml:"stagingBucketType" enum:"S3,GCS,Azure" description:"Object storage of the staging bucket: 'S3' (Amazon S3 or an S3-compatible service such as Cloudflare R2), 'GCS' (Google Cloud Storage) or 'Azure' (Azure Blob Storage)."`
	BucketS3           string            `yaml:"bucketS3,omitempty" description:"Name of the S3 bucket, without dots, with 'S3'."`
	AWSAccessKeyID     string            `yaml:"awsAccessKeyId,omitempty" description:"Access key ID of a user that can read and write the bucket, with 'S3'."`
	AWSSecretAccessKey string            `yaml:"awsSecretAccessKey,omitempty" description:"Secret access key of that user, with 'S3'. Write-only."`
	Region             string            `yaml:"region,omitempty" description:"Region of the S3 bucket, with 'S3' (e.g., 'us-east-1', or 'auto' on Cloudflare R2)."`
	BucketPathS3       string            `yaml:"bucketPathS3,omitempty" description:"Prefix of the objects staged in the S3 bucket, with 'S3'."`
	Endpoint           string            `yaml:"endpoint,omitempty" credentials:"forbidden" description:"URL of an S3-compatible service, with 'S3' (e.g., 'https://<account-id>.r2.cloudflarestorage.com' for Cloudflare R2). Omitted, the bucket is in Amazon S3."`
	BucketGCS          string            `yaml:"bucketGCS,omitempty" description:"Name of the Cloud Storage bucket, with 'GCS'."`
	CredentialsJSON    string            `yaml:"credentialsJSON,omitempty" description:"Key of a service account that can read and write the bucket, as a JSON string, with 'GCS'. Write-only."`
	GCSHMACAccessID    string            `yaml:"gcsHMACAccessID,omitempty" description:"Access ID of an HMAC key of that service account, with 'GCS'."`
	GCSHMACSecret      string            `yaml:"gcsHMACSecret,omitempty" description:"Secret of that HMAC key, with 'GCS'. Write-only."`
	BucketPathGCS      string            `yaml:"bucketPathGCS,omitempty" description:"Prefix of the objects staged in the Cloud Storage bucket, with 'GCS'."`
	StorageAccountName string            `yaml:"storageAccountName,omitempty" description:"Name of the storage account, with 'Azure'."`
	StorageAccountKey  string            `yaml:"storageAccountKey,omitempty" secret:"true" description:"Access key of the storage account, with 'Azure'. Write-only."`
	ContainerName      string            `yaml:"containerName,omitempty" description:"Name of the blob container, with 'Azure'."`
	BucketPathAzure    string            `yaml:"bucketPathAzure,omitempty" description:"Prefix of the objects staged in the container, with 'Azure'."`
}

// Advanced holds the advanced endpoint options.
type Advanced struct {
	NoFlowDocument bool   `yaml:"no_flow_document,omitempty" description:"Stops requiring the flow_document field in bindings with standard updates. Defaults to false."`
	FeatureFlags   string `yaml:"feature_flags,omitempty" description:"Connector settings for edge cases and experimental features. Intended for Estuary internal use: change them only as directed by Estuary support."`
}

// Config is the materialize-motherduck connector configuration.
type Config struct {
	Token         string                        `yaml:"token,omitempty" required:"create" description:"MotherDuck service token. The connector requires it; an imported materialization can leave it out to keep the token Estuary holds. Write-only."`
	Database      string                        `yaml:"database" description:"MotherDuck database of every table."`
	Schema        string                        `yaml:"schema" x-default-namespace:"true" description:"Schema of the bound tables, unless a binding sets its own, and of the materialization metadata table (e.g., 'main')."`
	HardDelete    bool                          `yaml:"hardDelete,omitempty" description:"Deletes rows when the source deletes them. By default, the _meta/op column marks deleted rows."`
	StagingBucket StagingBucket                 `yaml:"stagingBucket" description:"Bucket data is staged in before MotherDuck loads it."`
	SyncSchedule  *materialization.SyncSchedule `yaml:"syncSchedule,omitempty" description:"When and how often transactions run."`
	Advanced      *Advanced                     `yaml:"advanced,omitempty" description:"Options for advanced users, rarely needed."`
}

// Resource identifies the MotherDuck table a collection is materialized into.
type Resource struct {
	Table        string `yaml:"table" x-collection-name:"true" description:"Name of the table. Names differing only in case are the same table."`
	Schema       string `yaml:"schema,omitempty" x-schema-name:"true" description:"Schema of the table, overriding config.schema."`
	DeltaUpdates bool   `yaml:"delta_updates,omitempty" x-delta-updates:"true" description:"Appends changes instead of merging them into one row per key. Defaults to false. Switching from true to false requires setting or raising backfill.trigger on the binding or materialization in the same plan."`
}

// Binding maps a source collection to its MotherDuck table.
type Binding = materialization.Binding[Resource]

// EndpointSpec wraps the connector under the "connector" key, as in endpoint.connector.
type EndpointSpec = endpoint.ConnectorSpec[Config]

// Spec is a full MotherDuck materialization entry, keyed by its catalog name in a catalog spec.
type Spec = materialization.Spec[EndpointSpec, Resource]
