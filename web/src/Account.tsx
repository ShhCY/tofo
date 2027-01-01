import { Scan } from "./Devices";
import { QRCodeSVG } from "qrcode.react";
import { useState, useEffect } from "react";
import { api, toast } from "./api";
import { KeyRound, Users, ShieldCheck, Trash2 } from "lucide-react";
const enc = new TextEncoder();
const b64 = (buf: ArrayBuffer) =>
  btoa(String.fromCharCode(...new Uint8Array(buf)))
    .replaceAll("+", "-")
    .replaceAll("/", "_")
    .replace(/=+$/, "");
const bytes = (s: string) =>
  Uint8Array.from(atob(s.replaceAll("-", "+").replaceAll("_", "/")), (c) =>
    c.charCodeAt(0),
  );
const curve = { name: "ECDSA", namedCurve: "P-256" };
const sign = async (key: CryptoKey, text: string) =>
  b64(
    await crypto.subtle.sign(
      { name: "ECDSA", hash: "SHA-256" },
      key,
      enc.encode(text),
    ),
  );
const generate = () =>
  crypto.subtle.generateKey(curve, true, [
    "sign",
    "verify",
  ]) as Promise<CryptoKeyPair>;
const raw = async (k: CryptoKey) =>
  b64(await crypto.subtle.exportKey("raw", k));
