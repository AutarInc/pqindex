package main

import (
	"path"
	"sort"
)

// graphLock: lockfiles markUnreachableDev can follow.
var graphLock = map[string]bool{"Gemfile.lock": true, "poetry.lock": true, "composer.lock": true}

// The supply chain: which of the repo's own direct dependencies bring each flagged package in, and through what.
// Edges come from wherever the scan sees one package require another: lockfiles that carry a graph (Cargo.lock,
// package-lock.json, yarn, pnpm, bun, uv) and the registry and Maven resolution of unlocked manifests. Lockfiles
// without one (go.mod, Gemfile.lock, poetry.lock, composer.lock, Pipfile.lock) leave a transitive package's paths empty.

const (
	maxPathsPerPackage = 10 // one chain per direct dependency that reaches it, the shortest of each
	maxPathLen         = 12
)

// addEdge records that parent requires child (names as the manifests write them; one ecosystem).
func (s *Scanner) addEdge(eco, parent, child string) {
	p, c := eco+"\x00"+normName(eco, parent), eco+"\x00"+normName(eco, child)
	if p == c {
		return
	}
	if s.edges == nil {
		s.edges = map[string]map[string]bool{}
	}
	m := s.edges[p]
	if m == nil {
		m = map[string]bool{}
		s.edges[p] = m
	}
	m[c] = true
}

// markUnreachableDev: in an ecosystem whose lockfile records who requires whom but not what is for development
// (Gemfile.lock, poetry.lock), a locked package that no production direct dependency reaches is dev-only.
func (s *Scanner) markUnreachableDev(eco string) {
	var roots []string
	anyDev := false
	for _, k := range s.order {
		if d := s.deps[k]; d.Ecosystem == eco && d.Direct {
			if d.Dev {
				anyDev = true
			} else {
				roots = append(roots, k)
			}
		}
	}
	if !anyDev || len(s.edges) == 0 { // nothing declared dev-only: nothing to tell apart
		return
	}
	reach := map[string]bool{}
	queue := append([]string(nil), roots...)
	for _, r := range roots {
		reach[r] = true
	}
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		for c := range s.edges[k] {
			if !reach[c] {
				reach[c] = true
				queue = append(queue, c)
			}
		}
	}
	for _, k := range s.order {
		// Only packages from a lockfile that records the graph: a flat one (Pipfile.lock) has no edges to follow.
		if d := s.deps[k]; d.Ecosystem == eco && !d.Direct && !reach[k] && d.Visibility == "public" && graphLock[path.Base(d.Manifest)] {
			d.Dev = true
		}
	}
}

func flagged(status string) bool {
	return status == "vulnerable" || status == "pq-optional" || status == "partial"
}

// rootTrees: one shortest-path tree per direct production dependency (child key -> parent key), built once.
func (s *Scanner) rootTrees() []map[string]string {
	if s.trees != nil {
		return s.trees
	}
	var roots []string
	for _, k := range s.order {
		if d := s.deps[k]; d.Direct && !d.Dev {
			roots = append(roots, k)
		}
	}
	sort.Strings(roots)
	s.trees = []map[string]string{}
	for _, root := range roots {
		parent := map[string]string{root: ""}
		queue := []string{root}
		for len(queue) > 0 {
			k := queue[0]
			queue = queue[1:]
			for c := range s.edges[k] {
				if _, seen := parent[c]; !seen {
					parent[c] = k
					queue = append(queue, c)
				}
			}
		}
		s.trees = append(s.trees, parent)
	}
	return s.trees
}

func (s *Scanner) depName(k string) string {
	if d := s.deps[k]; d != nil {
		return d.Name
	}
	for i := len(k) - 1; i >= 0; i-- {
		if k[i] == 0 {
			return k[i+1:]
		}
	}
	return k
}

// chainsTo: for each direct production dependency that reaches the package, the shortest chain from it down to the
// package (the dependency alone when the package is direct), shortest first.
func (s *Scanner) chainsTo(eco, name string) [][]string {
	t := eco + "\x00" + normName(eco, name)
	var out [][]string
	for _, parent := range s.rootTrees() {
		if _, ok := parent[t]; !ok || len(out) >= maxPathsPerPackage {
			continue
		}
		var chain []string
		for k := t; k != ""; k = parent[k] {
			chain = append(chain, s.depName(k))
		}
		if len(chain) > maxPathLen {
			continue
		}
		for a, b := 0, len(chain)-1; a < b; a, b = a+1, b-1 {
			chain[a], chain[b] = chain[b], chain[a]
		}
		out = append(out, chain)
	}
	sort.SliceStable(out, func(a, b int) bool { return len(out[a]) < len(out[b]) })
	return out
}

// annotatePaths fills Paths on every flagged public production dependency.
func (s *Scanner) annotatePaths(pkgs []ReportPackage) {
	for i, p := range pkgs {
		if p.Visibility == "public" && !p.Dev && p.Source != "runtime" && flagged(p.Status) {
			pkgs[i].Paths = s.chainsTo(p.Ecosystem, p.Name)
		}
	}
}
