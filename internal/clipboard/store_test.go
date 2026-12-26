package clipboard

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testPNG(payload string) []byte {
	return append([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, []byte(payload)...)
}

func TestStoreTextAndPersistence(t *testing.T) {
	root := filepath.Join(t.TempDir(), "clipboard")
	store, err := NewStore(root)
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}

	item, err := store.AddText("line1\r\nline2", "Chrome · Windows")
	if err != nil {
		t.Fatalf("AddText() error = %v", err)
	}
	if item.ID != 1 || item.Kind != KindText || item.Text != "line1\nline2" {
		t.Fatalf("item = %+v", item)
	}
	if item.Size != int64(len("line1\nline2")) {
		t.Fatalf("item.Size = %d", item.Size)
	}

	snap, err := store.Snapshot(-1)
	if err != nil {
		t.Fatalf("Snapshot() error = %v", err)
	}
	if !snap.Changed || snap.Revision != 1 || len(snap.Items) != 1 {
		t.Fatalf("snap = %+v", snap)
	}

	contentItem, data, err := store.ReadContent(item.ID)
	if err != nil {
		t.Fatalf("ReadContent() error = %v", err)
	}
	if contentItem.ID != item.ID || string(data) != "line1\nline2" {
		t.Fatalf("content = %q, item = %+v", string(data), contentItem)
	}

	// Reopen and confirm persisted state.
	reopened, err := NewStore(root)
	if err != nil {
		t.Fatalf("reopen NewStore() error = %v", err)
	}
	snap, err = reopened.Snapshot(-1)
	if err != nil {
		t.Fatalf("reopened Snapshot() error = %v", err)
	}
	if len(snap.Items) != 1 || snap.Items[0].Text != "line1\nline2" || snap.Revision != 1 {
		t.Fatalf("reopened snap = %+v", snap)
	}
}

func TestStoreTextValidationAndDedupe(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "clipboard"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddText("   \n\t", "dev"); !errors.Is(err, ErrEmptyText) {
		t.Fatalf("empty text error = %v, want ErrEmptyText", err)
	}
	large := strings.Repeat("a", MaxTextBytes+1)
	if _, err := store.AddText(large, "dev"); !errors.Is(err, ErrTextTooLarge) {
		t.Fatalf("large text error = %v, want ErrTextTooLarge", err)
	}

	first, err := store.AddText("same", "dev1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.AddText("same", "dev2")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID || second.Device != "dev2" {
		t.Fatalf("dedupe failed: first=%+v second=%+v", first, second)
	}
	snap, _ := store.Snapshot(-1)
	if len(snap.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(snap.Items))
	}

	// since == revision should report unchanged.
	unchanged, err := store.Snapshot(snap.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Changed || len(unchanged.Items) != 0 || unchanged.Revision != snap.Revision {
		t.Fatalf("unchanged snap = %+v", unchanged)
	}
}

func TestStoreImageLifecycle(t *testing.T) {
	root := filepath.Join(t.TempDir(), "clipboard")
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	data := testPNG("image-payload")
	item, err := store.AddImage(data, "Safari · iPhone")
	if err != nil {
		t.Fatalf("AddImage() error = %v", err)
	}
	if item.Kind != KindImage || item.MIME != "image/png" || item.Ext != "png" || item.Size != int64(len(data)) {
		t.Fatalf("image item = %+v", item)
	}
	blobPath := filepath.Join(root, "blobs", "1.png")
	if _, err := os.Stat(blobPath); err != nil {
		t.Fatalf("blob missing: %v", err)
	}

	// Duplicate latest image updates metadata without adding another blob.
	dup, err := store.AddImage(data, "Chrome · Android")
	if err != nil {
		t.Fatal(err)
	}
	if dup.ID != item.ID || dup.Device != "Chrome · Android" {
		t.Fatalf("duplicate item = %+v", dup)
	}
	if snap, _ := store.Snapshot(-1); len(snap.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(snap.Items))
	}

	gotItem, gotData, err := store.ReadContent(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotItem.ID != item.ID || !bytes.Equal(gotData, data) {
		t.Fatalf("ReadContent mismatch")
	}

	if _, _, err := store.ReadContent(999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing content error = %v, want ErrNotFound", err)
	}

	// Unsupported format rejected.
	if _, err := store.AddImage([]byte("not an image"), "dev"); !errors.Is(err, ErrUnsupportedImage) {
		t.Fatalf("unsupported image error = %v", err)
	}

	rev, err := store.Delete(item.ID)
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if rev != store.Revision() {
		t.Fatalf("rev = %d, store rev = %d", rev, store.Revision())
	}
	if _, err := os.Stat(blobPath); !os.IsNotExist(err) {
		t.Fatalf("blob should be removed, stat err = %v", err)
	}
	if _, err := store.Delete(item.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete error = %v, want ErrNotFound", err)
	}
}

