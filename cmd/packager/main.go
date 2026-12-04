// packager 把构建好的二进制和配置文件打成 zip。
// 用 Go 实现而不是依赖系统 zip 命令，保证 Windows/Linux/macOS 上行为一致。
//
// 用法（在项目根目录）：
//
//	go run ./cmd/packager <zip输出路径> <基准目录> <文件...>
package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "用法: packager <输出zip> <基准目录> <文件...>")
		os.Exit(2)
	}
	out := os.Args[1]
	base := os.Args[2]
	files := os.Args[3:]

	if err := zipFiles(out, base, files); err != nil {
		fmt.Fprintln(os.Stderr, "打包失败:", err)
		os.Exit(1)
	}
	fmt.Println("已打包:", out)
}

// zipFiles 把给定文件打成 zip，路径按相对于 base 保留
func zipFiles(out, base string, files []string) error {
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	defer zw.Close()

	if err := writeDirs(zw, files); err != nil {
		return err
	}

	for _, rel := range files {
		full := filepath.Join(base, rel)
		info, err := os.Stat(full)
		if err != nil {
			return fmt.Errorf("读取 %s: %w", full, err)
		}
		if info.IsDir() {
			continue
		}

		// 关键：保留 Unix 权限位。
		//
		// zip 里存的是「外部属性」，解压工具据此还原执行权限。
		// 如果不设置，Go 的 zip.Writer.Create 会写出 0666 权限，
		// 在 macOS/Linux 上解压出来的二进制就没有执行权限，
		// 运行时报 "Permission denied"。（Windows 不受影响，所以容易漏掉）
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return fmt.Errorf("生成文件头 %s: %w", rel, err)
		}
		hdr.Name = filepath.ToSlash(rel)
		hdr.Method = zip.Deflate
		// 显式保证可执行位，避免源文件权限被裁剪后丢失
		hdr.SetMode(permFor(rel, info.Mode()))

		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		src, err := os.Open(full)
		if err != nil {
			return err
		}
		if _, err := io.Copy(w, src); err != nil {
			src.Close()
			return err
		}
		src.Close()
		fmt.Printf("  + %s (%.1f KB) mode=%v\n", rel, float64(info.Size())/1024, hdr.Mode())
	}
	return nil
}

// writeDirs 写入目录条目。
//
// macOS 的 Archive Utility 靠目录条目识别 .app bundle 结构，
// 缺了目录条目时应用包可能无法被当作可双击的应用打开。
func writeDirs(zw *zip.Writer, files []string) error {
	dirs := map[string]bool{}
	for _, rel := range files {
		dir := filepath.Dir(rel)
		for dir != "." && dir != "/" && dir != "" {
			dirs[dir] = true
			dir = filepath.Dir(dir)
		}
	}
	// 按路径长度排序，保证父目录先于子目录写入
	dirList := make([]string, 0, len(dirs))
	for d := range dirs {
		dirList = append(dirList, d)
	}
	sort.Slice(dirList, func(i, j int) bool {
		if len(dirList[i]) != len(dirList[j]) {
			return len(dirList[i]) < len(dirList[j])
		}
		return dirList[i] < dirList[j]
	})
	for _, d := range dirList {
		hdr := &zip.FileHeader{Name: filepath.ToSlash(d) + "/", Method: zip.Store}
		hdr.SetMode(0o755 | os.ModeDir)
		if _, err := zw.CreateHeader(hdr); err != nil {
			return err
		}
	}
	return nil
}

// permFor 决定写入 zip 的权限。
//
// 可执行文件（无扩展名，或 .sh/.command/.py 等）给 0755，
// 其余给 0644。判断依据是文件名而非源文件权限，
// 因为 Windows 上构建出来的文件权限位不可靠。
func permFor(rel string, srcMode os.FileMode) os.FileMode {
	base := filepath.Base(rel)
	ext := filepath.Ext(base)

	// 应用包元数据：内容固定但不是可执行程序
	if base == "PkgInfo" || base == "Info.plist" {
		return 0644
	}
	switch ext {
	case ".sh", ".command", ".py", ".bat", ".cmd":
		return 0755
	case ".plist", ".txt", ".md", ".yaml", ".yml", ".json", ".csv":
		return 0644
	}
	// 无扩展名的二进制
	if ext == "" {
		return 0755
	}
	return 0644
}
