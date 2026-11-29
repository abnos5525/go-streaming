package ptz

// ResolveURL maps a live session id to its ingest URL (set from api init).
var ResolveURL func(streamID string) string

func callRPCs(streamID string, in moveMsg) {
	if tryOnvifMove(streamID, in) {
		return
	}
	callRPCsStub(streamID, in)
}

func callRPCsStub(streamID string, in moveMsg) {
	dev := in.DeviceID
	if dev == "" {
		dev = streamID
	}
	switch {
	case abs(in.Zoom) >= rpcEps && abs(in.X) < rpcEps && abs(in.Y) < rpcEps:
		setZooming(dev, true)
		stubCameraZoom(dev, float32(in.Zoom))
	case abs(in.X) < rpcEps && abs(in.Y) < rpcEps && abs(in.Zoom) < rpcEps:
		if swapZoomingOff(dev) {
			stubCameraStopZoom(dev)
		} else {
			stubStop(dev, true, false)
		}
	default:
		setZooming(dev, false)
		stubContinuousMove(dev, float32(in.X), float32(in.Y))
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
