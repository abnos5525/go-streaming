package ptz

import (
	"bytes"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const onvifProfile = "MainProfile"

var onvifClient = &http.Client{
	Timeout: 5 * time.Second,
	Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // local mock PTZ only
	},
}

type onvifCreds struct {
	user, pass string
	endpoint   string
}

var onvifOnce sync.Map

func DemoRTSP() string {
	if u := strings.TrimSpace(os.Getenv("PTZ_DEMO_RTSP")); u != "" {
		return u
	}
	return "rtsp://admin:admin@127.0.0.1:8554/stream"
}

func ingestFor(streamID string) string {
	if ResolveURL == nil {
		return ""
	}
	return strings.TrimSpace(ResolveURL(streamID))
}

func isOnvifIngest(ingest string) bool {
	ingest = strings.TrimSpace(ingest)
	if ingest == "" {
		return false
	}
	want := strings.TrimSpace(os.Getenv("PTZ_ONVIF_RTSP"))
	if want == "" {
		want = DemoRTSP()
	}
	return sameIngest(ingest, want)
}

func sameIngest(a, b string) bool {
	ua, err := url.Parse(a)
	if err != nil {
		return false
	}
	ub, err := url.Parse(b)
	if err != nil {
		return false
	}
	return strings.EqualFold(ua.Host, ub.Host) && ua.Path == ub.Path
}

func onvifForIngest(ingest string) (onvifCreds, bool) {
	if v, ok := onvifOnce.Load(ingest); ok {
		return v.(onvifCreds), true
	}
	ru, err := url.Parse(ingest)
	if err != nil || ru.User == nil {
		return onvifCreds{}, false
	}
	user := ru.User.Username()
	pass, _ := ru.User.Password()
	ep := strings.TrimSpace(os.Getenv("PTZ_ONVIF_URL"))
	if ep == "" {
		ep = fmt.Sprintf("http://%s:8080/onvif/ptz_service", ru.Hostname())
	}
	cfg := onvifCreds{user: user, pass: pass, endpoint: ep}
	onvifOnce.Store(ingest, cfg)
	return cfg, true
}

func tryOnvifStop(streamID string) bool {
	ingest := ingestFor(streamID)
	if !isOnvifIngest(ingest) {
		return false
	}
	cfg, ok := onvifForIngest(ingest)
	if !ok {
		return false
	}
	setZooming(streamID, false)
	if err := onvifStop(cfg, true, true); err != nil {
		log.Printf("[ptz] onvif stop failed: %v", err)
		return true
	}
	return true
}

func tryOnvifMove(streamID string, in moveMsg) bool {
	ingest := ingestFor(streamID)
	if !isOnvifIngest(ingest) {
		return false
	}
	cfg, ok := onvifForIngest(ingest)
	if !ok {
		return false
	}
	dev := in.DeviceID
	if dev == "" {
		dev = streamID
	}
	pan := clamp(in.X)
	tilt := clamp(in.Y)
	zoom := clamp(in.Zoom)
	if abs(pan) < rpcEps && abs(tilt) < rpcEps && abs(zoom) < rpcEps {
		return tryOnvifStop(streamID)
	}
	setZooming(dev, abs(zoom) >= rpcEps)
	if err := onvifContinuous(cfg, pan, tilt, zoom); err != nil {
		log.Printf("[ptz] onvif move failed: %v", err)
	}
	return true
}

func tryOnvifAbsolute(streamID string, pan, tilt, zoom float64) bool {
	ingest := ingestFor(streamID)
	if !isOnvifIngest(ingest) {
		return false
	}
	cfg, ok := onvifForIngest(ingest)
	if !ok {
		return false
	}
	if err := onvifAbsolute(cfg, clamp(pan), clamp(tilt), clamp(zoom)); err != nil {
		log.Printf("[ptz] onvif absolute failed: %v", err)
	}
	return true
}

func tryOnvifStatus(streamID string) bool {
	ingest := ingestFor(streamID)
	if !isOnvifIngest(ingest) {
		return false
	}
	cfg, ok := onvifForIngest(ingest)
	if !ok {
		return false
	}
	if err := onvifGetStatus(cfg); err != nil {
		log.Printf("[ptz] onvif status failed: %v", err)
	}
	return true
}

func clamp(v float64) float64 {
	if v > 1 {
		return 1
	}
	if v < -1 {
		return -1
	}
	return v
}

