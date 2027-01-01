import { useState } from "react";
import { api, toast, url } from "./api";
import { QRCodeSVG } from "qrcode.react";

export const ticket = location.hash.startsWith("#send=")
  ? location.hash.slice(6)
  : "";
export function Receive() {
  const [link, set] = useState("");
  return (
    <div className="settings">
      <button
        onClick={() => api<string>("receive", {}, {}).then(set).catch(toast)}
      >
        {link ? "重新生成收件码" : "临时快传 · 生成收件码"}
      </button>
      {link && (
        <>
          <QRCodeSVG value={link} size={170} marginSize={4} />
          <small>5 分钟内可投递一个文件，无法浏览资源。新码会替换旧码。</small>
          <button
            onClick={() =>
              navigator.clipboard
                .writeText(link)
                .then(() => toast("链接已复制"))
                .catch(toast)
            }
          >
            复制链接
          </button>
        </>
      )}
    </div>
  );
}
export function Deposit() {
  const [status, set] = useState("");
  async function upload(f: File) {
    if (f.size > 1024 ** 3) {
      toast("单个文件不能超过 1 GiB");
      return;
    }
    set("发送中…");
    try {
      const r = await fetch(url("deposit", { path: f.name }), {
        method: "POST",
        headers: { "X-Tofo": "1", "X-Tofo-Deposit": ticket },
        body: f,
        credentials: "omit",
      });
      set(r.ok ? "已发送到快传区" : "发送失败，请重新生成收件码");
    } catch {
      set("连接中断，请重新生成收件码");
    }
  }
  return (
    <section className="settings">
      <h2>临时快传</h2>
      {status || (
        <>
          <p>选择一个文件发送至对方的快传区，最大 1 GiB。</p>
          <input
            type="file"
            onChange={(e) => {
              const f = e.target.files?.[0];
              if (f) upload(f);
            }}
          />
        </>
      )}
    </section>
  );
}
