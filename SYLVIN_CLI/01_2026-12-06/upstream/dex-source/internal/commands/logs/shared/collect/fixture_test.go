package collect

import (
	"bytes"
	"context"
	"errors"
	"io"
	"time"

	"dex/internal/providers/remote"
)

type fakeRemote struct {
	listings map[string][]remote.Entry
	files    map[string][]byte
	opened   int
	closed   int
}

func (f *fakeRemote) List(ctx context.Context, p string) ([]remote.Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	a, ok := f.listings[p]
	if !ok {
		return nil, errors.New("directory not found")
	}

	return a, nil
}
func (f *fakeRemote) Open(ctx context.Context, p string, offset int64) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	b, ok := f.files[p]
	if !ok {
		return nil, errors.New("missing file")
	}

	if offset < 0 || offset > int64(len(b)) {
		return nil, errors.New("bad offset")
	}

	f.opened++

	return io.NopCloser(bytes.NewReader(b[offset:])), nil
}
func (f *fakeRemote) Close() error { f.closed++; return nil }

func newLogFixture() *fakeRemote {
	return &fakeRemote{
		listings: map[string][]remote.Entry{
			"/logs":           {{Name: "Cluster_A", Path: "/logs/Cluster_A", Directory: true}, {Name: "link", Path: "/logs/link", Directory: true, Link: true}},
			"/logs/Cluster_A": {{Name: "SystemOut.log", Path: "/logs/Cluster_A/SystemOut.log", Size: 16, Modified: time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)}},
		},
		files: map[string][]byte{"/logs/Cluster_A/SystemOut.log": []byte("ERROR something\n")},
	}
}
