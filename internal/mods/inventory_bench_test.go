package mods

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"mcpkg/internal/profiles"
)

// A warm eight-JAR inventory including SHA-1, SHA-512 and Fabric metadata.
func BenchmarkUpgradeInventory(b *testing.B) {
	p := &profiles.Profile{GameDir: b.TempDir()}
	if err := os.MkdirAll(p.ModDir(), 0755); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		f, err := os.Create(filepath.Join(p.ModDir(), fmt.Sprintf("%d.jar", i)))
		if err != nil {
			b.Fatal(err)
		}
		w := zip.NewWriter(f)
		m, err := w.Create("fabric.mod.json")
		if err != nil {
			b.Fatal(err)
		}
		if _, err = fmt.Fprintf(m, `{"id":"mod%d","version":"1"}`, i); err != nil {
			b.Fatal(err)
		}
		blob, err := w.CreateHeader(&zip.FileHeader{Name: "payload", Method: zip.Store})
		if err != nil {
			b.Fatal(err)
		}
		if _, err = blob.Write(make([]byte, 1<<20)); err != nil {
			b.Fatal(err)
		}
		if err = w.Close(); err != nil {
			b.Fatal(err)
		}
		if err = f.Close(); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		items, err := Inventory(p)
		if err != nil || len(items) != 8 || items[7].SHA512 == "" || items[7].Fabric.ID != "mod7" {
			b.Fatal(items, err)
		}
	}
}
