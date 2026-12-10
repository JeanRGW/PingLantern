package backup

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/JeanRGW/PingLantern/internal/config"
	"github.com/JeanRGW/PingLantern/internal/metrics"
	"github.com/JeanRGW/PingLantern/internal/store"
)

// ObjectStore abstracts the S3/R2 operations needed for snapshot upload, listing, download, and pruning.
type ObjectStore interface {
	PutObject(ctx context.Context, key string, body io.Reader, contentType string) error
	ListKeys(ctx context.Context, prefix string) ([]string, error)
	GetObject(ctx context.Context, key string) (io.ReadCloser, error)
	DeleteObject(ctx context.Context, key string) error
}

// Manager performs consistent SQLite VACUUM INTO + gzip snapshots to S3/Cloudflare R2.
type Manager struct {
	cfg     config.BackupConfig
	store   *store.Store
	obj     ObjectStore
	metrics *metrics.Metrics
	logger  *slog.Logger
}

// NewManager initializes a Manager connected to S3 or Cloudflare R2.
func NewManager(ctx context.Context, cfg config.BackupConfig, st *store.Store, m *metrics.Metrics, logger *slog.Logger) (*Manager, error) {
	s3Store, err := newS3ObjectStore(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return NewManagerWithStore(cfg, st, s3Store, m, logger), nil
}

// NewManagerWithStore creates a Manager with a custom ObjectStore (useful for tests).
func NewManagerWithStore(cfg config.BackupConfig, st *store.Store, obj ObjectStore, m *metrics.Metrics, logger *slog.Logger) *Manager {
	return &Manager{
		cfg:     cfg,
		store:   st,
		obj:     obj,
		metrics: m,
		logger:  logger,
	}
}

// RunLoop executes scheduled snapshots until ctx is cancelled.
func (m *Manager) RunLoop(ctx context.Context) {
	ticker := time.NewTicker(m.cfg.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if key, err := m.RunOnce(ctx); err != nil {
				m.logger.Error("scheduled sqlite backup failed", "error", err)
			} else {
				m.logger.Info("scheduled sqlite backup completed", "key", key)
			}
		}
	}
}

// RunOnce creates a consistent VACUUM INTO snapshot, gzips it, uploads it, and prunes old snapshots.
func (m *Manager) RunOnce(ctx context.Context) (string, error) {
	tmpDir, err := os.MkdirTemp("", "pinglantern-backup-*")
	if err != nil {
		m.recordMetric("error")
		return "", err
	}
	defer os.RemoveAll(tmpDir)

	snapPath := filepath.Join(tmpDir, "snapshot.db")
	if err := m.store.VacuumInto(ctx, snapPath); err != nil {
		m.recordMetric("error")
		return "", err
	}

	gzPath := snapPath + ".gz"
	if err := gzipFile(snapPath, gzPath); err != nil {
		m.recordMetric("error")
		return "", err
	}

	f, err := os.Open(gzPath)
	if err != nil {
		m.recordMetric("error")
		return "", err
	}
	defer f.Close()

	ts := time.Now().UTC().Format("20060102T150405Z")
	key := fmt.Sprintf("%s/pinglantern-%s.db.gz", strings.Trim(m.cfg.Prefix, "/"), ts)
	if strings.Trim(m.cfg.Prefix, "/") == "" {
		key = fmt.Sprintf("pinglantern-%s.db.gz", ts)
	}

	if err := m.obj.PutObject(ctx, key, f, "application/gzip"); err != nil {
		m.recordMetric("error")
		return "", fmt.Errorf("upload snapshot %s: %w", key, err)
	}

	if err := m.pruneOldSnapshots(ctx); err != nil {
		m.logger.Warn("failed to prune old snapshots", "error", err)
	}

	m.recordMetric("success")
	if m.metrics != nil {
		m.metrics.LastBackupTimestamp.Set(float64(time.Now().Unix()))
	}
	return key, nil
}

