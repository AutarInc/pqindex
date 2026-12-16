package main

import (
	"reflect"
	"testing"
)

// Each flagged production dependency carries the chain from every direct dependency that brings it in.
func TestPathsFromDirectDependencies(t *testing.T) {
	lock := `version = 4

[[package]]
name = "app"
version = "0.1.0"
dependencies = ["reqwest", "hyper-rustls", "serde"]

[[package]]
name = "reqwest"
version = "0.12.0"
source = "registry+https://github.com/rust-lang/crates.io-index"
dependencies = ["hyper-rustls"]

[[package]]
name = "hyper-rustls"
version = "0.27.0"
source = "registry+https://github.com/rust-lang/crates.io-index"
dependencies = ["rustls"]

[[package]]
name = "rustls"
version = "0.23.0"
source = "registry+https://github.com/rust-lang/crates.io-index"
dependencies = ["ring"]

[[package]]
name = "ring"
version = "0.17.0"
source = "registry+https://github.com/rust-lang/crates.io-index"

[[package]]
name = "serde"
version = "1.0.0"
source = "registry+https://github.com/rust-lang/crates.io-index"
`
	r := scanDir(t, writeFiles(t, map[string]string{"Cargo.lock": lock,
		"Cargo.toml": "[package]\nname = \"app\"\nversion = \"0.1.0\"\n[dependencies]\nreqwest = \"0.12\"\nhyper-rustls = \"0.27\"\nserde = \"1\"\n"}))
	p := find(r, "cargo", "rustls")
	if p == nil || p.Status != "vulnerable" {
		t.Fatalf("rustls: %+v", p)
	}
	want := [][]string{{"hyper-rustls", "rustls"}, {"reqwest", "hyper-rustls", "rustls"}}
	if !reflect.DeepEqual(p.Paths, want) {
		t.Errorf("rustls paths %v, want %v", p.Paths, want)
	}
	if s := find(r, "cargo", "serde"); s != nil && len(s.Paths) > 0 {
		t.Errorf("an unflagged package carries paths: %v", s.Paths)
	}
}

// package-lock.json entries name what they require.
func TestPathsFromPackageLock(t *testing.T) {
	r := scanDir(t, writeFiles(t, map[string]string{
		"package.json": `{"name":"app","dependencies":{"express-jwt":"^8"}}`,
		"package-lock.json": `{"lockfileVersion":3,"packages":{"":{"name":"app","dependencies":{"express-jwt":"^8"}},
"node_modules/express-jwt":{"version":"8.4.1","resolved":"https://registry.npmjs.org/express-jwt/-/express-jwt-8.4.1.tgz","dependencies":{"jsonwebtoken":"^9"}},
"node_modules/jsonwebtoken":{"version":"9.0.2","resolved":"https://registry.npmjs.org/jsonwebtoken/-/jsonwebtoken-9.0.2.tgz"}}}`}))
	p := find(r, "npm", "jsonwebtoken")
	if p == nil {
		t.Fatal("jsonwebtoken missing")
	}
	if want := [][]string{{"express-jwt", "jsonwebtoken"}}; !reflect.DeepEqual(p.Paths, want) {
		t.Errorf("paths %v, want %v (status %s)", p.Paths, want, p.Status)
	}
}
