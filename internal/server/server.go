package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"file-server/internal/clipboard"
	"file-server/internal/version"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// Options 创建 Server 所需的配置项。
type Options struct {
	RootDir     string
	Port        string
	MaxUploadGB int64
	PublicURL   string
	Clipboard   *clipboard.Store
}

// Server 封装 HTTP 文件服务。
type Server struct {
	rootDir   string
	port      string
	maxUpload int64
	absRoot   string
	publicURL string
	clipboard *clipboard.Store
	collator  *collate.Collator
}

// FileInfo 文件/目录列表项。
type FileInfo struct {
	Filename    string    `json:"filename"`
	Size        int64     `json:"size"`
	ModifyTime  time.Time `json:"modify_time"`
	IsDirectory bool      `json:"is_directory"`
	// Path 相对根目录的路径（统一使用 "/" 分隔），用于下载/进入子目录等。
	Path string `json:"path"`
	// Ext 扩展名（小写，无点），方便前端显示图标。
	Ext string `json:"ext"`
}

// New 校验并准备文件根目录，构造 Server。
func New(opts Options) (*Server, error) {
	abs, err := filepath.Abs(opts.RootDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0755); err != nil {
		return nil, fmt.Errorf("create root dir failed: %w", err)
	}
	return &Server{
		rootDir:   opts.RootDir,
		port:      opts.Port,
		absRoot:   abs,
		maxUpload: opts.MaxUploadGB << 30,
		publicURL: opts.PublicURL,
		clipboard: opts.Clipboard,
		// Chinese 排序基于拼音（中文按拼音、英文按字母、数字按大小）。
		collator: collate.New(language.Chinese, collate.Loose),
	}, nil
}

// resolve 将用户提供的相对路径安全地解析为绝对路径，阻止路径穿越。
func (s *Server) resolve(rel string) (string, error) {
	rel = strings.ReplaceAll(rel, "\\", "/")
	rel = strings.TrimPrefix(rel, "/")
	clean := filepath.Clean(filepath.Join(s.absRoot, filepath.FromSlash(rel)))
	if !isWithin(s.absRoot, clean) {
		return "", fmt.Errorf("illegal path")
	}
	return clean, nil
}

// isWithin 判断 target 是否位于 base 目录内（包含 base 本身）。
func isWithin(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

// relOf 返回 abs 相对根目录的相对路径（"/" 分隔）。
func (s *Server) relOf(abs string) string {
	r, err := filepath.Rel(s.absRoot, abs)
	if err != nil || r == "." {
		return ""
	}
	return filepath.ToSlash(r)
}

// Handler 返回注册好路由的 http.Handler。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.indexHandler)
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) {
		writeOK(w, map[string]string{"name": version.AppName, "version": version.Version})
	})
	mux.HandleFunc("/api/info", s.infoHandler)
	mux.HandleFunc("/api/qrcode", s.qrcodeHandler)
	mux.HandleFunc("/api/list", s.listHandler)
	mux.HandleFunc("/api/download", s.downloadHandler)
	mux.HandleFunc("/api/upload", s.uploadHandler)
	mux.HandleFunc("/api/mkdir", s.mkdirHandler)
	mux.HandleFunc("/api/rename", s.renameHandler)
	mux.HandleFunc("/api/move", s.moveHandler)

	if s.clipboard != nil {
		mux.HandleFunc("GET /api/clipboard", s.clipboardListHandler)
		mux.HandleFunc("POST /api/clipboard", s.clipboardAddHandler)
		mux.HandleFunc("DELETE /api/clipboard", s.clipboardClearHandler)
		mux.HandleFunc("DELETE /api/clipboard/{id}", s.clipboardDeleteHandler)
		mux.HandleFunc("GET /api/clipboard/{id}/content", s.clipboardContentHandler)
		mux.HandleFunc("POST /api/clipboard/create-file", s.clipboardCreateFileHandler)
	}
	return mux
}

func writeOK(w http.ResponseWriter, obj interface{}) {
	writeJSON(w, http.StatusOK, obj)
}

func writeJSON(w http.ResponseWriter, status int, obj interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(obj)
}
