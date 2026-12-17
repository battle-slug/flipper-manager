// Command gate refuses commits that hold secrets, personal data or untested
// code. The Git hooks in .githooks run it.
package main

import (
	"os"

	"flippermanager/internal/gate"
)

var exit = os.Exit // replaced in tests

func main() { exit(gate.Main(".", os.Args[1:], os.Stdout)) }
