// Package imagecache is a compatibility alias over internal/core/imagecache
// kept until old internal/server is removed.
package imagecache

import coreimagecache "github.com/iwwwanow/owo/internal/core/imagecache"

type Cache = coreimagecache.Cache

func New(uploadsDir, cacheDir string) *Cache {
	return coreimagecache.New(uploadsDir, cacheDir)
}
