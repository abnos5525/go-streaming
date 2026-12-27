import { useEffect, useRef } from "react";
import Hls from "hls.js";
import { hlsLiveConfig } from "@/hlsLive";
import { onHlsFatal, resetRtcMedia, watchRtcPlayback } from "@/playbackHealth";

type Slot = { offer: string; channel: string; dc_id: number };

export function LiveView({
  origin,
  mediaURL,
  outputType,
  baselineWebRTC = false,
  hlsFallback = false,
}: {
  origin: string;
  mediaURL: string;
  outputType: 6 | 7;
  baselineWebRTC?: boolean;
  hlsFallback?: boolean;
}) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const hlsRef = useRef<Hls | null>(null);
  const id = mediaURL.match(/\/(?:hls|webrtc)\/([0-9a-f]{16})\//i)?.[1] ?? "";

  useEffect(() => {
    const video = videoRef.current;
    if (!video || !id) return;
    const arm = () => {
      video.muted = true;
      void video.play().catch(() => undefined);
    };
    const clearVideo = () => {
      video.pause();
      resetRtcMedia(video, null);
      video.removeAttribute("src");
      try {
        video.load();
      } catch {
        /* ignore */
      }
    };
    arm();
    const attachHls = (src: string) => {
      if (!Hls.isSupported()) {
        video.src = src;
        arm();
        return clearVideo;
      }
      const player = new Hls(hlsLiveConfig());
      hlsRef.current = player;
      player.loadSource(src);
      player.attachMedia(video);
      player.on(Hls.Events.MANIFEST_PARSED, arm);
      player.on(Hls.Events.ERROR, (_, data) => onHlsFatal(player, video, data));
      const wake = window.setInterval(() => {
        if (!video.paused) return;
        arm();
      }, 2000);
      return () => {
        if (hlsRef.current === player) hlsRef.current = null;
        window.clearInterval(wake);
        player.destroy();
        clearVideo();
      };
    };
    if (outputType === 6) {
      return attachHls(mediaURL);
    }

    let closed = false;
    let pc: RTCPeerConnection | null = null;
    let stopHls: (() => void) | null = null;
    let retryMs = 400;
    const fallbackURL = hlsFallback ? `${origin}/hls/${id}/index.m3u8` : "";
    const sleep = (ms: number) => new Promise((resolve) => window.setTimeout(resolve, ms));
    const wake = window.setInterval(() => {
      if (closed || !video.paused) return;
      arm();
    }, 2000);
    const switchToHls = () => {
      if (closed || !fallbackURL || stopHls) return false;
      resetRtcMedia(video, pc);
      pc = null;
      stopHls = attachHls(fallbackURL);
      return true;
    };
    void (async () => {
      while (!closed && !stopHls) {
        const ready = await webrtcReady(origin, id, () => closed || Boolean(stopHls), fallbackURL ? 5000 : 0);
        if (closed || stopHls) return;
        if (!ready) {
          if (switchToHls()) return;
          continue;
        }
        pc?.close();
        const viewers = await fetch(`${origin}/webrtc/${id}/viewers`, { method: "POST" });
        if (closed || stopHls) return;
        if (!viewers.ok) {
          await sleep(retryMs);
          retryMs = Math.min(2000, retryMs + 200);
          continue;
        }
        retryMs = 400;
        const slot = (await viewers.json()) as Slot;
        pc = new RTCPeerConnection({ iceServers: loopbackIce() });
        pc.addTransceiver("video", { direction: "recvonly" });
        if (baselineWebRTC || firefoxUA()) preferBaselineH264(pc);
        else preferMainH264(pc);
        pc.createDataChannel(slot.channel, { negotiated: true, id: slot.dc_id });
        pc.ontrack = (event) => {
          const receiver = event.receiver as RTCRtpReceiver & { playoutDelayHint?: number };
          const ff = firefoxUA();
          const jt = ff ? 80 : 100;
          const pd = ff ? 0.1 : 0.12;
          try {
            receiver.jitterBufferTarget = jt;
            receiver.playoutDelayHint = pd;
          } catch {
            void receiver;
          }
          video.srcObject = event.streams[0] ?? new MediaStream([event.track]);
          arm();
        };
        try {
          const raw = await pc.createOffer();
          const offered = { type: raw.type, sdp: forcePacketMode1(raw.sdp ?? "") };
          const iceWait = waitForICE(pc, fallbackURL ? 600 : undefined);
          try {
            await pc.setLocalDescription(offered);
          } catch {
            await pc.setLocalDescription(raw);
          }
          const gathered = await iceWait;
          if (closed || stopHls || !pc.localDescription) return;
          if (!gathered && switchToHls()) return;
          const offerURL = slot.offer.startsWith("http") ? slot.offer : `${origin}${slot.offer}`;
          const sdp = scrubOfferSdp(pc.localDescription.sdp);
          const answer = await fetch(offerURL, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ sdp, type: pc.localDescription.type }),
          });
          if (!answer.ok || closed || stopHls) {
            await sleep(400);
            continue;
          }
          await pc.setRemoteDescription(await answer.json());
          arm();
          await waitRTCConnected(pc, () => closed || Boolean(stopHls), fallbackURL ? 4000 : 12000);
          if (closed || stopHls) return;
          try {
            await watchRtcPlayback(pc, video, () => closed || Boolean(stopHls), fallbackURL ? 4000 : 15000);
          } catch {
            if (switchToHls()) return;
            resetRtcMedia(video, pc, false);
            pc = null;
          }
        } catch {
          if (closed || stopHls) return;
          if (switchToHls()) return;
          resetRtcMedia(video, pc, false);
          pc = null;
          await sleep(retryMs);
          retryMs = Math.min(2000, retryMs + 200);
        }
      }
    })();
    return () => {
      closed = true;
      window.clearInterval(wake);
      if (stopHls) {
        stopHls();
        stopHls = null;
      }
      resetRtcMedia(video, pc);
      pc = null;
    };
  }, [id, mediaURL, origin, outputType, baselineWebRTC, hlsFallback]);

  return <video ref={videoRef} className="live" autoPlay playsInline muted controls />;
}

