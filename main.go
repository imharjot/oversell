package main

import (
	"os"

	"github.com/imharjot/oversell/cmd"
)

func main() {
	os.Exit(cmd.Execute())
}
