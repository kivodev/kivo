package api

// The server and its bundled web app ship together. Generate their constants
// and request validators from this release's known values. Published clients
// can still decode future values as strings.
//go:generate sh -c "mkdir -p ../../bin && sed 's/x-extensible-enum:/enum:/' openapi.yaml > ../../bin/openapi-server.yaml"
//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.0 -config oapi-codegen.yaml ../../bin/openapi-server.yaml

// The route table with each operation's access level, from openapi.yaml.
//go:generate go run ../../tools/routegen -spec openapi.yaml -out routes_gen.go

// The Roku app's requests and enums, from the same contract.
//go:generate go run ./internal/brsgen ../../bin/openapi-server.yaml ../../../clients/roku/source/generated/api.bs ../../../clients/roku/source/generated/types.bs
