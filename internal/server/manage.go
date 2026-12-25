package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// uploadHandler 上传文件（支持多文件）  form: file(可多个), path(目标子目录)。
func (s *Server) uploadHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Just POST", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.maxUpload)
	if err := r.ParseMultipartForm(s.maxUpload); err != nil {
		http.Error(w, fmt.Sprintf("Upload failed (max %dGB): %v", s.maxUpload>>30, err), http.StatusBadRequest)
		return
	}

	subDir := r.FormValue("path")
	targetDir, err := s.resolve(subDir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		http.Error(w, fmt.Sprintf("Create target dir failed: %v", err), http.StatusInternalServerError)
		return
	}

	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		http.Error(w, "No file field found", http.StatusBadRequest)
		return
	}

	type uploaded struct {
		Filename string `json:"filename"`
		Size     int64  `json:"size"`
	}
	var results []uploaded

	for _, fh := range files {
		name := filepath.Base(fh.Filename)
		if name == "" || name == "." || name == ".." {
			continue
		}
		dstPath := filepath.Join(targetDir, name)

		src, err := fh.Open()
		if err != nil {
			http.Error(w, fmt.Sprintf("Open upload file failed: %v", err), http.StatusBadRequest)
			return
		}
		dst, err := os.Create(dstPath)
		if err != nil {
			src.Close()
			http.Error(w, fmt.Sprintf("Create file failed: %v", err), http.StatusInternalServerError)
			return
		}
		written, err := io.Copy(dst, src)
		dst.Close()
		src.Close()
		if err != nil {
			http.Error(w, fmt.Sprintf("Save file failed: %v", err), http.StatusInternalServerError)
			return
		}
		results = append(results, uploaded{Filename: name, Size: written})
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "files": results})
}

// mkdirHandler 新建文件夹  form: path(父目录), name(新文件夹名)。
func (s *Server) mkdirHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Just POST", http.StatusMethodNotAllowed)
		return
	}
	parent := r.FormValue("path")
	name := strings.TrimSpace(r.FormValue("name"))
	if !validName(name) {
		http.Error(w, "Invalid folder name", http.StatusBadRequest)
		return
	}
	parentAbs, err := s.resolve(parent)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	target := filepath.Join(parentAbs, name)
	if _, err := os.Stat(target); err == nil {
		http.Error(w, "Folder already exists", http.StatusConflict)
		return
	}
	if err := os.MkdirAll(target, 0755); err != nil {
		http.Error(w, fmt.Sprintf("Create folder failed: %v", err), http.StatusInternalServerError)
		return
	}
	writeOK(w, map[string]interface{}{"success": true, "path": s.relOf(target)})
}

// renameHandler 重命名  form: path(原相对路径), name(新名称)。
func (s *Server) renameHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Just POST", http.StatusMethodNotAllowed)
		return
	}
	srcRel := r.FormValue("path")
	name := strings.TrimSpace(r.FormValue("name"))
	if !validName(name) {
		http.Error(w, "Invalid name", http.StatusBadRequest)
		return
	}
	srcAbs, err := s.resolve(srcRel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if srcAbs == s.absRoot {
		http.Error(w, "Cannot rename root", http.StatusBadRequest)
		return
	}
	if _, err := os.Stat(srcAbs); os.IsNotExist(err) {
		http.Error(w, "Source not found", http.StatusNotFound)
		return
	}
	dstAbs := filepath.Join(filepath.Dir(srcAbs), name)
	if dstAbs != srcAbs {
		if _, err := os.Stat(dstAbs); err == nil {
			http.Error(w, "Target already exists", http.StatusConflict)
			return
		}
	}
	if err := os.Rename(srcAbs, dstAbs); err != nil {
		http.Error(w, fmt.Sprintf("Rename failed: %v", err), http.StatusInternalServerError)
		return
	}
	writeOK(w, map[string]interface{}{"success": true, "path": s.relOf(dstAbs)})
}

// moveHandler 移动  form: path(源相对路径), dest(目标目录相对路径)。
func (s *Server) moveHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Just POST", http.StatusMethodNotAllowed)
		return
	}
	srcRel := r.FormValue("path")
	destRel := r.FormValue("dest")
	srcAbs, err := s.resolve(srcRel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	destAbs, err := s.resolve(destRel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if srcAbs == s.absRoot {
		http.Error(w, "Cannot move root", http.StatusBadRequest)
		return
	}
	if _, err := os.Stat(srcAbs); os.IsNotExist(err) {
		http.Error(w, "Source not found", http.StatusNotFound)
		return
	}
	di, err := os.Stat(destAbs)
	if err != nil || !di.IsDir() {
		http.Error(w, "Destination is not a directory", http.StatusBadRequest)
		return
	}
	// 防止把目录移动到自身或其子目录内。
	if destAbs == srcAbs || strings.HasPrefix(destAbs+string(os.PathSeparator), srcAbs+string(os.PathSeparator)) {
		http.Error(w, "Cannot move into itself", http.StatusBadRequest)
		return
	}
	dstAbs := filepath.Join(destAbs, filepath.Base(srcAbs))
	if dstAbs != srcAbs {
		if _, err := os.Stat(dstAbs); err == nil {
			http.Error(w, "Target already exists", http.StatusConflict)
			return
		}
	}
	if err := os.Rename(srcAbs, dstAbs); err != nil {
		http.Error(w, fmt.Sprintf("Move failed: %v", err), http.StatusInternalServerError)
		return
	}
	writeOK(w, map[string]interface{}{"success": true, "path": s.relOf(dstAbs)})
}

// validName 校验单个文件/文件夹名（不含路径分隔符、非法字符）。
func validName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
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
