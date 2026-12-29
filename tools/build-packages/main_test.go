// SPDX-License-Identifier: MIT
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestMkIPKStructure(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "usr", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "zerowrt"), []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("zerowrt", filepath.Join(binDir, "z")); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "zerotools.ipk")
	if err := mkIPK("1.0.0", "x86_64", root, out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	names := tarNames(t, b)
	for _, want := range []string{"./debian-binary", "./control.tar.gz", "./data.tar.gz"} {
		if !names[want] {
			t.Errorf("ipk missing %s, has %v", want, names)
		}
	}
}

func tarNames(t *testing.T, b []byte) map[string]bool {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return names
		}
		if err != nil {
			t.Fatal(err)
		}
		names[hdr.Name] = true
	}
}
