// Package rtp parses RTP transport: headers, H264 payload shapes, SDP and
// multicast helpers. Pure parsing plus socket setup, no session state.
package rtp

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"golang.org/x/net/ipv4"
)

// Shared 90 kHz media clock (HLS PTS + WebRTC RTP ts).
const (
	Frame90k = 3600  // 40ms at 90 kHz (25 fps)
	Jump90k  = 90000 // 1s — a larger RTP gap makes Chrome hold currentTime
)

// SDP describes the local relay (or source) as an H264 RTP session.
// sps/pps carry learned parameters so decoders join with them.
func SDP(u *url.URL, sps, pps string) string {
	s := fmt.Sprintf("v=0\no=- 0 0 IN IP4 127.0.0.1\ns=stream\nc=IN IP4 %s\nt=0 0\nm=video %s RTP/AVP 96\na=rtpmap:96 H264/90000\na=fmtp:96 packetization-mode=1", u.Hostname(), u.Port())
	if sps != "" && pps != "" {
		s += ";sprop-parameter-sets=" + sps + "," + pps
	}
	return s + "\n"
}

// RelayPort derives a stable localhost UDP port from a stream id.
func RelayPort(id string) int {
	v, _ := strconv.ParseUint(id[:4], 16, 16)
	return 30000 + int(v%20000)
}

func ifaceByIP(ip string) *net.Interface {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, ifi := range ifaces {
		addrs, _ := ifi.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			v4 := n.IP.To4()
			if v4 != nil && v4.String() == ip {
				return &ifi
			}
		}
	}
	return nil
}

// vpnIface reports tunnel/virtual NICs so LanIPv4 does not bind IGMP to them
// when a VPN is up (common cause of multicast drop / flap).
func vpnIface(name string) bool {
	n := strings.ToLower(name)
	for _, needle := range []string{
		"wireguard", "wintun", "tun", "tap", "openvpn", "nordlynx", "nordvpn",
		"zerotier", "tailscale", "cisco", "anyconnect", "proton", "mullvad",
		"softether", "pptp", "l2tp", "ppp", "tunnel", "vpn",
		"vethernet", "hyper-v", "docker", "kerio",
	} {
		if strings.Contains(n, needle) {
			return true
		}
	}
	return false
}

// LanIPv4 prefers 192.168 before 10.x on physical NICs for multicast joins.
func LanIPv4() string {
	var lan10, lan192, fallback string
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 || vpnIface(ifi.Name) {
			continue
		}
		addrs, _ := ifi.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := n.IP.To4()
			if ip == nil || ip[0] == 169 {
				continue
			}
			// RFC 6598 — often VPN / carrier; skip for camera multicast.
			if ip[0] == 100 && ip[1] >= 64 && ip[1] <= 127 {
				continue
			}
			s := ip.String()
			switch {
			case ip[0] == 10 && lan10 == "":
				lan10 = s
			case ip[0] == 192 && ip[1] == 168 && lan192 == "":
				lan192 = s
			case fallback == "":
				fallback = s
			}
		}
	}
	if lan192 != "" {
		return lan192
	}
	if lan10 != "" {
		return lan10
	}
	return fallback
}

// mcastIface prefers HOST_IP when set so sniff joins the NIC that
// actually carries camera multicast, not an arbitrary 192.168 address.
func mcastIface() *net.Interface {
	if ip := strings.TrimSpace(os.Getenv("HOST_IP")); ip != "" {
		if ifi := ifaceByIP(ip); ifi != nil {
			return ifi
		}
	}
	if lan := LanIPv4(); lan != "" {
		return ifaceByIP(lan)
	}
	return nil
}

func mcastIfaces() []*net.Interface {
	var out []*net.Interface
	seen := map[int]bool{}
	add := func(ifi *net.Interface) {
		if ifi == nil || seen[ifi.Index] {
			return
		}
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagMulticast == 0 || ifi.Flags&net.FlagLoopback != 0 {
			return
		}
		seen[ifi.Index] = true
		out = append(out, ifi)
	}
	add(mcastIface())
	ifaces, _ := net.Interfaces()
	for i := range ifaces {
		add(&ifaces[i])
	}
	return out
}

// JoinMulticast opens the multicast group on every up NIC. A single
// ListenMulticastUDP on an arbitrary 192.168/Docker iface gets zero RTP
// (ready=false, WebRTC answers Baseline and stays black).
func JoinMulticast(u *url.URL) (*net.UDPConn, error) {
	addr, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(u.Hostname(), u.Port()))
	if err != nil {
		return nil, err
	}
	c, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return listenOne(addr)
	}
	p := ipv4.NewPacketConn(c)
	n := 0
	for _, ifi := range mcastIfaces() {
		if err := p.JoinGroup(ifi, &net.UDPAddr{IP: addr.IP}); err == nil {
			n++
		}
	}
	if n == 0 {
		c.Close()
		return listenOne(addr)
	}
	_ = c.SetReadBuffer(4 << 20)
	return c, nil
}

// Rejoin restores IGMP membership on an already-open socket.
// Windows drops the group for the whole NIC when any socket Leaves, so a
// sibling on the same 224.x address (different UDP port) goes silent until
// it Joins again.
func Rejoin(c *net.UDPConn, ip net.IP) {
	if c == nil || ip == nil {
		return
	}
	p := ipv4.NewPacketConn(c)
	for _, ifi := range mcastIfaces() {
		_ = p.JoinGroup(ifi, &net.UDPAddr{IP: ip})
	}
}

func listenOne(addr *net.UDPAddr) (*net.UDPConn, error) {
	c, err := net.ListenMulticastUDP("udp4", mcastIface(), addr)
	if err != nil {
		return nil, err
	}
	_ = c.SetReadBuffer(4 << 20)
	return c, nil
}

