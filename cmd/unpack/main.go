// unpack 解压 zip，用于验证发布包内容
package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "用法: unpack <zip> <目标目录>")
		os.Exit(2)
	}
	zr, err := zip.OpenReader(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		target := filepath.Join(os.Args[2], f.Name)
		if f.FileInfo().IsDir() {
			os.MkdirAll(target, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(target), 0o755)
		rc, err := f.Open()
		if err != nil {
			panic(err)
		}
		out, err := os.Create(target)
		if err != nil {
			panic(err)
		}
		io.Copy(out, rc)
		out.Close()
		rc.Close()
		fmt.Printf("  %s (%d bytes)\n", f.Name, f.UncompressedSize64)
	}
}
