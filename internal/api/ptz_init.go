package api

import (
	"github.com/abnos5525/go-streaming/internal/ptz"
	"github.com/abnos5525/go-streaming/internal/stream"
)

func init() {
	ptz.ResolveURL = stream.IngestURL
}
