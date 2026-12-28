package content

import "github.com/iwwwanow/owo/internal/packages/domain"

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
