// Package api holds the contracts of the REST and GraphQL APIs, and the settings of the code generators that read them.
package api

import _ "embed"

// OpenAPI is the contract of the REST API, in YAML.
//
//go:embed openapi.yaml
var OpenAPI []byte
