package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ---- RubyGems: Gemfile.lock ----

var gemSpec = regexp.MustCompile(`^    ([A-Za-z0-9._-]+) \(([^)]+)\)$`)
var gemDirect = regexp.MustCompile(`^  ([A-Za-z0-9._-]+)(!)?`)

// gemRequires: a line under a spec naming what it requires ("      nio4r (~> 2.0)"), for the paths (paths.go).
var gemRequires = regexp.MustCompile(`^      ([A-Za-z0-9._-]+)(?: \(|$)`)

// devGemGroups: Bundler groups for working on a project, not running it.
var devGemGroups = map[string]bool{"development": true, "test": true, "dev": true, "ci": true, "lint": true, "rubocop": true,
	"debug": true, "docs": true, "doc": true, "tools": true, "benchmark": true, "benchmarks": true, "spec": true, "local": true}

var (
	gemLine     = regexp.MustCompile(`^\s*gem\s+["']([A-Za-z0-9._-]+)["'](.*)$`)
	gemGroupOpt = regexp.MustCompile(`(?:group|groups):?\s*(?:=>\s*)?(\[[^\]]*\]|:[A-Za-z_]+)`)
	groupBlock  = regexp.MustCompile(`^\s*group\s+(.+?)\s+do\b`)
	symbol      = regexp.MustCompile(`:([A-Za-z_]+)`)
	blockOpen   = regexp.MustCompile(`\bdo\b(\s*\|[^|]*\|)?\s*$`)
)

// gemfileDevGems reads the Gemfile next to a Gemfile.lock: the gems declared only in development or test groups
// (group :development, :test do … end, or gem "x", group: :test). The lockfile doesn't say.
func gemfileDevGems(dir string) map[string]bool {
	b, err := os.ReadFile(filepath.Join(dir, "Gemfile"))
	if err != nil {
		return nil
	}
	devOnly := func(groups string) bool {
		syms := symbol.FindAllStringSubmatch(groups, -1)
		if len(syms) == 0 {
			return false
		}
		for _, m := range syms {
			if !devGemGroups[strings.ToLower(m[1])] {
				return false
			}
		}
		return true
	}
	out := map[string]bool{}
	var stack []bool // one per open do-block: whether it is a dev group
	inDev := func() bool {
		for _, d := range stack {
			if d {
				return true
			}
		}
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if m := groupBlock.FindStringSubmatch(t); m != nil {
			stack = append(stack, devOnly(m[1]))
			continue
		}
		if m := gemLine.FindStringSubmatch(t); m != nil {
			dev := inDev()
			if g := gemGroupOpt.FindStringSubmatch(m[2]); g != nil {
				dev = dev || devOnly(g[1])
			}
			if prev, seen := out[strings.ToLower(m[1])]; !seen || prev {
				out[strings.ToLower(m[1])] = dev // declared outside a dev group anywhere: it ships
			}
			continue
		}
		if t == "end" && len(stack) > 0 {
			stack = stack[:len(stack)-1]
		} else if blockOpen.MatchString(t) {
			stack = append(stack, false) // platforms, source, install_if, git blocks: not a group
		}
	}
	return out
}

func (s *Scanner) parseGemfileLock(dir string) {
	devGems := gemfileDevGems(dir)
	file := filepath.Join(dir, "Gemfile.lock")
	f, err := os.Open(file)
	if err != nil {
		return
	}
	defer f.Close()
	man := s.rel(file)
	section, remote, spec := "", "", ""
	var added []*Dep
	direct := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line != "" && line[0] != ' ' {
			section, remote, spec = strings.TrimSpace(line), "", ""
			continue
		}
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "remote:") {
			remote = strings.TrimSpace(strings.TrimPrefix(t, "remote:"))
			continue
		}
		if section == "DEPENDENCIES" {
			if m := gemDirect.FindStringSubmatch(line); m != nil {
				direct[strings.ToLower(m[1])] = true
			}
			continue
		}
		if r := gemRequires.FindStringSubmatch(line); r != nil {
			if spec != "" {
				s.addEdge("rubygems", spec, r[1])
			}
			continue
		}
		m := gemSpec.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		spec = m[1]
		d := Dep{Ecosystem: "rubygems", Name: m[1], Version: m[2], exact: true, Manifest: man, devUnknown: true}
		switch section {
		case "GIT":
			d.Visibility, d.PrivateReason = "private", "git dependency "+originOf(remote)
		case "PATH":
			d.Visibility, d.PrivateReason = "private", "local path "+remote
			if p := filepath.Join(dir, remote); isDir(p) {
				d.SourceDir = p
			}
		case "GEM":
			if h := hostOf(remote); h != "" && h != "rubygems.org" && h != "gem.coop" {
				d.Visibility, d.PrivateReason = "private", "gem source "+originOf(remote)
			}
		}
		if x := s.add(d); x != nil {
			added = append(added, x)
		}
	}
	for _, d := range added {
		if direct[d.Name] {
			d.Direct = true
			if devGems[strings.ToLower(d.Name)] {
				d.Dev = true
			}
		}
	}
}

