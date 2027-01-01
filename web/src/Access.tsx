import { useState, useEffect } from "react";
import { api, toast } from "./api";
type Request = { ID: string; Code: string; Name: string };
type Status = {
  Pending: Request[];
  Active: Record<string, { Name: string; Modes: Record<string, string> }>;
  Resources: Record<string, string>;
  Migration: boolean;
  Spaces: Record<string, { Name: string; Paused: boolean }>;
};
function Approval({
  x,
  resources,
  act,
}: {
  x: Request;
  resources: Record<string, string>;
  act: (op: string, data: Record<string, string>) => void;
}) {
  const [selected, pick] = useState<string[]>([]),
    [write, set] = useState(false),
    [remember, keep] = useState(false);
  return (
    <article className="stack">
      <strong className="digits">{x.Code}</strong>
      <small>{x.Name}</small>
      {Object.entries(resources).map(([id, name]) => (
        <label key={id}>
          <input
            type="checkbox"
            checked={selected.includes(id)}
            onChange={(e) =>
              pick(
                e.target.checked
                  ? [...selected, id]
                  : selected.filter((i) => i !== id),
              )
            }
          />{" "}
          {name}
        </label>
      ))}
      <label>
        <input
          type="checkbox"
          checked={write}
          onChange={(e) => set(e.target.checked)}
        />{" "}
        允许读写（受资源上限限制）
      </label>
      <label>
        <input
          type="checkbox"
          checked={remember}
          onChange={(e) => keep(e.target.checked)}
        />{" "}
        信任此浏览器 30 天
      </label>
      <div>
        <button onClick={() => act("reject", { ID: x.ID })}>拒绝</button>
        <button
          className="primary"
          disabled={!selected.length}
          onClick={() =>
            act("approve", {
              ID: x.ID,
              Mode: write ? "write" : "read",
              Remember: remember ? "yes" : "no",
              Resources: selected.join(","),
            })
          }
        >
          允许访问
        </button>
      </div>
    </article>
  );
}
export function Access({ spaces }: { spaces: boolean }) {
  const [data, set] = useState<Status>();
  function refresh() {
    api<Status>("door-list", {}, {}).then(set).catch(toast);
  }
  function act(op: string, p: Record<string, string>) {
    api("door-" + op, {}, p)
      .then(refresh)
      .catch(toast);
  }
  useEffect(() => {
    refresh();
    const t = setInterval(refresh, 2500);
    return () => clearInterval(t);
  }, []);
  if (!data) return null;
  return (
    <section className="settings">
      <h2>{spaces ? "所属空间" : "当前访问"}</h2>
      {data.Migration && (
        <article>
          <h3>确认升级</h3>
          <p>
            已备份旧配置。保留资源和账号，旧配对与目录授权不再生效，请重新授权。
          </p>
          {Object.values(data.Resources).map((label) => (
            <p key={label}>{label}</p>
          ))}
          <button onClick={() => act("migrate", {})}>确认保留上述资源</button>
        </article>
      )}
      {spaces ? (
        <>
          {!Object.keys(data.Spaces).length && <p>尚未关联共享空间</p>}
          {Object.entries(data.Spaces).map(([ID, x]) => (
            <article key={ID}>
              {x.Name}
              <button onClick={() => act("space", { ID })}>
                {x.Paused ? "恢复" : "暂停"}
              </button>
              <button
                onClick={() =>
                  confirm("撤回本节点的资源并清除本空间授权？") &&
                  act("space", { ID, Mode: "leave" })
                }
              >
                本机退出空间
              </button>
            </article>
          ))}
        </>
      ) : (
        <>
          {!data.Pending.length && (
            <p>电脑打开局域网地址并点击「请求访问」后，在这里核对数字。</p>
          )}
          {data.Pending.map((x) => (
            <Approval key={x.ID} x={x} resources={data.Resources} act={act} />
          ))}
          {Object.entries(data.Active).map(([ID, x]) => (
            <article key={ID}>
              <small>{x.Name}</small>
              {Object.entries(x.Modes).map(([k, v]) => (
                <p key={k}>
                  {data.Resources[k]} · {v === "write" ? "读写" : "只读"}
                </p>
              ))}
              <button onClick={() => act("disconnect", { ID })}>
                断开连接
              </button>
            </article>
          ))}
        </>
      )}
    </section>
  );
}