// RestoreLatest downloads the most recent snapshot and atomically replaces destPath.
func (m *Manager) RestoreLatest(ctx context.Context, destPath string) (string, error) {
	prefix := strings.Trim(m.cfg.Prefix, "/")
	if prefix != "" {
		prefix += "/"
	}
	keys, err := m.obj.ListKeys(ctx, prefix)
	if err != nil {
		return "", fmt.Errorf("list snapshots: %w", err)
	}
	filtered := make([]string, 0, len(keys))
	for _, k := range keys {
		if strings.HasSuffix(k, ".db.gz") {
			filtered = append(filtered, k)
		}
	}
	if len(filtered) == 0 {
		return "", errors.New("no backup snapshots found in bucket")
	}
	sort.Strings(filtered)
	latest := filtered[len(filtered)-1]

	rc, err := m.obj.GetObject(ctx, latest)
	if err != nil {
		return "", fmt.Errorf("download %s: %w", latest, err)
	}
	defer rc.Close()

	gzr, err := gzip.NewReader(rc)
	if err != nil {
		return "", fmt.Errorf("gzip reader: %w", err)
	}
	defer gzr.Close()

	if err := os.MkdirAll(filepath.Dir(destPath), 0o750); err != nil {
		return "", err
	}
	tmpOut := destPath + ".restore.tmp"
	out, err := os.OpenFile(tmpOut, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, gzr); err != nil {
		_ = out.Close()
		_ = os.Remove(tmpOut)
		return "", err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmpOut)
		return "", err
	}

	// Clean stale WAL/SHM files before swapping in the restored snapshot.
	_ = os.Remove(destPath + "-wal")
	_ = os.Remove(destPath + "-shm")
	if err := os.Rename(tmpOut, destPath); err != nil {
		return "", err
	}
	return latest, nil
}

func (m *Manager) pruneOldSnapshots(ctx context.Context) error {
	if m.cfg.RetentionCount <= 0 {
		return nil
	}
	prefix := strings.Trim(m.cfg.Prefix, "/")
	if prefix != "" {
		prefix += "/"
	}
	keys, err := m.obj.ListKeys(ctx, prefix)
	if err != nil {
		return err
	}
	filtered := make([]string, 0, len(keys))
	for _, k := range keys {
		if strings.HasSuffix(k, ".db.gz") {
			filtered = append(filtered, k)
		}
	}
	sort.Strings(filtered)
	if len(filtered) <= m.cfg.RetentionCount {
		return nil
	}
	toDelete := filtered[:len(filtered)-m.cfg.RetentionCount]
	for _, key := range toDelete {
		if err := m.obj.DeleteObject(ctx, key); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) recordMetric(result string) {
	if m.metrics != nil {
		m.metrics.BackupRunsTotal.WithLabelValues(result).Inc()
	}
}

func gzipFile(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(dst)
	if _, err := io.Copy(gz, src); err != nil {
		_ = gz.Close()
		_ = dst.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		_ = dst.Close()
		return err
	}
	return dst.Close()
}

type s3ObjectStore struct {
	client *s3.Client
	bucket string
}

func newS3ObjectStore(ctx context.Context, cfg config.BackupConfig) (*s3ObjectStore, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.Region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			cfg.AccessKeyID, cfg.SecretAccessKey, "",
		)),
	)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
			o.UsePathStyle = true
		}
	})
	return &s3ObjectStore{client: client, bucket: cfg.Bucket}, nil
}

func (s *s3ObjectStore) PutObject(ctx context.Context, key string, body io.Reader, contentType string) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		Body:        body,
		ContentType: aws.String(contentType),
	})
	return err
}

func (s *s3ObjectStore) ListKeys(ctx context.Context, prefix string) ([]string, error) {
	var keys []string
	paginator := s3.NewListObjectsV2Paginator(s.client, &s3.ListObjectsV2Input{
		Bucket: aws.String(s.bucket),
		Prefix: aws.String(prefix),
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, obj := range page.Contents {
			if obj.Key != nil {
				keys = append(keys, *obj.Key)
			}
		}
	}
	return keys, nil
}

func (s *s3ObjectStore) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, err
	}
	return out.Body, nil
}

func (s *s3ObjectStore) DeleteObject(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	return err
}
