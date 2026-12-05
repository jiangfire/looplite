// Command looplite-mcp serves the platform over the Model Context Protocol.
//
// The server speaks MCP on stdin and stdout and forwards every tool call to
// the running LoopLite API. It publishes the platform's operation catalog,
// so an agent sees exactly the operations the HTTP API exposes.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"

	"looplite/internal/mcpserver"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := mcpserver.ServeRemoteStdio(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}

func init() {
	if os.Getenv("LOOPLITE_API_URL") == "" {
		fmt.Fprintln(os.Stderr, "looplite-mcp: set LOOPLITE_API_URL to the running LoopLite server")
	}
}
