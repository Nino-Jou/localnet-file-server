package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"file-server/internal/clipboard"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	root := t.TempDir()
	store, err := clipboard.NewStore(filepath.Join(t.TempDir(), "clipboard"))
	if err != nil {
		t.Fatalf("clipboard.NewStore() error = %v", err)
	}
	srv, err := New(Options{
		RootDir:     root,
		Port:        "54000",
		MaxUploadGB: 1,
		Clipboard:   store,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return srv, root
}

func TestResolveBlocksTraversal(t *testing.T) {
	srv, _ := newTestServer(t)

	for _, rel := range []string{"..", "../secret", "sub/../../secret", `..\secret`, `sub\..\..\secret`} {
		if _, err := srv.resolve(rel); err == nil {
			t.Fatalf("resolve(%q) expected error", rel)
		}
	}

	got, err := srv.resolve("sub/file.txt")
	if err != nil {
		t.Fatalf("resolve valid path error = %v", err)
	}
	want := filepath.Join(srv.absRoot, "sub", "file.txt")
	if got != want {
		t.Fatalf("resolve = %q, want %q", got, want)
	}
}

func TestIsWithinRoot(t *testing.T) {
	base := filepath.Clean(string(filepath.Separator))
	if !isWithin(base, filepath.Join(base, "tmp")) {
		t.Fatal("isWithin should accept child of filesystem root")
	}
	if !isWithin(filepath.Join(base, "tmp"), filepath.Join(base, "tmp")) {
		t.Fatal("isWithin should accept the base itself")
	}
	if isWithin(filepath.Join(base, "tmp"), filepath.Join(base, "other")) {
		t.Fatal("isWithin should reject sibling directory")
	}
}

func TestValidNameForOS(t *testing.T) {
	commonInvalid := []string{"", ".", "..", "a/b", `a\b`, "a\x00b"}
	for _, name := range commonInvalid {
		if validNameForOS(name, false) {
			t.Fatalf("unix validNameForOS(%q) = true, want false", name)
		}
		if validNameForOS(name, true) {
			t.Fatalf("windows validNameForOS(%q) = true, want false", name)
		}
	}

	unixOnlyValid := []string{"CON", "aux.txt", "a:b", "a?b", "a*b"}
	for _, name := range unixOnlyValid {
		if !validNameForOS(name, false) {
			t.Fatalf("unix validNameForOS(%q) = false, want true", name)
		}
		if validNameForOS(name, true) {
			t.Fatalf("windows validNameForOS(%q) = true, want false", name)
		}
	}

	if !validNameForOS("正常 文件.txt", false) || !validNameForOS("正常 文件.txt", true) {
		t.Fatal("normal unicode file name should be valid on both platforms")
	}
}

func TestFileManagementAPI(t *testing.T) {
	srv, root := newTestServer(t)
	handler := srv.Handler()

	// mkdir
	rec := doForm(t, handler, "/api/mkdir", url.Values{"path": {""}, "name": {"docs"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("mkdir status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if fi, err := os.Stat(filepath.Join(root, "docs")); err != nil || !fi.IsDir() {
		t.Fatalf("docs directory not created: err=%v", err)
	}

	// upload
	rec = doUpload(t, handler, "docs", "a.txt", "hello")
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// list
	req := httptest.NewRequest(http.MethodGet, "/api/list?path=docs", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Files []FileInfo `json:"files"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Files) != 1 || listResp.Files[0].Filename != "a.txt" {
		t.Fatalf("list files = %+v", listResp.Files)
	}

	// rename
	rec = doForm(t, handler, "/api/rename", url.Values{"path": {"docs/a.txt"}, "name": {"b.txt"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("rename status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// move
	rec = doForm(t, handler, "/api/mkdir", url.Values{"path": {""}, "name": {"archive"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("mkdir archive status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = doForm(t, handler, "/api/move", url.Values{"path": {"docs/b.txt"}, "dest": {"archive"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("move status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// download
	req = httptest.NewRequest(http.MethodGet, "/api/download?path=archive/b.txt", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "hello" {
		t.Fatalf("download status = %d, body = %q", rec.Code, rec.Body.String())
	}

	// traversal rejected
	req = httptest.NewRequest(http.MethodGet, "/api/list?path=../", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("traversal status = %d, want 400", rec.Code)
	}
}

func TestMoveIntoItselfRejected(t *testing.T) {
	srv, root := newTestServer(t)
	if err := os.MkdirAll(filepath.Join(root, "parent", "child"), 0755); err != nil {
		t.Fatal(err)
	}
	handler := srv.Handler()
	rec := doForm(t, handler, "/api/move", url.Values{"path": {"parent"}, "dest": {"parent/child"}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("move into itself status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func doForm(t *testing.T, handler http.Handler, target string, values url.Values) *httptest.ResponseRecorder {
	t.Helper()
	body := strings.NewReader(values.Encode())
	req := httptest.NewRequest(http.MethodPost, target, body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func doUpload(t *testing.T, handler http.Handler, dir, filename, content string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if err := writer.WriteField("path", dir); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(part, content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/upload", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}