func onvifMoveTimeout() string {
	if d := strings.TrimSpace(os.Getenv("PTZ_ONVIF_MOVE_TIMEOUT")); d != "" {
		return d
	}
	return "PT1S"
}

func onvifContinuous(c onvifCreds, pan, tilt, zoom float64) error {
	timeout := onvifMoveTimeout()
	body := fmt.Sprintf(`<tptz:ContinuousMove xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl" xmlns:tt="http://www.onvif.org/ver10/schema">
  <tptz:ProfileToken>%s</tptz:ProfileToken>
  <tptz:Velocity>
    <tt:PanTilt x="%.4f" y="%.4f" space="http://www.onvif.org/ver10/tptz/PanTiltSpaces/VelocityGenericSpace"/>
    <tt:Zoom x="%.4f" space="http://www.onvif.org/ver10/tptz/ZoomSpaces/VelocityGenericSpace"/>
  </tptz:Velocity>
  <tt:Timeout>%s</tt:Timeout>
</tptz:ContinuousMove>`, onvifProfile, pan, tilt, zoom, xmlEscape(timeout))
	return onvifSOAP(c, body)
}

func onvifStop(c onvifCreds, panTilt, zoom bool) error {
	body := fmt.Sprintf(`<tptz:Stop xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl">
  <tptz:ProfileToken>%s</tptz:ProfileToken>
  <tptz:PanTilt>%t</tptz:PanTilt>
  <tptz:Zoom>%t</tptz:Zoom>
</tptz:Stop>`, onvifProfile, panTilt, zoom)
	return onvifSOAP(c, body)
}

func onvifAbsolute(c onvifCreds, pan, tilt, zoom float64) error {
	body := fmt.Sprintf(`<tptz:AbsoluteMove xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl" xmlns:tt="http://www.onvif.org/ver10/schema">
  <tptz:ProfileToken>%s</tptz:ProfileToken>
  <tptz:Position>
    <tt:PanTilt x="%.4f" y="%.4f" space="http://www.onvif.org/ver10/tptz/PanTiltSpaces/PositionGenericSpace"/>
    <tt:Zoom x="%.4f" space="http://www.onvif.org/ver10/tptz/ZoomSpaces/PositionGenericSpace"/>
  </tptz:Position>
</tptz:AbsoluteMove>`, onvifProfile, pan, tilt, zoom)
	return onvifSOAP(c, body)
}

func onvifGetStatus(c onvifCreds) error {
	body := fmt.Sprintf(`<tptz:GetStatus xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl">
  <tptz:ProfileToken>%s</tptz:ProfileToken>
</tptz:GetStatus>`, onvifProfile)
	return onvifSOAP(c, body)
}

func onvifSOAP(c onvifCreds, inner string) error {
	created := time.Now().UTC().Format(time.RFC3339)
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	nonceB64 := base64.StdEncoding.EncodeToString(nonce)
	h := sha1.New()
	h.Write(nonce)
	h.Write([]byte(created))
	h.Write([]byte(c.pass))
	digest := base64.StdEncoding.EncodeToString(h.Sum(nil))

	envelope := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"
  xmlns:wsse="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd"
  xmlns:wsu="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-utility-1.0.xsd">
  <s:Header>
    <wsse:Security s:mustUnderstand="1">
      <wsse:UsernameToken>
        <wsse:Username>%s</wsse:Username>
        <wsse:Password Type="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-username-token-profile-1.0#PasswordDigest">%s</wsse:Password>
        <wsse:Nonce EncodingType="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-soap-message-security-1.0#Base64Binary">%s</wsse:Nonce>
        <wsu:Created>%s</wsu:Created>
      </wsse:UsernameToken>
    </wsse:Security>
  </s:Header>
  <s:Body>%s</s:Body>
</s:Envelope>`, xmlEscape(c.user), digest, nonceB64, created, inner)

	req, err := http.NewRequest(http.MethodPost, c.endpoint, bytes.NewReader([]byte(envelope)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/soap+xml; charset=utf-8")
	res, err := onvifClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("onvif unauthorized")
	}
	if res.StatusCode >= 400 {
		return fmt.Errorf("onvif http %d: %s", res.StatusCode, truncate(string(b), 200))
	}
	if strings.Contains(string(b), "Fault") {
		return fmt.Errorf("onvif fault: %s", truncate(string(b), 200))
	}
	log.Printf("[ptz] onvif ok endpoint=%s", c.endpoint)
	return nil
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
