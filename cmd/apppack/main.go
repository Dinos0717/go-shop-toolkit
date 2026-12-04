// apppack 生成 macOS .app bundle。
//
// 为什么需要：macOS 的 Finder 无法直接运行裸二进制——双击时系统不知道
// 它是可执行程序，会当成文本文档用 TextEdit 打开，于是报
// 「文本编码 Unicode (UTF-8) 不适用」。
//
// .app bundle 是 macOS 认可的应用结构，双击即可运行。
//
// 用法（在项目根目录）：
//
//	go run ./cmd/apppack <bundle名> <二进制路径> <输出目录> [图标路径]
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "用法: apppack <应用名> <二进制路径> <输出目录> [图标icns]")
		os.Exit(2)
	}
	appName := os.Args[1]
	binPath := os.Args[2]
	outDir := os.Args[3]
	icon := ""
	if len(os.Args) > 4 {
		icon = os.Args[4]
	}

	if err := build(appName, binPath, outDir, icon); err != nil {
		fmt.Fprintln(os.Stderr, "生成 .app 失败:", err)
		os.Exit(1)
	}
	fmt.Println("已生成:", filepath.Join(outDir, appName+".app"))
}

func build(appName, binPath, outDir, icon string) error {
	app := filepath.Join(outDir, appName+".app")
	contents := filepath.Join(app, "Contents")
	macOS := filepath.Join(contents, "MacOS")
	resources := filepath.Join(contents, "Resources")

	for _, d := range []string{macOS, resources} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}

	// 复制二进制到 Contents/MacOS/
	dst := filepath.Join(macOS, appName)
	if err := copyFile(binPath, dst, 0o755); err != nil {
		return err
	}

	// Info.plist
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleName</key>
    <string>%s</string>
    <key>CFBundleDisplayName</key>
    <string>%s</string>
    <key>CFBundleIdentifier</key>
    <string>com.tool.spider</string>
    <key>CFBundleExecutable</key>
    <string>%s</string>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
    <key>CFBundleShortVersionString</key>
    <string>1.0.0</string>
    <key>CFBundleVersion</key>
    <string>1.0.0</string>
    <key>LSMinimumSystemVersion</key>
    <string>11.0</string>
    <key>NSHighResolutionCapable</key>
    <true/>
    <key>NSSupportsAutomaticGraphicsSwitching</key>
    <true/>
</dict>
</plist>
`, appName, appName, appName)

	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0o644); err != nil {
		return err
	}

	// 可选图标
	if icon != "" {
		if err := copyFile(icon, filepath.Join(resources, "icon.icns"), 0o644); err != nil {
			return err
		}
		// 引用图标需要改 Info.plist，这里用 CFBundleIconFile 补充
		p2 := filepath.Join(contents, "Info.plist")
		b, _ := os.ReadFile(p2)
		s := string(b)
		s = replaceFirst(s, "</dict>", "    <key>CFBundleIconFile</key>\n    <string>icon.icns</string>\n</dict>")
		os.WriteFile(p2, []byte(s), 0o644)
	}

	// PkgInfo
	os.WriteFile(filepath.Join(contents, "PkgInfo"), []byte("APPL????"), 0o644)

	return nil
}

// copyFile 复制文件并设置权限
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
	defer out.Close()
	if _, err := out.ReadFrom(in); err != nil {
		return err
	}
	// 明确设置权限（umask 可能影响创建时的权限）
	return os.Chmod(dst, mode)
}

// replaceFirst 替换第一次出现的子串
func replaceFirst(s, old, new string) string {
	i := indexOf(s, old)
	if i < 0 {
		return s
	}
	return s[:i] + new + s[i+len(old):]
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

var _ = exec.Command
