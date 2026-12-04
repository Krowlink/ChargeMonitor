// Command chargemonitor is the PC receiver for the ChargeMonitor project.
//
// It listens for UDP packets from the Android sender and serves a web
// dashboard. This scaffold only reports its version; the receiver is
// implemented in later tasks.
package main

import "fmt"

// version is the build version. It is overridden at build time with
// -ldflags "-X main.version=<version>".
var version = "dev"

func main() {
	fmt.Printf("chargemonitor %s\n", version)
}
