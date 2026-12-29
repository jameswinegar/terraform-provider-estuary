package builder

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/estuary/terraform-provider-estuary/internal/catalog"
	"github.com/estuary/terraform-provider-estuary/internal/catalog/common/endpoint"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

type secretsConfig struct {
	Host        string              `yaml:"host"`
	Password    string              `yaml:"password,omitempty"`
	Credentials *secretsCredentials `yaml:"credentials,omitempty"`
	Tunnel      *secretsTunnel      `yaml:"tunnel,omitempty"`
}

type secretsCredentials struct {
	AuthType string `yaml:"auth_type" enum:"UserPassword,APIKey,IAM"`
	User     string `yaml:"user,omitempty"`
	Password string `yaml:"password,omitempty"`
	APIKey   string `yaml:"api_key,omitempty"`
}

type secretsTunnel struct {
	Endpoint   string `yaml:"endpoint"`
	PrivateKey string `yaml:"privateKey,omitempty" required:"create"`
}

type secretsSpec = CaptureSpec[secretsConfig, testResource]

type secretsEntry = entryResource[captureDocument[secretsConfig, testResource], secretsSpec]

// secretsLiveSpec returns a sealed live spec with config, whose encrypted keys end in _sops.
func secretsLiveSpec(config map[string]any) map[string]any {
	config["sops"] = map[string]any{"mac": "<encrypted>"}

	return map[string]any{
		"endpoint": map[string]any{"connector": map[string]any{"image": testNamedConnector.Image, "config": config}},
		"bindings": []any{map[string]any{"resource": map[string]any{"table": "orders"}, "target": "acmeCo/orders"}},
	}
}

func newSecretsEntry(live map[string]any) (*secretsEntry, *testBackend) {
	var backend *testBackend = &testBackend{live: live}

	entry := NewCapture[secretsConfig, testResource](testNamedConnector)().(*secretsEntry)

	entry.Configure(context.Background(), resource.ConfigureRequest{ProviderData: &catalog.Session{Backend: backend, Tenant: "acmeCo/"}}, &resource.ConfigureResponse{})

	return entry, backend
}

// secretsConfigValue returns the configuration of a capture named name with config.
func secretsConfigValue(test *testing.T, entry *secretsEntry, name string, config secretsConfig) tftypes.Value {
	test.Helper()

	value, err := entry.codec.Value(name, secretsSpec{Endpoint: endpoint.ConnectorSpec[secretsConfig]{Connector: endpoint.Connector[secretsConfig]{Image: testNamedConnector.Image, Config: config}}})

	if err != nil {
		test.Fatal(err)
	}

	return value
}

// planSecrets imports the live entry, unless it creates it, and returns its state, its plan of config and the errors.
func planSecrets(test *testing.T, entry *secretsEntry, config tftypes.Value, create bool) (tftypes.Value, tftypes.Value, diag.Diagnostics) {
	test.Helper()

	var ctx context.Context = context.Background()
	var state tftypes.Value = tftypes.NewValue(config.Type(), nil)

	if !create {
		var importResp resource.ImportStateResponse = resource.ImportStateResponse{State: tfsdk.State{Schema: entry.codec.Schema(), Raw: state}}

		entry.ImportState(ctx, resource.ImportStateRequest{ID: "acmeCo/shop/source-test"}, &importResp)

		if importResp.Diagnostics.HasError() {
			test.Fatalf("import: %v", importResp.Diagnostics)
		}

		state = importResp.State.Raw
	}

	proposed, err := entry.codec.secrets.nullSecrets(config)

	if err != nil {
		test.Fatal(err)
	}

	var planResp resource.ModifyPlanResponse = resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: entry.codec.Schema(), Raw: proposed}}

	entry.ModifyPlan(ctx, resource.ModifyPlanRequest{
		State:  tfsdk.State{Schema: entry.codec.Schema(), Raw: state},
		Plan:   planResp.Plan,
		Config: tfsdk.Config{Schema: entry.codec.Schema(), Raw: config},
	}, &planResp)

	return state, planResp.Plan.Raw, planResp.Diagnostics.Errors()
}

