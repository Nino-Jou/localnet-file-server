package server

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"file-server/internal/clipboard"
)

const multipartMemory = 8 << 20

var errInvalidFileName = errors.New("invalid file name")

func (s *Server) clipboardListHandler(w http.ResponseWriter, r *http.Request) {
	since := int64(-1)
	if v := strings.TrimSpace(r.URL.Query().Get("since")); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			http.Error(w, "Invalid since parameter", http.StatusBadRequest)
			return
		}
		since = n
	}
	snap, err := s.clipboard.Snapshot(since)
	if err != nil {
		writeClipboardError(w, err)
		return
	}
	writeOK(w, snap)
}

func (s *Server) clipboardAddHandler(w http.ResponseWriter, r *http.Request) {
	if !parseClipboardMultipart(w, r) {
		return
	}
	defer cleanupMultipartForm(r)

	kind := strings.ToLower(strings.TrimSpace(r.FormValue("kind")))
	if kind == "" {
		if len(r.MultipartForm.File["file"]) > 0 {
			kind = clipboard.KindImage
		} else {
			kind = clipboard.KindText
		}
	}
	device := r.FormValue("device")

	var (
		item clipboard.Item
		err  error
	)
	switch kind {
	case clipboard.KindText:
		item, err = s.clipboard.AddText(r.FormValue("text"), device)
	case clipboard.KindImage:
		var data []byte
		data, err = readMultipartImage(r)
		if err == nil {
			item, err = s.clipboard.AddImage(data, device)
		}
	default:
		http.Error(w, "Unsupported clipboard kind", http.StatusBadRequest)
		return
	}
	if err != nil {
		writeClipboardError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"success":  true,
		"revision": s.clipboard.Revision(),
		"item":     item,
	})
}

func (s *Server) clipboardDeleteHandler(w http.ResponseWriter, r *http.Request) {
	id, err := parseClipboardID(r.PathValue("id"))
	if err != nil {
		http.Error(w, "Invalid clipboard id", http.StatusBadRequest)
		return
	}
	rev, err := s.clipboard.Delete(id)
	if err != nil {
		writeClipboardError(w, err)
		return
	}
	writeOK(w, map[string]interface{}{"success": true, "revision": rev})
}

func (s *Server) clipboardClearHandler(w http.ResponseWriter, r *http.Request) {
	rev, err := s.clipboard.Clear()
	if err != nil {
		writeClipboardError(w, err)
		return
	}
	writeOK(w, map[string]interface{}{"success": true, "revision": rev})
}

