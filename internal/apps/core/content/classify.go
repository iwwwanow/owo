package content

import (
	"os"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

// Classify is kept for compatibility; new code uses domain.Classify.
func Classify(filename string, info os.FileInfo) Kind {
	return domain.Classify(filename, info.IsDir())
}

func IsVideoExt(path string) bool {
	return domain.IsVideoExt(path)
}
