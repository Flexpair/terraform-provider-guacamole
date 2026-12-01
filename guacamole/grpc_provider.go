package guacamole

import (
	"context"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/go-cty/cty/msgpack"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// grpcProviderServer wraps the SDK server to work around terraform-plugin-sdk
// v2.41.1 GenerateResourceConfig emitting the SDK-implicit "id" attribute,
// which ValidateResourceTypeConfig then rejects as an unknown key.
type grpcProviderServer struct {
	*schema.GRPCProviderServer
	provider *schema.Provider
}

// NewGRPCProviderServer returns the provider's protocol v5 server.
func NewGRPCProviderServer() tfprotov5.ProviderServer {
	return newGRPCProviderServer(Provider())
}

func newGRPCProviderServer(provider *schema.Provider) tfprotov5.ProviderServer {
	return &grpcProviderServer{
		GRPCProviderServer: schema.NewGRPCProviderServer(provider),
		provider:           provider,
	}
}

func (s *grpcProviderServer) GenerateResourceConfig(ctx context.Context, req *tfprotov5.GenerateResourceConfigRequest) (*tfprotov5.GenerateResourceConfigResponse, error) {
	resp, err := s.GRPCProviderServer.GenerateResourceConfig(ctx, req)
	if err != nil || resp == nil || resp.Config == nil || hasErrorDiagnostic(resp.Diagnostics) {
		return resp, err
	}

	res, ok := s.provider.ResourcesMap[req.TypeName]
	if !ok {
		return resp, nil
	}
	if _, explicit := res.SchemaMap()["id"]; explicit {
		return resp, nil
	}

	ty := res.CoreConfigSchema().ImpliedType()
	config, err := msgpack.Unmarshal(resp.Config.MsgPack, ty)
	if err != nil {
		return generateResourceConfigError(resp, err), nil
	}
	if config.IsNull() || !config.IsKnown() {
		return resp, nil
	}
	attributes := config.AsValueMap()
	if id, ok := attributes["id"]; !ok || id.IsNull() {
		return resp, nil
	}
	attributes["id"] = cty.NullVal(cty.String)

	configMP, err := msgpack.Marshal(cty.ObjectVal(attributes), ty)
	if err != nil {
		return generateResourceConfigError(resp, err), nil
	}
	resp.Config = &tfprotov5.DynamicValue{MsgPack: configMP}
	return resp, nil
}

func generateResourceConfigError(resp *tfprotov5.GenerateResourceConfigResponse, err error) *tfprotov5.GenerateResourceConfigResponse {
	resp.Config = nil
	resp.Diagnostics = append(resp.Diagnostics, &tfprotov5.Diagnostic{
		Severity: tfprotov5.DiagnosticSeverityError,
		Summary:  "Unable to remove implicit id from generated resource configuration",
		Detail:   err.Error(),
	})
	return resp
}

func hasErrorDiagnostic(diagnostics []*tfprotov5.Diagnostic) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == tfprotov5.DiagnosticSeverityError {
			return true
		}
	}
	return false
}
