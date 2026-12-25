package server

import (
	"path/filepath"
	"runtime"
	"strings"
)

// validName 按当前操作系统规则校验单个文件/文件夹名。
func validName(name string) bool {
	return validNameForOS(name, runtime.GOOS == "windows")
}

func validNameForOS(name string, windows bool) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	// 所有平台都禁止路径分隔符和 NUL，保证 API 路径语义一致。
	if strings.ContainsAny(name, "/\\\x00") {
		return false
	}
	if !windows {
		return true
	}
	if strings.ContainsAny(name, `:*?"<>|`) {
		return false
	}
	// Windows 保留名。
	switch strings.ToUpper(strings.TrimSuffix(name, filepath.Ext(name))) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return false
	}
	return true
}
