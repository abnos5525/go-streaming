import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { PtzJoystick } from "@/components/PtzJoystick";
import { StreamPanel } from "@/components/StreamPanel";
import { apiBaseURL } from "@/config/api";
import { isPtzDemoSource, ptzDemoCamera } from "@/cameras";
import type { PtzAck } from "@/ptzSocket";

type StartBody = { url: string; output_type: number };
const demoCamera = "rtsp://stream.strba.sk:1935/strba/VYHLAD_JAZERO.stream";
const squareCamera = "rtsp://stream.strba.sk:1935/strba/VYHLAD_NAMESTIE.stream";
const localCamera = "udp://127.0.0.1:5600"; // server starts ball feed on Start; GST_ROOT in .env

const cameraButtons = [
  { source: demoCamera, label: "دوربین دریاچه" },
  { source: squareCamera, label: "دوربین میدان" },
  { source: localCamera, label: "تصویر محلی (UDP)" },
  { source: ptzDemoCamera, label: "دوربین PTZ (ONVIF)" },
] as const;

type Slide = { source: string; label: string; mediaURL: string; lane: 6 | 7 };

function cameraLabel(source: string) {
  return cameraButtons.find((cam) => cam.source === source)?.label ?? "دوربین";
}

function streamId(mediaURL: string) {
  return mediaURL.match(/\/(?:hls|webrtc)\/([0-9a-f]{16})\//i)?.[1] ?? "";
}

function playURL(mediaURL: string) {
  const id = streamId(mediaURL);
  if (!id) return "";
  return `${new URL(mediaURL).origin}/play/${id}`;
}

function playbackURL(origin: string, id: string, lane: 6 | 7) {
  if (!id) return "";
  const base = origin.replace(/\/$/, "");
  return lane === 6 ? `${base}/hls/${id}/index.m3u8` : `${base}/webrtc/${id}/offer`;
}

async function apiError(res: Response) {
  const body = (await res.json().catch(() => null)) as { message?: string } | null;
  return body?.message || `${res.status}`;
}

export function Scenario() {
  const [source, setSource] = useState(demoCamera);
  const [outputType, setOutputType] = useState<6 | 7>(6);
  const [slides, setSlides] = useState<Slide[]>([]);
  const [slideAt, setSlideAt] = useState(0);
  const [error, setError] = useState("");
  const [token, setToken] = useState("");
  const [tokenReady, setTokenReady] = useState(false);
  const [toast, setToast] = useState("");
  const [liveError, setLiveError] = useState("");
  const [streamLive, setStreamLive] = useState(false);
  const [busy, setBusy] = useState(false);
  const [ptzOut, setPtzOut] = useState<PtzAck | null>(null);
  const viewRef = useRef<HTMLDivElement>(null);
  const pickedSource = useRef(false);

  const origin = apiBaseURL;
  const active = slides[Math.min(slideAt, Math.max(slides.length - 1, 0))];
  const mediaURL = active?.mediaURL ?? "";
  const sessionId = streamId(mediaURL);
  const viewingThis = Boolean(active && active.source === source.trim());
  const lane: 6 | 7 = viewingThis && active ? active.lane : outputType;
  const playMediaURL = sessionId ? playbackURL(origin, sessionId, active?.lane ?? outputType) : mediaURL;
  const playerURL = sessionId ? playURL(playMediaURL) : "";

  const onPtzOutput = useCallback((ack: PtzAck) => {
    setPtzOut(ack);
  }, []);

  const ptzActive = Boolean(active && isPtzDemoSource(active.source));
  const streamOutputs = useMemo(
    () => (ptzActive && ptzOut ? { ptz: ptzOut } : undefined),
    [ptzActive, ptzOut],
  );

  useEffect(() => {
    if (!sessionId) setPtzOut(null);
  }, [sessionId]);

  useEffect(() => {
    // The first RTCPeerConnection in a fresh renderer can block ~1s while
    // Chrome starts WebRTC networking; warm it before the user presses Start.
    try {
      const warm = new RTCPeerConnection({ iceServers: [] });
      warm.close();
    } catch {
      /* WebRTC unavailable */
    }
  }, []);

  useEffect(() => {
    const ac = new AbortController();
    fetch(`${origin}/demo`, { signal: ac.signal })
      .then((res) => (res.ok ? res.json() : null))
      .then((data: { url?: string } | null) => {
        if (data?.url && !pickedSource.current) setSource(data.url);
      })
      .catch(() => {});
    return () => ac.abort();
  }, [origin]);

  useEffect(() => {
    const id = streamId(mediaURL);
    if (!id) {
      setStreamLive(false);
      return;
    }
    const meta = () => {
      void fetch(`${origin}/stream/meta/${id}`)
        .then(async (res) => {
          if (!res.ok) return;
          const body = (await res.json()) as {
            error?: string;
            hls_ready?: boolean;
            webrtc_ready?: boolean;
          };
          setLiveError(body.error ?? "");
          const laneNow = active?.lane ?? outputType;
          setStreamLive(laneNow === 7 ? body.webrtc_ready === true : body.hls_ready === true);
        })
        .catch(() => undefined);
    };
    meta();
    const timer = window.setInterval(meta, 2000);
    return () => window.clearInterval(timer);
  }, [mediaURL, origin, active?.lane, outputType]);

  const scrolled = useRef(false);
  useEffect(() => {
    if (!mediaURL) {
      scrolled.current = false;
      return;
    }
    if (scrolled.current) return;
    scrolled.current = true;
    viewRef.current?.scrollIntoView({ block: "nearest" });
  }, [mediaURL]);

  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(""), 4500);
    return () => window.clearTimeout(timer);
  }, [toast]);

  async function fetchToken() {
    setBusy(true);
    setError("");
    try {
      const res = await fetch(`${origin}/auth/token`);
      const body = (await res.json().catch(() => null)) as { token?: string; message?: string } | null;
      if (!res.ok || !body?.token) {
        throw new Error(body?.message || (await apiError(res)));
      }
      setToken(body.token);
      setTokenReady(true);
      const check = await fetch(`${origin}/`, { headers: { Authorization: `Bearer ${body.token}` } });
      if (!check.ok) throw new Error("توکن دریافت شد ولی GET / رد شد");
    } catch (err) {
      setToken("");
      setTokenReady(false);
      setToast(err instanceof Error ? err.message : "دریافت توکن ناموفق");
    } finally {
      setBusy(false);
    }
  }

  async function armStream(lane: 6 | 7) {
    const src = source.trim();
    const ptz = isPtzDemoSource(src);
    const laneOut = ptz ? 7 : lane;
    if (!tokenReady || !token.trim()) {
      setToast("خطای دسترسی — ابتدا توکن را دریافت کنید");
      return;
    }
    setBusy(true);
    setError("");
    try {
      const postStart = async (out: 6 | 7) => {
        const body: StartBody = { url: src, output_type: out };
        const res = await fetch(`${origin}/stream/start`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        });
        if (!res.ok) throw new Error(await apiError(res));
        return (await res.json()) as { url?: string };
      };
      if (laneOut === 7 && !ptz) {
        // Keep the LL-HLS lane alive beside WebRTC so the management player
        // can fall back when the browser cannot complete ICE.
        await postStart(6);
      }
      const data = await postStart(laneOut);
      if (!data.url) throw new Error("پاسخ بدون url");
      const slide: Slide = { source: src, label: cameraLabel(src), mediaURL: data.url, lane: laneOut };
      setOutputType(laneOut);
      setSlides((prev) => {
        const at = prev.findIndex((item) => item.source === src);
        if (at >= 0) {
          setSlideAt(at);
          return prev.map((item, i) => (i === at ? slide : item));
        }
        setSlideAt(prev.length);
        return [...prev, slide];
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : "start failed");
    } finally {
      setBusy(false);
    }
  }

  async function start() {
    await armStream(outputType);
  }

  function onOutputTypeChange(next: 6 | 7) {
    if (next === lane) return;
    if (!viewingThis) {
      setOutputType(next);
      return;
    }
    void armStream(next);
  }

  async function stop() {
    setBusy(true);
    setError("");
    try {
      const src = (active?.source || source).trim();
      const laneOut = active?.lane ?? outputType;
      const lanes: (6 | 7)[] = laneOut === 7 && !isPtzDemoSource(src) ? [6, 7] : [laneOut];
      for (const out of lanes) {
        const res = await fetch(`${origin}/stream/stop`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ url: src, output_type: out }),
        });
        if (!res.ok) throw new Error(await apiError(res));
      }
      setSlides((prev) => {
        const next = prev.filter((item) => item.source !== src);
        setSlideAt((at) => Math.max(0, Math.min(at, next.length - 1)));
        return next;
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : "stop failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="scene on scenario" aria-label="سناریوی پخش">
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void start();
        }}
      >
        <h2>سناریوی پخش</h2>
        <p className="world-hint">
          سرور Go باید روی پورت ۸۰۸۵ بالا باشد. Start همان قرارداد واقعی API را صدا می‌زند.
        </p>
        <label>
          آدرس منبع
          <input
            value={source}
            onChange={(event) => {
              pickedSource.current = true;
              setSource(event.target.value);
            }}
            spellCheck={false}
          />
        </label>
        <p className="world-hint">
          دوربین PTZ فقط روی WebRTC (کپی مستقیم H.264) پخش می‌شود. جوی‌استیک و ترمینال JSON فقط برای «دوربین PTZ (ONVIF)» است. اول{" "}
          <code>docker compose -f docker-compose.ptz.yml up -d</code> (mock از{" "}
          <a href="https://github.com/ohcnetwork/mock-ptz-camera" rel="noreferrer" target="_blank">
            mock-ptz-camera
          </a>
          )، بعد Start روی همان دکمه.
        </p>
        <div className="row">
          {cameraButtons.map((cam) => (
            <Button
              key={cam.source}
              type="button"
              variant={cam.source === ptzDemoCamera ? "primary" : "default"}
              disabled={busy}
              aria-pressed={source === cam.source}
              onClick={() => {
                pickedSource.current = true;
                setSource(cam.source);
                if (isPtzDemoSource(cam.source)) setOutputType(7);
              }}
            >
              {cam.label}
            </Button>
          ))}
        </div>
        <label>
          توکن JWT
          <input
            value={token}
            readOnly={tokenReady}
            spellCheck={false}
            placeholder="روی «دریافت توکن» بزنید"
            className={tokenReady ? "token-locked" : undefined}
          />
        </label>
        <div className="row">
          <Button type="button" disabled={busy || tokenReady} onClick={() => void fetchToken()}>
            دریافت توکن
          </Button>
        </div>
        <label>
          نوع خروجی
          <select
            value={lane}
            disabled={busy || isPtzDemoSource(source)}
            onChange={(event) => onOutputTypeChange(event.target.value === "7" ? 7 : 6)}
          >
            {!isPtzDemoSource(source) ? <option value={6}>LL-HLS</option> : null}
            <option value={7}>WebRTC</option>
          </select>
        </label>
        <div className="row">
          <Button type="submit" variant="primary" className="btn primary" disabled={busy}>
            Start
          </Button>
          <Button type="button" disabled={busy} onClick={() => void stop()}>
            Stop
          </Button>
        </div>
        {error ? <p className="err">{error}</p> : null}
        {mediaURL ? (
          <div className={`scenario-stage box${ptzActive ? "" : " no-ptz"}`} ref={viewRef}>
            <StreamPanel
              origin={origin}
              mediaURL={playMediaURL || mediaURL}
              showPtzTerminal={ptzActive}
              panes={slides.map((slide, index) => {
                const id = streamId(slide.mediaURL);
                return {
                  key: `${id}-${slide.lane}`,
                  mediaURL: id ? playbackURL(origin, id, slide.lane) : slide.mediaURL,
                  outputType: slide.lane,
                  active: index === Math.min(slideAt, slides.length - 1),
                  baselineWebRTC: isPtzDemoSource(slide.source),
                  hlsFallback: slide.lane === 7 && !isPtzDemoSource(slide.source),
                };
              })}
              playerURL={playerURL}
              liveError={liveError}
              outputs={streamOutputs}
              slide={
                slides.length > 1 && active
                  ? {
                      label: active.label,
                      onPrev: () => {
                        const at = (slideAt - 1 + slides.length) % slides.length;
                        setSlideAt(at);
                        setSource(slides[at].source);
                        setOutputType(slides[at].lane);
                      },
                      onNext: () => {
                        const at = (slideAt + 1) % slides.length;
                        setSlideAt(at);
                        setSource(slides[at].source);
                        setOutputType(slides[at].lane);
                      },
                    }
                  : undefined
              }
            />
            {ptzActive ? (
              <PtzJoystick
                apiOrigin={origin}
                streamId={sessionId}
                disabled={!sessionId}
                streamLive={streamLive}
                onOutput={onPtzOutput}
              />
            ) : null}
          </div>
        ) : null}
      </form>
      {toast ? (
        <div className="scenario-toast" role="alert">
          {toast}
        </div>
      ) : null}
    </section>
  );
}
