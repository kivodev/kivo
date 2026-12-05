package api

// The Go server types and strict-server interface, generated from openapi.yaml.
//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.0 -config oapi-codegen.yaml openapi.yaml

// The route table with each operation's access level, from openapi.yaml.
//go:generate go run ../../tools/routegen -spec openapi.yaml -out routes_gen.go
