package clipboard

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// MaxTextBytes 单条文本上限。
	MaxTextBytes = 64 * 1024
	// MaxImageBytes 单张图片上限。
	MaxImageBytes = 20 * 1024 * 1024
	// MaxItems 剪贴板最多保留条数。
	MaxItems = 100
	// TTL 剪贴板记录保留时间。
	TTL = 7 * 24 * time.Hour
	// MaxTotalImageBytes 图片总占用上限。
	MaxTotalImageBytes int64 = 200 * 1024 * 1024
)

const (
	// KindText 文本记录。
	KindText = "text"
	// KindImage 图片记录。
	KindImage = "image"
)

var (
	// ErrNotFound 记录不存在。
	ErrNotFound = errors.New("clipboard item not found")
	// ErrEmptyText 文本为空或仅包含空白。
	ErrEmptyText = errors.New("clipboard text is empty")
	// ErrInvalidText 文本不是合法 UTF-8。
	ErrInvalidText = errors.New("clipboard text is not valid UTF-8")
	// ErrTextTooLarge 文本超过上限。
	ErrTextTooLarge = errors.New("clipboard text is too large")
	// ErrEmptyImage 图片为空。
	ErrEmptyImage = errors.New("clipboard image is empty")
	// ErrImageTooLarge 图片超过上限。
	ErrImageTooLarge = errors.New("clipboard image is too large")
	// ErrUnsupportedImage 不支持的图片格式。
	ErrUnsupportedImage = errors.New("unsupported image format")
)

