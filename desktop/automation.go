//go:build e2e

package main

// Lets mygo-automation drive the running window. Never in normal builds.
import _ "github.com/egoist/mygo/plugins/automation"
