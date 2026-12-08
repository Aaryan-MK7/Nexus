// Package artifact defines a future authorized, verified blob boundary.
package artifact

import (
	"context"
	"io"

	"github.com/Aaryan-MK7/Nexus/internal/domain"
)

type Manifest struct {
	DigestSHA256 string
	SizeBytes    int64
	RelativePath string
}

type Store interface {
	Stage(context.Context, domain.Fence, Manifest, io.Reader) error
	Open(context.Context, string, Manifest) (io.ReadCloser, error)
}
