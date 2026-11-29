# go-streaming — رزومهٔ فنی پروژه

پروژهٔ شخصی و قابل اجرا برای نمایش مهارت در **استریم زنده با تأخیر پایین**: ingest از UDP/multicast یا RTSP، خروجی **Apple LL-HLS** و **WebRTC** هم‌زمان، لایهٔ React برای راهنما و سناریوی واقعی API.

هیچ نام شرکت، محصول داخلی، یا secret تولیدی در این مخزن نیست. JWT با `AUTH_SECRET` محلی است؛ PTZ فقط WebSocket آزمایشی است.

---

## خلاصه برای کارفرما

| موضوع | جزئیات |
|--------|--------|
| زبان / نسخه | Go 1.27 |
| ماژول | `github.com/abnos5525/go-streaming` |
| HTTP API | `:8085` — Start/Stop، meta، HLS، WebRTC، `/play` |
| gRPC | `:9095` — `stream.v1.Control` (Start/Stop/Status) |
| فرانت رزومه | React + Vite تحت `/docs/` (نقشه، ۲۴ قدم داخلی، سناریوی پخش) |
| پروتکل‌های ویدیو | RTP/UDP، H.264، LL-HLS (gohlslib)، WebRTC (pion) |
| RTSP | GStreamer remux (بدون ffmpeg در محصول) |
| امنیت اختیاری | JWT فقط روی `GET /` |
| Overlay | JSON باکس روی canvas — نه burn-in روی ویدیو |

---

## چه چیزی را نشان می‌دهد

1. **دو lane روی یک منبع** — `output_type` 6 و 7 هر دو ingest را زنده نگه می‌دارند؛ `/play/{id}` آخرین نوع درخواست‌شده را می‌گیرد.
2. **شناسهٔ session** — ۱۶ hex از SHA-256 آدرس منبع (پایدار بین ری‌استارت منطقی API).
3. **WebRTC چند بیننده** — `POST /webrtc/{id}/viewers` و offer جدا برای هر تب؛ hub مشترک، صف per-viewer و arm روی IDR.
4. **LL-HLS کم‌تأخیر** — part duration و پنجرهٔ playlist قابل تنظیم با env.
5. **سند زنده** — سایت `/docs/`: نقشه Record → Go → React، انیمیشن ۲۴ قدم، سناریو با دو دوربین عمومی Strba، carousel و PTZ روی همان API.
6. **قرارداد شفاف** — OpenAPI در `/api/doc`، مثال curl و grpcurl در README.

---

## اجرا (همان چیزی که در مرورگر Cursor تست شد)

**ترمینال ۱ — API**

```bash
cd go-streaming
go run .
```

**ترمینال ۲ — UI توسعه (HMR)**

```bash
cd go-streaming/web
pnpm install   # یک‌بار
pnpm dev
```

مرورگر: **http://localhost:5173/docs/** → **سناریوی پخش** → **دریافت توکن** → **Start** (دوربین دریاچه LL-HLS، میدان WebRTC).

بدون Vite: `pnpm build` و فقط **http://127.0.0.1:8085/docs/** روی همان پروسهٔ Go.

پیش‌نیاز RTSP: `gst-launch-1.0` در PATH (یا `GST_ROOT` در `.env`).

---

## معماری (کوتاه)

```mermaid
flowchart LR
  CAM[Camera UDP/RTSP]
  ING[stream session]
  HLS[LL-HLS hub]
  RTC[WebRTC hub]
  BR[Browser /play or /docs]
  CAM --> ING
  ING --> HLS
  ING --> RTC
  HLS --> BR
  RTC --> BR
```

- **Media plane:** sniff یا GStreamer → fan-out به HLS و RTP WebRTC.
- **Control plane:** Gin HTTP، signaling SDP، optional gRPC، WS PTZ stub.

---

## محدودیت‌های عمدی (صادقانه در مصاحبه)

- بدون Kafka، بدون ffmpeg/ffprobe در باینری محصول.
- PTZ روی دوربین‌های عمومی (Strba) نیست. در سناریو دکمهٔ **«دوربین PTZ (ONVIF)»** → `rtsp://admin:admin@127.0.0.1:8554/stream` (mock با `docker compose -f docker-compose.ptz.yml up -d`). جوی‌استیک فقط روی همان اسلاید.
- Overlay از RAM/JSON است، نه SEI روی پیکسل.
- این مخزن **شبیه‌سازی معماری** یک mobile stream API است، نه کپی خط‌به‌خط محصول شرکت.

---

## فایل‌هایی که ارزش مرور در مصاحبه دارند

| فایل | موضوع |
|------|--------|
| `internal/stream/stream.go` | session، dual-lane، remux |
| `internal/stream/webrtc_signal.go` | offer/answer، viewer slots |
| `internal/protocols/webrtc/hub.go` | RTP fan-out، needKey، IDR arm |
| `internal/api/stream.go` | routes، `/play`، docs embed |
| `web/src/Scenario.tsx` | سناریوی زنده API |
| `web/src/steps.ts` | ۲۴ قدم آموزشی |

---

## لینک‌های محلی پس از `go run .`

| URL | کار |
|-----|-----|
| http://127.0.0.1:8085/docs/ | رزومهٔ تعاملی (بعد از `pnpm build`) |
| http://127.0.0.1:8085/api/doc | Swagger |
| http://127.0.0.1:8085/play/{id} | پلیر داخلی |

---

*آخرین به‌روزرسانی: هم‌راستا با سناریوی دو دوربین، carousel، و بهینه‌سازی سوییچ WebRTC در UI.*