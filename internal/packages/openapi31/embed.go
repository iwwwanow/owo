package openapi31

import _ "embed"

//go:embed gateway.json
var gatewayJSON []byte

// GatewayJSON returns a copy of the embedded generated gateway specification.
func GatewayJSON() []byte {
	return append([]byte(nil), gatewayJSON...)
}
