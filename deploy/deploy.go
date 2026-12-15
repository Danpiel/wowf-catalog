// Package deploy holds what runs the site on hive: the pod's launcher (launcher.sh), embedded here so the tests can
// check it, and in k8s/ the cluster's objects (deploy/apply.sh puts them there).
package deploy

import _ "embed"

// Launcher is launcher.sh.
//
//go:embed launcher.sh
var Launcher string
