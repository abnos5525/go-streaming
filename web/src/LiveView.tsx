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
}: {
  origin: string;
  mediaURL: string;
  outputType: 6 | 7;
  baselineWebRTC?: boolean;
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
    arm();
    if (outputType === 6) {
      if (Hls.isSupported()) {
        const player = new Hls(hlsLiveConfig());
        hlsRef.current = player;
        player.loadSource(mediaURL);
        player.attachMedia(video);
        player.on(Hls.Events.MANIFEST_PARSED, arm);
        player.on(Hls.Events.ERROR, (_, data) => onHlsFatal(player, video, data));
        const wake = window.setInterval(() => {
          if (!video.paused) return;
          arm();
        }, 2000);
        return () => {
          hlsRef.current = null;
          window.clearInterval(wake);
          player.destroy();
        };
      }
      video.src = mediaURL;
      arm();
      return;
    }

    let closed = false;
    let pc: RTCPeerConnection | null = null;
    let retryMs = 400;
    const sleep = (ms: number) => new Promise((resolve) => window.setTimeout(resolve, ms));
    const wake = window.setInterval(() => {
      if (closed || !video.paused) return;
      arm();
    }, 2000);
    void (async () => {
      while (!closed) {
        if (!(await webrtcReady(origin, id, () => closed))) return;
        pc?.close();
        const viewers = await fetch(`${origin}/webrtc/${id}/viewers`, { method: "POST" });
        if (closed) return;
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
          try {
            await pc.setLocalDescription(offered);
          } catch {
            await pc.setLocalDescription(raw);
          }
          await waitForICE(pc);
          if (closed || !pc.localDescription) return;
          const offerURL = slot.offer.startsWith("http") ? slot.offer : `${origin}${slot.offer}`;
          const sdp = scrubOfferSdp(pc.localDescription.sdp);
          const answer = await fetch(offerURL, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ sdp, type: pc.localDescription.type }),
          });
          if (!answer.ok || closed) {
            await sleep(400);
            continue;
          }
          await pc.setRemoteDescription(await answer.json());
          arm();
          await waitRTCConnected(pc, () => closed);
          if (closed) return;
          try {
            await watchRtcPlayback(pc, video, () => closed);
          } catch {
            resetRtcMedia(video, pc, false);
            pc = null;
          }
        } catch {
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
      pc?.close();
    };
  }, [id, mediaURL, origin, outputType, baselineWebRTC]);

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

function waitForICE(pc: RTCPeerConnection) {
  const cap = firefoxUA() && isLoopbackOrigin() ? 5000 : 800;
  return Promise.race([
    new Promise<void>((resolve) => {
      if (pc.iceGatheringState === "complete") return resolve();
      const done = () => {
        if (pc.iceGatheringState === "complete") {
          pc.removeEventListener("icegatheringstatechange", done);
          resolve();
        }
      };
      pc.addEventListener("icegatheringstatechange", done);
    }),
    new Promise<void>((resolve) => {
      const hit = (event: Event) => {
        const candidate = (event as RTCPeerConnectionIceEvent).candidate?.candidate ?? "";
        const host = candidate.includes("typ host");
        const usable = host && (firefoxUA() || !candidate.includes(".local"));
        if (usable) {
          pc.removeEventListener("icecandidate", hit);
          resolve();
        }
      };
      pc.addEventListener("icecandidate", hit);
    }),
    new Promise<void>((resolve) => window.setTimeout(resolve, cap)),
  ]);
}

async function webrtcReady(origin: string, id: string, closed: () => boolean) {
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
    await new Promise((resolve) => window.setTimeout(resolve, 250));
  }
  return false;
}

async function waitRTCConnected(pc: RTCPeerConnection, closed: () => boolean) {
  if (pc.iceConnectionState === "connected" || pc.iceConnectionState === "completed") return;
  await new Promise<void>((resolve, reject) => {
    const timer = window.setTimeout(() => reject(new Error("ice timeout")), 12000);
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
  const keepMdns = firefoxUA() && isLoopbackOrigin();
  return fixed
    .split(/\r?\n/)
    .filter((line) => {
      if (!line.startsWith("a=candidate:")) return true;
      if (!keepMdns && line.includes(".local")) return false;
      if (/\s169\.254\./.test(line)) return false;
      if (/\s172\.(1[6-9]|2\d|3[01])\./.test(line)) return false;
      return true;
    })
  .join("\r\n");
}