// Item 单条剪贴板记录。
type Item struct {
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"`
	Text      string    `json:"text,omitempty"`
	MIME      string    `json:"mime,omitempty"`
	Ext       string    `json:"ext,omitempty"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256,omitempty"`
	Device    string    `json:"device,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Snapshot 返回给客户端的剪贴板快照。
type Snapshot struct {
	Revision int64  `json:"revision"`
	Changed  bool   `json:"changed"`
	Items    []Item `json:"items"`
}

type persistedState struct {
	Revision int64  `json:"revision"`
	NextID   int64  `json:"next_id"`
	Items    []Item `json:"items"`
}

type storeSnapshot struct {
	items    []Item
	revision int64
	nextID   int64
}

// Store 管理共享剪贴板数据与图片 blob 文件。
type Store struct {
	mu                 sync.Mutex
	rootDir            string
	statePath          string
	blobsDir           string
	revision           int64
	nextID             int64
	items              []Item
	now                func() time.Time
	maxTextBytes       int
	maxImageBytes      int
	maxItems           int
	ttl                time.Duration
	maxTotalImageBytes int64
}

// NewStore 初始化剪贴板目录并加载已有数据。
// rootDir 通常为 <data_dir>/clipboard。
func NewStore(rootDir string) (*Store, error) {
	abs, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, err
	}
	blobsDir := filepath.Join(abs, "blobs")
	if err := os.MkdirAll(blobsDir, 0755); err != nil {
		return nil, fmt.Errorf("create clipboard dir failed: %w", err)
	}

	s := &Store{
		rootDir:            abs,
		statePath:          filepath.Join(abs, "state.json"),
		blobsDir:           blobsDir,
		nextID:             1,
		now:                time.Now,
		maxTextBytes:       MaxTextBytes,
		maxImageBytes:      MaxImageBytes,
		maxItems:           MaxItems,
		ttl:                TTL,
		maxTotalImageBytes: MaxTotalImageBytes,
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.statePath)
	if err != nil {
		if os.IsNotExist(err) {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.saveLocked()
		}
		return fmt.Errorf("read clipboard state failed: %w", err)
	}

	var st persistedState
	if err := json.Unmarshal(data, &st); err != nil {
		backup := fmt.Sprintf("%s.corrupt-%d", s.statePath, time.Now().Unix())
		if renameErr := os.Rename(s.statePath, backup); renameErr != nil {
			log.Printf("clipboard state corrupted (%v), backup to %s failed: %v", err, backup, renameErr)
		} else {
			log.Printf("clipboard state corrupted (%v), backed up to %s", err, backup)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.saveLocked()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.revision = st.Revision
	s.nextID = st.NextID
	maxID := int64(0)
	validItems := make([]Item, 0, len(st.Items))
	for _, it := range st.Items {
		if it.ID <= 0 || (it.Kind != KindText && it.Kind != KindImage) {
			continue
		}
		if it.CreatedAt.IsZero() {
			it.CreatedAt = s.now()
		}
		if it.ID > maxID {
			maxID = it.ID
		}
		validItems = append(validItems, it)
	}
	s.items = validItems
	if s.nextID <= maxID {
		s.nextID = maxID + 1
	}
	if s.nextID <= 0 {
		s.nextID = 1
	}

	removed, pruned := s.pruneLocked(s.now())
	s.cleanupOrphansLocked()
	if pruned || len(validItems) != len(st.Items) {
		if err := s.saveLocked(); err != nil {
			return err
		}
		s.removeBlobPaths(removed)
	}
	return nil
}

func (s *Store) saveLocked() error {
	items := s.items
	if items == nil {
		items = []Item{}
	}
	st := persistedState{
		Revision: s.revision,
		NextID:   s.nextID,
		Items:    items,
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := s.statePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("write clipboard state failed: %w", err)
	}
	if err := os.Rename(tmpPath, s.statePath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("replace clipboard state failed: %w", err)
	}
	return nil
}

// NormalizeText 校验并规范化文本内容。
func NormalizeText(text string) (string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if strings.TrimSpace(text) == "" {
		return "", ErrEmptyText
	}
	if !utf8.ValidString(text) {
		return "", ErrInvalidText
	}
	if len(text) > MaxTextBytes {
		return "", ErrTextTooLarge
	}
	return text, nil
}

// AddText 新增文本记录。
func (s *Store) AddText(text, device string) (Item, error) {
	normalized, err := NormalizeText(text)
	if err != nil {
		return Item{}, err
	}
	if len(normalized) > s.maxTextBytes {
		return Item{}, ErrTextTooLarge
	}
	device = sanitizeDevice(device)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	snap := s.takeSnapshotLocked()
	removed, _ := s.pruneLocked(now)

	if len(s.items) > 0 && s.items[0].Kind == KindText && s.items[0].Text == normalized {
		s.items[0].CreatedAt = now
		s.items[0].Device = device
		s.revision++
		if err := s.saveLocked(); err != nil {
			s.restoreSnapshotLocked(snap)
			return Item{}, err
		}
		s.removeBlobPaths(removed)
		return s.items[0], nil
	}

	item := Item{
		ID:        s.nextID,
		Kind:      KindText,
		Text:      normalized,
		Size:      int64(len(normalized)),
		Device:    device,
		CreatedAt: now,
	}
	s.nextID++
	s.items = append([]Item{item}, s.items...)
	s.revision++
	moreRemoved, _ := s.pruneLocked(now)
	removed = append(removed, moreRemoved...)
	if err := s.saveLocked(); err != nil {
		s.restoreSnapshotLocked(snap)
		return Item{}, err
	}
	s.removeBlobPaths(removed)
	return item, nil
}

// AddImage 校验并新增图片记录，按原始字节保存。
func (s *Store) AddImage(data []byte, device string) (Item, error) {
	if len(data) == 0 {
		return Item{}, ErrEmptyImage
	}
	if len(data) > s.maxImageBytes {
		return Item{}, ErrImageTooLarge
	}
	info, ok := DetectImage(data)
	if !ok {
		return Item{}, ErrUnsupportedImage
	}
	device = sanitizeDevice(device)
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	snap := s.takeSnapshotLocked()
	removed, _ := s.pruneLocked(now)

	if len(s.items) > 0 && s.items[0].Kind == KindImage && s.items[0].SHA256 == hash {
		s.items[0].CreatedAt = now
		s.items[0].Device = device
		s.revision++
		if err := s.saveLocked(); err != nil {
			s.restoreSnapshotLocked(snap)
			return Item{}, err
		}
		s.removeBlobPaths(removed)
		return s.items[0], nil
	}

	item := Item{
		ID:        s.nextID,
		Kind:      KindImage,
		MIME:      info.MIME,
		Ext:       info.Ext,
		Size:      int64(len(data)),
		SHA256:    hash,
		Device:    device,
		CreatedAt: now,
	}
	s.nextID++
	s.items = append([]Item{item}, s.items...)
	s.revision++
	moreRemoved, _ := s.pruneLocked(now)
	removed = append(removed, moreRemoved...)
	blobPath := s.blobPath(item)
	if err := os.WriteFile(blobPath, data, 0644); err != nil {
		s.restoreSnapshotLocked(snap)
		return Item{}, fmt.Errorf("save clipboard image failed: %w", err)
	}
	if err := s.saveLocked(); err != nil {
		s.restoreSnapshotLocked(snap)
		_ = os.Remove(blobPath)
		return Item{}, err
	}
	s.removeBlobPaths(removed)
	return item, nil
}

// Snapshot 返回当前快照；since 与当前 revision 相同时 Changed 为 false。
// since 传 -1 表示强制返回完整内容。
func (s *Store) Snapshot(since int64) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	snap := s.takeSnapshotLocked()
	removed, pruned := s.pruneLocked(s.now())
	if pruned {
		if err := s.saveLocked(); err != nil {
			s.restoreSnapshotLocked(snap)
			return Snapshot{}, err
		}
		s.removeBlobPaths(removed)
	}
	if since >= 0 && since == s.revision {
		return Snapshot{Revision: s.revision, Changed: false, Items: []Item{}}, nil
	}
	items := make([]Item, len(s.items))
	copy(items, s.items)
	return Snapshot{Revision: s.revision, Changed: true, Items: items}, nil
}

// Revision 返回当前 revision。
func (s *Store) Revision() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revision
}

// Delete 删除单条记录。
func (s *Store) Delete(id int64) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i, it := range s.items {
		if it.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return s.revision, ErrNotFound
	}
	snap := s.takeSnapshotLocked()
	item := s.items[idx]
	s.items = append(s.items[:idx], s.items[idx+1:]...)
	s.revision++
	if err := s.saveLocked(); err != nil {
		s.restoreSnapshotLocked(snap)
		return snap.revision, err
	}
	if item.Kind == KindImage {
		s.removeBlobPaths([]string{s.blobPath(item)})
	}
	return s.revision, nil
}

// Clear 清空全部记录。
func (s *Store) Clear() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.items) == 0 {
		return s.revision, nil
	}
	snap := s.takeSnapshotLocked()
	paths := make([]string, 0, len(s.items))
	for _, it := range s.items {
		if it.Kind == KindImage {
			paths = append(paths, s.blobPath(it))
		}
	}
	s.items = []Item{}
	s.revision++
	if err := s.saveLocked(); err != nil {
		s.restoreSnapshotLocked(snap)
		return snap.revision, err
	}
	s.removeBlobPaths(paths)
	return s.revision, nil
}

// ReadContent 读取某条记录的原始内容（文本返回 UTF-8 字节，图片返回原始字节）。
func (s *Store) ReadContent(id int64) (Item, []byte, error) {
	s.mu.Lock()
	var item Item
	found := false
	for _, it := range s.items {
		if it.ID == id {
			item = it
			found = true
			break
		}
	}
	s.mu.Unlock()
	if !found {
		return Item{}, nil, ErrNotFound
	}
	if item.Kind == KindText {
		return item, []byte(item.Text), nil
	}
	data, err := os.ReadFile(s.blobPath(item))
	if err != nil {
		if os.IsNotExist(err) {
			return Item{}, nil, ErrNotFound
		}
		return Item{}, nil, err
	}
	return item, data, nil
}

func (s *Store) takeSnapshotLocked() storeSnapshot {
	return storeSnapshot{
		items:    append([]Item(nil), s.items...),
		revision: s.revision,
		nextID:   s.nextID,
	}
}

func (s *Store) restoreSnapshotLocked(snap storeSnapshot) {
	s.items = snap.items
	s.revision = snap.revision
	s.nextID = snap.nextID
}

func (s *Store) pruneLocked(now time.Time) ([]string, bool) {
	var removed []string
	changed := false
	kept := make([]Item, 0, len(s.items))
	totalImageBytes := int64(0)

	for _, it := range s.items {
		if s.ttl > 0 && now.Sub(it.CreatedAt) > s.ttl {
			if it.Kind == KindImage {
				removed = append(removed, s.blobPath(it))
			}
			changed = true
			continue
		}
		kept = append(kept, it)
		if it.Kind == KindImage {
			totalImageBytes += it.Size
		}
	}

	if s.maxItems > 0 && len(kept) > s.maxItems {
		for _, it := range kept[s.maxItems:] {
			if it.Kind == KindImage {
				removed = append(removed, s.blobPath(it))
			}
			changed = true
		}
		kept = kept[:s.maxItems]
	}

	for s.maxTotalImageBytes > 0 && totalImageBytes > s.maxTotalImageBytes && len(kept) > 0 {
		last := kept[len(kept)-1]
		kept = kept[:len(kept)-1]
		if last.Kind == KindImage {
			totalImageBytes -= last.Size
			removed = append(removed, s.blobPath(last))
		}
		changed = true
	}

	if changed {
		s.items = kept
		s.revision++
	}
	return removed, changed
}

func (s *Store) blobPath(item Item) string {
	return filepath.Join(s.blobsDir, fmt.Sprintf("%d.%s", item.ID, item.Ext))
}

func (s *Store) removeBlobPaths(paths []string) {
	for _, p := range paths {
		if p == "" {
			continue
		}
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			log.Printf("remove clipboard blob %s failed: %v", p, err)
		}
	}
}

func (s *Store) cleanupOrphansLocked() {
	valid := make(map[string]bool, len(s.items))
	for _, it := range s.items {
		if it.Kind == KindImage {
			valid[filepath.Base(s.blobPath(it))] = true
		}
	}
	entries, err := os.ReadDir(s.blobsDir)
	if err != nil {
		log.Printf("read clipboard blobs dir failed: %v", err)
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || valid[entry.Name()] {
			continue
		}
		if err := os.Remove(filepath.Join(s.blobsDir, entry.Name())); err != nil && !os.IsNotExist(err) {
			log.Printf("remove orphan clipboard blob %s failed: %v", entry.Name(), err)
		}
	}
}

func sanitizeDevice(device string) string {
	device = strings.TrimSpace(device)
	device = strings.Join(strings.Fields(device), " ")
	if len(device) > 100 {
		runes := []rune(device)
		if len(runes) > 80 {
			device = string(runes[:80])
		}
	}
	return device
}
