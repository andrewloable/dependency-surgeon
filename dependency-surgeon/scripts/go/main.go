// Command surgeon finds the facts the dependency-surgeon skill works from. It only reads:
// it never changes the app.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

const usage = `surgeon finds facts about the third-party code of an app. Output is JSON.

Usage:
  surgeon scan [--ecosystem NAME] [--dir APP] [--packages-dir DIR]
               [--osv-dir DIR | --offline] [--public PATTERNS]
        one record per third-party module of the app
  surgeon unused [--ecosystem NAME] --dir DIR [--module-root ROOT]
        types, variables and constants that nothing refers to
  surgeon symbols [--ecosystem NAME] --dir DIR --import-path PATH
        functions and methods declared in a folder
  surgeon check [--ecosystem NAME] [--manifest FILE] [--dir APP] [--packages-dir DIR]
                [--osv-dir DIR | --offline]
        advisories for the code recorded in the manifest, and third-party modules
        in use that the manifest does not list as kept
  surgeon version
        the version of this program

NAME is go, npm, nuget, cargo, pub, gradle, swiftpm or cocoapods. Without --ecosystem it is found from the project
file in the root folder of the app; symbols takes go. --packages-dir is the global packages
folder of nuget, the home folder of gradle, or for swiftpm the folder that holds checkouts,
when it is not in its usual place. PATTERNS name modules that are public although the project
does not say so, as in 'com.squareup.*,github.com/apple': their names are sent to the advisory
service.

Exit codes: 0 success, 1 check found affected code or an unlisted
module, 2 error.
`

// version is set when a release is built.
var version = "dev"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// run executes one command and returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stderr, usage)
		return 0
	case "version":
		fmt.Fprintln(stdout, version)
		return 0
	case "scan":
		return runScan(args[1:], stdout, stderr)
	case "unused":
		return runUnused(args[1:], stdout, stderr)
	case "symbols":
		return runSymbols(args[1:], stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	}
	fmt.Fprintf(stderr, "surgeon: unknown command %q\n\n%s", args[0], usage)
	return 2
}

// fail reports err and returns the exit code for errors.
func fail(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, "surgeon:", err)
	return 2
}

// writeJSON writes v as indented JSON and returns the exit code.
func writeJSON(stdout, stderr io.Writer, v any) int {
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return fail(stderr, err)
	}
	return 0
}
