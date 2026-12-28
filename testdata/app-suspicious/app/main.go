package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: app FIRST LAST")
		os.Exit(2)
	}
	fmt.Println(Label(os.Args[1], os.Args[2]))
}
