package main

import (
	"flag"
	"os"

	"localhost-mcp-relay/internal/testutil"
)

func main() {
	var name string
	flag.StringVar(&name, "name", "dummy", "dummy server name")
	flag.Parse()
	os.Exit(testutil.RunDummyDownstream(name))
}

