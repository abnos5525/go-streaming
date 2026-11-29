export const ptzDemoCamera = "rtsp://admin:admin@127.0.0.1:8554/stream";

export function isPtzDemoSource(source: string) {
  return source.trim() === ptzDemoCamera;
}