func (s *Server) clipboardContentHandler(w http.ResponseWriter, r *http.Request) {
	id, err := parseClipboardID(r.PathValue("id"))
	if err != nil {
		http.Error(w, "Invalid clipboard id", http.StatusBadRequest)
		return
	}
	item, data, err := s.clipboard.ReadContent(id)
	if err != nil {
		writeClipboardError(w, err)
		return
	}
	if item.Kind == clipboard.KindImage {
		w.Header().Set("Content-Type", item.MIME)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="clipboard-%d.%s"`, item.ID, item.Ext))
		w.Header().Set("Cache-Control", "private, max-age=3600")
	} else {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

// clipboardCreateFileHandler 从本机粘贴内容或共享剪贴板记录在当前目录创建文件。
// multipart 字段：path、name、item_id 或 kind + (text | file)。
func (s *Server) clipboardCreateFileHandler(w http.ResponseWriter, r *http.Request) {
	if !parseClipboardMultipart(w, r) {
		return
	}
	defer cleanupMultipartForm(r)

	dirRel := r.FormValue("path")
	dirAbs, err := s.resolve(dirRel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	fi, err := os.Stat(dirAbs)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "Directory not found", http.StatusNotFound)
			return
		}
		http.Error(w, fmt.Sprintf("Read directory failed: %v", err), http.StatusInternalServerError)
		return
	}
	if !fi.IsDir() {
		http.Error(w, "Not a directory", http.StatusBadRequest)
		return
	}

	kind := ""
	textContent := ""
	var imageData []byte
	imageInfo := clipboard.ImageInfo{}

	if idStr := strings.TrimSpace(r.FormValue("item_id")); idStr != "" {
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil || id <= 0 {
			http.Error(w, "Invalid item_id", http.StatusBadRequest)
			return
		}
		item, data, err := s.clipboard.ReadContent(id)
		if err != nil {
			writeClipboardError(w, err)
			return
		}
		if item.Kind == clipboard.KindText {
			kind = clipboard.KindText
			textContent = string(data)
		} else {
			kind = clipboard.KindImage
			imageData = data
			info, ok := clipboard.DetectImage(data)
			if !ok {
				http.Error(w, clipboard.ErrUnsupportedImage.Error(), http.StatusUnsupportedMediaType)
				return
			}
			imageInfo = info
		}
	} else {
		kind = strings.ToLower(strings.TrimSpace(r.FormValue("kind")))
		if kind == "" {
			if len(r.MultipartForm.File["file"]) > 0 {
				kind = clipboard.KindImage
			} else {
				kind = clipboard.KindText
			}
		}
		switch kind {
		case clipboard.KindText:
			normalized, err := clipboard.NormalizeText(r.FormValue("text"))
			if err != nil {
				writeClipboardError(w, err)
				return
			}
			textContent = normalized
		case clipboard.KindImage:
			data, err := readMultipartImage(r)
			if err != nil {
				writeClipboardError(w, err)
				return
			}
			info, ok := clipboard.DetectImage(data)
			if !ok {
				http.Error(w, clipboard.ErrUnsupportedImage.Error(), http.StatusUnsupportedMediaType)
				return
			}
			imageData = data
			imageInfo = info
		default:
			http.Error(w, "Unsupported content kind", http.StatusBadRequest)
			return
		}
	}

	finalName, err := resolveClipboardFileName(r.FormValue("name"), kind, imageInfo.Ext, dirAbs)
	if err != nil {
		switch {
		case errors.Is(err, errInvalidFileName):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, fs.ErrExist):
			http.Error(w, "File already exists", http.StatusConflict)
		default:
			http.Error(w, fmt.Sprintf("Resolve file name failed: %v", err), http.StatusInternalServerError)
		}
		return
	}

	var content []byte
	if kind == clipboard.KindText {
		content = []byte(textContent)
	} else {
		content = imageData
	}

	target := filepath.Join(dirAbs, finalName)
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			http.Error(w, "File already exists", http.StatusConflict)
			return
		}
		http.Error(w, fmt.Sprintf("Create file failed: %v", err), http.StatusInternalServerError)
		return
	}
	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		_ = os.Remove(target)
		http.Error(w, fmt.Sprintf("Save file failed: %v", err), http.StatusInternalServerError)
		return
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(target)
		http.Error(w, fmt.Sprintf("Save file failed: %v", err), http.StatusInternalServerError)
		return
	}

	writeOK(w, map[string]interface{}{
		"success":  true,
		"filename": finalName,
		"path":     s.relOf(target),
		"size":     len(content),
		"kind":     kind,
	})
}

func parseClipboardID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id")
	}
	return id, nil
}

func parseClipboardMultipart(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, clipboard.MaxImageBytes+(1<<20))
	if err := r.ParseMultipartForm(multipartMemory); err != nil {
		status := http.StatusBadRequest
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			status = http.StatusRequestEntityTooLarge
		}
		http.Error(w, fmt.Sprintf("Parse form failed: %v", err), status)
		return false
	}
	return true
}

func cleanupMultipartForm(r *http.Request) {
	if r.MultipartForm != nil {
		_ = r.MultipartForm.RemoveAll()
	}
}

func readMultipartImage(r *http.Request) ([]byte, error) {
	file, _, err := r.FormFile("file")
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			return nil, clipboard.ErrEmptyImage
		}
		return nil, err
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, clipboard.MaxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, clipboard.ErrEmptyImage
	}
	if len(data) > clipboard.MaxImageBytes {
		return nil, clipboard.ErrImageTooLarge
	}
	if _, ok := clipboard.DetectImage(data); !ok {
		return nil, clipboard.ErrUnsupportedImage
	}
	return data, nil
}

func resolveClipboardFileName(rawName, kind, imageExt, dirAbs string) (string, error) {
	rawName = strings.TrimSpace(rawName)
	if rawName == "" {
		ext := "txt"
		if kind == clipboard.KindImage {
			ext = imageExt
		}
		if ext == "" {
			return "", errInvalidFileName
		}
		base := "CB_" + strconv.FormatInt(time.Now().Unix(), 10)
		for i := 0; i < 1000; i++ {
			suffix := ""
			if i > 0 {
				suffix = "_" + strconv.Itoa(i)
			}
			candidate := base + suffix + "." + ext
			if !validName(candidate) {
				continue
			}
			if _, err := os.Stat(filepath.Join(dirAbs, candidate)); os.IsNotExist(err) {
				return candidate, nil
			} else if err != nil {
				return "", err
			}
		}
		return "", fmt.Errorf("generate unique file name failed")
	}

	finalName := applyClipboardExtension(rawName, kind, imageExt)
	if !validName(finalName) {
		return "", errInvalidFileName
	}
	if _, err := os.Stat(filepath.Join(dirAbs, finalName)); err == nil {
		return "", fs.ErrExist
	} else if !os.IsNotExist(err) {
		return "", err
	}
	return finalName, nil
}

func applyClipboardExtension(name, kind, imageExt string) string {
	if kind == clipboard.KindText {
		if filepath.Ext(name) == "" {
			return name + ".txt"
		}
		return name
	}

	lower := strings.ToLower(name)
	if imageExt == "jpg" && (strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".jpeg")) {
		return name
	}
	if strings.HasSuffix(lower, "."+imageExt) {
		return name
	}
	ext := filepath.Ext(name)
	if ext == "" {
		return name + "." + imageExt
	}
	extLower := strings.ToLower(strings.TrimPrefix(ext, "."))
	switch extLower {
	case "png", "jpg", "jpeg", "gif", "webp", "heic", "heif":
		return strings.TrimSuffix(name, ext) + "." + imageExt
	default:
		return name + "." + imageExt
	}
}

func writeClipboardError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, clipboard.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, clipboard.ErrEmptyText),
		errors.Is(err, clipboard.ErrInvalidText),
		errors.Is(err, clipboard.ErrEmptyImage):
		status = http.StatusBadRequest
	case errors.Is(err, clipboard.ErrTextTooLarge),
		errors.Is(err, clipboard.ErrImageTooLarge):
		status = http.StatusRequestEntityTooLarge
	case errors.Is(err, clipboard.ErrUnsupportedImage):
		status = http.StatusUnsupportedMediaType
	}
	msg := err.Error()
	if status == http.StatusInternalServerError {
		msg = fmt.Sprintf("clipboard operation failed: %v", err)
	}
	http.Error(w, msg, status)
}