func TestPlanRejectsOmittedSecrets(test *testing.T) {
	var sealedTunnel func() map[string]any = func() map[string]any {
		return map[string]any{
			"host":        "db.example.com",
			"credentials": map[string]any{"auth_type": "UserPassword", "user": "flow", "password_sops": "ENC[a]"},
			"tunnel":      map[string]any{"endpoint": "ssh://bastion.example.com", "privateKey_sops": "ENC[b]"},
		}
	}

	var password *secretsCredentials = &secretsCredentials{AuthType: "UserPassword", User: "flow"}
	var tunnel *secretsTunnel = &secretsTunnel{Endpoint: "ssh://bastion.example.com"}

	expectations := map[string]struct {
		live   map[string]any
		name   string
		config secretsConfig
		create bool
		want   []string
	}{
		"unchanged endpoint": {
			live:   sealedTunnel(),
			config: secretsConfig{Host: "db.example.com", Credentials: password, Tunnel: tunnel},
		},
		"changed endpoint": {
			live:   sealedTunnel(),
			config: secretsConfig{Host: "other.example.com", Credentials: password, Tunnel: tunnel},
			want:   []string{"config.credentials.password", "config.tunnel.private_key"},
		},
		"changed endpoint with every secret": {
			live: sealedTunnel(),
			config: secretsConfig{
				Host:        "other.example.com",
				Credentials: &secretsCredentials{AuthType: "UserPassword", User: "flow", Password: "secret"},
				Tunnel:      &secretsTunnel{Endpoint: "ssh://bastion.example.com", PrivateKey: "<private-key>"},
			},
		},
		"one of two secrets": {
			live:   sealedTunnel(),
			config: secretsConfig{Host: "db.example.com", Credentials: &secretsCredentials{AuthType: "UserPassword", User: "flow", Password: "secret"}, Tunnel: tunnel},
			want:   []string{"config.tunnel.private_key"},
		},
		"renamed entry": {
			live:   sealedTunnel(),
			name:   "acmeCo/renamed",
			config: secretsConfig{Host: "db.example.com", Credentials: password, Tunnel: tunnel},
			want:   []string{"config.credentials.password", "config.tunnel.private_key"},
		},
		"another variant": {
			live:   map[string]any{"host": "db.example.com", "credentials": map[string]any{"auth_type": "UserPassword", "password_sops": "ENC[a]"}},
			config: secretsConfig{Host: "db.example.com", Credentials: &secretsCredentials{AuthType: "IAM"}},
		},
		"another variant beside a tunnel": {
			live:   sealedTunnel(),
			config: secretsConfig{Host: "db.example.com", Credentials: &secretsCredentials{AuthType: "IAM"}, Tunnel: tunnel},
			want:   []string{"config.tunnel.private_key"},
		},
		"deprecated password replaced by credentials": {
			live:   map[string]any{"host": "db.example.com", "password_sops": "ENC[a]"},
			config: secretsConfig{Host: "db.example.com", Credentials: &secretsCredentials{AuthType: "IAM"}},
		},
		"removed block": {
			live:   map[string]any{"host": "db.example.com", "tunnel": map[string]any{"endpoint": "ssh://bastion.example.com", "privateKey_sops": "ENC[b]"}},
			config: secretsConfig{Host: "db.example.com"},
		},
		"secret Estuary doesn't hold": {
			live:   map[string]any{"host": "db.example.com", "credentials": map[string]any{"auth_type": "UserPassword"}},
			config: secretsConfig{Host: "other.example.com", Credentials: &secretsCredentials{AuthType: "UserPassword"}},
		},
		"new tunnel without its key": {
			live:   map[string]any{"host": "db.example.com"},
			config: secretsConfig{Host: "db.example.com", Tunnel: tunnel},
			want:   []string{"config.tunnel.private_key"},
		},
		"new entry without the tunnel key": {
			config: secretsConfig{Host: "db.example.com", Credentials: password, Tunnel: tunnel},
			create: true,
			want:   []string{"config.tunnel.private_key"},
		},
	}

	for name, expected := range expectations {
		test.Run(name, func(test *testing.T) {
			var live map[string]any

			if expected.live != nil {
				live = secretsLiveSpec(expected.live)
			}

			if expected.name == "" {
				expected.name = "acmeCo/shop"
			}

			entry, _ := newSecretsEntry(live)

			_, _, errors := planSecrets(test, entry, secretsConfigValue(test, entry, expected.name, expected.config), expected.create)

			if (len(errors) > 0) != (len(expected.want) > 0) || len(errors) > 1 {
				test.Fatalf("errors = %v, want one naming %v", errors, expected.want)
			}

			for _, secret := range []string{"config.password", "config.credentials.password", "config.credentials.api_key", "config.tunnel.private_key"} {
				if named := len(errors) == 1 && strings.Contains(errors[0].Detail(), secret); named != slices.Contains(expected.want, secret) {
					test.Errorf("errors = %v, want %s named %v", errors, secret, !named)
				}
			}
		})
	}
}

