package ptz

import (
	"bytes"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/xml"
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

const defaultOnvifProfile = "MainProfile"

var onvifClient = &http.Client{
	Timeout: 5 * time.Second,
	Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // cameras commonly use self-signed certificates on private LANs
	},
}

type onvifCreds struct {
	user, pass string
	endpoint   string
	profile    string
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
	if err != nil {
		return onvifCreds{}, false
	}
	user, pass := "", ""
	if ru.User != nil {
		user = ru.User.Username()
		pass, _ = ru.User.Password()
	}
	if v := strings.TrimSpace(os.Getenv("PTZ_ONVIF_USER")); v != "" {
		user = v
	}
	if v, ok := os.LookupEnv("PTZ_ONVIF_PASS"); ok {
		pass = v
	}
	if user == "" {
		return onvifCreds{}, false
	}
	ep := strings.TrimSpace(os.Getenv("PTZ_ONVIF_URL"))
	profile := strings.TrimSpace(os.Getenv("PTZ_ONVIF_PROFILE"))
	if profile == "" {
		profile = defaultOnvifProfile
	}
	cfg := onvifCreds{user: user, pass: pass, endpoint: ep, profile: profile}
	if ep == "" {
		if sameIngest(ingest, DemoRTSP()) {
			cfg.endpoint = fmt.Sprintf("http://%s:8080/onvif/ptz_service", ru.Hostname())
		} else {
			cfg.endpoint = fmt.Sprintf("http://%s/onvif/device_service", ru.Hostname())
			if err := discoverOnvif(&cfg); err != nil {
				log.Printf("[ptz] onvif discovery failed host=%s: %v", ru.Hostname(), err)
				return onvifCreds{}, false
			}
		}
	}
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
	</tptz:ContinuousMove>`, xmlEscape(c.profile), pan, tilt, zoom, xmlEscape(timeout))
	return onvifSOAP(c, body)
}

func onvifStop(c onvifCreds, panTilt, zoom bool) error {
	body := fmt.Sprintf(`<tptz:Stop xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl">
  <tptz:ProfileToken>%s</tptz:ProfileToken>
  <tptz:PanTilt>%t</tptz:PanTilt>
  <tptz:Zoom>%t</tptz:Zoom>
	</tptz:Stop>`, xmlEscape(c.profile), panTilt, zoom)
	return onvifSOAP(c, body)
}

func onvifAbsolute(c onvifCreds, pan, tilt, zoom float64) error {
	body := fmt.Sprintf(`<tptz:AbsoluteMove xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl" xmlns:tt="http://www.onvif.org/ver10/schema">
  <tptz:ProfileToken>%s</tptz:ProfileToken>
  <tptz:Position>
    <tt:PanTilt x="%.4f" y="%.4f" space="http://www.onvif.org/ver10/tptz/PanTiltSpaces/PositionGenericSpace"/>
    <tt:Zoom x="%.4f" space="http://www.onvif.org/ver10/tptz/ZoomSpaces/PositionGenericSpace"/>
  </tptz:Position>
	</tptz:AbsoluteMove>`, xmlEscape(c.profile), pan, tilt, zoom)
	return onvifSOAP(c, body)
}

func onvifGetStatus(c onvifCreds) error {
	body := fmt.Sprintf(`<tptz:GetStatus xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl">
  <tptz:ProfileToken>%s</tptz:ProfileToken>
	</tptz:GetStatus>`, xmlEscape(c.profile))
	return onvifSOAP(c, body)
}

// discoverOnvif resolves the PTZ service and a usable media profile from the
// standard device service. PTZ_ONVIF_URL and PTZ_ONVIF_PROFILE remain
// available for cameras that require vendor-specific settings.
func discoverOnvif(c *onvifCreds) error {
	capabilities, err := onvifSOAPResponse(*c, `<tds:GetCapabilities xmlns:tds="http://www.onvif.org/ver10/device/wsdl"/>`)
	if err != nil {
		return fmt.Errorf("get capabilities: %w", err)
	}
	var caps struct {
		Capabilities struct {
			Media struct {
				XAddr string `xml:"XAddr"`
			} `xml:"Media"`
			PTZ struct {
				XAddr string `xml:"XAddr"`
			} `xml:"PTZ"`
		} `xml:"Capabilities"`
	}
	if err := xml.Unmarshal(capabilities, &caps); err != nil || strings.TrimSpace(caps.Capabilities.PTZ.XAddr) == "" {
		return fmt.Errorf("camera did not return a PTZ service address")
	}
	deviceURL, err := url.Parse(c.endpoint)
	if err != nil {
		return err
	}
	ptzURL, err := deviceURL.Parse(strings.TrimSpace(caps.Capabilities.PTZ.XAddr))
	if err != nil {
		return fmt.Errorf("invalid PTZ service address: %w", err)
	}
	c.endpoint = ptzURL.String()

	mediaEndpoint := deviceURL.String()
	if mediaAddr := strings.TrimSpace(caps.Capabilities.Media.XAddr); mediaAddr != "" {
		mediaURL, err := deviceURL.Parse(mediaAddr)
		if err != nil {
			return fmt.Errorf("invalid media service address: %w", err)
		}
		mediaEndpoint = mediaURL.String()
	}
	profiles, err := onvifSOAPResponse(onvifCreds{user: c.user, pass: c.pass, endpoint: mediaEndpoint, profile: c.profile}, `<trt:GetProfiles xmlns:trt="http://www.onvif.org/ver10/media/wsdl"/>`)
	if err != nil {
		return fmt.Errorf("get profiles: %w", err)
	}
	var media struct {
		Profiles []struct {
			Token string    `xml:"token,attr"`
			PTZ   *struct{} `xml:"PTZConfiguration"`
		} `xml:"Profiles"`
	}
	if err := xml.Unmarshal(profiles, &media); err != nil {
		return fmt.Errorf("parse profiles: %w", err)
	}
	for _, profile := range media.Profiles {
		if profile.PTZ != nil && strings.TrimSpace(profile.Token) != "" {
			c.profile = profile.Token
			return nil
		}
	}
	return fmt.Errorf("camera did not return a profile with PTZ configuration")
}

func onvifSOAP(c onvifCreds, inner string) error {
	_, err := onvifSOAPResponse(c, inner)
	return err
}

func onvifSOAPResponse(c onvifCreds, inner string) ([]byte, error) {
	created := time.Now().UTC().Format(time.RFC3339)
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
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
		return nil, err
	}
	req.Header.Set("Content-Type", "application/soap+xml; charset=utf-8")
	res, err := onvifClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode == http.StatusUnauthorized {
		return nil, fmt.Errorf("onvif unauthorized")
	}
	if res.StatusCode >= 400 {
		return nil, fmt.Errorf("onvif http %d: %s", res.StatusCode, truncate(string(b), 200))
	}
	if strings.Contains(string(b), "Fault") {
		return nil, fmt.Errorf("onvif fault: %s", truncate(string(b), 200))
	}
	log.Printf("[ptz] onvif ok endpoint=%s", c.endpoint)
	return b, nil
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
