package hls

// Acc gathers H264 NALs into one access unit by RTP timestamp / marker.
type Acc struct {
	have bool
	ts   uint32
	PTS  int64
	nals [][]byte
	un   tsUnwrap
}

type tsUnwrap struct {
	init   bool
	last   uint32
	cycles int64
}

func (u *tsUnwrap) pts(ts uint32) int64 {
	if !u.init {
		u.init, u.last = true, ts
		return int64(ts)
	}
	if ts < u.last && u.last-ts > 1<<31 {
		u.cycles++
	} else if ts > u.last && ts-u.last > 1<<31 {
		u.cycles--
	}
	u.last = ts
	return u.cycles<<32 + int64(ts)
}

// FlushTS returns the prior AU when ts advances; same ts returns nil.
func (a *Acc) FlushTS(ts uint32) [][]byte {
	if !a.have || ts == a.ts {
		return nil
	}
	out := a.nals
	a.nals = nil
	return out
}

// Append adds NALs for ts (copies each NAL).
func (a *Acc) Append(ts uint32, nals [][]byte) {
	a.have, a.ts, a.PTS = true, ts, a.un.pts(ts)
	for _, n := range nals {
		a.nals = append(a.nals, append([]byte(nil), n...))
	}
}

// Take returns and clears the current AU (marker bit).
func (a *Acc) Take() [][]byte {
	if len(a.nals) == 0 {
		return nil
	}
	out := a.nals
	a.nals = nil
	a.have = false
	return out
}
