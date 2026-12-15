// Package wowfcatalog is the root of the Forever Addons catalog (https://foreveraddons.danpiel.net): it carries
// catalog.json, the list of GitHub-tracked addons, into the server.
package wowfcatalog

import _ "embed"

// CatalogJSON is catalog.json as it was built in.
//
//go:embed catalog.json
var CatalogJSON []byte
