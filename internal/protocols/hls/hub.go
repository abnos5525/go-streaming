package hls

import (
	"log"
	"strings"
	"sync"
	"time"

	"github.com/bluenviron/gohlslib/v2"
	"github.com/bluenviron/gohlslib/v2/pkg/codecs"

	"github.com/abnos5525/go-streaming/internal/protocols/rtp"
)

// partDurWarn once: gohlslib adapts PartMin; spam is not actionable here.
var partDurWarn sync.Once

// Hub is the LL-HLS mux core: PTS map, NTP, WriteH264 into gohlslib.
type Hub struct {
	mux     *gohlslib.Muxer
	tr      *gohlslib.Track
	ptsInit bool
	SrcPTS  int64
	PTS     int64
	ntp0    time.Time
	pts0    int64
}

// NewHub starts a low-latency muxer with the given segment policy.
func NewHub(segCount int, segMin, partMin time.Duration) (*Hub, error) {
	tr := &gohlslib.Track{Codec: &codecs.H264{}, ClockRate: 90000}
	mux := &gohlslib.Muxer{
		Variant:            gohlslib.MuxerVariantLowLatency,
		Tracks:             []*gohlslib.Track{tr},
		SegmentCount:       segCount,
		SegmentMinDuration: segMin,
		PartMinDuration:    partMin,
		SegmentMaxSize:     SegMax,
		// Default OnEncodeError logs every part-duration tweak (variable GOP/TS).
		OnEncodeError: func(e error) {
			msg := e.Error()
			if strings.Contains(msg, "part duration changed") {
				partDurWarn.Do(func() {
					log.Printf("[stream] WARN  │ -                │ - │ LL-HLS part duration adapts to sample timing (iOS 85%% rule); further changes suppressed")
				})
				return
			}
			log.Printf("[stream] WARN  │ -                │ - │ hls encode: %v", e)
		},
	}
	if err := mux.Start(); err != nil {
		return nil, err
	}
	return &Hub{mux: mux, tr: tr}, nil
}

// Close stops the muxer.
func (h *Hub) Close() {
	if h != nil && h.mux != nil {
		h.mux.Close()
	}
}

// Muxer returns the gohlslib muxer (HTTP Handle / tests).
func (h *Hub) Muxer() *gohlslib.Muxer {
	if h == nil {
		return nil
	}
	return h.mux
}

// Track returns the H264 mux track.
func (h *Hub) Track() *gohlslib.Track {
	if h == nil {
		return nil
	}
	return h.tr
}

// MapPTS remaps source PTS to a monotonic mux timeline.
func (h *Hub) MapPTS(src int64) int64 {
	if !h.ptsInit {
		h.ptsInit, h.SrcPTS, h.PTS = true, src, src
		return src
	}
	if src == h.SrcPTS {
		return h.PTS
	}
	d := src - h.SrcPTS
	h.SrcPTS = src
	switch {
	case d >= int64(rtp.Jump90k), d <= -int64(rtp.Jump90k):
		h.PTS += int64(rtp.Frame90k)
	case d < 1:
		h.PTS++ // B-frame reorder: one 90k tick, not a full Frame90k step
	default:
		h.PTS += d
	}
	return h.PTS
}

// NtpOf maps mux PTS to wall-clock NTP for gohlslib.
func (h *Hub) NtpOf(pts int64) time.Time {
	if h.ntp0.IsZero() {
		h.ntp0 = time.Now()
		h.pts0 = pts
		return h.ntp0
	}
	return h.ntp0.Add(time.Duration(pts-h.pts0) * time.Second / 90000)
}

// WriteH264 writes one AU at the given (already mapped) PTS.
func (h *Hub) WriteH264(pts int64, au [][]byte) error {
	return h.mux.WriteH264(h.tr, h.NtpOf(pts), pts, au)
}
