//go:build !windows

package dsh

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNodeImportGuards(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	}
	prefix := "node-v24.24.0-" + runtime.GOOS + "-" + arch + "/"
	for _, tc := range []struct {
		name, extra string
		ok          bool
	}{
		{"preview", "", true}, {"escape", "lib/node_modules/npm/../../../../outside", false}, {"duplicate", "bin/node", false}, {"hash", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(home, tc.name+".tar.gz")
			f, err := os.Create(p)
			if err != nil {
				t.Fatal(err)
			}
			gz := gzip.NewWriter(f)
			tw := tar.NewWriter(gz)
			for _, n := range []string{"bin/node", "lib/node_modules/npm/bin/npm-cli.js", tc.extra} {
				if n != "" {
					if err := tw.WriteHeader(&tar.Header{Name: prefix + n, Typeflag: tar.TypeReg, Mode: 0700}); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, err := range []error{tw.Close(), gz.Close(), f.Close()} {
				if err != nil {
					t.Fatal(err)
				}
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			sum := fmt.Sprintf("%x", sha256.Sum256(raw))
			if tc.name == "hash" {
				sum = strings.Repeat("0", 64)
			}
			dst := filepath.Join(home, "target")
			_, err = ImportNode(t.Context(), p, dst, sum, tc.name == "hash")
			if (err == nil) != tc.ok {
				t.Fatalf("不符合预期：%v", err)
			}
			if _, err := os.Stat(dst); !os.IsNotExist(err) {
				t.Fatal("校验失败或干跑不能留下目录")
			}
		})
	}
}
