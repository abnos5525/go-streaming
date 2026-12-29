export const ptzDemoCamera =
  import.meta.env.VITE_PTZ_RTSP?.trim() || "rtsp://admin:admin@127.0.0.1:8554/stream";

export function isPtzDemoSource(source: string) {
  return source.trim() === ptzDemoCamera;
}
