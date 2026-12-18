// Package spec holds the API contract this library is built from: the
// OpenAPI document of the REST API, the AsyncAPI document of the realtime
// channels and one or more valid example payloads per schema. The files
// are pinned copies of the published contract; spec/VERSION says which.
package spec

import "embed"

// OpenAPI is the REST contract (OpenAPI 3.1).
//
//go:embed openapi.yaml
var OpenAPI []byte

// AsyncAPI is the realtime contract (AsyncAPI 3.0). Its payload schemas
// reference OpenAPI as "../openapi/v1.yaml".
//
//go:embed asyncapi.yaml
var AsyncAPI []byte

// Version records the contract versions and where the files come from.
//
//go:embed VERSION
var Version string

// Fixtures holds fixtures/<Schema>.json and fixtures/<Schema>.<variant>.json:
// valid payloads of each component schema of both documents.
//
//go:embed fixtures/*.json
var Fixtures embed.FS