function preferBaselineH264(pc: RTCPeerConnection) {
  const transceiver = pc.getTransceivers()[0];
  const caps = RTCRtpReceiver.getCapabilities("video");
  if (!transceiver?.setCodecPreferences || !caps) return;
  const h264 = caps.codecs.filter(
    (codec) => /H264/i.test(codec.mimeType) && /packetization-mode=1/.test(codec.sdpFmtpLine || ""),
  );
  const baseline = h264.filter((codec) => /profile-level-id=42/i.test(codec.sdpFmtpLine || ""));
  const pref = baseline.length > 0 ? baseline : h264;
  if (pref.length === 0) return;
  try {
    transceiver.setCodecPreferences(pref);
  } catch {
    return;
  }
}

function preferMainH264(pc: RTCPeerConnection) {
  const transceiver = pc.getTransceivers()[0];
  const caps = RTCRtpReceiver.getCapabilities("video");
  if (!transceiver?.setCodecPreferences || !caps) return;
  const h264 = caps.codecs.filter(
    (codec) => /H264/i.test(codec.mimeType) && /packetization-mode=1/.test(codec.sdpFmtpLine || ""),
  );
  const pref: RTCRtpCodec[] = [];
  const add = (codecs: RTCRtpCodec[]) => {
    for (const codec of codecs) if (!pref.includes(codec)) pref.push(codec);
  };
  add(h264.filter((codec) => /profile-level-id=(4d|64)/i.test(codec.sdpFmtpLine || "")));
  add(h264.filter((codec) => !/42e01f/.test(codec.sdpFmtpLine || "")));
  add(h264);
  add(caps.codecs);
  try {
    transceiver.setCodecPreferences(pref);
  } catch {
    return;
  }
}