// ---- Packagist: composer.json + composer.lock ----

type composerJSON struct {
	Name         string            `json:"name"`
	Version      string            `json:"version"`
	Require      map[string]string `json:"require"`
	RequireDev   map[string]string `json:"require-dev"`
	Repositories json.RawMessage   `json:"repositories"`
}

type composerRepo struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

func readComposer(file string) (*composerJSON, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var c composerJSON
	return &c, json.Unmarshal(b, &c)
}

func composerName(file string) (string, string) {
	c, err := readComposer(file)
	if err != nil {
		return "", ""
	}
	return c.Name, c.Version
}

func composerRepos(raw json.RawMessage) []composerRepo {
	var list []composerRepo
	if json.Unmarshal(raw, &list) == nil {
		return list
	}
	var m map[string]composerRepo
	if json.Unmarshal(raw, &m) == nil {
		for _, r := range m {
			list = append(list, r)
		}
	}
	return list
}

func isPlatformPackage(name string) bool {
	n := strings.ToLower(name)
	return n == "php" || strings.HasPrefix(n, "ext-") || strings.HasPrefix(n, "lib-") || n == "composer-plugin-api" || n == "composer-runtime-api"
}

var publicComposerHosts = map[string]bool{"github.com": true, "api.github.com": true, "codeload.github.com": true,
	"gitlab.com": true, "bitbucket.org": true, "repo.packagist.org": true, "packagist.org": true}

func (s *Scanner) parseComposer(dir string, hasLock bool) {
	file := filepath.Join(dir, "composer.json")
	c, err := readComposer(file)
	if err != nil {
		s.Warn("could not read " + s.rel(file) + ": " + err.Error())
		return
	}
	man := s.rel(file)
	if dir != s.Root && c.Name != "" {
		s.add(Dep{Ecosystem: "packagist", Name: c.Name, Version: c.Version, Visibility: "private",
			PrivateReason: "local Composer package", Manifest: man, SourceDir: dir})
	}
	repos := composerRepos(c.Repositories)
	privateURLs := map[string]string{}
	for _, r := range repos {
		if r.Type == "vcs" || r.Type == "git" || r.Type == "path" || r.Type == "composer" && hostOf(r.URL) != "repo.packagist.org" {
			privateURLs[strings.TrimSuffix(r.URL, ".git")] = r.Type
		}
	}
	vendorDir := func(name string) string {
		if p := filepath.Join(dir, "vendor", filepath.FromSlash(name)); isDir(p) {
			return p
		}
		return ""
	}
	for i, m := range []map[string]string{c.Require, c.RequireDev} {
		for name, v := range m {
			if isPlatformPackage(name) {
				continue
			}
			s.add(Dep{Ecosystem: "packagist", Name: name, Version: v, Direct: true, Dev: i == 1, Manifest: man, SourceDir: vendorDir(name)})
		}
	}
	if !hasLock {
		return
	}
	lockFile := filepath.Join(dir, "composer.lock")
	b, err := os.ReadFile(lockFile)
	if err != nil {
		return
	}
	type src struct{ Type, URL string }
	var lock struct {
		Packages, PackagesDev []struct {
			Name    string            `json:"name"`
			Version string            `json:"version"`
			Source  src               `json:"source"`
			Dist    src               `json:"dist"`
			Require map[string]string `json:"require"` // what it requires (paths.go)
		}
	}
	if err := json.Unmarshal(b, &lock); err != nil {
		s.Warn("could not read " + s.rel(lockFile) + ": " + err.Error())
		return
	}
	devCount := len(lock.PackagesDev)
	for i, p := range append(lock.Packages, lock.PackagesDev...) {
		dev := i >= len(lock.Packages) && devCount > 0 // composer.lock's packages-dev: installed only with --dev
		for req := range p.Require {
			if !isPlatformPackage(req) {
				s.addEdge("packagist", p.Name, req)
			}
		}
		d := Dep{Ecosystem: "packagist", Name: p.Name, Version: p.Version, exact: true, Manifest: s.rel(lockFile),
			SourceDir: vendorDir(p.Name), Dev: dev}
		u := p.Source.URL
		if u == "" {
			u = p.Dist.URL
		}
		switch {
		case p.Dist.Type == "path" || p.Source.Type == "path":
			d.Visibility, d.PrivateReason = "private", "local path package"
		case privateURLs[strings.TrimSuffix(u, ".git")] != "":
			d.Visibility, d.PrivateReason = "private", privateURLs[strings.TrimSuffix(u, ".git")]+" repository "+originOf(u)
		case u != "" && hostOf(u) != "" && !publicComposerHosts[hostOf(u)]:
			d.Visibility, d.PrivateReason = "private", "from "+originOf(u)
		}
		s.add(d)
	}
}