type Vault = { v: number; salt: string; iv: string; data: string };
async function derive(pass: string, salt: string) {
  const key = await crypto.subtle.importKey(
    "raw",
    enc.encode(pass),
    "PBKDF2",
    false,
    ["deriveKey"],
  );
  return crypto.subtle.deriveKey(
    { name: "PBKDF2", hash: "SHA-256", iterations: 600000, salt: bytes(salt) },
    key,
    { name: "AES-GCM", length: 256 },
    false,
    ["encrypt", "decrypt"],
  );
}
const storage = "tofo.vault.1";
function download() {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(
    new Blob([localStorage.getItem(storage)!], { type: "application/json" }),
  );
  a.download = "Tofo.tofo-backup";
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 5000);
}
export function Login({ local }: { local: boolean }) {
  const [pass, password] = useState(""),
    [name, nick] = useState(""),
    [code, invite] = useState(""),
    [mode, set] = useState(localStorage.getItem(storage) ? "登录" : "创建账号"),
    [busy, wait] = useState(false);
  const [pair, newPair] = useState<CryptoKeyPair>(),
    [request, ask] = useState(""),
    [response, answer] = useState("");
  const [backup, file] = useState<File>();
  async function enter() {
    if (busy) return;
    wait(true);
    try {
      if (!crypto.subtle) throw Error("请使用本机入口或 HTTPS");
      const creating = mode === "创建账号";
      let vault: Vault,
        root: CryptoKey,
        account: string,
        terminal: CryptoKey,
        cert: string,
        pub: string,
        label: string;
      if (mode === "配对登录") {
        if (!pair || pass.length < 12 || !response)
          throw Error("请完成配对并设置至少 12 位本机密码");
        const auth = JSON.parse(response);
        pub = await raw(pair.publicKey);
        if (auth.pub !== pub) throw Error("终端不匹配");
        account = auth.account;
        label = auth.label;
        cert = auth.cert;
        terminal = pair.privateKey;
        const salt = b64(crypto.getRandomValues(new Uint8Array(16)).buffer),
          iv = b64(crypto.getRandomValues(new Uint8Array(12)).buffer);
        const device = await crypto.subtle.exportKey("jwk", terminal);
        vault = {
          v: 1,
          salt,
          iv,
          data: b64(
            await crypto.subtle.encrypt(
              { name: "AES-GCM", iv: bytes(iv) },
              await derive(pass, salt),
              enc.encode(JSON.stringify({ label, device, account, pub, cert })),
            ),
          ),
        };
      } else if (creating || backup) {
        let master: JsonWebKey;
        if (creating) {
          if (!name.trim() || pass.length < 12)
            throw Error("填写昵称和至少 12 位恢复密码");
          master = await crypto.subtle.exportKey(
            "jwk",
            (await generate()).privateKey,
          );
          label = name.trim();
        } else {
          if (!backup || backup.size > 16384) throw Error("请选择恢复文件");
          const b: Vault = JSON.parse(await backup.text());
          const identity = JSON.parse(
            new TextDecoder().decode(
              await crypto.subtle.decrypt(
                { name: "AES-GCM", iv: bytes(b.iv) },
                await derive(pass, b.salt),
                bytes(b.data),
              ),
            ),
          );
          master = identity.master;
          label = identity.label;
        }
        root = await crypto.subtle.importKey("jwk", master, curve, false, [
          "sign",
        ]);
        account = b64(
          Uint8Array.from([4, ...bytes(master.x!), ...bytes(master.y!)]).buffer,
        );
        const pair = await generate();
        terminal = pair.privateKey;
        pub = await raw(pair.publicKey);
        cert = await sign(root, "tofo-terminal-v1:" + pub);
        const salt = b64(crypto.getRandomValues(new Uint8Array(16)).buffer),
          iv = b64(crypto.getRandomValues(new Uint8Array(12)).buffer);
        const device = await crypto.subtle.exportKey("jwk", terminal);
        vault = {
          v: 1,
          salt,
          iv,
          data: b64(
            await crypto.subtle.encrypt(
              { name: "AES-GCM", iv: bytes(iv) },
              await derive(pass, salt),
              enc.encode(
                JSON.stringify({ label, master, device, account, pub, cert }),
              ),
            ),
          ),
        };
      } else {
        vault = JSON.parse(localStorage.getItem(storage) || "null");
        if (!vault) throw Error("请先导入恢复文件");
        const info = JSON.parse(
          new TextDecoder().decode(
            await crypto.subtle.decrypt(
              { name: "AES-GCM", iv: bytes(vault.iv) },
              await derive(pass, vault.salt),
              bytes(vault.data),
            ),
          ),
        );
        terminal = await crypto.subtle.importKey(
          "jwk",
          info.device,
          curve,
          false,
          ["sign"],
        );
        ({ account, pub, cert, label } = info);
      }
      if (
        mode !== "登录" &&
        localStorage.getItem(storage) &&
        !confirm("替换此浏览器保存的账号？请先备份原账号。")
      )
        return;
      const { Nonce, Node } = await api<{ Nonce: string; Node: string }>(
        "account-challenge",
        {},
        {},
      );
      const Proof = await sign(terminal, "tofo-login-v1:" + Node + ":" + Nonce);
      const { Targets, Until } = await api<{
        Targets: string[];
        Until: number;
      }>(
        "account-authenticate",
        {},
        {
          Nonce,
          Proof,
          Account: account,
          Name: label,
          Cert: cert,
          Terminal: pub,
          Code: code.trim(),
        },
      );
      await Promise.all(
        Targets.map(async (Member) =>
          api(
            "account-delegate",
            {},
            {
              Member,
              Cert: cert,
              Proof: await sign(
                terminal,
                "tofo-personal-v1:" + Node + ":" + Member + ":" + Until,
              ),
            },
          ).catch(toast),
        ),
      );
      localStorage.setItem(storage, JSON.stringify(vault));
      localStorage.setItem(
        storage + ".primary",
        String(
          mode === "创建账号" ||
            mode === "恢复账号" ||
            (mode === "登录" &&
              localStorage.getItem(storage + ".primary") === "true"),
        ),
      );
      if (creating) download();
      location.replace(location.pathname + "#/?page=files");
      location.reload();
    } catch (e) {
      toast(e instanceof DOMException ? "恢复密码或文件不正确" : e);
    } finally {
      wait(false);
    }
  }
  return (
    <section className="settings">
      <h2>
        <KeyRound /> {mode}
      </h2>
      {mode === "创建账号" && (
        <input
          placeholder="昵称"
          value={name}
          onChange={(e) => nick(e.target.value)}
        />
      )}
      {mode === "配对登录" && (
        <>
          <p>在可信终端的空间管理中选择「授权新终端」，再扫码接收授权结果。</p>
          <p>本终端 · {request.slice(-12)}</p>
          <Exchange value={request} receive={answer} />
          {response && <small>已收到授权结果</small>}
        </>
      )}
      {mode === "恢复账号" && (
        <input type="file" onChange={(e) => file(e.target.files?.[0])} />
      )}
      <input
        type="password"
        placeholder={
          mode === "配对登录"
            ? "本机密码（至少 12 位）"
            : "恢复密码或本机密码（至少 12 位）"
        }
        value={pass}
        onChange={(e) => password(e.target.value)}
      />
      {!local && (
        <input
          placeholder="首次加入请填写邀请码"
          value={code}
          onChange={(e) => invite(e.target.value)}
        />
      )}
      {mode === "创建账号" && (
        <small>
          {local
            ? "首次创建将绑定本机管理账号，并关闭旧口令和旧配对的文件访问。"
            : ""}
          仅在可信节点使用。请保存恢复文件与密码。
        </small>
      )}
      <button className="primary" disabled={busy} onClick={enter}>
        {busy ? "正在验证…" : mode}
      </button>
      <div>
        {["创建账号", "登录", "恢复账号", "配对登录"]
          .filter((x) => x !== mode)
          .map((x) => (
            <button
              key={x}
              onClick={() => {
                if (x === "配对登录") {
                  answer("");
                  generate()
                    .then(async (pair) => {
                      newPair(pair);
                      ask("tofo1:" + (await raw(pair.publicKey)));
                    })
                    .catch(toast);
                }
                file(undefined);
                set(x);
              }}
            >
              {x}
            </button>
          ))}
      </div>
    </section>
  );
}
type Member = { Name: string; Grants: Record<string, string> };
type Room = {
  Source: string;
  ValidUntil: number;
  Links: Record<string, boolean> | null;
  Name: string;
  Members: Record<string, Member>;
  Requests: Record<string, string>;
  Invite: string;
  Until: number;
  Paused: boolean;
};
type Profile = {
  Node: string;
  Peers: Record<string, { Name: string }>;
  Me: { Account: string; Terminal: string; Space: string; Name: string };
  Admin: boolean;
  Rooms: Record<string, Room>;
  Terminals: string[];
  Resources: { Name: string; ID: string; ReadOnly: boolean }[];
};
export function Spaces() {
  const [p, set] = useState<Profile>(),
    [name, edit] = useState("");
  async function refresh() {
    set(await api<Profile>("account-profile"));
  }
  useEffect(() => {
    refresh().catch(toast);
  }, []);
  async function act(op: string, data: Record<string, string> = {}) {
    try {
      await api("account-" + op, {}, data);
      if (op === "switch") location.reload();
      else await refresh();
    } catch (e) {
      toast(e);
    }
  }
  if (!p) return null;
  return (
    <section className="settings">
      <h2>
        <Users /> {p.Me.Name}
      </h2>
      <small>账号 · {p.Me.Account.slice(-12)}</small>
      <Issue me={p.Me} />
      <div>
        {localStorage.getItem(storage + ".primary") === "true" && (
          <button onClick={download}>备份账号</button>
        )}
        <button onClick={() => refresh().catch(toast)}>刷新</button>
      </div>
      {p.Admin && (
        <div>
          <input
            placeholder="空间名称"
            value={name}
            onChange={(e) => edit(e.target.value)}
          />
          <button
            onClick={() => act("create", { Name: name }).then(() => edit(""))}
          >
            创建空间
          </button>
        </div>
      )}
      {p.Admin && (
        <button
          onClick={() => {
            const Code = prompt("粘贴已配对节点提供的空间编号");
            if (Code) act("import", { Code: Code.trim() });
          }}
        >
          加入已有空间
        </button>
      )}
      {!Object.keys(p.Rooms).length && <p>等待管理员批准，请稍后刷新。</p>}
      {Object.entries(p.Rooms).map(([Space, s]) => (
        <article key={Space}>
          <div>
            <strong>{s.Name}</strong>
            <button
              disabled={Space === p.Me.Space}
              onClick={() => act("switch", { Space })}
            >
              {Space === p.Me.Space ? "当前空间" : "切换"}
            </button>
          </div>
          {p.Admin && Space !== "personal" && (
            <>
              <div>
                <button onClick={() => act("pause", { Space })}>
                  {s.Paused ? "恢复共享" : "暂停共享"}
                </button>
                {!s.Source && (
                  <button onClick={() => act("invite-member", { Space })}>
                    邀请成员
                  </button>
                )}
              </div>
              {s.Source ? (
                <div>
                  <button
                    onClick={() => act("import", { Code: s.Source + Space })}
                  >
                    同步成员
                  </button>
                  <button
                    onClick={() =>
                      confirm("退出空间将清除本机资源授权，保留原文件。") &&
                      act("leave", { Space })
                    }
                  >
                    本机退出空间
                  </button>
                </div>
              ) : (
                Object.entries(p.Peers).map(([Member, x]) => (
                  <div key={Member}>
                    {x.Name}
                    {s.Links?.[Member] ? (
                      <button
                        onClick={() =>
                          navigator.clipboard
                            .writeText(p.Node + Space)
                            .then(() => toast("已复制空间编号"))
                            .catch(toast)
                        }
                      >
                        复制空间编号
                      </button>
                    ) : (
                      <button
                        onClick={() =>
                          confirm("向该节点开放成员名单？对方还需确认加入。") &&
                          act("link", { Space, Member })
                        }
                      >
                        允许节点加入
                      </button>
                    )}
                  </div>
                ))
              )}
              <div>
                <small>
                  {s.Source ? "已同步成员 · 本机独立授权" : "成员与资源权限"}
                </small>
              </div>
              {s.Invite && s.Until > Date.now() / 1000 && (
                <button
                  onClick={() =>
                    navigator.clipboard
                      .writeText(s.Invite)
                      .then(() => toast("已复制一次性邀请码"))
                      .catch(toast)
                  }
                >
                  复制邀请码 · 10 分钟内有效
                </button>
              )}
              {Object.entries(s.Requests || {}).map(([Member, n]) => (
                <div key={Member}>
                  {n} · {Member.slice(-8)}
                  <button
                    onClick={() => act("approve-member", { Space, Member })}
                  >
                    批准
                  </button>
                  <button
                    onClick={() => act("reject-member", { Space, Member })}
                  >
                    拒绝
                  </button>
                </div>
              ))}
              {Object.entries(s.Members)

                .map(([Member, m]) => (
                  <article key={Member}>
                    <div>
                      {m.Name} · {Member.slice(-8)}
                      {!s.Source && Member !== p.Me.Account && (
                        <button
                          onClick={() =>
                            confirm("移除成员并撤销资源授权？") &&
                            act("remove-member", { Member, Space })
                          }
                        >
                          <Trash2 />
                        </button>
                      )}
                    </div>
                    {p.Resources.map((r) => (
                      <div key={r.ID}>
                        {r.Name}
                        <select
                          value={m.Grants[r.ID] || ""}
                          onChange={(e) =>
                            act("authorize", {
                              Space,
                              Member,
                              Resource: r.ID,
                              Mode: e.target.value,
                            })
                          }
                        >
                          <option value="">无权限</option>
                          <option value="read">只读</option>
                          {!r.ReadOnly && <option value="write">读写</option>}
                        </select>
                      </div>
                    ))}
                  </article>
                ))}
            </>
          )}
        </article>
      ))}
      <h3>
        <ShieldCheck /> 登录终端
      </h3>
      {p.Terminals.map((Terminal) => (
        <div key={Terminal}>
          {Terminal.slice(-12)}
          {Terminal === p.Me.Terminal ? (
            "本终端"
          ) : (
            <button
              onClick={() =>
                confirm("撤销该终端在此节点的登录？") &&
                act("revoke", { Terminal })
              }
            >
              撤销
            </button>
          )}
        </div>
      ))}
    </section>
  );
}