function firefoxUA() {
  return /Firefox\//i.test(navigator.userAgent);
}

function isLoopbackOrigin() {
  const host = new URL(window.location.href).hostname;
  return host === "127.0.0.1" || host === "localhost" || host === "[::1]";
}

function loopbackIce(): RTCIceServer[] {
  if (isLoopbackOrigin()) {
    return [{ urls: "stun:stun.services.mozilla.com:3478" }];
  }
  return [];
}

function waitForICE(pc: RTCPeerConnection, capMs?: number) {
  const cap = capMs ?? (firefoxUA() && isLoopbackOrigin() ? 5000 : 800);
  return new Promise<boolean>((resolve) => {
    let done = false;
    const finish = (ok: boolean) => {
      if (done) return;
      done = true;
      pc.removeEventListener("icecandidate", onCandidate);
      pc.removeEventListener("icegatheringstatechange", onGather);
      window.clearTimeout(timer);
      resolve(ok);
    };
    const onGather = () => {
      if (pc.iceGatheringState === "complete") finish(false);
    };
    const onCandidate = (event: Event) => {
      const candidate = (event as RTCPeerConnectionIceEvent).candidate?.candidate ?? "";
      if (candidate.includes("typ host")) finish(true);
    };
    const timer = window.setTimeout(() => finish(false), cap);
    pc.addEventListener("icecandidate", onCandidate);
    pc.addEventListener("icegatheringstatechange", onGather);
    if (pc.iceGatheringState === "complete") finish(false);
  });
}

async function webrtcReady(origin: string, id: string, closed: () => boolean, timeoutMs = 0) {
  const deadline = timeoutMs > 0 ? Date.now() + timeoutMs : 0;
  while (!closed()) {
    try {
      const res = await fetch(`${origin}/stream/meta/${id}`);
      if (res.ok) {
        const body = (await res.json()) as { webrtc_ready?: boolean };
        if (body.webrtc_ready) return true;
      }
    } catch {
      /* meta while the lane is still arming */
    }
    if (deadline && Date.now() >= deadline) return false;
    await new Promise((resolve) => window.setTimeout(resolve, 100));
  }
  return false;
}

async function waitRTCConnected(pc: RTCPeerConnection, closed: () => boolean, timeoutMs = 12000) {
  if (pc.iceConnectionState === "connected" || pc.iceConnectionState === "completed") return;
  await new Promise<void>((resolve, reject) => {
    const timer = window.setTimeout(() => reject(new Error("ice timeout")), timeoutMs);
    const done = () => {
      if (closed()) {
        window.clearTimeout(timer);
        reject(new Error("closed"));
        return;
      }
      const ok = pc.connectionState === "connected" || pc.iceConnectionState === "connected" || pc.iceConnectionState === "completed";
      const bad = pc.connectionState === "failed" || pc.iceConnectionState === "failed";
      if (ok) {
        window.clearTimeout(timer);
        pc.removeEventListener("connectionstatechange", done);
        pc.removeEventListener("iceconnectionstatechange", done);
        resolve();
      } else if (bad) {
        window.clearTimeout(timer);
        pc.removeEventListener("connectionstatechange", done);
        pc.removeEventListener("iceconnectionstatechange", done);
        reject(new Error("failed"));
      }
    };
    pc.addEventListener("connectionstatechange", done);
    pc.addEventListener("iceconnectionstatechange", done);
    done();
  });
}

function forcePacketMode1(sdp: string) {
  return sdp.replaceAll("packetization-mode=0", "packetization-mode=1");
}

function scrubOfferSdp(sdp: string) {
  const fixed = forcePacketMode1(sdp);
  return fixed
    .split(/\r?\n/)
    .filter((line) => {
      if (!line.startsWith("a=candidate:")) return true;
      if (/\s169\.254\./.test(line)) return false;
      if (/\s172\.(1[6-9]|2\d|3[01])\./.test(line)) return false;
      return true;
    })
  .join("\r\n");
}
