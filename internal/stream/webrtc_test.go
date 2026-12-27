package stream

import (
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

func TestGSTRTPCmd(t *testing.T) {
	s := strings.Join(gstRTPCmd("in", 23456).Args, " ")
	for _, want := range []string{"gst-launch-1.0", "rtph264pay", "udpsink", "127.0.0.1", "port=23456"} {
		if !strings.Contains(s, want) {
			t.Fatalf("rtp cmd missing %q: %s", want, s)
		}
	}
	if strings.Contains(s, "x264enc") || strings.Contains(s, "openh264enc") || strings.Contains(s, "hlssink") {
		t.Fatalf("rtp fallback must stay copy RTP only: %s", s)
	}
	rtsp := strings.Join(gstSrc("rtsp://x/1"), " ")
	for _, want := range []string{"protocols=tcp", "latency=150", "buffer-mode=auto", "tcp-timeout="} {
		if !strings.Contains(rtsp, want) {
			t.Fatalf("rtsp ingest missing %q: %s", want, rtsp)
		}
	}
	dual := strings.Join(gstRTPCmd("rtsp://camera/stream", 11111, 22222).Args, " ")
	for _, want := range []string{"tee", "leaky=downstream", "rtph264pay", "port=22222"} {
		if !strings.Contains(dual, want) {
			t.Fatalf("dual ingest missing %q: %s", want, dual)
		}
	}
	for _, unwanted := range []string{"avdec_h264", "videoscale", "openh264enc", "width=1280,height=720"} {
		if strings.Contains(dual, unwanted) {
			t.Fatalf("dual ingest must pass through camera H264 without transcoding (%s): %s", unwanted, dual)
		}
	}
	ptz := strings.Join(gstRTPCmd("rtsp://admin:admin@127.0.0.1:8554/stream", 11111, 22222).Args, " ")
	if strings.Contains(ptz, "openh264enc") || strings.Contains(ptz, "x264enc") {
		t.Fatalf("mock ptz must copy baseline H264 only: %s", ptz)
	}
	if !strings.Contains(ptz, "user-id=admin") || !strings.Contains(ptz, "user-pw=admin") {
		t.Fatalf("mock ptz rtsp auth props: %s", ptz)
	}
}

func TestGSTBallFeedI420(t *testing.T) {
	s := strings.Join(gstBallFeedCmd("127.0.0.1", localDemoPort).Args, " ")
	for _, want := range []string{"videotestsrc", "videoconvert", "video/x-raw,format=I420", "x264enc", "key-int-max=25"} {
		if !strings.Contains(s, want) {
			t.Fatalf("ball feed missing %q: %s", want, s)
		}
	}
}

func TestKeepRunRebuildsForWebRTC(t *testing.T) {
	s := &session{gen: 1, wantLL: true, remuxLL: true}
	if !s.keepRun(1, 0) {
		t.Fatal("hls-only ingest must keep running")
	}
	s.wantRTC = true
	if s.keepRun(1, 0) {
		t.Fatal("hls ingest must restart once webrtc is wanted")
	}
	s.remuxRTC = true
	if !s.keepRun(1, 0) {
		t.Fatal("dual ingest must stay up")
	}
	r := &session{gen: 1, wantRTC: true, remuxRTC: true}
	if !r.keepRun(1, 0) {
		t.Fatal("rtc-only ingest must keep running")
	}
	r.wantLL = true
	if r.keepRun(1, 0) {
		t.Fatal("rtc ingest must restart once hls is wanted")
	}
	r.remuxLL = true
	if !r.keepRun(1, 0) {
		t.Fatal("both lanes in one remux must stay up")
	}
}

func TestKeepRunKeepsLocalDemoFeed(t *testing.T) {
	s := &session{gen: 1, running: true, wantLL: true}
	if !s.keepRun(1, -1) {
		t.Fatal("local demo feed must stay up in HLS-only mode")
	}
	s.wantRTC = true
	if !s.keepRun(1, -1) {
		t.Fatal("local demo feed must stay up when WebRTC lane starts")
	}
	s.wantLL = false
	if !s.keepRun(1, -1) {
		t.Fatal("local demo feed must stay up in WebRTC-only mode")
	}
	s.running = false
	if s.keepRun(1, -1) {
		t.Fatal("local demo feed must stop with the session")
	}
}

func TestRTCAnswerUnknown(t *testing.T) {
	off := webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: "v=0"}
	if _, err := RTCAnswer("dddddddddddddddd", off, false); err == nil || err.Error() != "unknown stream" {
		t.Fatalf("want unknown stream, got %v", err)
	}
}

func TestViewerDCID(t *testing.T) {
	if viewerDCID("0000000000000001") != 2 {
		t.Fatal("stream id 0 is reserved")
	}
	for _, id := range []string{"0000000000000001", "abcd000000000001", "ffff000000000001", "0001000000000001"} {
		got := viewerDCID(id)
		if got == 0 || got >= 1024 || got%2 != 0 {
			t.Fatalf("chrome rejects negotiated id %d for %s", got, id)
		}
	}
	if viewerChannel("abcd000000000001") != "v-abcd000000000001" {
		t.Fatal("channel label")
	}
}