func TestStoreClearRemovesBlobs(t *testing.T) {
	root := filepath.Join(t.TempDir(), "clipboard")
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddText("text", "dev"); err != nil {
		t.Fatal(err)
	}
	imgItem, err := store.AddImage(testPNG("img"), "dev")
	if err != nil {
		t.Fatal(err)
	}
	blobPath := filepath.Join(root, "blobs", "2.png")

	rev, err := store.Clear()
	if err != nil {
		t.Fatal(err)
	}
	if rev <= 0 || store.Revision() != rev {
		t.Fatalf("rev = %d, store rev = %d", rev, store.Revision())
	}
	if _, err := os.Stat(blobPath); !os.IsNotExist(err) {
		t.Fatalf("blob should be removed after clear, stat err = %v", err)
	}
	snap, _ := store.Snapshot(-1)
	if len(snap.Items) != 0 {
		t.Fatalf("items after clear = %d", len(snap.Items))
	}
	if _, err := store.Delete(imgItem.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete cleared item error = %v", err)
	}
}

func TestStoreTTLAndLimits(t *testing.T) {
	root := filepath.Join(t.TempDir(), "clipboard")
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	store.maxItems = 2
	store.ttl = time.Hour

	if _, err := store.AddText("old", "dev"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(30 * time.Minute)
	if _, err := store.AddText("new1", "dev"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddText("new2", "dev"); err != nil {
		t.Fatal(err)
	}
	snap, err := store.Snapshot(-1)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Items) != 2 || snap.Items[0].Text != "new2" || snap.Items[1].Text != "new1" {
		t.Fatalf("trimmed items = %+v", snap.Items)
	}

	now = now.Add(2 * time.Hour)
	snap, err = store.Snapshot(-1)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Items) != 0 {
		t.Fatalf("expired items = %+v", snap.Items)
	}
}

func TestStoreImageTotalQuotaAndOrphanCleanup(t *testing.T) {
	root := filepath.Join(t.TempDir(), "clipboard")
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	store.maxTotalImageBytes = 20
	first, err := store.AddImage(testPNG(strings.Repeat("a", 12)), "dev")
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.AddImage(testPNG(strings.Repeat("b", 12)), "dev")
	if err != nil {
		t.Fatal(err)
	}
	snap, _ := store.Snapshot(-1)
	if len(snap.Items) != 1 || snap.Items[0].ID != second.ID {
		t.Fatalf("quota trimmed items = %+v", snap.Items)
	}
	if _, err := os.Stat(filepath.Join(root, "blobs", "1.png")); !os.IsNotExist(err) {
		t.Fatalf("oldest blob should be removed, first id=%d statErr=%v", first.ID, err)
	}

	// Orphan blob gets cleaned on reopen.
	orphan := filepath.Join(root, "blobs", "orphan.png")
	if err := os.WriteFile(orphan, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("orphan blob should be removed, stat err = %v", err)
	}
}

func TestStoreCorruptStateBackup(t *testing.T) {
	root := filepath.Join(t.TempDir(), "clipboard")
	if err := os.MkdirAll(filepath.Join(root, "blobs"), 0755); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(root, "state.json")
	if err := os.WriteFile(statePath, []byte("{not json"), 0644); err != nil {
		t.Fatal(err)
	}

	store, err := NewStore(root)
	if err != nil {
		t.Fatalf("NewStore() on corrupt state error = %v", err)
	}
	snap, err := store.Snapshot(-1)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Items) != 0 {
		t.Fatalf("items = %+v, want empty", snap.Items)
	}
	matches, err := filepath.Glob(statePath + ".corrupt-*")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) == 0 {
		t.Fatal("corrupt state backup file not found")
	}
}
