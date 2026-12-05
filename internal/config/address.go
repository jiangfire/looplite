// Package config settles the address of the running process once, at
// start-up, so that no other package has to read the environment again.
//
// The platform runs as one process on one node: it serves the API, it keeps
// the work orders and it hands out the resources. The upstream deployment
// topology — an API plane, a control plane and a worker plane, each with an
// address of its own — does not exist here, so none of those addresses are
// kept: they would be read by nobody.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// envHTTPPort holds the port the server listens on.
const envHTTPPort = "LOOPLITE_HTTP_PORT"

// fallbackHTTPPort is the port the server listens on when the deployment says
// nothing.
const fallbackHTTPPort = "8080"

// ListenAddr resolves the address the HTTP server binds to. addrFlag is the
// value of the -addr command line flag; it wins over the port taken from the
// environment.
func ListenAddr(addrFlag string) (string, error) {
	if addr := strings.TrimSpace(addrFlag); addr != "" {
		return addr, nil
	}
	port, err := resolveHTTPPort()
	if err != nil {
		return "", err
	}
	return ":" + port, nil
}

// resolveHTTPPort reads the port of the server from the environment. The port
// must be a TCP port number; anything else stops the process.
func resolveHTTPPort() (string, error) {
	port := strings.TrimSpace(os.Getenv(envHTTPPort))
	if port == "" {
		return fallbackHTTPPort, nil
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return "", fmt.Errorf("invalid %s %q: want a TCP port between 1 and 65535", envHTTPPort, port)
	}
	return port, nil
}
