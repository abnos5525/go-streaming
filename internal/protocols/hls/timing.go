package hls

import "time"

// LL-HLS timing / size (single source; stream must not duplicate).
const (
	PartMin = 200 * time.Millisecond
	SegMax  = 50 << 20 // match mediamtx / gohlslib default SegmentMaxSize
)
