import type { HlsConfig } from "hls.js";

/**
 * LL-HLS tuning: stable edge (no playback-rate / sync-count chase).
 * Tighter values caused visible ticks when combined with startLoad recovery.
 */
export function hlsLiveConfig(): Partial<HlsConfig> {
  return {
    lowLatencyMode: true,
    enableWorker: false,
    backBufferLength: 4,
    liveBackBufferLength: 1,
    liveSyncDuration: 0.6,
    liveMaxLatencyDuration: 2.5,
    maxBufferLength: 8,
  };
}

/** Serialize for /play inline script — keep in sync with hlsLiveConfig(). */
export function hlsLiveConfigLiteral(): string {
  return "lowLatencyMode:true,enableWorker:false,backBufferLength:4,liveBackBufferLength:1,liveSyncDuration:0.6,liveMaxLatencyDuration:2.5,maxBufferLength:8";
}