import { VideoPlayer } from "./Video";
import { useEffect, useRef, useState } from "react";
import {
  ChevronLeft,
  ChevronRight,
  Download,
  Maximize,
  ZoomIn,
  ZoomOut,
  X,
  RotateCcw,
} from "lucide-react";
import Markdown from "react-markdown";
import gfm from "remark-gfm";
import worker from "pdfjs-dist/build/pdf.worker.min.mjs?url";
import { kind, link, type Item } from "./api";
import { Button } from "./components/ui/button";

function Reader({ x, fail }: { x: Item; fail: () => void }) {
  const [text, setText] = useState<string>(),
    [source, sourceSet] = useState(false),
    [page, setPage] = useState(1),
    [count, total] = useState(0);
  const canvas = useRef<HTMLCanvasElement>(null);
  const [pdf, setPdf] = useState<import("pdfjs-dist").PDFDocumentProxy>();
  useEffect(() => {
    let closed = false;
    let done: undefined | (() => void);
    const ctrl = new AbortController();
    async function read() {
      if (x.Size > (kind(x) === "pdf" ? 100 : 5) * 1024 * 1024) throw Error();
      const res = await fetch(link(x), { signal: ctrl.signal });
      if (!res.ok) throw Error();
      if (kind(x) === "pdf") {
        const lib = await import("pdfjs-dist");
        lib.GlobalWorkerOptions.workerSrc = worker;
        const data = await res.arrayBuffer();
        if (closed) return;
        const job = lib.getDocument({ data, isEvalSupported: false });
        done = () => {
          void job.destroy();
        };
        const doc = await job.promise;
        if (!closed) {
          total(doc.numPages);
          setPdf(doc);
        }
      } else setText(await res.text());
    }
    read().catch(() => {
      if (!closed) fail();
    });
    return () => {
      closed = true;
      ctrl.abort();
      done?.();
    };
  }, []);
  useEffect(() => {
    if (!pdf) return;
    let closed = false,
      task: import("pdfjs-dist").RenderTask | undefined;
    pdf
      .getPage(page)
      .then((p) => {
        const el = canvas.current;
        if (!el || closed) return;
        const v = p.getViewport({ scale: 1 });
        const viewport = p.getViewport({
          scale: Math.min(2, 3000 / Math.max(v.width, v.height)),
        });
        el.width = viewport.width;
        el.height = viewport.height;
        task = p.render({ canvas: el, viewport });
        return task.promise;
      })
      .catch(() => {
        if (!closed) fail();
      });
    return () => {
      closed = true;
      task?.cancel();
    };
  }, [pdf, page]);
  if (kind(x) === "pdf")
    return (
      <div className="reader">
        <div className="pager">
          <button disabled={page === 1} onClick={() => setPage(page - 1)}>
            上一页
          </button>
          {count ? page + " / " + count : "读取中"}
          <button disabled={page >= count} onClick={() => setPage(page + 1)}>
            下一页
          </button>
        </div>
        <canvas ref={canvas} className="max-w-full mx-auto" />
      </div>
    );
  function image(src: string) {
    if (
      !src ||
      src.startsWith("/") ||
      src.includes(":") ||
      x.Path.startsWith("@/")
    )
      return;
    const parts = x.Path.split("/").slice(0, -1);
    try {
      for (const s of decodeURIComponent(src).split("/")) {
        if (s === "..") {
          if (!parts.pop()) return;
        } else if (s && s !== ".") parts.push(s);
      }
    } catch {
      return;
    }
    const img = { ...x, Name: parts.at(-1) || "", Path: parts.join("/") };
    if (kind(img) === "photo") return link(img);
  }
  return (
    <article className="reader">
      {kind(x) === "md" && (
        <Button
          variant="outline"
          size="sm"
          className="float-right"
          onClick={() => sourceSet(!source)}
        >
          {source ? "渲染" : "源码"}
        </Button>
      )}
      {text === undefined ? (
        "读取中…"
      ) : kind(x) === "md" && !source ? (
        <Markdown
          skipHtml
          remarkPlugins={[gfm]}
          components={{
            img: ({ src, alt }) => (
              <img src={image(String(src || ""))} alt={alt} />
            ),
            a: ({ href, children }) => (
              <a
                href={/^https?:/.test(href || "") ? href : undefined}
                rel="noreferrer"
                target="_blank"
              >
                {children}
              </a>
            ),
          }}
        >
          {text}
        </Markdown>
      ) : (
        <pre>{text}</pre>
      )}
    </article>
  );
}
export default function Preview({
  scope,
  x,
  close,
  step,
}: {
  x: Item;
  close: () => void;
  step: (dir: number) => void;
  scope: string;
}) {
  const k = kind(x),
    [failed, fail] = useState(k === "file"),
    [z, zoom] = useState(1),
    [pos, move] = useState([0, 0]);
  const box = useRef<HTMLDivElement>(null);
  const points = useRef(new Map<number, number[]>()),
    start = useRef(0);
  const clamp = (v: number) => {
    zoom(Math.max(1, Math.min(6, v)));
    if (v <= 1) move([0, 0]);
  };
  const dist = () => {
    const [a, b] = [...points.current.values()];
    return Math.hypot(a[0] - b[0], a[1] - b[1]);
  };
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape") close();
      if (k === "photo" && ["ArrowLeft", "ArrowRight"].includes(e.key))
        step(e.key === "ArrowLeft" ? -1 : 1);
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  });
  const error = () => fail(true);
  return (
    <div className="viewer" ref={box} role="dialog" aria-label="预览">
      <header>
        <b className="truncate flex-1">{x.Name}</b>
        <a href={link(x, "file", "1")} title="下载">
          <Download />
        </a>
        <button
          title="全屏"
          onClick={() =>
            document.fullscreenElement
              ? document.exitFullscreen()
              : box.current?.requestFullscreen?.()
          }
        >
          <Maximize />
        </button>
        <button title="关闭" onClick={close}>
          <X />
        </button>
      </header>
      <section>
        {failed ? (
          <div className="text-center">
            <p className="mb-4">
              {k === "file"
                ? "此格式暂不支持预览"
                : "无法预览，请检查文件大小、格式或来源节点"}
            </p>
            <Button asChild>
              <a href={link(x, "file", "1")}>下载原文件</a>
            </Button>
          </div>
        ) : k === "photo" ? (
          <>
            <div
              className="lightbox"
              onWheel={(e) => clamp(z - e.deltaY / 400)}
              onDoubleClick={() => clamp(z === 1 ? 2 : 1)}
              onPointerDown={(e) => {
                e.currentTarget.setPointerCapture(e.pointerId);
                points.current.set(e.pointerId, [e.clientX, e.clientY]);
                start.current = e.clientX;
              }}
              onPointerMove={(e) => {
                const m = points.current,
                  p = m.get(e.pointerId);
                if (!p) return;
                const d = m.size === 2 ? dist() : 0;
                m.set(e.pointerId, [e.clientX, e.clientY]);
                if (d) clamp((z * dist()) / d);
                else if (z > 1)
                  move(([a, b]) => [
                    a + e.clientX - p[0],
                    b + e.clientY - p[1],
                  ]);
              }}
              onPointerUp={(e) => {
                const m = points.current;
                if (
                  z === 1 &&
                  m.size === 1 &&
                  start.current &&
                  Math.abs(e.clientX - start.current) > 70
                )
                  step(e.clientX > start.current ? -1 : 1);
                else if (
                  z === 1 &&
                  m.size === 1 &&
                  Math.abs(e.clientX - start.current) < 6
                ) {
                  const b = e.currentTarget.getBoundingClientRect(),
                    f = (e.clientX - b.left) / b.width;
                  if (f < 0.23 || f > 0.77) step(f < 0.23 ? -1 : 1);
                }
                start.current = 0;
                m.delete(e.pointerId);
              }}
              onPointerCancel={() => points.current.clear()}
            >
              <img
                draggable={false}
                alt={x.Name}
                src={link(x)}
                onError={error}
                style={{
                  transform:
                    "translate(" +
                    pos[0] +
                    "px," +
                    pos[1] +
                    "px) scale(" +
                    z +
                    ")",
                }}
              />
            </div>
            <div className="tools">
              <button title="上一张" onClick={() => step(-1)}>
                <ChevronLeft />
              </button>
              <button title="缩小" onClick={() => clamp(z - 0.5)}>
                <ZoomOut />
              </button>
              {Math.round(z * 100)}%
              <button title="放大" onClick={() => clamp(z + 0.5)}>
                <ZoomIn />
              </button>
              <button title="重置" onClick={() => clamp(1)}>
                <RotateCcw />
              </button>
              <button title="下一张" onClick={() => step(1)}>
                <ChevronRight />
              </button>
            </div>
          </>
        ) : k === "video" ? (
          <VideoPlayer x={x} scope={scope} />
        ) : k === "audio" ? (
          <audio controls autoPlay onError={error} src={link(x)} />
        ) : (
          <Reader x={x} fail={error} />
        )}
      </section>
    </div>
  );
}
