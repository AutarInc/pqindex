package main

import (
	"bytes"
	"strings"
	"sync"
)

// Go's paths. go.mod lists every module a build needs (// indirect ones too) but not who requires whom, and go.sum
// only checksums. Each public module's own go.mod, from the Go module proxy (cached, immutable per version), says
// what it requires: the edges `go mod graph` would print. Only with --resolve (the index's scans); the default leaves
// Go repos without paths rather than send every module name to the proxy.

var goProxyBase = "https://proxy.golang.org/"

const maxGoGraphModules = 3000

// goProxyEscape: the proxy's case encoding of a module path (an upper-case letter becomes ! and the lower-case one).
func goProxyEscape(p string) string {
	var b strings.Builder
	for _, r := range p {
		if r >= 'A' && r <= 'Z' {
			b.WriteByte('!')
			b.WriteRune(r + ('a' - 'A'))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (s *Scanner) goGraph() {
	var mods []*Dep
	in := map[string]bool{}
	for _, k := range s.order {
		d := s.deps[k]
		if d.Ecosystem == "go" && d.Visibility == "public" && d.Name != "go-stdlib" && d.Version != "" && strings.HasPrefix(d.Version, "v") {
			mods = append(mods, d)
			in[normName("go", d.Name)] = true
		}
	}
	if len(mods) == 0 || len(mods) > maxGoGraphModules {
		return
	}
	requires := make([][]string, len(mods))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, d := range mods {
		wg.Add(1)
		go func(i int, d *Dep) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			b, err := fetchCached(goProxyBase+goProxyEscape(d.Name)+"/@v/"+goProxyEscape(d.Version)+".mod", true)
			if err != nil {
				return
			}
			gm, err := parseGoMod(bytes.NewReader(b))
			if err != nil {
				return
			}
			for _, r := range gm.Requires {
				if in[normName("go", r.Path)] {
					requires[i] = append(requires[i], r.Path)
				}
			}
		}(i, d)
	}
	wg.Wait()
	for i, d := range mods {
		for _, c := range requires[i] {
			s.addEdge("go", d.Name, c)
		}
	}
}
