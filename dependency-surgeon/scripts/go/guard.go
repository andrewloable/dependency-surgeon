package main

// unlistedModules is the dependency guard. unlisted are the third-party modules the app
// reaches, tests included, without going through a kept module. keptUnused are the kept
// modules that are no longer in the build.
func unlistedModules(dir string, kept []Kept) (unlisted, keptUnused []string, err error) {
	b, err := loadBuild(dir)
	if err != nil {
		return nil, nil, err
	}
	allowed, unused := set{}, set{}
	for _, k := range kept {
		if k.Ecosystem != "go" {
			continue
		}
		allowed.add(k.Module)
		if len(b.byModule[k.Module]) == 0 {
			unused.add(k.Module)
		}
	}
	return b.reachedModules(allowed).sorted(), unused.sorted(), nil
}
