import { useState, useRef, useEffect } from "react";
import { QRCodeSVG } from "qrcode.react";
import {
  Copy,
  ScanLine,
  Folder,
  Images,
  Clapperboard,
  FileText,
  ChevronRight,
  QrCode,
  Plus,
  Globe,
  ChevronDown,
  Monitor,
  Smartphone,
  Pencil,
} from "lucide-react";
import { api, toast, size, type Info, type Peer, type State } from "./api";
import { Button } from "./components/ui/button";

export function Scan({ finish }: { finish: (s: string) => void }) {
  const video = useRef<HTMLVideoElement>(null);
  useEffect(() => {
    let end = false,
      stop: (() => void) | undefined;
    import("@zxing/browser")
      .then(async ({ BrowserQRCodeReader }) => {
        if (end) return;
        const camera = await new BrowserQRCodeReader().decodeFromVideoDevice(
          undefined,
          video.current!,
          (r) => {
            if (r && !end) finish(r.getText());
          },
        );
        stop = () => camera.stop();
        if (end) stop();
      })
      .catch(() => {
        toast("摄像头不可用，请手动输入");
        finish("");
      });
    return () => {
      end = true;
      stop?.();
    };
  }, []);
  return <video muted playsInline ref={video} className="w-full max-h-48" />;
}
type DeviceProps = {
  s: State;
  info: Record<string, Info | null>;
  refresh: () => void;
  go: (
    p: "device" | "files" | "photo" | "media" | "docs" | "quick",
    id?: string,
    path?: string,
  ) => void;
};
function Identity({
  peer,
  i,
  self,
}: {
  peer: Peer;
  i: Info | null;
  self: boolean;
}) {
  return (
    <span className="identity">
      <span className="hardware">
        {peer.Mobile ? <Smartphone /> : <Monitor />}
      </span>
      <span className="min-w-0">
        <b className="block truncate">{peer.Name}</b>
        <small>
          {self ? "本机 · " : ""}
          {i ? "在线" : i === null ? "离线或未授权" : "连接中"}
          {!self && " · " + peer.ID.slice(0, 8)}
        </small>
      </span>
    </span>
  );
}
export function Overview({
  s,
  info,
  go,
  refresh,
  id,
}: DeviceProps & { id: string }) {
  const self = id === s.Me.ID,
    p = self ? s.Me : s.Peers[id],
    i = info[id];
  if (!p) return <p>节点已移除</p>;
  const [free, total] = i?.Capacity || [0, 0];
  return (
    <div className="overview">
      <Identity peer={p} i={i} self={self} />
      {i?.Shared ? (
        <>
          <div className="flex items-center justify-between gap-2 mt-8">
            <h2>
              {i.Mounts?.length
                ? i.Mounts.length + " 个资源"
                : i.Alias + " · " + (i.Writable ? "可读写" : "只读")}
            </h2>
            <Button onClick={() => go("files", id)}>
              浏览文件
              <ChevronRight />
            </Button>
          </div>
          {i.Mounts?.map((m) => (
            <button
              className="mountRow"
              key={m.Alias}
              onClick={() => go("files", id, m.Alias)}
            >
              <Folder />
              <span className="min-w-0 flex-1">
                <b className="block truncate">{m.Alias}</b>
                <small>
                  {m.Writable ? "可读写" : "只读"} ·{" "}
                  {m.Indexed ? "参与索引" : "未索引"}
                </small>
              </span>
              <small>可用 {size(m.Capacity[0])}</small>
              <ChevronRight />
            </button>
          ))}
          {total > 0 && (
            <>
              <progress value={total - free} max={total} />
              <small>
                可用 {size(free)}，共 {size(total)}
              </small>
            </>
          )}
          <div className="shortcuts">
            {(
              [
                ["files", "文件", Folder],
                ["photo", "相册", Images],
                ["media", "影音", Clapperboard],
                ["docs", "文档", FileText],
              ] as const
            ).map(([key, label, Icon]) => (
              <button key={key} onClick={() => go(key, id)}>
                <Icon />
                {label}
              </button>
            ))}
          </div>
        </>
      ) : i ? (
        <div className="my-6">
          {(s.Quick || s.Personal) && (
            <Button variant="outline" onClick={() => go("quick", id)}>
              查看快传
            </Button>
          )}
          <p className="hint mt-3">当前节点暂无可用共享资源。</p>
        </div>
      ) : (
        <p className="hint my-5">
          {i === null ? "请检查节点是否在线。换网后可更新地址。" : "正在连接…"}
        </p>
      )}
    </div>
  );
}
