package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"file-server/internal/version"
	"file-server/internal/web"
)

func (s *Server) indexHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// 注入版本号占位符 {{VERSION}} / {{NAME}}。
	html := strings.NewReplacer("{{VERSION}}", version.Version, "{{NAME}}", version.AppName).Replace(web.IndexHTML)
	_, _ = w.Write([]byte(html))
}

// listHandler 列出某个目录下的文件。
// 参数：path=相对路径（空=根目录）；sort=name|size|date；order=asc|desc。
func (s *Server) listHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Just GET", http.StatusMethodNotAllowed)
		return
	}

	rel := r.URL.Query().Get("path")
	dirPath, err := s.resolve(rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	fi, err := os.Stat(dirPath)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "Directory not found", http.StatusNotFound)
			return
		}
		http.Error(w, fmt.Sprintf("Read dir info failed: %v", err), http.StatusInternalServerError)
		return
	}
	if !fi.IsDir() {
		http.Error(w, "Not a directory", http.StatusBadRequest)
		return
	}

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("Read dir failed: %v", err), http.StatusInternalServerError)
		return
	}

	files := make([]FileInfo, 0, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		childPath := filepath.ToSlash(filepath.Join(rel, e.Name()))
		ext := ""
		if !e.IsDir() {
			ext = strings.ToLower(strings.TrimPrefix(filepath.Ext(e.Name()), "."))
		}
		files = append(files, FileInfo{
			Filename:    e.Name(),
			Size:        info.Size(),
			ModifyTime:  info.ModTime(),
			IsDirectory: e.IsDir(),
			Path:        childPath,
			Ext:         ext,
		})
	}

	sortField := r.URL.Query().Get("sort")
	order := r.URL.Query().Get("order")
	s.sortFiles(files, sortField, order)

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"path":  rel,
		"root":  s.rootDir,
		"base":  s.shareBaseURL(r),
		"files": files,
	})
}

// sortFiles 排序：目录始终在前；再按 name(默认,中文按拼音) / size / date 排序。
func (s *Server) sortFiles(files []FileInfo, field, order string) {
	desc := strings.EqualFold(order, "desc")
	sort.SliceStable(files, func(i, j int) bool {
		a, b := files[i], files[j]
		// 目录永远排在文件前面。
		if a.IsDirectory != b.IsDirectory {
			return a.IsDirectory
		}
		var less bool
		switch field {
		case "size":
			if a.Size == b.Size {
				less = s.collator.CompareString(a.Filename, b.Filename) < 0
			} else {
				less = a.Size < b.Size
			}
		case "date":
			if a.ModifyTime.Equal(b.ModifyTime) {
				less = s.collator.CompareString(a.Filename, b.Filename) < 0
			} else {
				less = a.ModifyTime.Before(b.ModifyTime)
			}
		default: // name
			less = s.collator.CompareString(a.Filename, b.Filename) < 0
		}
		if desc {
			return !less
		}
		return less
	})
}

// downloadHandler 下载文件  ?path=相对路径。
func (s *Server) downloadHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Just GET", http.StatusMethodNotAllowed)
		return
	}
	rel := r.URL.Query().Get("path")
	if rel == "" {
		http.Error(w, "Lost path param", http.StatusBadRequest)
		return
	}
	filePath, err := s.resolve(rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	fi, err := os.Stat(filePath)
	if os.IsNotExist(err) {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, fmt.Sprintf("Read file info failed: %v", err), http.StatusInternalServerError)
		return
	}
	if fi.IsDir() {
		http.Error(w, "Cannot download a directory", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(filePath)))
	w.Header().Set("Content-Length", strconv.FormatInt(fi.Size(), 10))
	http.ServeFile(w, r, filePath)
}
