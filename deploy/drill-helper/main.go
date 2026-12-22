// Command drill-helper is local test equipment. Do not install it as a service.
package main

import (
	"errors"
	"fmt"
	"os"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 3 && args[0] == "prepare" {
		return prepare(args[1], args[2])
	}
	if len(args) == 2 {
		switch args[0] {
		case "probe":
			return probe(args[1])
		case "snapshot":
			return snapshot(args[1], os.Stdout)
		}
	}
	return errors.New("usage: drill-helper prepare WORK FIXTURES_DIR | probe WORK | snapshot WORK")
}
