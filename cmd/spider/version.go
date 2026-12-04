package main

import "runtime"

// runtimeVersion 返回 Go 运行时版本，用于版本信息展示
func runtimeVersion() string {
	return runtime.Version()
}
