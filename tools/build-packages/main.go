// SPDX-License-Identifier: MIT
// Command build-packages builds .apk/.ipk packages from dist/ binaries.
// Usage: go run ./tools/build-packages VERSION
package main

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

const release = "1"

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: build-packages VERSION")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(version string) error {
	out := filepath.Join("dist", "packages")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	// aarch64_generic covers rockchip targets such as R4S.
	for _, pair := range []struct{ bin, arch string }{
		{"dist/zerotools-x86_64", "x86_64"},
		{"dist/zerotools-arm64", "aarch64_generic"},
		{"dist/zerotools-arm64", "aarch64_cortex-a53"},
	} {
		if err := build(version, out, pair.bin, pair.arch); err != nil {
			return err
		}
	}
	return nil
}

func build(version, out, bin, arch string) error {
	root, err := os.MkdirTemp("", "zw-root-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	binDir := filepath.Join(root, "usr", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}
	if err := copyFile(bin, filepath.Join(binDir, "zerowrt"), 0o755); err != nil {
		return err
	}
	for _, link := range []string{"ZeroWrt", "z"} {
		if err := os.Symlink("zerowrt", filepath.Join(binDir, link)); err != nil {
			return err
		}
	}
	apkFile := filepath.Join(out, fmt.Sprintf("zerotools_%s-r%s_%s.apk", version, release, arch))
	if err := mkAPK(version, arch, root, apkFile); err != nil {
		return err
	}
	ipkFile := filepath.Join(out, fmt.Sprintf("zerotools_%s-r%s_%s.ipk", version, release, arch))
	if err := mkIPK(version, arch, root, ipkFile); err != nil {
		return err
	}
	fmt.Printf("built %s %s\n", apkFile, ipkFile)
	return nil
}

func mkAPK(version, arch, root, output string) error {
	infos := []string{
		"name:zerotools",
		"version:" + version + "-r" + release,
		"arch:" + arch,
		"description:ZeroWrt terminal setup wizard",
		"license:MIT",
		"maintainer:MinimaxFlora <MinimaxFlora@users.noreply.github.com>",
		"url:https://github.com/MinimaxFlora/zerotools",
		"depends:ca-bundle",
	}
	args := []string{"mkpkg"}
	for _, info := range infos {
		args = append(args, "--info", info)
	}
	if _, err := exec.LookPath("apk"); err == nil {
		args = append(args, "--files", root, "--output", output)
		return runCmd("apk", args...)
	}
	// apk mkpkg needs apk-tools v3; Alpine edge ships it.
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	dockerArgs := []string{"run", "--rm", "-v", wd + ":/work", "-v", root + ":/rootfs:ro", "-w", "/work", "alpine:edge", "apk"}
	dockerArgs = append(dockerArgs, args...)
	dockerArgs = append(dockerArgs, "--files", "/rootfs", "--output", output)
	return runCmd("docker", dockerArgs...)
}

func mkIPK(version, arch, root, output string) error {
	control := fmt.Sprintf(`Package: zerotools
Version: %s-r%s
Architecture: %s
Maintainer: MinimaxFlora <MinimaxFlora@users.noreply.github.com>
Section: utils
Depends: ca-bundle
Description: ZeroWrt terminal setup wizard
`, version, release, arch)
	controlTar, err := tarGz(map[string]tarEntry{"./control": {body: []byte(control), mode: 0o644}})
	if err != nil {
		return err
	}
	dataTar, err := tarGzDir(root)
	if err != nil {
		return err
	}
	outer, err := tarGz(map[string]tarEntry{
		"./debian-binary":  {body: []byte("2.0\n"), mode: 0o644},
		"./control.tar.gz": {body: controlTar, mode: 0o644},
		"./data.tar.gz":    {body: dataTar, mode: 0o644},
	})
	if err != nil {
		return err
	}
	return os.WriteFile(output, outer, 0o644)
}

type tarEntry struct {
	body []byte
	mode int64
}

func tarGz(entries map[string]tarEntry) ([]byte, error) {
	// Fixed member order keeps package bytes reproducible.
	order := []string{"./debian-binary", "./control.tar.gz", "./data.tar.gz", "./control"}
	var buf byteBuffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range order {
		e, ok := entries[name]
		if !ok {
			continue
		}
		hdr := &tar.Header{Name: name, Mode: e.mode, Size: int64(len(e.body))}
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, err
		}
		if _, err := tw.Write(e.body); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.b, nil
}

func tarGzDir(root string) ([]byte, error) {
	var buf byteBuffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		name := "./" + filepath.ToSlash(rel)
		hdr := &tar.Header{Name: name, Mode: int64(info.Mode().Perm())}
		switch {
		case info.IsDir():
			hdr.Typeflag = tar.TypeDir
			hdr.Name += "/"
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			hdr.Typeflag = tar.TypeSymlink
			hdr.Linkname = target
		default:
			hdr.Typeflag = tar.TypeReg
			hdr.Size = info.Size()
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if hdr.Typeflag == tar.TypeReg {
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			_, err = io.Copy(tw, f)
			f.Close()
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.b, nil
}

type byteBuffer struct{ b []byte }

func (b *byteBuffer) Write(p []byte) (int, error) { b.b = append(b.b, p...); return len(p), nil }

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func runCmd(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