// TestApplyRejectsSecretsResolvingToNull checks the secrets a plan can't read, as one built from another resource.
func TestApplyRejectsSecretsResolvingToNull(test *testing.T) {
	entry, backend := newSecretsEntry(secretsLiveSpec(map[string]any{"host": "db.example.com", "credentials": map[string]any{"auth_type": "UserPassword", "password_sops": "ENC[a]"}}))

	var config tftypes.Value = secretsConfigValue(test, entry, "acmeCo/shop", secretsConfig{Host: "other.example.com", Credentials: &secretsCredentials{AuthType: "UserPassword"}})

	unknown, err := withValue(config, configPath.WithAttributeName("credentials").WithAttributeName("password"), tftypes.UnknownValue)

	if err != nil {
		test.Fatal(err)
	}

	state, plan, errors := planSecrets(test, entry, unknown, false)

	if len(errors) > 0 {
		test.Fatalf("plan errors = %v, want none while the password is unknown", errors)
	}

	var updateResp resource.UpdateResponse = resource.UpdateResponse{State: tfsdk.State{Schema: entry.codec.Schema()}}

	entry.Update(context.Background(), resource.UpdateRequest{
		State:  tfsdk.State{Schema: entry.codec.Schema(), Raw: state},
		Plan:   tfsdk.Plan{Schema: entry.codec.Schema(), Raw: plan},
		Config: tfsdk.Config{Schema: entry.codec.Schema(), Raw: config},
	}, &updateResp)

	if errors := updateResp.Diagnostics.Errors(); len(errors) != 1 || !strings.Contains(errors[0].Detail(), "config.credentials.password") {
		test.Errorf("apply errors = %v, want one naming the password", errors)
	}

	if backend.published != nil {
		test.Errorf("published = %v, want nothing published", backend.published)
	}
}

func TestPublishesNothing(test *testing.T) {
	type config struct {
		Host    string `yaml:"host"`
		Path    string `yaml:"path,omitempty"`
		Delete  bool   `yaml:"delete,omitempty"`
		Verify  *bool  `yaml:"verify,omitempty"`
		Retries *int   `yaml:"retries,omitempty"`
	}

	codec, err := newCodec[captureDocument[config, testResource]](testNamedConnector, captureType[testResource]())

	if err != nil {
		test.Fatal(err)
	}

	var spec func(config map[string]any, resources ...map[string]any) map[string]any = func(config map[string]any, resources ...map[string]any) map[string]any {
		var bindings []any = []any{}

		for _, resource := range resources {
			bindings = append(bindings, map[string]any{"resource": resource, "target": "acmeCo/orders"})
		}

		return map[string]any{"endpoint": map[string]any{"connector": map[string]any{"image": testNamedConnector.Image, "config": config}}, "bindings": bindings}
	}

	expectations := map[string]struct {
		document map[string]any
		live     map[string]any
		want     bool
	}{
		"equal":                          {spec(map[string]any{"host": "db"}), spec(map[string]any{"host": "db"}), true},
		"blank and false live values":    {spec(map[string]any{"host": "db"}), spec(map[string]any{"host": "db", "path": "", "delete": false}), true},
		"null live value":                {spec(map[string]any{"host": "db"}), spec(map[string]any{"host": "db", "path": nil}), true},
		"zero live value of a binding":   {spec(map[string]any{"host": "db"}, map[string]any{"table": "orders"}), spec(map[string]any{"host": "db"}, map[string]any{"table": "orders", "priority": 0}), true},
		"removed value":                  {spec(map[string]any{"host": "db"}), spec(map[string]any{"host": "db", "path": "raw"}), false},
		"removed false an attribute has": {spec(map[string]any{"host": "db"}), spec(map[string]any{"host": "db", "verify": false}), false},
		"removed zero an attribute has":  {spec(map[string]any{"host": "db"}), spec(map[string]any{"host": "db", "retries": 0}), false},
		"added value":                    {spec(map[string]any{"host": "db", "path": "raw"}), spec(map[string]any{"host": "db", "path": ""}), false},
		"added binding":                  {spec(map[string]any{"host": "db"}, map[string]any{"table": "orders"}), spec(map[string]any{"host": "db"}), false},
		"changed binding":                {spec(map[string]any{"host": "db"}, map[string]any{"table": "orders"}), spec(map[string]any{"host": "db"}, map[string]any{"table": "users"}), false},
	}

	for name, expected := range expectations {
		if got, err := codec.publishesNothing(expected.document, expected.live); err != nil || got != expected.want {
			test.Errorf("%s: publishesNothing = %v, %v, want %v", name, got, err, expected.want)
		}
	}
}

func TestKeepSourceNaming(test *testing.T) {
	var live map[string]any = map[string]any{"source": map[string]any{"capture": "acmeCo/shop/source-test", "targetNaming": "withSchema"}}

	expectations := map[string]struct {
		document map[string]any
		live     map[string]any
		want     map[string]any
	}{
		"keeps the live naming":            {map[string]any{"source": map[string]any{"capture": "acmeCo/other/source-test"}}, live, map[string]any{"source": map[string]any{"capture": "acmeCo/other/source-test", "targetNaming": "withSchema"}}},
		"drops it with the source":         {map[string]any{}, live, map[string]any{}},
		"adds none to a source without it": {map[string]any{"source": map[string]any{}}, map[string]any{"source": map[string]any{}}, map[string]any{"source": map[string]any{}}},
	}

	for name, expected := range expectations {
		keepSourceNaming(expected.document, expected.live)

		if !reflect.DeepEqual(expected.document, expected.want) {
			test.Errorf("%s: document = %v, want %v", name, expected.document, expected.want)
		}
	}
}
