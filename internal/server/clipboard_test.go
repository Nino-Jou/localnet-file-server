package server

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"file-server/internal/clipboard"
)

func multipartBody(t *testing.T, fields map[string]string, fileField, fileName string, fileData []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := writer.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if fileField != "" {
		part, err := writer.CreateFormFile(fileField, fileName)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(fileData); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, writer.FormDataContentType()
}

func doMultipart(t *testing.T, handler http.Handler, method, target string, fields map[string]string, fileField, fileName string, fileData []byte) *httptest.ResponseRecorder {
	t.Helper()
	body, contentType := multipartBody(t, fields, fileField, fileName, fileData)
	req := httptest.NewRequest(method, target, body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func pngBytes(payload string) []byte {
	return append([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, []byte(payload)...)
}

func heicBytes() []byte {
	buf := make([]byte, 24)
	binary.BigEndian.PutUint32(buf[0:4], 24)
	copy(buf[4:8], "ftyp")
	copy(buf[8:12], "heic")
	copy(buf[16:20], "mif1")
	copy(buf[20:24], "heic")
	return buf
}

func TestClipboardAPI(t *testing.T) {
	srv, _ := newTestServer(t)
	handler := srv.Handler()

	// Initial empty snapshot.
	req := httptest.NewRequest(http.MethodGet, "/api/clipboard", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("initial list status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var snap clipboard.Snapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if !snap.Changed || len(snap.Items) != 0 {
		t.Fatalf("initial snap = %+v", snap)
	}

	// Add text.
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard", map[string]string{
		"kind": "text", "text": "hello\r\nworld", "device": "Chrome · Windows",
	}, "", "", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add text status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var addResp struct {
		Revision int64          `json:"revision"`
		Item     clipboard.Item `json:"item"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &addResp); err != nil {
		t.Fatal(err)
	}
	if addResp.Item.ID != 1 || addResp.Item.Kind != clipboard.KindText || addResp.Item.Text != "hello\nworld" || addResp.Item.Device != "Chrome · Windows" {
		t.Fatalf("added text item = %+v", addResp.Item)
	}

	// since == revision is unchanged.
	req = httptest.NewRequest(http.MethodGet, "/api/clipboard?since="+itoa(addResp.Revision), nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unchanged list status = %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.Changed || len(snap.Items) != 0 {
		t.Fatalf("unchanged snap = %+v", snap)
	}

	// Add image.
	imgData := pngBytes("clipboard-image")
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard", map[string]string{
		"kind": "image", "device": "Safari · iPhone",
	}, "file", "photo.png", imgData)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add image status = %d, body = %s", rec.Code, rec.Body.String())
	}
	addResp = struct {
		Revision int64          `json:"revision"`
		Item     clipboard.Item `json:"item"`
	}{}
	if err := json.Unmarshal(rec.Body.Bytes(), &addResp); err != nil {
		t.Fatal(err)
	}
	imgID := addResp.Item.ID
	if addResp.Item.Kind != clipboard.KindImage || addResp.Item.MIME != "image/png" || addResp.Item.Ext != "png" {
		t.Fatalf("added image item = %+v", addResp.Item)
	}

	// Get image content.
	req = httptest.NewRequest(http.MethodGet, "/api/clipboard/"+itoa(imgID)+"/content", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("content status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("content type = %q", rec.Header().Get("Content-Type"))
	}
	if !bytes.Equal(rec.Body.Bytes(), imgData) {
		t.Fatal("content bytes mismatch")
	}

	// Unsupported image rejected.
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard", map[string]string{"kind": "image"}, "file", "x.svg", []byte("<svg></svg>"))
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("unsupported image status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// Delete item.
	req = httptest.NewRequest(http.MethodDelete, "/api/clipboard/"+itoa(imgID), nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/api/clipboard/"+itoa(imgID)+"/content", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("deleted content status = %d, want 404", rec.Code)
	}

	// Clear all.
	req = httptest.NewRequest(http.MethodDelete, "/api/clipboard", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("clear status = %d, body = %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/api/clipboard", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	snap = clipboard.Snapshot{}
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Items) != 0 {
		t.Fatalf("items after clear = %+v", snap.Items)
	}
}

func TestClipboardCreateFile(t *testing.T) {
	srv, root := newTestServer(t)
	handler := srv.Handler()

	// Default generated text file.
	rec := doMultipart(t, handler, http.MethodPost, "/api/clipboard/create-file", map[string]string{
		"path": "", "kind": "text", "text": "hello",
	}, "", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("create default text status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Filename string `json:"filename"`
		Path     string `json:"path"`
		Size     int    `json:"size"`
		Kind     string `json:"kind"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^CB_\d+\.txt$`).MatchString(resp.Filename) {
		t.Fatalf("default text filename = %q", resp.Filename)
	}
	if data, err := os.ReadFile(filepath.Join(root, resp.Filename)); err != nil || string(data) != "hello" {
		t.Fatalf("created text file data=%q err=%v", string(data), err)
	}

	// Manual name without extension appends .txt.
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard/create-file", map[string]string{
		"path": "", "kind": "text", "text": "notes content", "name": "notes",
	}, "", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("create notes status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Filename != "notes.txt" {
		t.Fatalf("notes filename = %q", resp.Filename)
	}
	if data, err := os.ReadFile(filepath.Join(root, "notes.txt")); err != nil || string(data) != "notes content" {
		t.Fatalf("notes content=%q err=%v", string(data), err)
	}

	// Manual conflict returns 409.
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard/create-file", map[string]string{
		"path": "", "kind": "text", "text": "again", "name": "notes.txt",
	}, "", "", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// Default generated image file uses detected extension.
	imgData := pngBytes("created-png")
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard/create-file", map[string]string{
		"path": "", "kind": "image",
	}, "file", "whatever.bin", imgData)
	if rec.Code != http.StatusOK {
		t.Fatalf("create default image status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^CB_\d+\.png$`).MatchString(resp.Filename) {
		t.Fatalf("default image filename = %q", resp.Filename)
	}
	if data, err := os.ReadFile(filepath.Join(root, resp.Filename)); err != nil || !bytes.Equal(data, imgData) {
		t.Fatalf("created image mismatch err=%v", err)
	}

	// Manual image name with wrong extension is corrected; no extension appended.
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard/create-file", map[string]string{
		"path": "", "kind": "image", "name": "pic.jpg",
	}, "file", "x.jpg", imgData)
	if rec.Code != http.StatusOK {
		t.Fatalf("create pic status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Filename != "pic.png" {
		t.Fatalf("pic filename = %q, want pic.png", resp.Filename)
	}

	// HEIC detection via direct create.
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard/create-file", map[string]string{
		"path": "", "kind": "image", "name": "iphone",
	}, "file", "IMG_0001.HEIC", heicBytes())
	if rec.Code != http.StatusOK {
		t.Fatalf("create heic status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Filename != "iphone.heic" {
		t.Fatalf("heic filename = %q, want iphone.heic", resp.Filename)
	}

	// Create from existing shared clipboard text and image items.
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard", map[string]string{
		"kind": "text", "text": "from shared", "device": "dev",
	}, "", "", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add shared text status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var sharedResp struct {
		Item clipboard.Item `json:"item"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &sharedResp); err != nil {
		t.Fatal(err)
	}
	textItemID := sharedResp.Item.ID

	if err := os.MkdirAll(filepath.Join(root, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard/create-file", map[string]string{
		"path": "sub", "name": "from-shared", "item_id": itoa(textItemID),
	}, "", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("create from shared text status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Filename != "from-shared.txt" || resp.Path != "sub/from-shared.txt" {
		t.Fatalf("from shared resp = %+v", resp)
	}

	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard", map[string]string{
		"kind": "image", "device": "dev",
	}, "file", "a.png", imgData)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add shared image status = %d, body = %s", rec.Code, rec.Body.String())
	}
	sharedResp = struct {
		Item clipboard.Item `json:"item"`
	}{}
	if err := json.Unmarshal(rec.Body.Bytes(), &sharedResp); err != nil {
		t.Fatal(err)
	}
	imgItemID := sharedResp.Item.ID
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard/create-file", map[string]string{
		"path": "sub", "name": "from-shared-img", "item_id": itoa(imgItemID),
	}, "", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("create from shared image status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Filename != "from-shared-img.png" {
		t.Fatalf("from shared image filename = %q", resp.Filename)
	}

	// Traversal and invalid names rejected.
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard/create-file", map[string]string{
		"path": "../", "kind": "text", "text": "x", "name": "evil",
	}, "", "", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("traversal path status = %d", rec.Code)
	}
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard/create-file", map[string]string{
		"path": "", "kind": "text", "text": "x", "name": "../evil",
	}, "", "", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid name status = %d", rec.Code)
	}

	// Missing shared item.
	rec = doMultipart(t, handler, http.MethodPost, "/api/clipboard/create-file", map[string]string{
		"path": "", "name": "x", "item_id": "999",
	}, "", "", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing item status = %d, want 404", rec.Code)
	}
}

func itoa(v int64) string {
	return strconv.FormatInt(v, 10)
}
