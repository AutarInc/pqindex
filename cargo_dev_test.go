package main

import "testing"

// A crate's [dev-dependencies] and [build-dependencies] do not ship with it: syn's tests pull in reqwest, and that
// must not make syn (or serde, which depends on it) RSA/ECC.
func TestCargoDevAndBuildDependenciesAreNotShipped(t *testing.T) {
	dir := writeFiles(t, map[string]string{"Cargo.toml": "[package]\nname = \"syn\"\nversion = \"2.0.0\"\n\n" +
		"[dependencies]\nproc-macro2 = \"1\"\nring = { version = \"0.17\" }\n\n" +
		"[dev-dependencies]\nreqwest = \"0.12\"\nring = \"0.17\"\n\n" +
		"[build-dependencies]\ncc = \"1\"\n\n" +
		"[target.'cfg(unix)'.dev-dependencies]\nrustls = \"0.23\"\n\n" +
		"[dev-dependencies.insta]\nversion = \"1\"\n\n" +
		"[dependencies.quote]\nversion = \"1\"\n"})
	r := scanDir(t, dir)
	for name, dev := range map[string]bool{"proc-macro2": false, "quote": false, "ring": false, "reqwest": true, "cc": true, "rustls": true, "insta": true} {
		p := find(r, "cargo", name)
		if p == nil {
			t.Errorf("%s missing", name)
			continue
		}
		if p.Dev != dev {
			t.Errorf("%s: dev %v, want %v", name, p.Dev, dev)
		}
	}
	if self := find(r, "cargo", "syn"); self != nil {
		for _, v := range self.Via {
			if v == "rustls" || v == "reqwest" {
				t.Errorf("syn inherits from a dev-dependency: %v", self.Via)
			}
		}
	}
}

// A published crate ships a Cargo.lock that lists its dev-dependencies' trees too: only what a production
// dependency reaches ships.
func TestCargoLockDevOnlyByReachability(t *testing.T) {
	lock := `version = 4

[[package]]
name = "syn"
version = "2.0.0"
dependencies = [
 "proc-macro2",
 "reqwest",
]

[[package]]
name = "proc-macro2"
version = "1.0.0"
source = "registry+https://github.com/rust-lang/crates.io-index"
dependencies = ["unicode-ident"]

[[package]]
name = "unicode-ident"
version = "1.0.0"
source = "registry+https://github.com/rust-lang/crates.io-index"

[[package]]
name = "reqwest"
version = "0.12.0"
source = "registry+https://github.com/rust-lang/crates.io-index"
dependencies = [
 "rustls 0.23.0 (registry+https://github.com/rust-lang/crates.io-index)",
]

[[package]]
name = "rustls"
version = "0.23.0"
source = "registry+https://github.com/rust-lang/crates.io-index"
`
	dir := writeFiles(t, map[string]string{"Cargo.lock": lock,
		"Cargo.toml": "[package]\nname = \"syn\"\nversion = \"2.0.0\"\n[dependencies]\nproc-macro2 = \"1\"\n[dev-dependencies]\nreqwest = \"0.12\"\n"})
	r := scanDir(t, dir)
	for name, dev := range map[string]bool{"proc-macro2": false, "unicode-ident": false, "reqwest": true, "rustls": true} {
		p := find(r, "cargo", name)
		if p == nil {
			t.Errorf("%s missing", name)
		} else if p.Dev != dev {
			t.Errorf("%s: dev %v, want %v", name, p.Dev, dev)
		}
	}
}

// unicode-ident declares only [dev-dependencies]: nothing in its Cargo.lock ships.
func TestCargoOnlyDevDependencies(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"Cargo.toml": "[package]\nname = \"unicode-ident\"\nversion = \"1.0.0\"\n[dev-dependencies.rand]\nversion = \"0.9\"\n",
		"Cargo.lock": "version = 4\n\n[[package]]\nname = \"unicode-ident\"\nversion = \"1.0.0\"\ndependencies = [\"rand\"]\n\n[[package]]\nname = \"rand\"\nversion = \"0.9.0\"\nsource = \"registry+https://github.com/rust-lang/crates.io-index\"\ndependencies = [\"getrandom\"]\n\n[[package]]\nname = \"getrandom\"\nversion = \"0.3.0\"\nsource = \"registry+https://github.com/rust-lang/crates.io-index\"\n"})
	r := scanDir(t, dir)
	for _, name := range []string{"rand", "getrandom"} {
		if p := find(r, "cargo", name); p == nil || !p.Dev {
			t.Errorf("%s should be dev-only: %+v", name, p)
		}
	}
}

// A workspace's own crates list their dev-dependencies in Cargo.lock too; those don't ship.
func TestCargoWorkspaceMemberDevDependencies(t *testing.T) {
	lock := "version = 4\n\n[[package]]\nname = \"axum\"\nversion = \"0.8.0\"\ndependencies = [\"bytes\", \"reqwest\"]\n\n" +
		"[[package]]\nname = \"bytes\"\nversion = \"1.0.0\"\nsource = \"registry+https://github.com/rust-lang/crates.io-index\"\n\n" +
		"[[package]]\nname = \"reqwest\"\nversion = \"0.12.0\"\nsource = \"registry+https://github.com/rust-lang/crates.io-index\"\ndependencies = [\"rustls\"]\n\n" +
		"[[package]]\nname = \"rustls\"\nversion = \"0.23.0\"\nsource = \"registry+https://github.com/rust-lang/crates.io-index\"\n"
	r := scanDir(t, writeFiles(t, map[string]string{
		"Cargo.toml":      "[workspace]\nmembers = [\"axum\"]\n",
		"Cargo.lock":      lock,
		"axum/Cargo.toml": "[package]\nname = \"axum\"\nversion = \"0.8.0\"\n[dependencies]\nbytes = \"1\"\n[dev-dependencies]\nreqwest = \"0.12\"\n"}))
	for name, dev := range map[string]bool{"bytes": false, "reqwest": true, "rustls": true} {
		if p := find(r, "cargo", name); p == nil || p.Dev != dev {
			t.Errorf("%s: want dev %v, got %+v", name, dev, p)
		}
	}
}
