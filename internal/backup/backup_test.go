package backup

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/JeanRGW/PingLantern/internal/config"
	"github.com/JeanRGW/PingLantern/internal/metrics"
	"github.com/JeanRGW/PingLantern/internal/store"
)

type memObjectStore struct {
	mu   sync.Mutex
	data map[string][]byte
}

func newMemObjectStore() *memObjectStore {
	return &memObjectStore{data: make(map[string][]byte)}
}

func (m *memObjectStore) PutObject(_ context.Context, key string, body io.Reader, _ string) error {
	b, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[key] = b
	return nil
}

func (m *memObjectStore) ListKeys(_ context.Context, prefix string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0)
	for k := range m.data {
		if strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	return out, nil
}

func (m *memObjectStore) GetObject(_ context.Context, key string) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return io.NopCloser(bytes.NewReader(m.data[key])), nil
}

func (m *memObjectStore) DeleteObject(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, key)
	return nil
}

func TestBackupAndRestore(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "primary.db")

	st, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open primary: %v", err)
	}
	defer st.Close()

	_, err = st.CreateMonitor(ctx, store.Monitor{
		Name: "Backed Up Site", URL: "https://example.com", Public: true, Enabled: true,
	})
	if err != nil {
		t.Fatalf("create monitor: %v", err)
	}

	obj := newMemObjectStore()
	mgr := NewManagerWithStore(
		config.BackupConfig{Prefix: "backups", RetentionCount: 2},
		st, obj, metrics.New(), slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	key, err := mgr.RunOnce(ctx)
	if err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if !strings.HasSuffix(key, ".db.gz") {
		t.Fatalf("unexpected key %q", key)
	}

	restoredPath := filepath.Join(t.TempDir(), "restored.db")
	restoredKey, err := mgr.RestoreLatest(ctx, restoredPath)
	if err != nil {
		t.Fatalf("RestoreLatest: %v", err)
	}
	if restoredKey != key {
		t.Fatalf("expected restored key %q, got %q", key, restoredKey)
	}

	restoredStore, err := store.Open(ctx, restoredPath)
	if err != nil {
		t.Fatalf("open restored: %v", err)
	}
	defer restoredStore.Close()

	mons, err := restoredStore.ListMonitors(ctx)
	if err != nil || len(mons) != 1 || mons[0].Name != "Backed Up Site" {
		t.Fatalf("restored monitors mismatch: %+v err=%v", mons, err)
	}
}