// MediaURL parses udp/rtp URLs with host:port (multicast or unicast).
func MediaURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		return nil
	}
	if u.Scheme != "udp" && u.Scheme != "rtp" {
		return nil
	}
	if u.Hostname() == "" || u.Port() == "" {
		return nil
	}
	return u
}

// MulticastURL parses udp/rtp URLs that point at a multicast group.
func MulticastURL(raw string) *url.URL {
	u := MediaURL(raw)
	if u == nil {
		return nil
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil || !ip.IsMulticast() {
		return nil
	}
	return u
}

// Open binds UDP for a media URL: IGMP join for multicast, :port for unicast.
func Open(u *url.URL) (*net.UDPConn, error) {
	if u == nil {
		return nil, fmt.Errorf("nil url")
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && ip.IsMulticast() {
		return JoinMulticast(u)
	}
	return listenUnicast(u)
}

func listenUnicast(u *url.URL) (*net.UDPConn, error) {
	host := "0.0.0.0"
	if ip := net.ParseIP(u.Hostname()); ip != nil {
		switch {
		case ip.IsLoopback(), ip.IsUnspecified():
			host = ip.String()
		case ifaceByIP(ip.String()) != nil:
			host = ip.String()
		}
	}
	addr, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(host, u.Port()))
	if err != nil {
		return nil, err
	}
	lc := net.ListenConfig{Control: reuseAddrControl}
	pc, err := lc.ListenPacket(context.Background(), "udp4", addr.String())
	if err != nil {
		return nil, err
	}
	c, ok := pc.(*net.UDPConn)
	if !ok {
		_ = pc.Close()
		return nil, fmt.Errorf("udp listen: unexpected conn type")
	}
	_ = c.SetReadBuffer(4 << 20)
	return c, nil
}

// Parse splits an RTP datagram into payload + header-extension bytes.
func Parse(b []byte) (pt int, ts uint32, payload, ext []byte, ok bool) {
	if len(b) < 12 || b[0]>>6 != 2 {
		return 0, 0, nil, nil, false
	}
	off := 12 + 4*int(b[0]&0x0f)
	if off > len(b) {
		return 0, 0, nil, nil, false
	}
	ts = uint32(b[4])<<24 | uint32(b[5])<<16 | uint32(b[6])<<8 | uint32(b[7])
	if b[0]&0x10 != 0 {
		if len(b) < off+4 {
			return 0, 0, nil, nil, false
		}
		w := (int(b[off+2]) << 8) | int(b[off+3])
		if len(b) < off+4+4*w {
			return 0, 0, nil, nil, false
		}
		ext = b[off+4 : off+4+4*w]
		off += 4 + 4*w
	}
	if off > len(b) {
		return 0, 0, nil, nil, false
	}
	payload = b[off:]
	if b[0]&0x20 != 0 && len(payload) > 0 {
		pad := int(payload[len(payload)-1])
		if pad <= len(payload) {
			payload = payload[:len(payload)-pad]
		}
	}
	return int(b[1] & 0x7f), ts, payload, ext, true
}

// NALs unpacks H264 RTP payloads: single NAL, STAP-A aggregation and
// fragmented FU-A (reassembled across calls via fu). Only SEI-carrying
// shapes are returned; video NALs yield nil.
func NALs(payload []byte, fu *[]byte) [][]byte {
	if len(payload) < 1 {
		return nil
	}
	switch payload[0] & 0x1f {
	case 6:
		return [][]byte{payload}
	case 24:
		var out [][]byte
		off := 1
		for off+2 <= len(payload) {
			n := int(payload[off])<<8 | int(payload[off+1])
			off += 2
			if n <= 0 || off+n > len(payload) {
				break
			}
			out = append(out, payload[off:off+n])
			off += n
		}
		return out
	case 28:
		if len(payload) < 2 {
			return nil
		}
		hdr := payload[1]
		orig := hdr & 0x1f
		if orig != 6 {
			return nil
		}
		if hdr&0x80 != 0 {
			*fu = append([]byte{payload[0]&0xe0 | orig}, payload[2:]...)
		} else if len(*fu) > 0 {
			*fu = append(*fu, payload[2:]...)
		}
		if hdr&0x40 != 0 && len(*fu) > 0 {
			n := *fu
			*fu = nil
			return [][]byte{n}
		}
	}
	return nil
}

// Unpack returns every H264 NAL in one RTP payload (single, STAP-A, FU-A).
// Unlike NALs, this includes video slices, not only SEI.
func Unpack(payload []byte, fu *[]byte) [][]byte {
	if len(payload) < 1 {
		return nil
	}
	switch payload[0] & 0x1f {
	case 24:
		var out [][]byte
		off := 1
		for off+2 <= len(payload) {
			n := int(payload[off])<<8 | int(payload[off+1])
			off += 2
			if n <= 0 || off+n > len(payload) {
				break
			}
			out = append(out, payload[off:off+n])
			off += n
		}
		return out
	case 28:
		if len(payload) < 2 {
			return nil
		}
		hdr := payload[1]
		orig := hdr & 0x1f
		if hdr&0x80 != 0 {
			*fu = append([]byte{payload[0]&0xe0 | orig}, payload[2:]...)
		} else if len(*fu) > 0 {
			*fu = append(*fu, payload[2:]...)
		}
		if hdr&0x40 != 0 && len(*fu) > 0 {
			n := *fu
			*fu = nil
			return [][]byte{n}
		}
		return nil
	default:
		if t := payload[0] & 0x1f; t >= 1 && t <= 23 {
			return [][]byte{payload}
		}
	}
	return nil
}
