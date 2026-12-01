package guacamole

import (
	"context"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/go-cty/cty/msgpack"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestGenerateResourceConfigOmitsImplicitID(t *testing.T) {
	cases := map[string]map[string]cty.Value{
		"guacamole_user_group": {
			"id":         cty.StringVal("test-group"),
			"identifier": cty.StringVal("test-group"),
		},
		"guacamole_user": {
			"id":       cty.StringVal("test-user"),
			"username": cty.StringVal("test-user"),
		},
		"guacamole_connection_group": {
			"id":                cty.StringVal("7"),
			"name":              cty.StringVal("test-connection-group"),
			"parent_identifier": cty.StringVal("ROOT"),
		},
	}
	server := NewGRPCProviderServer()
	for typeName, stateAttributes := range cases {
		t.Run(typeName, func(t *testing.T) {
			ctx := context.Background()
			ty := Provider().ResourcesMap[typeName].CoreConfigSchema().ImpliedType()
			config := generateResourceConfig(ctx, t, server, typeName, ty, stateAttributes)

			if id := config.GetAttr("id"); !id.IsNull() {
				t.Errorf("generated config id = %#v, want null for the SDK-implicit id", id)
			}
			for name, want := range stateAttributes {
				if name == "id" {
					continue
				}
				if got := config.GetAttr(name); !got.RawEquals(want) {
					t.Errorf("generated config %s = %#v, want %#v", name, got, want)
				}
			}

			configMP, err := msgpack.Marshal(config, ty)
			if err != nil {
				t.Fatalf("marshal generated config: %v", err)
			}
			validated, err := server.ValidateResourceTypeConfig(ctx, &tfprotov5.ValidateResourceTypeConfigRequest{
				TypeName: typeName,
				Config:   &tfprotov5.DynamicValue{MsgPack: configMP},
			})
			if err != nil {
				t.Fatalf("ValidateResourceTypeConfig: %v", err)
			}
			requireNoErrorDiagnostics(t, "ValidateResourceTypeConfig", validated.Diagnostics)
		})
	}
}

func TestGenerateResourceConfigKeepsExplicitIDSchemaBehavior(t *testing.T) {
	// The id is Optional-only so the SDK keeps it; the wrapper must not strip it.
	provider := &schema.Provider{
		ResourcesMap: map[string]*schema.Resource{
			"test_explicit_id": {
				Schema: map[string]*schema.Schema{
					"id":   {Type: schema.TypeString, Optional: true},
					"name": {Type: schema.TypeString, Required: true},
				},
			},
		},
	}
	ctx := context.Background()
	ty := provider.ResourcesMap["test_explicit_id"].CoreConfigSchema().ImpliedType()
	state := map[string]cty.Value{"id": cty.StringVal("explicit"), "name": cty.StringVal("name")}

	sdkConfig := generateResourceConfig(ctx, t, schema.NewGRPCProviderServer(provider), "test_explicit_id", ty, state)
	config := generateResourceConfig(ctx, t, newGRPCProviderServer(provider), "test_explicit_id", ty, state)
	if !config.RawEquals(sdkConfig) {
		t.Errorf("generated config = %#v, want SDK result %#v", config, sdkConfig)
	}
	if id := config.GetAttr("id"); !id.RawEquals(cty.StringVal("explicit")) {
		t.Errorf("generated config id = %#v, want explicitly declared id to be kept", id)
	}
}

func generateResourceConfig(ctx context.Context, t *testing.T, server tfprotov5.ProviderServer, typeName string, ty cty.Type, stateAttributes map[string]cty.Value) cty.Value {
	t.Helper()
	attributes := make(map[string]cty.Value, len(ty.AttributeTypes()))
	for name, attributeType := range ty.AttributeTypes() {
		attributes[name] = cty.NullVal(attributeType)
	}
	for name, value := range stateAttributes {
		attributes[name] = value
	}
	stateMP, err := msgpack.Marshal(cty.ObjectVal(attributes), ty)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}

	generated, err := server.GenerateResourceConfig(ctx, &tfprotov5.GenerateResourceConfigRequest{
		TypeName: typeName,
		State:    &tfprotov5.DynamicValue{MsgPack: stateMP},
	})
	if err != nil {
		t.Fatalf("GenerateResourceConfig: %v", err)
	}
	requireNoErrorDiagnostics(t, "GenerateResourceConfig", generated.Diagnostics)
	if generated.Config == nil {
		t.Fatal("GenerateResourceConfig returned no config")
	}
	config, err := msgpack.Unmarshal(generated.Config.MsgPack, ty)
	if err != nil {
		t.Fatalf("unmarshal generated config: %v", err)
	}
	return config
}

func requireNoErrorDiagnostics(t *testing.T, rpc string, diagnostics []*tfprotov5.Diagnostic) {
	t.Helper()
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == tfprotov5.DiagnosticSeverityError {
			t.Fatalf("%s returned error diagnostic: %s: %s", rpc, diagnostic.Summary, diagnostic.Detail)
		}
	}
}
