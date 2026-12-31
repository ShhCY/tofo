import { useState, useRef, useEffect } from "react";
import { QRCodeSVG } from "qrcode.react";
import {
  Copy,
  ScanLine,
  Link2,
  Monitor,
  Smartphone,
  Pencil,
} from "lucide-react";
import { api, toast, size, type Info, type Peer, type State } from "./api";
import { Button } from "./components/ui/button";

function Permission({
  value,
  change,
}: {
  value: string;
  change: (s: string) => void;
}) {
  return (
    <select
      aria-label="本机授予对方"
      value={value}
      onChange={(e) => change(e.target.value)}
    >
      <option value="write">目录读写 + 快传</option>
      <option value="read">目录只读 + 快传</option>
      <option value="quick">仅快传</option>
    </select>
  );
}
function Scan({ finish }: { finish: (s: string) => void }) {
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
        toast("摄像头不可用，请粘贴邀请");
        finish("");
      });
    return () => {
      end = true;
      stop?.();
    };
  }, []);
  return <video muted playsInline ref={video} className="w-full max-h-48" />;
}
export function Devices({
  s,
  info,
  refresh,
}: {
  s: State;
  info: Record<string, Info | null>;
  refresh: () => void;
}) {
  const [addr, address] = useState(s.URLs[0]),
    [invite, show] = useState(""),
    [value, input] = useState(""),
    [access, choose] = useState("write"),
    [scan, camera] = useState(false),
    [qr, display] = useState(false);
  async function send(
    op: string,
    data: Record<string, string>,
    message = "已保存",
  ) {
    try {
      const r = await api<string>(op, {}, data);
      if (op === "invite") {
        show(r);
        return;
      }
      if (op === "pair") input("");
      toast(message);
      refresh();
    } catch (e) {
      toast(e);
    }
  }
  function row(p: Peer, pending = false) {
    const self = p.ID === s.Me.ID,
      i = info[p.ID],
      ID = p.ID;
    return (
      <div className="pair" key={ID}>
        <div className="inline-flex items-center gap-3">
          {p.Mobile ? <Smartphone /> : <Monitor />}
          <div>
            <b>{p.Name}</b> ·{" "}
            {pending
              ? "请求配对"
              : self
                ? "本机"
                : i
                  ? "在线"
                  : i === null
                    ? "离线或未授权"
                    : "连接中"}
            <small>
              {p.Addr}　指纹 {ID.slice(0, 12)}
            </small>
            {i && (
              <small>
                {i.Shared
                  ? i.Alias +
                    " · " +
                    (i.Writable ? "可读写" : "只读") +
                    " · 可用 " +
                    size(i.Capacity[0]) +
                    " / " +
                    size(i.Capacity[1])
                  : "仅快传"}
              </small>
            )}
          </div>
        </div>
        {!self && s.Owner && (
          <div className="flex gap-2 flex-wrap items-center">
            {pending ? (
              <Button
                size="sm"
                onClick={() => send("approve", { ID, Access: access })}
              >
                按下方权限通过
              </Button>
            ) : (
              <>
                <Permission
                  value={p.Access}
                  change={(Access) => send("permission", { Access, ID })}
                />
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    const Value = prompt("对方新的 HTTPS 地址", p.Addr);
                    if (Value) send("address", { ID, Value });
                  }}
                >
                  改地址
                </Button>
              </>
            )}
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                if (confirm("终止本机与这台设备的授权？其他设备需分别撤销。"))
                  send("remove", { ID });
              }}
            >
              移除
            </Button>
          </div>
        )}
      </div>
    );
  }
  return (
    <div className="devices">
      {s.Owner && (
        <div className="flex items-center gap-2">
          <h2>{s.Group}</h2>
          <Button
            title="设置本机组名"
            size="icon"
            variant="ghost"
            onClick={() => {
              const Value = prompt("本机设备组名称", s.Group);
              if (Value) send("group", { Value });
            }}
          >
            <Pencil />
          </Button>
        </div>
      )}
      {row(s.Me)}
      {Object.values(s.Peers).map((p) => row(p))}
      {s.Owner && (
        <>
          <p className="hint">
            权限菜单决定对方能访问本机的哪些内容。设备需要两两配对。更换网络后请重启服务并更新地址，连接失败时检查防火墙和热点隔离。
          </p>
          {Object.values(s.Pending).map((p) => row(p.Peer, true))}
          <div className="my-5 flex items-center gap-3 flex-wrap">
            配对时授予对方 <Permission value={access} change={choose} />
          </div>
          <div className="grid md:grid-cols-2 gap-4">
            <article>
              <h2>邀请设备</h2>
              <p>选择对方可达的本机地址。邀请仅限一次，5 分钟内有效。</p>
              <select
                className="w-full"
                value={addr}
                onChange={(e) => {
                  address(e.target.value);
                  show("");
                }}
              >
                {s.URLs.map((a) => (
                  <option key={a}>{a}</option>
                ))}
              </select>
              <Button onClick={() => send("invite", { Addr: addr })}>
                <Link2 />
                {invite ? "重新生成" : "生成邀请"}
              </Button>
              {invite && (
                <>
                  <QRCodeSVG value={invite} size={188} />
                  <input
                    readOnly
                    value={invite}
                    onFocus={(e) => e.target.select()}
                  />
                  <Button
                    variant="outline"
                    onClick={() =>
                      navigator.clipboard
                        .writeText(invite)
                        .then(() => toast("已复制邀请"))
                        .catch(() => toast("请手动复制"))
                    }
                  >
                    <Copy />
                    复制邀请
                  </Button>
                </>
              )}
            </article>
            <article>
              <h2>加入设备</h2>
              <p>
                扫描另一台设备的邀请，核对指纹后发起配对。请让对方在本页确认。
              </p>
              <textarea
                placeholder="粘贴完整的邀请链接"
                value={value}
                onChange={(e) => input(e.target.value)}
              />
              {scan && (
                <Scan
                  finish={(v) => {
                    input(v);
                    camera(false);
                  }}
                />
              )}
              <Button variant="outline" onClick={() => camera(!scan)}>
                <ScanLine />
                {scan ? "取消扫码" : "扫描邀请"}
              </Button>
              <Button
                disabled={!value.trim()}
                onClick={() => {
                  if (
                    confirm(
                      "确认对方指纹 " +
                        value.split("#pair=")[1]?.slice(0, 12) +
                        " 并授予所选权限？",
                    )
                  )
                    send(
                      "pair",
                      { Value: value, Addr: addr, Access: access },
                      "已发送，请在对方设备确认",
                    );
                }}
              >
                发起配对
              </Button>
            </article>
          </div>
          <details className="py-5">
            <summary>其他浏览器只读访问</summary>
            <p className="hint">
              仅向可信用户提供口令。此口令可读本机所有共享内容，重启后更换。登录前核对自签证书的
              SHA-256 指纹。
            </p>
            <code className="break-all">{s.Me.ID}</code>
            <div className="flex items-center gap-3 flex-wrap my-4">
              {addr}
              <Button variant="outline" onClick={() => display(!qr)}>
                {qr ? "隐藏" : "显示入口和口令"}
              </Button>
            </div>
            {qr && (
              <>
                <QRCodeSVG value={addr} />
                <p className="mt-3">{s.Guest}</p>
              </>
            )}
          </details>
        </>
      )}
    </div>
  );
}
