package main

import (
	"reflect"
	"testing"
)

// Pipfile says what was asked for; each pinned version's PyPI metadata says what it requires.
func TestPipfilePathsFromPyPIMetadata(t *testing.T) {
	srv, _ := registryServer(t, map[string]string{
		"/msal/1.28.0/json":     `{"info":{"requires_dist":["requests (<3,>=2.0.0)","PyJWT[crypto] (<3,>=1.0.0)","pymsalruntime ; extra == 'broker'"]}}`,
		"/pyjwt/2.8.0/json":     `{"info":{"requires_dist":[]}}`,
		"/requests/2.31.0/json": `{"info":{"requires_dist":[]}}`,
	})
	old := pypiBase
	pypiBase = srv.URL + "/"
	t.Cleanup(func() { pypiBase = old })
	dir := writeFiles(t, map[string]string{
		"Pipfile":      "[packages]\nmsal = \"*\"\n\n[dev-packages]\npytest = \"*\"\n",
		"Pipfile.lock": `{"default":{"msal":{"version":"==1.28.0"},"pyjwt":{"version":"==2.8.0"},"requests":{"version":"==2.31.0"}},"develop":{"pytest":{"version":"==8.0.0"}}}`,
	})
	cat, _ := parseCatalog([]byte(testCatalog))
	s := NewScanner(dir, cat)
	s.Resolve = true
	r := s.Run()
	if p := find(r, "pypi", "msal"); p == nil || !p.Direct {
		t.Errorf("the Pipfile names msal as direct: %+v", p)
	}
	if got := r.chains("pypi", "pyjwt"); len(got) == 0 || !reflect.DeepEqual(got[0], []string{"msal", "pyjwt"}) {
		t.Errorf("paths %v", got)
	}
}
