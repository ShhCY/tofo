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
    p: "device" | "files" | "photo" | "media" | "docs" | "devices" | "quick",
    id?: string,
    path?: string,
  ) => void;
};
async function edit(
  op: string,
  data: Record<string, string>,
  refresh: () => void,
) {
  try {
    await api(op, {}, data);
    refresh();
    return true;
  } catch (e) {
    toast(e);
    return false;
  }
}
function Address({
  s,
  value,
  change,
}: {
  s: State;
  value: string;
  change: (addr: string) => void;
}) {
  return (
    <select
      aria-label="本机局域网地址"
      className="w-full"
      value={value}
      onChange={(e) => change(e.target.value)}
    >
      {s.URLs.map((url) => (
        <option key={url}>{url}</option>
      ))}
    </select>
  );
}
function copy(value: string) {
  navigator.clipboard
    .writeText(value)
    .then(() => toast("已复制"))
    .catch(() => toast("请选中后手动复制"));
}
export function AddDevice({
  s,
  refresh,
  close,
}: {
  s: State;
  refresh: () => void;
  close: () => void;
}) {
  const [join, mode] = useState(false),
    [addr, address] = useState(s.URLs[0]),
    [invite, show] = useState(""),
    [value, input] = useState(""),
    [access, choose] = useState("write"),
    [scan, camera] = useState(false),
    [busy, wait] = useState(false);
  const pending = Object.values(s.Pending);
  useEffect(() => {
    if (invite && pending.length) {
      close();
      toast("收到配对请求，请在节点管理中确认");
    }
  }, [pending.length]);
  useEffect(() => {
    address(s.URLs[0]);
    show("");
  }, [s.URLs.join()]);
  async function submit() {
    if (
      join &&
      !confirm(
        "确认对方指纹 " +
          value.split("#pair=")[1]?.slice(0, 12) +
          " 并授予所选权限？",
      )
    )
      return;
    wait(true);
    try {
      if (join) {
        await api(
          "pair",
          {},
          { Value: value.trim(), Addr: addr, Access: access },
        );
        refresh();
        close();
        toast("已发送，请在另一个节点确认");
      } else show(await api<string>("invite", {}, { Addr: addr }));
    } catch (e) {
      toast(e);
    } finally {
      wait(false);
    }
  }
  return (
    <>
      <h2>添加节点</h2>
      <div className="seg">
        <button
          aria-pressed={!join}
          onClick={() => {
            mode(false);
            camera(false);
          }}
        >
          <QrCode />
          发出邀请
        </button>
        <button aria-pressed={join} onClick={() => mode(true)}>
          <ScanLine />
          接受邀请
        </button>
      </div>
      {join ? (
        <>
          <Button variant="outline" onClick={() => camera(!scan)}>
            <ScanLine />
            {scan ? "停止扫码" : "扫描对方二维码"}
          </Button>
          {scan && (
            <Scan
              finish={(v) => {
                input(v);
                camera(false);
              }}
            />
          )}
          <textarea
            aria-label="邀请链接"
            placeholder="或粘贴完整的邀请链接"
            value={value}
            onChange={(e) => input(e.target.value)}
          />
          <label>
            允许对方访问本机
            <Permission value={access} change={choose} />
          </label>
          <Button disabled={busy || !value.trim()} onClick={submit}>
            {busy ? "正在连接…" : "发起配对"}
          </Button>
        </>
      ) : (
        <>
          <p className="hint">
            在另一个节点点「＋ → 接受邀请」，扫码或粘贴链接。
          </p>
          <Address
            s={s}
            value={addr}
            change={(v) => {
              address(v);
              show("");
            }}
          />
          {invite && (
            <>
              <QRCodeSVG className="mx-auto" value={invite} size={188} />
              <small className="text-center">5 分钟内有效，仅可使用一次</small>
              <div className="flex gap-2">
                <input
                  readOnly
                  value={invite}
                  onFocus={(e) => e.target.select()}
                />
                <Button title="复制邀请" onClick={() => copy(invite)}>
                  <Copy />
                  复制
                </Button>
              </div>
            </>
          )}
          <Button
            variant={invite ? "ghost" : "default"}
            disabled={busy}
            onClick={submit}
          >
            {invite ? "重新生成" : "生成邀请"}
          </Button>
        </>
      )}
    </>
  );
}
function Request({ peer, refresh }: { peer: Peer; refresh: () => void }) {
  const [access, choose] = useState("write");
  return (
    <div className="request">
      <div>
        <b>{peer.Name} 请求配对</b>
        <small>核对指纹 {peer.ID.slice(0, 12)}</small>
      </div>
      <label>
        允许访问本机 <Permission value={access} change={choose} />
      </label>
      <div className="flex gap-1">
        <Button
          size="sm"
          variant="ghost"
          onClick={() => edit("reject", { ID: peer.ID }, refresh)}
        >
          拒绝
        </Button>
        <Button
          size="sm"
          onClick={() =>
            edit("approve", { ID: peer.ID, Access: access }, refresh)
          }
        >
          同意
        </Button>
      </div>
    </div>
  );
}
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
function Visitor({ s }: { s: State }) {
  const [addr, address] = useState(s.URLs[0]);
  return (
    <details className="visitor">
      <summary>
        <Globe />
        浏览器只读访问
        <ChevronDown />
      </summary>
      <div className="flex flex-wrap items-center gap-6 py-4">
        <QRCodeSVG size={140} value={addr} />
        <div className="space-y-2 min-w-0 flex-1">
          <Address s={s} value={addr} change={address} />
          <p>
            {s.Guest ? (
              <>
                访问口令　<b>{s.Guest}</b>
              </>
            ) : (
              "已启用账号访问"
            )}
          </p>
          {s.Guest && (
            <small>可读取本机所有共享文件和快传。重启服务后口令更新。</small>
          )}
          <small className="break-all">证书指纹　{s.Me.ID}</small>
        </div>
      </div>
    </details>
  );
}
export function Devices({
  s,
  info,
  refresh,
  go,
  add,
}: DeviceProps & { add: () => void }) {
  return (
    <div className="devices">
      {Object.values(s.Pending).map((r) => (
        <Request key={r.Peer.ID} peer={r.Peer} refresh={refresh} />
      ))}
      <details><summary>旧版节点连接</summary><div className="flex items-center gap-2 mb-4">
        <h2 className="truncate">{s.Group}</h2>
        <Button
          title="修改组名"
          size="icon"
          variant="ghost"
          onClick={() => {
            const Value = prompt("本机节点组名称", s.Group);
            if (Value) edit("group", { Value }, refresh);
          }}
        >
          <Pencil />
        </Button>
        <div className="flex-1" />
        <Button onClick={add}>
          <Plus />
          添加节点
        </Button>
      </div>
      </details><div className="peerLine legend">
        <span>节点</span>
        <span>我能访问</span>
        <span>允许对方访问本机</span>
      </div>
      {[s.Me, ...Object.values(s.Peers)].map((p) => {
        const id = p.ID,
          self = id === s.Me.ID,
          i = info[id];
        return (
          <div key={id} className="peerLine">
            <button className="min-w-0" onClick={() => go("device", id)}>
              <Identity peer={p} i={i} self={self} />
            </button>
            <span>
              <small className="onlyPhone">我能访问</small>
              {!i
                ? "—"
                : i.Shared
                  ? i.Mounts?.length
                    ? i.Mounts.length + " 个资源"
                    : i.Writable
                      ? "目录读写 + 快传"
                      : "目录只读 + 快传"
                  : "仅快传"}
            </span>
            <span>
              {self ? (
                "—"
              ) : (
                <>
                  <small className="onlyPhone">允许对方访问本机</small>
                  <Permission
                    value={p.Access}
                    change={(Access) =>
                      edit("permission", { ID: id, Access }, refresh)
                    }
                  />
                </>
              )}
            </span>
            <button
              title={"查看" + p.Name}
              className="detailArrow"
              onClick={() => go("device", id)}
            >
              <ChevronRight />
            </button>
          </div>
        );
      })}
      <Visitor key={s.URLs.join()} s={s} />
    </div>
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
          <Button variant="outline" onClick={() => go("quick", id)}>
            查看快传
          </Button>
          <p className="hint mt-3">
            {self ? "要资源，请在本机客户端选择文件夹。" : "对方仅开放了快传。"}
          </p>
        </div>
      ) : (
        <p className="hint my-5">
          {i === null ? "请检查节点是否在线。换网后可更新地址。" : "正在连接…"}
        </p>
      )}
      {!self && s.Owner && (
        <div className="setting">
          允许对方访问本机
          <Permission
            value={p.Access}
            change={(Access) => edit("permission", { ID: id, Access }, refresh)}
          />
        </div>
      )}
      {s.Owner && (
        <div className="setting">
          局域网地址
          <span className="break-all">
            {self ? s.URLs[0] : p.Addr}
            {!self && (
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  const Value = prompt("节点的新 HTTPS 地址", p.Addr);
                  if (Value) edit("address", { ID: id, Value }, refresh);
                }}
              >
                修改
              </Button>
            )}
          </span>
        </div>
      )}
      <div className="setting">
        节点指纹<code>{p.ID.slice(0, 12)}</code>
      </div>
      {self && s.Owner && <Visitor key={s.URLs.join()} s={s} />}
      {!self && s.Owner && (
        <Button
          className="mt-6 text-red-700"
          variant="outline"
          onClick={async () => {
            if (
              confirm(
                "解除本机与「" + p.Name + "」的配对？其他节点需分别撤销。",
              ) &&
              (await edit("remove", { ID: id }, refresh))
            )
              go("devices");
          }}
        >
          解除配对
        </Button>
      )}
    </div>
  );
}
