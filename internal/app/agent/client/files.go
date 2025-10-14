package client

import (
	"context"
)

var _ FilesPort = (*filesPort)(nil)

type filesPort struct{ fs FS }

func newFilesPort(fs FS) *filesPort { return &filesPort{fs} }

func (fp *filesPort) Read(ctx context.Context, path string) ([]byte, error) {
	return fp.fs.Read(ctx, path)
}

func (fp *filesPort) Write(ctx context.Context, path string, data []byte) error {
	return fp.fs.Write(ctx, path, data)
}
