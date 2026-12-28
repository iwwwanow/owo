// Package content is a compatibility alias over internal/core/content kept
// until old internal/server is removed.
package content

import (
	corecontent "github.com/iwwwanow/owo/internal/core/content"
	"github.com/iwwwanow/owo/internal/domain"
)

type Kind = domain.Kind

const (
	KindImage = domain.KindImage
	KindVideo = domain.KindVideo
	KindText  = domain.KindText
	KindDir   = domain.KindDir
	KindOther = domain.KindOther
)

type Meta = domain.Meta

type Extension = domain.Extension

type Static = domain.Static

type Resource = domain.Resource

type Store = corecontent.Store

func NewStore(root string) *Store {
	return corecontent.NewStore(root)
}
