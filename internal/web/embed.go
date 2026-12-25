package web

import _ "embed"

// IndexHTML 是编译进程序的前端单页界面。
//
//go:embed index.html
var IndexHTML string
