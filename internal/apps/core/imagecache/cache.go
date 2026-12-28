package imagecache

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/disintegration/imaging"
)

const maxConcurrentResizes = 3

type Cache struct {
	uploadsDir string
	cacheDir   string
	semaphore  chan struct{}
}

func New(uploadsDir, cacheDir string) *Cache {
	return &Cache{
		uploadsDir: uploadsDir,
		cacheDir:   cacheDir,
		semaphore:  make(chan struct{}, maxConcurrentResizes),
	}
}

func (c *Cache) ResizedPath(uploadsRelPath, widthStr, heightStr string) (string, error) {
	width, _ := strconv.Atoi(widthStr)
	height, _ := strconv.Atoi(heightStr)

	if width == 0 && height == 0 {
		return filepath.Join(c.uploadsDir, uploadsRelPath), nil
	}

	dimKey := fmt.Sprintf("%dx%d", width, height)
	cachedPath := filepath.Join(c.cacheDir, dimKey, uploadsRelPath)

	if _, err := os.Stat(cachedPath); err == nil {
		return cachedPath, nil
	}

	originalPath := filepath.Join(c.uploadsDir, uploadsRelPath)

	if strings.ToLower(filepath.Ext(uploadsRelPath)) == ".gif" {
		return originalPath, nil
	}

	c.semaphore <- struct{}{}
	defer func() { <-c.semaphore }()

	src, err := imaging.Open(originalPath, imaging.AutoOrientation(true))
	if err != nil {
		return "", err
	}

	resized := imaging.Fill(src, width, height, imaging.Center, imaging.Box)

	if err := os.MkdirAll(filepath.Dir(cachedPath), 0755); err != nil {
		return "", err
	}
	if err := imaging.Save(resized, cachedPath); err != nil {
		return "", err
	}

	return cachedPath, nil
}

var removeAll = os.RemoveAll

func (c *Cache) Clear() error {
	entries, err := os.ReadDir(c.cacheDir)
	if err != nil {
		if os.IsNotExist(err) {
			return os.MkdirAll(c.cacheDir, 0755)
		}
		return err
	}
	for _, entry := range entries {
		if err := removeAll(filepath.Join(c.cacheDir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// RunCleanup clears the resize cache on every interval tick until ctx is done.
func (c *Cache) RunCleanup(ctx context.Context, interval time.Duration, logger *slog.Logger) {
	if logger == nil {
		logger = slog.Default()
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := c.Clear(); err != nil {
				logger.Warn("image cache cleanup failed", "error", err)
			}
		}
	}
}
