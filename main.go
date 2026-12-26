// Command anyplug is a plugin manager for the Anytype Local API.
//
// Anytype has no in-app plugin system; the Local API is its extension surface.
// anyplug owns the API credentials, discovers plugin manifests and runs each
// plugin's executable on its schedule, recording every run.
package main

import "anyplug/cmd"

func main() {
	cmd.Execute()
}
