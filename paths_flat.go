package main

import (
	"path"
	"path/filepath"
	"strings"
	"sync"
)

// Pipfile and the flat lockfiles. Pipfile.lock and Gradle's lockfiles pin every package without saying who requires
// whom; with --resolve each pinned version's own requirements (its PyPI metadata, its Maven POM) supply the edges for
// the paths (paths.go). The Pipfile next to a Pipfile.lock says which packages were asked for.

// parsePipfile reads [packages] and [dev-packages]: the direct dependencies, which Pipfile.lock doesn't mark.
func (s *Scanner) parsePipfile(dir string) {
	file := filepath.Join(dir, "Pipfile")
	tables, err := readTOML(file)
	if err != nil {
		return
	}
	for _, t := range tables {
		if t.Name != "packages" && t.Name != "dev-packages" {
			continue
		}
		for _, name := range t.Keys {
			if strings.Contains(name, ".") {
				continue
			}
			s.add(Dep{Ecosystem: "pypi", Name: name, Direct: true, Dev: t.Name == "dev-packages", Manifest: s.rel(file)})
		}
	}
}

func (s *Scanner) flatLockEdges() {
	type pin struct{ eco, name, version string }
	var pins []pin
	in := map[string]bool{}
	for _, k := range s.order {
		d := s.deps[k]
		base := path.Base(d.Manifest)
		flat := d.Ecosystem == "pypi" && base == "Pipfile.lock" || d.Ecosystem == "maven" && strings.HasSuffix(base, ".lockfile")
		if d.Visibility == "public" && d.Version != "" && flat {
			pins = append(pins, pin{d.Ecosystem, d.Name, d.Version})
		}
		in[k] = true
	}
	if len(pins) == 0 || len(pins) > maxGoGraphModules {
		return
	}
	requires := make([][]string, len(pins))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, p := range pins {
		wg.Add(1)
		go func(i int, p pin) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			switch p.eco {
			case "pypi":
				for _, req := range pyRequires(p.name, strings.TrimPrefix(p.version, "==")) {
					if m := pep508.FindStringSubmatch(req); m != nil && (m[4] == "" || markerTrue(m[4])) {
						requires[i] = append(requires[i], m[1])
					}
				}
			case "maven":
				g, a, ok := strings.Cut(p.name, ":")
				if !ok {
					return
				}
				e := mvnEffectivePom(g, a, p.version, 0)
				if e == nil {
					return
				}
				for _, d := range e.deps {
					scope := strings.ToLower(d.Scope)
					if scope != "" && scope != "compile" && scope != "runtime" || strings.EqualFold(d.Optional, "true") {
						continue
					}
					requires[i] = append(requires[i], d.GroupID+":"+d.ArtifactID)
				}
			}
		}(i, p)
	}
	wg.Wait()
	for i, p := range pins {
		for _, c := range requires[i] {
			if in[p.eco+"\x00"+normName(p.eco, c)] {
				s.addEdge(p.eco, p.name, c)
			}
		}
	}
}
