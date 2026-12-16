package main

import "testing"

// A pom's test, provided and system dependencies don't ship; optional ones don't reach a published library's users.
func TestMavenScopesAreNotShipped(t *testing.T) {
	pom := `<project><groupId>org.apache.curator</groupId><artifactId>curator-client</artifactId><version>5.9.0</version><dependencies>
<dependency><groupId>com.google.guava</groupId><artifactId>guava</artifactId><version>33.0.0-jre</version></dependency>
<dependency><groupId>org.junit.jupiter</groupId><artifactId>junit-jupiter-api</artifactId><version>5.10.0</version><scope>test</scope></dependency>
<dependency><groupId>jakarta.servlet</groupId><artifactId>jakarta.servlet-api</artifactId><version>6.0.0</version><scope>provided</scope></dependency>
<dependency><groupId>io.micrometer</groupId><artifactId>micrometer-core</artifactId><version>1.12.0</version><optional>true</optional></dependency>
</dependencies></project>`
	app := scanDir(t, writeFiles(t, map[string]string{"pom.xml": pom}))
	want := map[string]bool{"com.google.guava:guava": false, "org.junit.jupiter:junit-jupiter-api": true, "jakarta.servlet:jakarta.servlet-api": true,
		"io.micrometer:micrometer-core": false} // an application's own build includes its optional dependencies
	for name, dev := range want {
		if p := find(app, "maven", name); p == nil || p.Dev != dev {
			t.Errorf("app: %s dev want %v: %+v", name, dev, p)
		}
	}
	s := NewScanner(writeFiles(t, map[string]string{"pom.xml": pom}), nil)
	cat, _ := parseCatalog([]byte(testCatalog))
	s = NewScanner(s.Root, cat)
	s.As = "maven:org.apache.curator:curator-client@5.9.0"
	if p := find(s.Run(), "maven", "io.micrometer:micrometer-core"); p == nil || !p.Dev {
		t.Errorf("a published library's optional dependency reaches its users: %+v", p)
	}
}

// A published npm package's nested package.json (a template, an example) doesn't say what the package installs.
func TestPublishedPackageNestedManifestsDontShip(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"package.json":               `{"name":"bower","version":"1.8.14","dependencies":{"semver":"^7"}}`,
		"templates/app/package.json": `{"name":"tpl","dependencies":{"jsonwebtoken":"^9"}}`,
	})
	cat, _ := parseCatalog([]byte(testCatalog))
	s := NewScanner(dir, cat)
	s.As = "npm:bower@1.8.14"
	r := s.Run()
	if p := find(r, "npm", "jsonwebtoken"); p == nil || !p.Dev {
		t.Errorf("a template's dependency ships: %+v", p)
	}
	if p := find(r, "npm", "semver"); p == nil || p.Dev {
		t.Errorf("the package's own dependency should ship: %+v", p)
	}
	if p := find(scanDir(t, dir), "npm", "jsonwebtoken"); p == nil || p.Dev {
		t.Errorf("in a repo scan a nested package.json is real code: %+v", p)
	}
}

// A Maven sources jar carries the artifact's own pom under META-INF/maven: that one does say what ships.
func TestSourcesJarPomShips(t *testing.T) {
	dir := writeFiles(t, map[string]string{"META-INF/maven/org.apache.curator/curator-client/pom.xml": `<project><groupId>org.apache.curator</groupId><artifactId>curator-client</artifactId><version>5.9.0</version><dependencies>
<dependency><groupId>com.google.guava</groupId><artifactId>guava</artifactId><version>33.0.0-jre</version></dependency>
<dependency><groupId>org.junit.jupiter</groupId><artifactId>junit-jupiter-api</artifactId><version>5.10.0</version><scope>test</scope></dependency>
</dependencies></project>`})
	cat, _ := parseCatalog([]byte(testCatalog))
	s := NewScanner(dir, cat)
	s.As = "maven:org.apache.curator:curator-client@5.9.0"
	r := s.Run()
	if p := find(r, "maven", "com.google.guava:guava"); p == nil || p.Dev {
		t.Errorf("guava ships with curator-client: %+v", p)
	}
	if p := find(r, "maven", "org.junit.jupiter:junit-jupiter-api"); p == nil || !p.Dev {
		t.Errorf("a test-scope dependency ships: %+v", p)
	}
}
