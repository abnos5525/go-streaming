package ptz

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSameIngest(t *testing.T) {
	a := "rtsp://admin:admin@127.0.0.1:8554/stream"
	b := "rtsp://admin:admin@127.0.0.1:8554/stream"
	if !sameIngest(a, b) {
		t.Fatal("expected same")
	}
	if sameIngest(a, "rtsp://127.0.0.1:8554/other") {
		t.Fatal("expected diff path")
	}
}

func TestIsOnvifIngest(t *testing.T) {
	t.Setenv("PTZ_ONVIF_RTSP", "")
	if !isOnvifIngest(DemoRTSP()) {
		t.Fatal("demo ingest")
	}
	if isOnvifIngest("rtsp://stream.strba.sk:1935/strba/VYHLAD_JAZERO.stream") {
		t.Fatal("strba not ptz demo")
	}
}

func TestOnvifSOAP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "ContinuousMove") {
			t.Fatalf("missing ContinuousMove: %s", body)
		}
		if !strings.Contains(string(body), "PasswordDigest") {
			t.Fatalf("missing digest auth")
		}
		w.Header().Set("Content-Type", "application/soap+xml")
		_, _ = w.Write([]byte(`<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body></s:Body></s:Envelope>`))
	}))
	defer srv.Close()

	c := onvifCreds{user: "admin", pass: "admin", endpoint: srv.URL}
	if err := onvifContinuous(c, 0.5, -0.2, 0); err != nil {
		t.Fatal(err)
	}
}