function Exchange({
  value,
  receive,
}: {
  value: string;
  receive?: (s: string) => void;
}) {
  const [camera, on] = useState(false);
  return (
    <>
      {value && (
        <>
          <QRCodeSVG value={value} marginSize={4} size={196} />
          <input
            readOnly
            value={value}
            onClick={(e) => e.currentTarget.select()}
          />
          <button
            onClick={() =>
              navigator.clipboard
                .writeText(value)
                .then(() => toast("已复制"))
                .catch(toast)
            }
          >
            复制配对信息
          </button>
        </>
      )}
      {receive && (
        <div>
          <button onClick={() => on(!camera)}>
            {camera ? "取消扫码" : "扫码"}
          </button>
          <button
            onClick={() => {
              const s = prompt("粘贴配对信息");
              if (s) receive(s.trim());
            }}
          >
            粘贴配对信息
          </button>
        </div>
      )}
      {receive && camera && (
        <Scan
          finish={(x) => {
            on(false);
            if (x) receive(x);
          }}
        />
      )}
    </>
  );
}
function Issue({ me }: { me: Profile["Me"] }) {
  const [request, ask] = useState(""),
    [response, show] = useState(""),
    [pass, pw] = useState("");
  async function issue() {
    const v: Vault = JSON.parse(localStorage.getItem(storage) || "null");
    const id = JSON.parse(
      new TextDecoder().decode(
        await crypto.subtle.decrypt(
          { name: "AES-GCM", iv: bytes(v.iv) },
          await derive(pass, v.salt),
          bytes(v.data),
        ),
      ),
    );
    pw("");
    if (!id.master || id.account !== me.Account)
      throw Error("需要账号创建端或恢复端");
    const pub = request.slice(6);
    if (!request.startsWith("tofo1:") || pub.length !== 87)
      throw Error("配对信息无效");
    await crypto.subtle.importKey("raw", bytes(pub), curve, false, ["verify"]);
    if (
      !confirm(
        "仅授权自己的终端。请核对新终端标识 " +
          pub.slice(-12) +
          "，授权后该终端可使用你的账号。",
      )
    )
      return;
    const root = await crypto.subtle.importKey("jwk", id.master, curve, false, [
      "sign",
    ]);
    const cert = await sign(root, "tofo-terminal-v1:" + pub);
    show(JSON.stringify({ cert, account: id.account, pub, label: id.label }));
  }
  return (
    <details>
      <summary>授权新终端</summary>
      {response ? (
        <>
          <p>在新终端扫描或粘贴授权结果</p>
          <Exchange value={response} />
          <button
            onClick={() => {
              show("");
              ask("");
            }}
          >
            完成
          </button>
        </>
      ) : (
        <>
          <p>请扫描新终端上的配对请求。</p>
          <Exchange value="" receive={ask} />
          {request && (
            <>
              <p>新终端 · {request.slice(-12)}</p>
              <input
                type="password"
                placeholder="确认恢复密码"
                value={pass}
                onChange={(e) => pw(e.target.value)}
              />
              <button
                onClick={() =>
                  issue().catch(() =>
                    toast("请检查配对请求、恢复密码和当前账号"),
                  )
                }
              >
                签发授权
              </button>
            </>
          )}
        </>
      )}
    </details>
  );
}