func TestOpenViewerUniqueAddress(t *testing.T) {
	id := "cccccccccccccccd"
	s := &session{id: id, running: true, wantRTC: true}
	key := "udp://224.2.0.1:59997"
	mu.Lock()
	sessions[key] = s
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		if s.rtcHub != nil {
			s.stopRTCLocked()
		}
		delete(sessions, key)
		mu.Unlock()
	})
	if _, err := OpenViewer("dddddddddddddddd"); err == nil || err.Error() != "unknown stream" {
		t.Fatalf("missing stream: %v", err)
	}
	a, err := OpenViewer(id)
	if err != nil {
		t.Fatal(err)
	}
	b, err := OpenViewer(id)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == b.ID || a.Offer == b.Offer || a.Channel == b.Channel {
		t.Fatalf("viewers must not share an address: %+v %+v", a, b)
	}
	if a.Offer != "/webrtc/"+id+"/v/"+a.ID+"/offer" || a.Channel != "v-"+a.ID || a.DCID == 0 {
		t.Fatalf("slot: %+v", a)
	}
	off := webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: "v=0"}
	if _, err := RTCAnswerViewer(id, "eeeeeeeeeeeeeeee", off, false); err == nil || err.Error() != "unknown viewer" {
		t.Fatalf("want unknown viewer, got %v", err)
	}
	if _, err := RTCAnswerViewer(id, a.ID, off, false); err == nil {
		t.Fatal("bad sdp must not consume the viewer")
	}
	mu.Lock()
	v := s.viewers[a.ID]
	busy := v != nil && v.busy
	outs := 0
	if s.rtcHub != nil {
		outs = s.rtcHub.OutCount()
	}
	mu.Unlock()
	if v == nil || busy || v.pc != nil {
		t.Fatal("failed offer must leave the address reusable")
	}
	if outs != 0 {
		t.Fatalf("failed offer leaked %d hub outs", outs)
	}
}

func TestWaitRTCAnswersBeforeSPS(t *testing.T) {
	id := "bbbbbbbbbbbbbbbb"
	s := &session{id: id, running: true, wantRTC: true}
	mu.Lock()
	sessions["udp://224.2.0.1:59998"] = s
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		if s.rtcHub != nil {
			s.stopRTCLocked()
		}
		delete(sessions, "udp://224.2.0.1:59998")
		mu.Unlock()
	})
	got, hub, _, _, err := waitRTC(id, 0)
	if err != nil || got != s || hub == nil {
		t.Fatalf("offer after start must not 404 before SPS, err=%v hub=%v", err, hub)
	}
}

func TestWaitRTCRequiresSPS(t *testing.T) {
	id := "cccccccccccccccc"
	s := &session{id: id, running: true, wantRTC: true}
	mu.Lock()
	sessions["udp://224.2.0.1:59997"] = s
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		if s.rtcHub != nil {
			s.stopRTCLocked()
		}
		delete(sessions, "udp://224.2.0.1:59997")
		mu.Unlock()
	})
	_, _, _, _, err := waitRTC(id, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "codec not ready") {
		t.Fatalf("live answer without SPS must fail, err=%v", err)
	}
}

func TestWaitRTCRequiresIDR(t *testing.T) {
	id := "dddddddddddddddd"
	s := &session{
		id: id, running: true, wantRTC: true,
		spsNAL: []byte{0x67, 0x4d, 0x00, 0x29, 0xaa},
		ppsNAL: []byte{0x68, 0xee, 0x3c, 0x80},
	}
	mu.Lock()
	sessions["udp://224.2.0.1:59996"] = s
	_ = s.ensureRTCLocked()
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		if s.rtcHub != nil {
			s.stopRTCLocked()
		}
		delete(sessions, "udp://224.2.0.1:59996")
		mu.Unlock()
	})
	_, _, _, _, err := waitRTC(id, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "codec not ready") {
		t.Fatalf("SPS without cached IDR must not answer yet, err=%v", err)
	}
	s.rtcHub.SetParams(s.spsNAL, s.ppsNAL)
	s.rtcHub.Feed(func() []byte {
		raw := make([]byte, 14)
		raw[0], raw[1], raw[12], raw[13] = 0x80, 96|0x80, 0x65, 0x88
		return raw
	}())
	got, hub, _, _, err := waitRTC(id, time.Second)
	if err != nil || got != s || hub == nil || !hub.HasIDR() {
		t.Fatalf("after first IDR waitRTC must succeed, err=%v hub=%v", err, hub)
	}
}

func TestH264CapIncludesPacketizationAndSprop(t *testing.T) {
	s := &session{}
	c := s.h264Cap()
	if !strings.Contains(c.SDPFmtpLine, "packetization-mode=1") {
		t.Fatalf("fmtp=%q", c.SDPFmtpLine)
	}
	if strings.Contains(c.SDPFmtpLine, "42e01f") || !strings.Contains(c.SDPFmtpLine, "4d0029") {
		t.Fatalf("default Baseline blacks Main cameras: %q", c.SDPFmtpLine)
	}
	s.spsNAL = []byte{0x67, 0x42, 0xe0, 0x1e, 0xaa}
	s.ppsNAL = []byte{0x68, 0xce, 0x06, 0xe2}
	c = s.h264Cap()
	if !strings.Contains(c.SDPFmtpLine, "sprop-parameter-sets=") || !strings.Contains(c.SDPFmtpLine, "profile-level-id=42e01e") {
		t.Fatalf("fmtp=%q", c.SDPFmtpLine)
	}
	s.spsNAL = []byte{0x67, 0x4d, 0x00, 0x29, 0xaa}
	c = s.h264Cap()
	if !strings.Contains(c.SDPFmtpLine, "profile-level-id=4d0029") {
		t.Fatalf("main camera fmtp=%q", c.SDPFmtpLine)
	}
}
