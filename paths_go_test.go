package main

import (
	"reflect"
	"testing"
)

// Go repos get their paths from each module's own go.mod on the module proxy.
func TestGoPathsFromTheModuleProxy(t *testing.T) {
	t.Setenv("ROSEBUD_CACHE_DIR", t.TempDir())
	t.Setenv("PQINDEX_CACHE_DIR", t.TempDir())
	srv, _ := registryServer(t, map[string]string{
		"/github.com/!azure/azure-sdk-for-go/sdk/azidentity/@v/v1.8.0.mod": "module github.com/Azure/azure-sdk-for-go/sdk/azidentity\n\nrequire (\n\tgithub.com/golang-jwt/jwt/v5 v5.2.1\n\tgolang.org/x/net v0.30.0 // indirect\n)\n",
		"/github.com/golang-jwt/jwt/v5/@v/v5.2.1.mod":                       "module github.com/golang-jwt/jwt/v5\n\ngo 1.18\n",
	})
	old := goProxyBase
	goProxyBase = srv.URL + "/"
	t.Cleanup(func() { goProxyBase = old })
	dir := writeFiles(t, map[string]string{
		"go.mod":  "module example.com/app\n\ngo 1.24\n\nrequire (\n\tgithub.com/Azure/azure-sdk-for-go/sdk/azidentity v1.8.0\n\tgithub.com/golang-jwt/jwt/v5 v5.2.1 // indirect\n)\n",
		"main.go": "package main\n\nimport _ \"github.com/Azure/azure-sdk-for-go/sdk/azidentity\"\n\nfunc main() {}\n",
	})
	cat, _ := parseCatalog([]byte(testCatalog))
	s := NewScanner(dir, cat)
	s.Resolve = true
	r := s.Run()
	want := []string{"github.com/Azure/azure-sdk-for-go/sdk/azidentity", "github.com/golang-jwt/jwt/v5"}
	if got := r.chains("go", "github.com/golang-jwt/jwt/v5"); len(got) == 0 || !reflect.DeepEqual(got[0], want) {
		t.Errorf("paths %v, want %v", got, want)
	}
}
