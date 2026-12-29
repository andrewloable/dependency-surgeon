package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// osvBaseURL is the public advisory service. Tests point it at a local server.
var osvBaseURL = "https://api.osv.dev"

// Import names the vulnerable functions of one package. No symbols means the whole package.
type Import struct {
	Path    string   `json:"path"`
	Symbols []string `json:"symbols"`
}

// Advisory is one known security problem of a module.
type Advisory struct {
	ID      string   `json:"id"`
	Aliases []string `json:"aliases"`
	Summary string   `json:"summary"`
	Fixed   string   `json:"fixed"`
	Imports []Import `json:"imports"`
	Status  string   `json:"status"`
}

// lookupAdvisories returns the advisories for a module at a version, from the saved files in
// osvDir when it is given, otherwise from the network. osvName is the ecosystem as the service
// calls it. The caller must have checked that the module is not private: what is passed here is sent to a public service.
func lookupAdvisories(osvName, osvDir, module, version string) ([]Advisory, error) {
	var data []byte
	var err error
	if osvDir != "" {
		data, err = readOSVDir(osvDir, module, version)
	} else {
		data, err = queryOSV(osvBaseURL, osvName, module, version)
	}
	if err != nil {
		return nil, err
	}
	return parseAdvisories(data, module)
}

// queryOSV asks the OSV service and returns {"vulns": [...]} with the items of all pages.
func queryOSV(baseURL, osvName, module, version string) ([]byte, error) {
	client := http.Client{Timeout: 20 * time.Second}
	body := map[string]any{
		"package": map[string]string{"name": module, "ecosystem": osvName},
		"version": version,
	}
	all := []json.RawMessage{}
	for page := 0; page < 100; page++ {
		req, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		resp, err := client.Post(baseURL+"/v1/query", "application/json", bytes.NewReader(req))
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("the advisory service answered with status %d", resp.StatusCode)
		}
		if err != nil {
			return nil, err
		}
		var answer struct {
			Vulns         []json.RawMessage `json:"vulns"`
			NextPageToken string            `json:"next_page_token"`
		}
		if err := json.Unmarshal(data, &answer); err != nil {
			return nil, fmt.Errorf("the answer of the advisory service: %w", err)
		}
		all = append(all, answer.Vulns...)
		if answer.NextPageToken == "" {
			return json.Marshal(map[string]any{"vulns": all})
		}
		body["page_token"] = answer.NextPageToken
	}
	return nil, errors.New("the advisory service does not stop sending pages")
}

// readOSVDir reads a saved answer. A missing file means there are no advisories; a missing
// folder is an error, so that a mistyped path does not look like a clean result.
func readOSVDir(dir, module, version string) ([]byte, error) {
	name := strings.NewReplacer("/", "_", ":", "_").Replace(module) + "@" + version + ".json"
	data, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		if _, err := os.Stat(dir); err != nil {
			return nil, err
		}
		return []byte("{}"), nil
	}
	return data, err
}

type osvItem struct {
	ID       string   `json:"id"`
	Aliases  []string `json:"aliases"`
	Summary  string   `json:"summary"`
	Affected []struct {
		Package struct {
			Name string `json:"name"`
		} `json:"package"`
		Ranges []struct {
			Events []struct {
				Fixed string `json:"fixed"`
			} `json:"events"`
		} `json:"ranges"`
		EcosystemSpecific struct {
			Imports []Import `json:"imports"` // Go
			Affects struct {
				Functions []string `json:"functions"`
			} `json:"affects"` // Rust
		} `json:"ecosystem_specific"`
	} `json:"affected"`
}

// parseAdvisories turns an OSV answer into one Advisory per problem; items that name each
// other as aliases are the same problem.
func parseAdvisories(data []byte, module string) ([]Advisory, error) {
	var answer struct {
		Vulns []osvItem `json:"vulns"`
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return nil, fmt.Errorf("advisories for %s: %w", module, err)
	}
	type group struct {
		ids   set
		items []osvItem
	}
	var groups []*group
	for _, it := range answer.Vulns {
		g := &group{ids: set{}, items: []osvItem{it}}
		g.ids.add(it.ID)
		g.ids.add(it.Aliases...)
		// Take in every earlier group that shares an id with this item.
		rest := []*group{g}
		for _, old := range groups {
			shared := false
			for id := range old.ids {
				shared = shared || g.ids[id]
			}
			if !shared {
				rest = append(rest, old)
				continue
			}
			g.ids.add(old.ids.sorted()...)
			g.items = append(old.items, g.items...)
		}
		groups = rest
	}
	advisories := []Advisory{}
	for _, g := range groups {
		advisories = append(advisories, mergeItems(g.ids, g.items, module))
	}
	sort.Slice(advisories, func(i, j int) bool { return advisories[i].ID < advisories[j].ID })
	return advisories, nil
}

// namesFunctions reports whether the id is one of a database that says which functions are
// affected.
func namesFunctions(id string) bool {
	return strings.HasPrefix(id, "GO-") || strings.HasPrefix(id, "RUSTSEC-")
}

