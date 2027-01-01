import { useEffect, useRef, useState } from "react";
import { Clapperboard, Download } from "lucide-react";
import { api, link, type Item } from "./api";
import { Button } from "./components/ui/button";

function clock(seconds: number) {
  const n = Math.floor(seconds);
  const pad = (v: number) => String(v).padStart(2, "0");
  return (
    (n >= 3600 ? Math.floor(n / 3600) + ":" : "") +
    pad(Math.floor(n / 60) % 60) +
    ":" +
    pad(n % 60)
  );
}
type Meta = { Duration: number; Codec: string; Poster: string };
// Leave browser connections available for navigation, video and health probes.
let active = 0;
const waiting: (() => void)[] = [];
async function loadPoster(x: Item, signal: AbortSignal) {
  if (active >= 2) await new Promise<void>((resolve) => waiting.push(resolve));
  else active++;
  try {
    if (signal.aborted) return;
    return await api<Meta>(
      "poster",
      { node: x.node, path: x.Path },
      undefined,
      signal,
    );
  } finally {
    const next = waiting.shift();
    if (next) next();
    else active--;
  }
}
export function VideoPoster({ x }: { x: Item }) {
  const span = useRef<HTMLSpanElement>(null);
  const [data, update] = useState<Meta>();
  useEffect(() => {
    update(undefined);
    const controller = new AbortController();
    const watch = new IntersectionObserver(
      ([entry]) => {
        if (!entry.isIntersecting) return;
        watch.disconnect();
        loadPoster(x, controller.signal)
          .then((v) => {
            if (!controller.signal.aborted) update(v);
          })
          .catch(() => {});
      },
      { rootMargin: "80px" },
    );
    watch.observe(span.current!);
    return () => {
      controller.abort();
      watch.disconnect();
    };
  }, [x.node, x.Path, x.Time]);
  return (
    <span className="film" ref={span}>
      {data?.Poster ? (
        <img alt="视频缩略图" src={"data:image/jpeg;base64," + data.Poster} />
      ) : (
        <Clapperboard />
      )}
      {!!data?.Duration && <time>{clock(data.Duration)}</time>}
    </span>
  );
}

export function VideoPlayer({ x }: { x: Item }) {
  const hold = useRef(0),
    rate = useRef<number | null>(null);
  function release() {
    window.clearTimeout(hold.current);
    if (video.current && rate.current !== null)
      video.current.playbackRate = rate.current;
    rate.current = null;
  }
  useEffect(() => () => window.clearTimeout(hold.current), []);
  const video = useRef<HTMLVideoElement>(null);
  const [compat, mode] = useState(false),
    [error, message] = useState(""),
    [loading, wait] = useState(false);
  const resume = useRef(0);
  const [retry, refresh] = useState(0);
  function choose(value: boolean, automatic = false) {
    if (value === compat) {
      if (!error) return;
      refresh((i) => i + 1);
    }
    resume.current = automatic ? 0 : video.current?.currentTime || 0;
    message("");
    wait(value);
    mode(value);
  }
  useEffect(() => {
    const v = video.current!;
    let disposed = false,
      destroy: (() => void) | undefined;
    let frames = false;
    if (!compat && v.requestVideoFrameCallback)
      v.requestVideoFrameCallback(() => {
        frames = true;
      });
    const check = () => {
      if (
        !compat &&
        !v.paused &&
        !v.seeking &&
        v.currentTime > 1 &&
        (!v.videoWidth ||
          ("requestVideoFrameCallback" in v &&
            !frames &&
            v.currentTime > 2.5 &&
            v.getVideoPlaybackQuality().totalVideoFrames === 0))
      )
        choose(true, true);
    };
    const timer = window.setInterval(check, 500);
    async function play() {
      if (!compat) {
        v.src = link(x);
        return;
      }
      const { default: Hls } = await import("hls.js");
      if (disposed) return;
      const src = link(x, "compat");
      if (Hls.isSupported()) {
        const player = new Hls({
          enableWorker: false,
          maxBufferLength: 16,
          maxMaxBufferLength: 28,
          backBufferLength: 16,
          startPosition: resume.current,
          fragLoadingTimeOut: 60000,
        });
        destroy = () => player.destroy();
        player.on(Hls.Events.ERROR, (_, event) => {
          if (event.fatal && !disposed) {
            message(
              event.response?.code === 501
                ? "请在 Windows 客户端的工作区打开手机视频，使用电脑转码。"
                : "兼容播放失败，请检查来源节点和 Windows 版 media 目录。",
            );
            wait(false);
          }
        });
        player.loadSource(src);
        player.attachMedia(v);
      } else if (v.canPlayType("application/vnd.apple.mpegurl")) v.src = src;
      else throw Error();
    }
    play().catch(() => {
      if (!disposed) {
        message("当前浏览器不支持兼容播放。");
        wait(false);
      }
    });
    return () => {
      disposed = true;
      clearInterval(timer);
      destroy?.();
      v.removeAttribute("src");
      v.load();
    };
  }, [compat, retry]);
  return (
    <div className="videoStage">
      <div className="playModes">
        <button aria-pressed={!compat} onClick={() => choose(false)}>
          原画
        </button>
        <button aria-pressed={compat} onClick={() => choose(true)}>
          兼容播放
        </button>
      </div>
      <video
        ref={video}
        onPointerDown={(e) => {
          const v = e.currentTarget,
            b = v.getBoundingClientRect(),
            f = (e.clientX - b.left) / b.width;
          if (v.paused || e.clientY > b.bottom - 66 || (f > 0.28 && f < 0.72))
            return;
          release();
          hold.current = window.setTimeout(() => {
            rate.current = v.playbackRate;
            v.playbackRate = 2;
          }, 420);
        }}
        onPointerUp={release}
        onPointerCancel={release}
        onPointerLeave={release}
        onPause={release}
        onTimeUpdate={(e) => {
          const v = e.currentTarget;
          if (!compat && Math.floor(v.currentTime) % 5 === 0)
            localStorage.setItem(
              "play:" + x.node + x.Path,
              String(v.currentTime),
            );
        }}
        onEnded={() => localStorage.removeItem("play:" + x.node + x.Path)}
        key={String(compat) + retry}
        controls
        playsInline
        autoPlay
        hidden={!!error}
        onLoadedMetadata={(e) => {
          if (!compat && !resume.current) {
            const at = Number(localStorage.getItem("play:" + x.node + x.Path));
            if (at > 5 && at < e.currentTarget.duration - 5)
              e.currentTarget.currentTime = at;
          }
          if (!compat && resume.current)
            e.currentTarget.currentTime = resume.current;
        }}
        onCanPlay={() => wait(false)}
        onError={(e) => {
          if (!e.currentTarget.getAttribute("src")) return;
          if (!compat) choose(true, true);
          else {
            message("无法解码。请尝试从 Windows 客户端开始来去。");
            wait(false);
          }
        }}
      />
      {loading && !error && <span className="waiting">正在准备兼容播放…</span>}
      {error && (
        <div className="text-center p-4">
          <p className="mb-3">{error}</p>
          <Button asChild>
            <a href={link(x, "file", "1")}>
              <Download />
              下载原片
            </a>
          </Button>
        </div>
      )}
    </div>
  );
}
