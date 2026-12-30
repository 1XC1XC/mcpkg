package minecraft

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestFabricModAndPredicates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mod.jar")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	member, err := writer.Create("fabric.mod.json")
	if err != nil {
		t.Fatal(err)
	}
	member.Write([]byte(`{"id":"iris","version":"1.11.7+26.3","depends":{"sodium":"0.9.x","minecraft":">=26.3"},"breaks":{"sodium":[">=0.10.0"]}}`))
	writer.Close()
	file.Close()
	mod, err := ReadFabricMod(path)
	if err != nil || mod.ID != "iris" {
		t.Fatalf("metadata: %+v / %v", mod, err)
	}
	for _, check := range []struct {
		version   string
		terms     []string
		ok, known bool
	}{
		{"0.9.2+mc26.3", mod.Depends["sodium"], true, true},
		{"0.8.9", mod.Depends["sodium"], false, true},
		{"0.9.3", []string{"<0.9.4"}, true, true},
		{"0.9.3", []string{">=0.9.4"}, false, true},
		{"0.9.3-beta.1", []string{">=0.9.2"}, true, true},
	} {
		got, known := Predicate(check.version, check.terms)
		if got != check.ok || known != check.known {
			t.Errorf("%s %v: got %v/%v", check.version, check.terms, got, known)
		}
	}
}

func TestFabricWildcardAcceptsBaseVersion(t *testing.T) {
	for _, tc := range []struct {
		version   string
		predicate string
		match     bool
	}{
		{"26.3", "26.3.x", true},
		{"26.3.0", "26.3.x", true},
		{"26.3.1", "26.3.X", true},
		{"26.3.2+build", "26.3.*", true},
		{"26.3-rc.1", "26.3.x", true},
		{"26.3.1-beta.1", "26.3.x", true},
		{"26.4", "26.3.x", false},
		{"26.30", "26.3.x", false},
		{"26.3bad", "26.3.x", false},
		{"26.2.9", "26.3.x", false},
	} {
		match, known := Predicate(tc.version, []string{tc.predicate})
		if !known || match != tc.match {
			t.Errorf("%q matches %q: %v / known %v", tc.version, tc.predicate, match, known)
		}
	}
}