// mergeItems builds the advisory for items that describe the same problem.
func mergeItems(ids set, items []osvItem, module string) Advisory {
	var a Advisory
	for _, it := range items {
		first, haveFirst := namesFunctions(it.ID), namesFunctions(a.ID)
		if a.ID == "" || first && !haveFirst || first == haveFirst && it.ID < a.ID {
			a.ID = it.ID
		}
		if a.Summary == "" {
			a.Summary = it.Summary
		}
	}
	delete(ids, a.ID)
	a.Aliases = ids.sorted()

	symbols, whole := map[string]set{}, set{}
	for _, it := range items {
		for _, aff := range it.Affected {
			if aff.Package.Name != module {
				continue
			}
			for _, r := range aff.Ranges {
				for _, e := range r.Events {
					if e.Fixed != "" {
						a.Fixed = e.Fixed
					}
				}
			}
			imports := aff.EcosystemSpecific.Imports
			for _, f := range aff.EcosystemSpecific.Affects.Functions {
				crate, _, _ := strings.Cut(f, "::")
				imports = append(imports, Import{crate, []string{f}})
			}
			for _, imp := range imports {
				if symbols[imp.Path] == nil {
					symbols[imp.Path] = set{}
				}
				symbols[imp.Path].add(imp.Symbols...)
				if len(imp.Symbols) == 0 {
					whole.add(imp.Path)
				}
			}
		}
	}
	a.Imports = []Import{}
	for _, p := range sortedKeys(symbols) {
		if whole[p] {
			symbols[p] = set{}
		}
		a.Imports = append(a.Imports, Import{p, symbols[p].sorted()})
	}
	return a
}

// matchesModule reports whether module matches one of the patterns, which have commas between
// them, by the rules of GOPRIVATE: a pattern matches the module path or a leading part of it.
func matchesModule(module, patterns string) bool {
	parts := strings.Split(module, "/")
	for _, pattern := range strings.Split(patterns, ",") {
		pattern = strings.TrimSuffix(strings.TrimSpace(pattern), "/")
		n := strings.Count(pattern, "/") + 1
		if pattern == "" || n > len(parts) {
			continue
		}
		if ok, _ := path.Match(pattern, strings.Join(parts[:n], "/")); ok {
			return true
		}
	}
	return false
}

func isPrivate(module, goprivate string) bool { return matchesModule(module, goprivate) }

// goPrivate returns the GOPRIVATE setting that applies in dir.
func goPrivate(dir string) (string, error) {
	out, err := goCommand(dir, "env", "GOPRIVATE")
	return strings.TrimSpace(string(out)), err
}

// originGo goes by the patterns alone, so it always has an answer.
func originGo(dir, _ string) (func(module string) origin, error) {
	patterns, err := goPrivate(dir)
	return func(module string) origin {
		if isPrivate(module, patterns) {
			return private
		}
		return public
	}, err
}

// addAdvisories fills in the advisories of every public module: of those that the project says
// are public, and of those of unknown origin that match res.publicNames. Saved files are read for
// an unknown origin too, because nothing is sent. The others stay nil: not looked up.
func addAdvisories(eco *ecosystem, dir, packages, osvDir string, res *ScanResult, stderr io.Writer) error {
	if eco.osvName == "" {
		return nil
	}
	originOf, err := eco.origin(dir, packages)
	if err != nil {
		return err
	}
	skipped := 0
	for _, d := range res.Dependencies {
		if eco.name == "swiftpm" && !swiftInDatabase(d.Module, d.Version) {
			continue
		}
		from := originOf(d.Module)
		if from == unknownOrigin && osvDir == "" && !matchesModule(d.Module, res.publicNames) {
			skipped++
			continue
		}
		if from == private {
			continue
		}
		advisories, err := lookupAdvisories(eco.osvName, osvDir, d.Module, d.Version)
		if err != nil {
			if osvDir != "" {
				return err
			}
			fmt.Fprintf(stderr, "surgeon: warning: no advisories for %s: %v\n", d.Module, err)
			continue
		}
		for i := range advisories {
			advisories[i].Status = scanStatus(advisories[i], d.PackagesInBuild, res.dead)
			// Only Go advisories always name functions when they are known.
			if eco.name != "go" && len(advisories[i].Imports) == 0 && d.Used {
				advisories[i].Status = "affected"
			} else if eco.name == "cargo" && len(advisories[i].Imports) > 0 {
				advisories[i].Status = rustStatus(advisories[i], d)
			}
		}
		d.Advisories = advisories
	}
	if skipped > 0 {
		fmt.Fprintf(stderr, "surgeon: warning: advisories not looked up for %d of %d modules, because it is not known whether they are public; name the public ones with --public\n", skipped, len(res.Dependencies))
	}
	return nil
}

// scanStatus says whether the build uses what the advisory is about. dead is nil when it is
// not known which functions are unreachable.
func scanStatus(a Advisory, inBuild []string, dead map[string]set) string {
	if len(a.Imports) == 0 {
		return "check_by_hand"
	}
	build := set{}
	build.add(inBuild...)
	for _, imp := range a.Imports {
		if !build[imp.Path] {
			continue
		}
		if len(imp.Symbols) == 0 {
			return "affected"
		}
		for _, name := range imp.Symbols {
			if !dead[imp.Path][name] {
				return "affected"
			}
		}
	}
	return "not_affected"
}
