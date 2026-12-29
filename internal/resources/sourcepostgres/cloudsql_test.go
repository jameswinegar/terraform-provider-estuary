package sourcepostgres

import (
	"reflect"
	"testing"

	"github.com/estuary/terraform-provider-estuary/internal/catalog"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/capture"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/capture/postgres"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/common/auth"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/common/endpoint"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/common/sslmode"
	"github.com/estuary/terraform-provider-estuary/internal/resources/builder"
	"github.com/estuary/terraform-provider-estuary/internal/resources/resourcetest"
	"github.com/estuary/terraform-provider-estuary/internal/utils"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const cloudSQLName string = "acmeCo/shop/source-google-cloud-sql-postgres"

// cloudSQLLive is a Cloud SQL capture as the dashboard publishes it: IAM authentication through the Cloud SQL Auth
// Proxy of a bastion, a sealed SSH key, blank defaults, and discovered bindings, one of them backfilled.
const cloudSQLLive string = `
	autoDiscover:
		addNewBindings: true
		evolveIncompatibleCollections: true
	endpoint:
		connector:
			image: ghcr.io/estuary/source-google-cloud-sql-postgres:v3
			config:
				address: 127.0.0.1:5432
				user: estuary-capture@my-project.iam
				database: shop
				historyMode: false
				credentials:
					auth_type: GCPIAM
					gcp_service_account_to_impersonate: estuary-capture@my-project.iam.gserviceaccount.com
					gcp_workload_identity_pool_audience: //iam.googleapis.com/projects/123456789012/locations/global/workloadIdentityPools/estuary/providers/estuary
				networkTunnel:
					sshForwarding:
						sshEndpoint: ssh://estuary@bastion.example.com:22
						privateKey_sops: ENC[AES256_GCM,data:abc,type:str]
						skipHostKeyVerification: true
				advanced:
					backfill_chunk_size: 50000
					publicationName: shop_publication
					rediscovery_interval: 15m
					slotName: shop_slot
					sslmode: disable
					statement_timeout: ""
					watermarksTable: public.shop_watermarks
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
					path: [public, orders]
				namespace: public
				stream: orders
			target: acmeCo/shop/public/orders
		- resource:
				_meta:
					path: [public, users]
				namespace: public
				stream: users
				mode: ""
			target: acmeCo/shop/public/users
			backfill: 1
		- resource:
				_meta:
					path: [public, events]
				namespace: public
				stream: events
			target: acmeCo/shop/public/events
	shards:
		flags:
			enable-runtime-v2: "true"
	expectPubId: "11:22:33:44:55:66:77:88"
`

func cloudSQLBinding(table string) capture.Binding[postgres.Resource] {
	return capture.Binding[postgres.Resource]{Resource: postgres.Resource{Namespace: "public", Stream: table}, Target: "acmeCo/shop/public/" + table}
}

// cloudSQLSpec returns the configuration matching cloudSQLLive, without its SSH key.
func cloudSQLSpec(bindings ...capture.Binding[postgres.Resource]) builder.CaptureSpec[postgres.Config, postgres.Resource] {
	return builder.CaptureSpec[postgres.Config, postgres.Resource]{
		AutoDiscover: &capture.AutoDiscover{AddNewBindings: true, EvolveIncompatibleCollections: true},
		Endpoint: endpoint.ConnectorSpec[postgres.Config]{Connector: endpoint.Connector[postgres.Config]{
			Image: postgres.ImageCloudSQL,
			Config: postgres.Config{
				Address:  "127.0.0.1:5432",
				User:     "estuary-capture@my-project.iam",
				Database: "shop",
				Credentials: &postgres.Credentials{DatabaseCredentials: auth.DatabaseCredentials{
					AuthType:                        auth.DatabaseAuthTypeGCPIAM,
					GCPServiceAccountToImpersonate:  "estuary-capture@my-project.iam.gserviceaccount.com",
					GCPWorkloadIdentityPoolAudience: "//iam.googleapis.com/projects/123456789012/locations/global/workloadIdentityPools/estuary/providers/estuary",
				}},
				NetworkTunnel: &endpoint.NetworkTunnel{SSHForwarding: &endpoint.SSHForwarding{SSHEndpoint: "ssh://estuary@bastion.example.com:22", SkipHostKeyVerification: true}},
				Advanced: &postgres.Advanced{
					PublicationName:     "shop_publication",
					SlotName:            "shop_slot",
					WatermarksTable:     "public.shop_watermarks",
					BackfillChunkSize:   50000,
					RediscoveryInterval: "15m",
					SSLMode:             sslmode.PostgresDisable,
				},
			},
		}},
		Bindings: bindings,
	}
}

func importCloudSQL(test *testing.T) (resourcetest.Entry[builder.CaptureSpec[postgres.Config, postgres.Resource]], tftypes.Value) {
	test.Helper()

	entry := resourcetest.NewCapture[postgres.Config, postgres.Resource](test, NewCloudSQL, cloudSQL, cloudSQLLive)

	return entry, entry.ImportState(test, cloudSQLName, false)
}

func TestCloudSQLImportPublishesNothing(test *testing.T) {
	entry, state := importCloudSQL(test)

	entry.AssertPlansNoChanges(test, "acmeCo/shop", cloudSQLSpec(), state)

	entry.AssertAppliesWithoutPublishing(test, "acmeCo/shop", cloudSQLSpec(cloudSQLBinding("orders"), cloudSQLBinding("users"), cloudSQLBinding("events")), state)
}

func TestCloudSQLChangedBindingKeepsTheRest(test *testing.T) {
	entry, state := importCloudSQL(test)

	var changed capture.Binding[postgres.Resource] = cloudSQLBinding("orders")

	changed.Resource.Priority = 5

	published, _ := entry.Apply(test, "acmeCo/shop", cloudSQLSpec(changed), state)

	want, err := utils.YAMLDocument(entry.Backend.Live)

	if err != nil {
		test.Fatal(err)
	}

	catalog.BindingResource(catalog.Bindings(want)[0])["priority"] = 5

	if got := map[string]any(published); !reflect.DeepEqual(got, want) {
		test.Errorf("published = %v, want the live spec with only the priority of orders changed, %v", got, want)
	}
}

func TestCloudSQLChangedEndpointRequiresItsKey(test *testing.T) {
	entry, state := importCloudSQL(test)

	var changed builder.CaptureSpec[postgres.Config, postgres.Resource] = cloudSQLSpec()

	changed.Endpoint.Connector.Config.Advanced.SlotName = "other_slot"

	entry.AssertPlanFails(test, "acmeCo/shop", changed, state, "Secrets missing from the configuration in ", "config.network_tunnel.ssh_forwarding.private_key")
}

func TestCloudSQLSecretsAreWriteOnly(test *testing.T) {
	entry := resourcetest.NewCapture[postgres.Config, postgres.Resource](test, NewCloudSQL, cloudSQL, "")

	var spec builder.CaptureSpec[postgres.Config, postgres.Resource] = cloudSQLSpec()

	spec.Endpoint.Connector.Config.NetworkTunnel.SSHForwarding.PrivateKey = "<private-key>"

	entry.AssertWriteOnly(test, "shop", spec, resourcetest.ConfigPath("network_tunnel", "ssh_forwarding", "private_key"))
}
