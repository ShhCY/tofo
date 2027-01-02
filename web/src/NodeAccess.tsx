import { useState, useEffect } from "react";
import { ArrowUpRight, Monitor, Wifi, QrCode, Plus } from "lucide-react";
import { api } from "./api";
import { Scan } from "./Devices";

export type Shortcut = { url: string; name: string };
// Addresses are never fetched by the Go service. Discard arbitrary links,
// embedded credentials and query strings (especially bootstrap tokens).
export function endpoint(raw: string) {
  const value = raw
    .trim()
    .replace(/^https:\/\//i, "")
    .replace(/\/$/, "");
  const match = /^(\d{1,3}(?:\.\d{1,3}){3})(?::([0-9]{1,5}))?$/.exec(value);
  if (!match) return "";
  const parts = match[1].split(".").map(Number);
  const [a, b] = parts,
    port = Number(match[2] || 8443);
  if (
    !port ||
    port > 65535 ||
    parts.some((x) => x > 255) ||
    !(
      a === 10 ||
      (a === 192 && b === 168) ||
      (a === 172 && b >= 16 && b <= 31) ||
      (a === 169 && b === 254) ||
      (a === 100 && b >= 64 && b <= 127)
    )
  )
    return "";
  return new URL("https://" + parts.join(".") + ":" + port).origin;
}
export function readLinks(key: string): Shortcut[] {
  try {
    return JSON.parse(localStorage.getItem(key) || "[]").filter(
      (x: Shortcut) =>
        x.url && endpoint(x.url) === x.url && typeof x.name === "string",
    );
  } catch {
    return [];
  }
}
export function AddNode({
  save,
  known,
}: {
  save: (x: Shortcut) => void;
  known: string[];
}) {
  const [addr, input] = useState(""),
    [alias, rename] = useState(""),
    [scan, camera] = useState(false);
  const [list, found] = useState<string[]>([]),
    [failed, fail] = useState(false);
  useEffect(() => {
    const c = new AbortController();
    let reading = false;
    async function refresh() {
      if (reading) return;
      reading = true;
      try {
        const items = await api<string[]>("nearby", {}, undefined, c.signal);
        if (!c.signal.aborted) {
          found(items.filter((x) => x && endpoint(x) === x));
          fail(false);
        }
      } catch {
        if (!c.signal.aborted) fail(true);
      } finally {
        reading = false;
      }
    }
    refresh();
    const id = setInterval(refresh, 3500);
    return () => {
      clearInterval(id);
      c.abort();
    };
  }, []);
  const available = list.filter((x) => !known.includes(x));
  const url = endpoint(addr);
  const duplicate = !!url && known.includes(url);
  return (
    <form
      className="connectNode"
      onSubmit={(e) => {
        e.preventDefault();
        if (!url || duplicate) return;
        save({ url, name: alias.trim() || new URL(url).host });
      }}
    >
      <h2>添加节点</h2>
      <p>保存快捷入口后，在目标节点的网页请求访问。无需创建账号或空间。</p>
      <h3>
        <Wifi size={17} />
        附近的节点
      </h3>
      {available.map((x) => (
        <button
          type="button"
          className="nearRow"
          key={x}
          onClick={() => input(x)}
        >
          <Monitor size={18} />
          {new URL(x).host}
          <span>选择</span>
        </button>
      ))}
      {!available.length && (
        <small>
          {failed
            ? "附近节点暂不可用，请手动输入。"
            : "未发现新节点。请确认连接同一局域网，并在目标客户端开启网络发现。"}
        </small>
      )}
      <label>
        节点地址
        <div className="addressRow">
          <input
            autoFocus
            value={addr}
            placeholder="192.168.1.8:8443"
            onChange={(e) => input(e.target.value)}
          />
          <button
            type="button"
            aria-label="扫描地址二维码"
            onClick={() => camera(!scan)}
          >
            <QrCode />
          </button>
        </div>
      </label>
      {scan && (
        <Scan
          finish={(x) => {
            camera(false);
            if (x) input(x);
          }}
        />
      )}
      {addr && !url && (
        <small role="alert">
          请输入局域网 IPv4 地址，可带 HTTPS 端口，请勿粘贴账号关联链接。
        </small>
      )}
      {duplicate && <small role="alert">此地址已在节点列表中。</small>}
      <label>
        备注名称（可选）
        <input
          maxLength={40}
          value={alias}
          onChange={(e) => rename(e.target.value)}
          placeholder="例如 一加 15"
        />
      </label>
      <small>
        仅在此浏览器保存地址。请核对目标客户端显示的地址和证书指纹。关联同一账号的节点会自动同步授权资源。
      </small>
      <button className="primary" disabled={!url || duplicate}>
        <Plus size={17} />
        添加并打开
        <ArrowUpRight size={15} />
      </button>
    </form>
  );
}
