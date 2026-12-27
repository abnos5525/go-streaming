import type Hls from "hls.js";

/** After fatal MSE/network errors only — do not poll currentTime (LL parts pause the clock). */
export function recoverHlsFatal(player: Hls, video: HTMLVideoElement) {
  try {
    player.recoverMediaError();
  } catch {
    /* best effort */
  }
  try {
    const edge = player.liveSyncPosition;
    if (edge != null && Number.isFinite(edge)) {
      player.startLoad(Math.max(0, edge - 0.15));
    } else {
      player.startLoad();
    }
  } catch {
    try {
      player.startLoad();
    } catch {
      /* ignore */
    }
  }
  video.muted = true;
  void video.play().catch(() => undefined);
}

export function onHlsFatal(player: Hls, video: HTMLVideoElement, data: { fatal?: boolean; type?: string }) {
  if (!data.fatal) return;
  if (data.type === "mediaError" || data.type === "networkError") {
    recoverHlsFatal(player, video);
    return;
  }
  try {
    player.destroy();
  } catch {
    /* ignore */
  }
  location.reload();
}

export function resumeHlsPane(video: HTMLVideoElement) {
  video.muted = true;
  void video.play().catch(() => undefined);
}

export type ICEGuard = { dispose: () => void };

/** Treat long ICE disconnected like failed — common with VPN. */
export function watchIceFlap(pc: RTCPeerConnection, onFlap: () => void, disconnectedMs = 5000): ICEGuard {
  let discAt = 0;
  const bump = () => {
    if (pc.iceConnectionState === "disconnected") {
      if (!discAt) discAt = Date.now();
      else if (Date.now() - discAt >= disconnectedMs) onFlap();
      return;
    }
    discAt = 0;
    if (pc.iceConnectionState === "failed" || pc.connectionState === "failed" || pc.connectionState === "closed") {
      onFlap();
    }
  };
  pc.addEventListener("iceconnectionstatechange", bump);
  pc.addEventListener("connectionstatechange", bump);
  return {
    dispose: () => {
      pc.removeEventListener("iceconnectionstatechange", bump);
      pc.removeEventListener("connectionstatechange", bump);
    },
  };
}

export function resetRtcMedia(video: HTMLVideoElement, pc: RTCPeerConnection | null, clearPicture = true) {
  if (clearPicture) video.srcObject = null;
  try {
    pc?.close();
  } catch {
    /* ignore */
  }
}

function inboundVideoBytes(stats: RTCStatsReport): number {
  let bytes = 0;
  stats.forEach((r) => {
    if (r.type === "inbound-rtp" && "kind" in r && r.kind === "video") {
      bytes = r.bytesReceived ?? 0;
    }
  });
  return bytes;
}

/** Match embedded /play rtcPage stall thresholds (bytes + clock, not LL-HLS). */
export function watchRtcPlayback(
  pc: RTCPeerConnection,
  video: HTMLVideoElement,
  closed: () => boolean,
  blackMs = 15000,
): Promise<void> {
  return new Promise((_live, reject) => {
    let lastBytes = 0;
    let byteStall = 0;
    let lastT = video.currentTime;
    let ctStall = 0;
    const fail = (why: string) => {
      cleanup();
      reject(new Error(why));
    };
    const cleanup = () => {
      window.clearTimeout(black);
      window.clearInterval(statsTimer);
      window.clearInterval(ctTimer);
      ice.dispose();
    };
    const ice = watchIceFlap(pc, () => fail("lost"));
    const black = window.setTimeout(() => {
      if (video.videoWidth === 0) fail("no video");
    }, blackMs);
    const statsTimer = window.setInterval(() => {
      if (closed() || video.videoWidth === 0) return;
      void pc.getStats().then((stats) => {
        if (closed()) return;
        const bytes = inboundVideoBytes(stats);
        if (bytes <= lastBytes) {
          if (++byteStall >= 3) fail("stall");
        } else {
          byteStall = 0;
          lastBytes = bytes;
        }
      });
    }, 350);
    const ctTimer = window.setInterval(() => {
      if (closed() || video.videoWidth === 0) return;
      if (video.currentTime === lastT) {
        if (++ctStall >= 8) fail("frozen");
      } else {
        ctStall = 0;
      }
      lastT = video.currentTime;
    }, 400);
    const onResize = () => {
      if (video.videoWidth > 0) {
        window.clearTimeout(black);
        video.removeEventListener("resize", onResize);
      }
    };
    video.addEventListener("resize", onResize);
    if (video.videoWidth > 0) onResize();
  });
}