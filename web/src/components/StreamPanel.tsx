import { JsonTerminal } from "@/components/JsonTerminal";
import { LiveView } from "@/LiveView";

export type SlidePane = {
  key: string;
  mediaURL: string;
  outputType: 6 | 7;
  active: boolean;
  baselineWebRTC?: boolean;
  hlsFallback?: boolean;
};

type StreamPanelProps = {
  origin: string;
  mediaURL: string;
  panes: SlidePane[];
  playerURL: string;
  liveError: string;
  outputs: unknown;
  showPtzTerminal?: boolean;
  slide?: { label: string; onPrev: () => void; onNext: () => void };
};

export function StreamPanel({
  origin,
  mediaURL,
  panes,
  playerURL,
  liveError,
  outputs,
  showPtzTerminal = false,
  slide,
}: StreamPanelProps) {
  return (
    <div className="stream-panel" aria-label="پخش زنده">
      <p className="prose stream-link">
        <a href={mediaURL}>{mediaURL}</a>
      </p>
      <div className="stream-video">
        {playerURL
          ? panes
              .filter((pane) => pane.active)
              .map((pane) => (
                <div key={pane.key} className="slide-pane on">
                  <LiveView
                    origin={origin}
                    mediaURL={pane.mediaURL}
                    outputType={pane.outputType}
                    baselineWebRTC={pane.baselineWebRTC}
                    hlsFallback={pane.hlsFallback}
                  />
                </div>
              ))
          : null}
        {slide ? (
          <>
            <button type="button" className="slide-nav prev" onClick={slide.onPrev} aria-label="دوربین قبلی">
              ‹
            </button>
            <button type="button" className="slide-nav next" onClick={slide.onNext} aria-label="دوربین بعدی">
              ›
            </button>
            <span className="slide-label">{slide.label}</span>
          </>
        ) : null}
      </div>
      {liveError ? <p className="err">{liveError}</p> : null}
      {showPtzTerminal ? (
        <JsonTerminal
          title="outputs · ptz"
          hint="ptz:ack"
          value={outputs}
          placeholder="{ move joystick — ack appears here }"
        />
      ) : null}
    </div>
  );
}