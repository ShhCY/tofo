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

type Stored = { name: string; primary: boolean; vault: Vault };
const key = "tofo.accounts.2";
function saved(): Record<string, Stored> {
  const items = JSON.parse(localStorage.getItem(key) || "{}");
  const legacy = localStorage.getItem("tofo.vault.1");
  if (legacy)
    items.legacy = {
      name: "原账号",
      primary: localStorage.getItem("tofo.vault.1.primary") === "true",
      vault: JSON.parse(legacy),
    };
  return items;
}
function save(items: Record<string, Stored>) {
  localStorage.setItem(key, JSON.stringify(items));
  if (!items.legacy) {
    localStorage.removeItem("tofo.vault.1");
    localStorage.removeItem("tofo.vault.1.primary");
  }
}
function download(item: Stored) {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(
    new Blob([JSON.stringify(item.vault)], { type: "application/json" }),
  );
  a.download = item.name + ".tofo";
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 5000);
}
const inviteCode = () =>
  location.hash.startsWith("#join=")
    ? location.hash.split(".").pop() || ""
    : "";
let session:
  | { account: string; pub: string; terminal: CryptoKey; cert: string }
  | undefined;
export function forgetSession() {
  session = undefined;
}
const delegated = new Set<string>();
export async function refreshRoutes() {
  const signer = session;
  if (!signer) return;
  const p = await api<Profile>("account-profile");
  if (p.Me.Terminal !== signer.pub) {
    session = undefined;
    return;
  }
  for (const [Space, targets] of Object.entries(p.Targets))
    for (const Member of targets) {
      const suffix =
        Space === "personal"
          ? ""
          : ":" + Space + ":" + p.Rooms[Space].Epoch[p.Me.Account];
      const msg =
        "tofo-personal-v1:" + p.Node + ":" + Member + ":" + p.Me.Until + suffix;
      if (delegated.has(msg)) continue;
      await api(
        "account-delegate",
        {},
        {
          Space,
          Member,
          Cert: signer.cert,
          Proof: await sign(signer.terminal, msg),
        },
      );
      delegated.add(msg);
    }
}
export let bindToken = location.hash.match(/^#bind=([a-f0-9]{40})$/)?.[1] || "";
if (bindToken) history.replaceState(null, "", location.pathname);
export function Login({ local }: { local: boolean }) {
  const [items, list] = useState(saved),
    [selected, select] = useState(""),
    [remember, keep] = useState(true),
    [bind, attach] = useState(local),
    [bound, setBound] = useState(false),
    [confirmPass, confirmPassword] = useState("");
  const [pass, password] = useState(""),
    [name, nick] = useState(""),
    [code, invite] = useState(inviteCode),
    [busy, wait] = useState(false),
    [mode, set] = useState(
      Object.keys(items).length
        ? "选择账号"
        : local || code
          ? "创建账号"
          : "访问节点",
    );
  const [pair, newPair] = useState<CryptoKeyPair>(),
    [request, ask] = useState(""),
    [response, answer] = useState(""),
    [backup, file] = useState<File>();
  const [preview, previewSet] = useState<Preview>();
  useEffect(() => {
    previewSet(undefined);
    if (code.trim().length === 40)
      api<Preview>("account-preview", {}, { Code: code.trim() })
        .then(previewSet)
        .catch(toast);
  }, [code]);
  useEffect(() => {
    if (mode !== "授权登录") return;
    let stop = false,
      t = 0;
    async function begin() {
      const keys = await generate(),
        pub = await raw(keys.publicKey);
      const req = await api<{ Code: string; Secret: string; Target: string }>(
        "enroll-new",
        {},
        { Pub: pub },
      );
      if (stop) return;
      newPair(keys);
      ask(req.Code);
      async function poll() {
        if (stop) return;
        try {
          const signed = await api<string>(
            "enroll-poll",
            {},
            { Code: req.Code, Secret: req.Secret },
          );
          if (!stop) {
            if (signed) answer(signed);
            else t = window.setTimeout(poll, 1300);
          }
        } catch (e) {
          if (!stop) {
            ask("");
            toast(e);
          }
        }
      }
      await poll();
    }
    begin().catch(toast);
    return () => {
      stop = true;
      clearTimeout(t);
    };
  }, [mode]);
  function change(x: string, id = "") {
    select(id);
    password("");
    confirmPassword("");
    file(undefined);
    answer("");
    ask("");
    set(x);
  }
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
      if (mode === "授权登录") {
        if (!pair || pass.length < 12 || !response)
          throw Error("请完成授权并设置至少 12 位本机密码");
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
          if (pass !== confirmPass) throw Error("两次密码不一致");
          if (!name.trim() || pass.length < 12)
            throw Error("填写昵称和至少 12 位账号密码");
          master = await crypto.subtle.exportKey(
            "jwk",
            (await generate()).privateKey,
          );
          label = name.trim();
        } else {
          if (!backup || backup.size > 16384) throw Error("请选择账号凭证");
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
        vault = items[selected]?.vault;
        if (!vault) throw Error("请先导入账号凭证");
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

      const { Nonce, Node } = await api<{ Nonce: string; Node: string }>(
        "account-challenge",
        {},
        {},
      );
      const Proof = await sign(terminal, "tofo-login-v1:" + Node + ":" + Nonce);
      const item = {
        name: label,
        primary: creating || !!backup || !!items[selected]?.primary,
        vault,
      };
      if (code && !preview) throw Error("请核对邀请");
      if (creating) download(item);
      await api(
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
          Bind: local && bind ? bindToken : "no",
          Signature:
            local && bind ? await sign(terminal, "tofo-node-v2:" + Node) : "",
        },
      );
      bindToken = "";
      if (remember) {
        const next = { ...items };
        if (selected === "legacy") delete next.legacy;
        if (!next[account]?.primary || item.primary) next[account] = item;
        try {
          save(next);
        } catch {
          toast("登录成功，浏览器未能保存账号");
        }
      }
      session = { account, pub, terminal, cert };
      delegated.clear();
      await refreshRoutes().catch(toast);
      location.hash = "/?page=" + (code ? "spaces" : "home");
      window.dispatchEvent(new Event("tofo-login"));
    } catch (e) {
      toast(e instanceof DOMException ? "密码或账号凭证不正确" : e);
    } finally {
      wait(false);
    }
  }
  const form = !["访问节点", "选择账号", "使用其他账号"].includes(mode);
  return (
    <section className="settings auth">
      <h2>
        <KeyRound />
        {mode}
      </h2>
      {preview && <Invitation value={preview} />}
      {mode === "访问节点" && (
        <>
          <p>
            只想取文件或快传？请求后，在目标客户端的「访问管理」中确认即可。
          </p>
          <Request />
        </>
      )}
      {mode === "创建账号" && (
        <p>
          {local
            ? "首次使用时创建账号，会自动建立「我的空间」。已有账号请选择下方授权登录。"
            : "创建账号只建立身份。关联自己的节点，请先从客户端「所属空间 → 关联账号」进入。"}
        </p>
      )}
      {mode === "使用其他账号" && (
        <p>有已登录的网页可选授权登录。换机时可导入账号凭证。</p>
      )}
      {mode === "选择账号" &&
        Object.entries(items).map(([id, x]) => (
          <div key={id}>
            <button onClick={() => change("登录", id)}>
              {x.name} · {id.slice(-6)} ›
            </button>
            <button
              onClick={() => {
                if (confirm("仅清除此浏览器记住的账号，请先备份账号凭证。")) {
                  const next = { ...items };
                  delete next[id];
                  save(next);
                  list(next);
                  if (!Object.keys(next).length) change("使用其他账号");
                }
              }}
            >
              移除此账号
            </button>
          </div>
        ))}
      {mode === "登录" && <strong>{items[selected]?.name}</strong>}
      {mode === "创建账号" && (
        <input
          placeholder="昵称"
          value={name}
          onChange={(e) => nick(e.target.value)}
        />
      )}
      {mode === "授权登录" && (
        <>
          {response ? (
            <strong>已获授权，请设置本机密码</strong>
          ) : request ? (
            <>
              <strong className="digits">{request}</strong>
              <QRCodeSVG value={request} marginSize={3} size={156} />
              <p>
                在可信网页的「授权登录」中输入数字或扫码，3 分钟内有效。核对终端{" "}
                {pair && <Terminal pair={pair} />}
              </p>
            </>
          ) : (
            <small>等待授权码，过期后请重新进入</small>
          )}
        </>
      )}
      {mode === "使用账号凭证登录" && (
        <input type="file" onChange={(e) => file(e.target.files?.[0])} />
      )}
      {form && (
        <>
          <input
            type="password"
            placeholder={
              mode === "授权登录"
                ? "本机密码（至少 12 位）"
                : "账号密码或本机密码（至少 12 位）"
            }
            value={pass}
            onChange={(e) => password(e.target.value)}
          />
          {mode === "创建账号" && (
            <>
              <input
                type="password"
                placeholder="确认密码"
                value={confirmPass}
                onChange={(e) => confirmPassword(e.target.value)}
              />
              <small>
                将自动下载账号凭证，请与密码分开保存。仅在可信网页创建账号。
              </small>
            </>
          )}
          {local && !bound && (
            <label>
              <input
                type="checkbox"
                checked={bind}
                onChange={(e) => attach(e.target.checked)}
              />{" "}
              关联此节点并授权访问已启用资源
            </label>
          )}
          <label>
            <input
              type="checkbox"
              checked={remember}
              onChange={(e) => keep(e.target.checked)}
            />{" "}
            记住账号
          </label>
          <button
            className="primary"
            disabled={
              busy ||
              (mode === "授权登录" && !response) ||
              (mode === "使用账号凭证登录" && !backup)
            }
            onClick={enter}
          >
            {busy ? "正在验证…" : mode}
            {code ? "并加入空间" : ""}
          </button>
        </>
      )}
      <div className="choices">
        {[
          ...(!local && mode !== "访问节点" ? ["访问节点"] : []),
          ...(Object.keys(items).length ? ["选择账号"] : []),
          ...(["选择账号", "访问节点", "登录"].includes(mode)
            ? ["使用其他账号"]
            : ["授权登录", "使用账号凭证登录", "创建账号"]),
        ]
          .filter((x) => x !== mode)
          .map((x) => (
            <button key={x} onClick={() => change(x)}>
              {mode === "访问节点" && x === "使用其他账号"
                ? "登录或创建账号"
                : x}
            </button>
          ))}
      </div>
    </section>
  );
}
function Terminal({ pair }: { pair: CryptoKeyPair }) {
  const [id, set] = useState("");
  useEffect(() => {
    raw(pair.publicKey).then((v) => set(v.slice(-12)));
  }, [pair]);
  return <b>{id}</b>;
}
function Request() {
  const [pending, wait] = useState(false);
  const [r, set] = useState<{ ID: string; Code: string; Secret: string }>();
  useEffect(() => {
    if (!r) return;
    let stop = false;
    const t = setInterval(async () => {
      try {
        if (
          (await api("door-poll", {}, { ID: r.ID, Secret: r.Secret })) &&
          !stop
        )
          location.reload();
      } catch (e) {
        if (!stop) {
          toast(e);
          set(undefined);
        }
      }
    }, 1300);
    return () => {
      stop = true;
      clearInterval(t);
    };
  }, [r]);
  return r ? (
    <>
      <strong className="digits">{r.Code}</strong>
      <p>请在节点的「访问管理」中核对数字并允许访问。</p>
      <button
        onClick={() => {
          api("door-cancel", {}, { ID: r.ID, Secret: r.Secret }).catch(toast);
          set(undefined);
        }}
      >
        取消
      </button>
    </>
  ) : (
    <button
      className="primary"
      onClick={async () => {
        try {
          wait(true);
          if (await api("door-poll", {}, { ID: "resume" })) location.reload();
          else set(await api("door-request", {}, {}));
        } catch (e) {
          toast(e);
        } finally {
          wait(false);
        }
      }}
      disabled={pending}
    >
      {pending ? "正在请求…" : "请求访问"}
    </button>
  );
}
type Preview = {
  Name: string;
  Modes: Record<string, string>;
  Targeted: boolean;
};
const levels: Record<string, string> = {
  deny: "不可访问",
  read: "只读",
  upload: "可上传",
  write: "读写",
};
function Invitation({ value: x }: { value: Preview }) {
  return (
    <article>
      <h3>加入 {x.Name}</h3>
      {Object.entries(x.Modes).map(([k, v]) => (
        <div key={k}>
          {k}
          <span>{levels[v]}</span>
        </div>
      ))}
      <small>
        {x.Targeted ? "仅限指定账号" : "需拥有者审批"} ·
        未列出的资源默认不可访问
      </small>
    </article>
  );
}
type Room = {
  Name: string;
  Source: string;
  ValidUntil: number;
  Epoch: Record<string, string>;
  Defaults: Record<string, string> | null;
  Members: Record<string, { Name: string; Grants: Record<string, string> }>;
  Requests: Record<string, string>;
  Paused: boolean;
  Invite: string;
  Until: number;
  Links: Record<string, boolean>;
  Version: number;
  Ack: Record<string, number>;
  Participants: Record<string, boolean>;
  Blocked: Record<string, boolean>;
};
type Resource = { ID: string; Name: string; ReadOnly: boolean };
type Profile = {
  Node: string;
  Address: string;
  Me: {
    Account: string;
    Name: string;
    Terminal: string;
    Space: string;
    Until: number;
  };
  Pending: number;
  Admin: boolean;
  Resources: Resource[];
  Rooms: Record<string, Room>;
  Peers: Record<string, { Name: string }>;
  Owners: Record<string, string>;
  Targets: Record<string, string[]>;
  Terminals: string[];
};
async function switchTo(Space: string) {
  try {
    await api("account-switch", {}, { Space });
    location.hash = "/?page=home";
    window.dispatchEvent(new Event("tofo-login"));
  } catch (e) {
    toast(e);
  }
}
export function Switcher() {
  const [p, set] = useState<Profile>();
  useEffect(() => {
    function refresh() {
      api<Profile>("account-profile").then(set).catch(toast);
    }
    refresh();
    const timer = setInterval(refresh, 6500);
    return () => clearInterval(timer);
  }, []);
  if (!p) return null;
  return (
    <select
      className="switcher"
      aria-label="切换空间"
      value={p.Me.Space}
      onChange={(e) => {
        const id = e.target.value;
        if (id === "new" || id === "join") {
          location.hash = "/?page=spaces&action=" + id;
          window.dispatchEvent(new Event("space-action"));
        } else switchTo(id);
      }}
    >
      {!p.Me.Space && <option value="">选择空间</option>}
      {p.Rooms.personal && <option value="personal">我的空间</option>}
      <optgroup label="共享空间">
        {Object.entries(p.Rooms)
          .filter(([id]) => id !== "personal")
          .map(([id, x]) => (
            <option key={id} value={id}>
              {x.Name}
            </option>
          ))}
      </optgroup>
      {p.Admin && <option value="new">＋ 创建共享空间</option>}
      <option value="join">加入空间</option>
    </select>
  );
}
export function Security() {
  const [p, set] = useState<Profile>();
  function refresh() {
    api<Profile>("account-profile").then(set).catch(toast);
  }
  useEffect(refresh, []);
  if (!p) return null;
  const item = saved()[p.Me.Account];
  return (
    <section className="settings">
      <h2>
        <KeyRound />
        {p.Me.Name}
      </h2>
      <button
        onClick={() =>
          navigator.clipboard
            .writeText(p.Me.Account)
            .then(() => toast("已复制账号标识"))
            .catch(toast)
        }
      >
        复制账号标识 · {p.Me.Account.slice(-10)}
      </button>
      {item?.primary ? (
        <>
          <button onClick={() => download(item)}>导出账号凭证</button>
          <Issue item={item} me={p.Me} />
        </>
      ) : (
        <p>请在记住账号的创建端或凭证登录端授权新终端。</p>
      )}
      <h3>登录终端</h3>
      {p.Terminals.map((id) => (
        <div key={id}>
          {id.slice(-12)}
          {p.Me.Terminal === id ? (
            " · 当前终端"
          ) : (
            <button
              onClick={() => {
                if (confirm("撤销该终端在本节点的访问？"))
                  api("account-revoke", {}, { Terminal: id })
                    .then(refresh)
                    .catch(toast);
              }}
            >
              撤销
            </button>
          )}
        </div>
      ))}
    </section>
  );
}
function Issue({ me, item }: { me: Profile["Me"]; item: Stored }) {
  const [code, set] = useState(""),
    [pass, pw] = useState(""),
    [camera, on] = useState(false);
  async function issue() {
    const v = item.vault,
      Code = code.trim();
    const id = JSON.parse(
      new TextDecoder().decode(
        await crypto.subtle.decrypt(
          { name: "AES-GCM", iv: bytes(v.iv) },
          await derive(pass, v.salt),
          bytes(v.data),
        ),
      ),
    );
    if (!id.master || id.account !== me.Account)
      throw Error("请使用创建账号或导入凭证的浏览器");
    const { Pub, Target } = await api<{ Pub: string; Target: string }>(
      "enroll-find",
      {},
      { Code },
    );
    await crypto.subtle.importKey("raw", bytes(Pub), curve, false, ["verify"]);
    if (
      !confirm("请核对新终端标识 " + Pub.slice(-12) + "，仅授权本人的浏览器。")
    )
      return;
    const root = await crypto.subtle.importKey("jwk", id.master, curve, false, [
      "sign",
    ]);
    const cert = await sign(root, "tofo-terminal-v1:" + Pub);
    await api(
      "enroll-send",
      {},
      {
        Code,
        Target,
        Answer: JSON.stringify({
          cert,
          account: id.account,
          pub: Pub,
          label: id.label,
        }),
      },
    );
    pw("");
    set("");
    toast("已授权，请在新终端完成登录");
  }
  return (
    <details open={location.hash.includes("authorize")}>
      <summary>授权登录</summary>
      <div className="stack">
        <input
          placeholder="6 位授权码"
          inputMode="numeric"
          value={code}
          onChange={(e) => set(e.target.value)}
        />
        <button onClick={() => on(!camera)}>扫码</button>
        {camera && (
          <Scan
            finish={(x) => {
              on(false);
              if (x) set(x);
            }}
          />
        )}
        <input
          type="password"
          placeholder="确认账号密码"
          value={pass}
          onChange={(e) => pw(e.target.value)}
        />
        <button
          className="primary"
          disabled={!/^\d{6}$/.test(code)}
          onClick={() =>
            issue().catch((e) =>
              toast(e instanceof DOMException ? "请核对账号密码" : e),
            )
          }
        >
          确认授权
        </button>
      </div>
    </details>
  );
}
function Mode({
  value,
  change,
  ro,
  inherit,
}: {
  value: string;
  change: (v: string) => void;
  ro: boolean;
  inherit?: string;
}) {
  return (
    <select
      aria-label="资源权限"
      value={value}
      onChange={(e) => change(e.target.value)}
    >
      {inherit && <option value="">跟随所有成员 · {levels[inherit]}</option>}
      {Object.entries(levels).map(([k, v]) => (
        <option
          disabled={ro && ["write", "upload"].includes(k)}
          key={k}
          value={k}
        >
          {v}
        </option>
      ))}
    </select>
  );
}
export function Spaces() {
  const [check, review] = useState<Preview>();
  const [p, set] = useState<Profile>(),
    [tab, pick] = useState("资源"),
    [name, edit] = useState(""),
    [recipient, target] = useState(""),
    [action, show] = useState(""),
    [joining, join] = useState(""),
    [invite, view] = useState(false);
  function refresh() {
    api<Profile>("account-profile").then(set).catch(toast);
  }
  useEffect(() => {
    refresh();

    function read() {
      show(location.hash.split("action=")[1] || "");
      const link = sessionStorage.getItem("tofo.invitation");
      if (link && location.hash.includes("action=join")) {
        sessionStorage.removeItem("tofo.invitation");
        join(link);
        api<Preview>("account-preview", {}, { Code: link })
          .then(review)
          .catch(toast);
      }
    }
    read();
    window.addEventListener("space-action", read);
    const t = setInterval(refresh, 6000);
    return () => {
      clearInterval(t);
      window.removeEventListener("space-action", read);
    };
  }, []);
  const remote = useCatalog(p, p?.Me.Space || "");
  if (!p) return null;
  const Space = p.Me.Space,
    s = p.Rooms[Space],
    shared = Space !== "personal" && s,
    owner = p.Admin && shared && !s.Source;
  async function act(op: string, data: Record<string, string> = {}) {
    try {
      await api("account-" + op, {}, { Space, ...data });
      refresh();
      show("");
      edit("");
      join("");
      review(undefined);
      if (op === "invite-member") view(true);
      if (op === "create") {
        pick("资源");
      }
      if (["create", "join", "quit", "dissolve", "leave"].includes(op)) {
        location.hash = "/?page=spaces";
        window.dispatchEvent(new Event("tofo-login"));
      }
    } catch (e) {
      toast(e);
    }
  }

  const localResources = p.Resources.map((x) => ({
    ...x,
    node: "",
    mode: s?.Defaults?.[x.ID],
  }));
  const all = [
    ...localResources,
    ...remote.ids.flatMap(
      (node) =>
        remote.catalogs[node]?.Resources.map((x) => ({
          ...x,
          Name: p.Peers[node].Name + " / " + x.Name,
          node,
          mode: remote.catalogs[node].Defaults?.[x.ID],
        })) || [],
    ),
  ];
  const attached = all.filter((x) => x.mode !== undefined);
  function change(x: (typeof all)[number], op: string, Mode = "", Member = "") {
    const data = { Resource: x.ID, Member, Mode };
    return x.node ? remote.edit(x.node, op, data) : act(op, data);
  }
  function grant(Member: string, x: (typeof all)[number]) {
    const value = x.node
      ? remote.catalogs[x.node]?.Grants[Member]?.[x.ID]
      : s.Members[Member].Grants[x.ID];
    return (
      <Mode
        value={value || ""}
        inherit={x.mode}
        ro={x.ReadOnly}
        change={(Mode) => change(x, "authorize", Mode, Member)}
      />
    );
  }
  const link = s?.Invite ? p.Address + "/#join=" + p.Node + "." + s.Invite : "";
  return (
    <section className="settings">
      <h2>
        <Users />
        {s?.Name || "我的邀请"}
      </h2>
      {action ? (
        <article>
          {action === "new" ? (
            <>
              <input
                placeholder="空间名称"
                value={name}
                onChange={(e) => edit(e.target.value)}
              />
              <button
                className="primary"
                disabled={!name.trim()}
                onClick={() => act("create", { Name: name.trim() })}
              >
                创建
              </button>
            </>
          ) : (
            <>
              <input
                placeholder="粘贴邀请链接"
                value={joining}
                onChange={(e) => {
                  join(e.target.value);
                  review(undefined);
                }}
              />
              {check ? (
                <>
                  <Invitation value={check} />
                  <button
                    className="primary"
                    onClick={() => act("join", { Code: joining.trim() })}
                  >
                    确认加入
                  </button>
                </>
              ) : (
                <button
                  onClick={() =>
                    api<Preview>(
                      "account-preview",
                      {},
                      { Code: joining.trim() },
                    )
                      .then(review)
                      .catch(toast)
                  }
                >
                  查看邀请
                </button>
              )}
            </>
          )}
          <button onClick={() => show("")}>取消</button>
        </article>
      ) : (
        <div>
          {p.Admin && (
            <button onClick={() => show("new")}>＋ 创建共享空间</button>
          )}
          <button onClick={() => show("join")}>加入空间</button>
          <button onClick={refresh}>刷新</button>
        </div>
      )}
      {!!p.Pending && <small>等待审批或节点确认 · {p.Pending}</small>}
      {!shared ? (
        <>
          {!s ? (
            <p>
              暂无可访问空间。如已申请，请等待拥有者批准后从左上角切换空间。
            </p>
          ) : (
            <p>
              仅本人可见，关联同一账号的节点自动汇集到这里。要与他人共享，请创建共享空间。
            </p>
          )}
          {Object.entries(p.Rooms)
            .filter(([id]) => id !== Space)
            .map(([id, x]) => (
              <button key={id} onClick={() => switchTo(id)}>
                {x.Name} ›
              </button>
            ))}
        </>
      ) : (
        <>
          {owner && attached.length === 0 && (
            <small>
              此空间尚未共享文件。请先在「资源」添加目录，再设置默认权限或给成员单独授权。
            </small>
          )}
          {s.Paused && <p>本节点已暂停共享</p>}
          {s.Source && (
            <div>
              <small>
                {s.ValidUntil * 1000 < Date.now()
                  ? "授权已过期"
                  : "有效至 " +
                    new Date(s.ValidUntil * 1000).toLocaleDateString()}
              </small>
              <button onClick={() => act("sync")}>同步</button>
            </div>
          )}
          <div className="tabs">
            {["资源", "成员", "节点", "设置"].map((x) => (
              <button
                className={tab === x ? "primary" : ""}
                key={x}
                onClick={() => pick(x)}
              >
                {x === "资源"
                  ? "资源与权限"
                  : x === "成员" && owner
                    ? "成员与邀请"
                    : x}
              </button>
            ))}
          </div>
          {tab === "成员" && (
            <>
              {owner && (
                <details open>
                  <summary>邀请成员</summary>
                  <div className="stack">
                    <input
                      placeholder="指定账号标识（留空则需审批）"
                      value={recipient}
                      onChange={(e) => target(e.target.value)}
                    />
                    {attached.map((x) => (
                      <small key={x.ID}>
                        {x.Name} · {levels[x.mode!]}
                      </small>
                    ))}
                    <small>
                      一次有效，24 小时后过期。重新生成将替换旧邀请。
                    </small>
                    <button
                      disabled={!!recipient && recipient.trim().length !== 87}
                      className="primary"
                      onClick={() =>
                        act("invite-member", { Member: recipient.trim() })
                      }
                    >
                      生成邀请
                    </button>
                    {invite && link && s.Until * 1000 > Date.now() && (
                      <>
                        <QRCodeSVG value={link} size={165} marginSize={3} />
                        <input readOnly value={link} />
                        <button
                          onClick={() =>
                            navigator.clipboard
                              .writeText(link)
                              .then(() => toast("已复制"))
                              .catch(toast)
                          }
                        >
                          复制邀请链接
                        </button>
                      </>
                    )}
                  </div>
                </details>
              )}
              {owner &&
                Object.entries(s.Requests || {}).map(([Member, label]) => (
                  <article key={Member}>
                    {label} · {Member.slice(-10)}
                    <button onClick={() => act("approve-member", { Member })}>
                      批准
                    </button>
                    <button onClick={() => act("reject-member", { Member })}>
                      拒绝
                    </button>
                  </article>
                ))}
              {Object.entries(s.Members).map(([Member, m]) => (
                <article key={Member}>
                  <div>
                    {m.Name} · {Member.slice(-8)}
                    {Member === p.Me.Account
                      ? "（我）"
                      : owner && (
                          <button
                            onClick={() =>
                              confirm("移除成员并撤回其资源？") &&
                              act("remove-member", { Member })
                            }
                          >
                            移出空间
                          </button>
                        )}
                  </div>
                </article>
              ))}
            </>
          )}
          {tab === "资源" && (
            <>
              {p.Admin ? (
                <>
                  <small>
                    本人节点的资源。默认权限适用于当前和未来成员，单独授权优先。
                  </small>
                  {attached.map((x) => (
                    <article key={x.ID}>
                      <h3>{x.Name}</h3>
                      <div>
                        所有成员
                        <Mode
                          ro={x.ReadOnly}
                          value={x.mode!}
                          change={(Mode) => change(x, "associate", Mode)}
                        />
                      </div>
                      {Object.entries(s.Members).map(([id, m]) => (
                        <div key={id}>
                          {m.Name}
                          {grant(id, x)}
                        </div>
                      ))}
                      <button
                        onClick={() =>
                          confirm(
                            "解除关联及授权，保留原文件。移除最后一项后本节点退出共享。",
                          ) && change(x, "detach")
                        }
                      >
                        从空间移除
                      </button>
                    </article>
                  ))}
                  {owner && attached.length > 0 && (
                    <button onClick={() => pick("成员")}>邀请成员</button>
                  )}
                  <h3>添加资源</h3>
                  {!all.length && (
                    <small>
                      没有可添加的资源。请在目标客户端「共享资源」添加目录，并关联同一账号。
                    </small>
                  )}
                  {remote.ids.map((id) => (
                    <div key={id}>
                      {p.Peers[id].Name} ·{" "}
                      {remote.pending[id] ||
                        (remote.catalogs[id] ? "已连接" : "连接中")}
                      <button onClick={() => remote.edit(id, "list")}>
                        刷新
                      </button>
                    </div>
                  ))}
                  {all
                    .filter((x) => !attached.includes(x))
                    .map((x) => (
                      <div key={x.ID}>
                        {x.Name}
                        <button onClick={() => change(x, "associate", "deny")}>
                          ＋ 添加
                        </button>
                      </div>
                    ))}
                  <small>添加后默认不可访问，设置权限后成员才可见。</small>
                </>
              ) : (
                <p>
                  从本人的节点打开「加入空间」并粘贴邀请，可添加自己的资源。已获授权的内容请在文件中查看。
                </p>
              )}
            </>
          )}
          {tab === "节点" && (
            <>
              <p>
                关联资源后，来源节点会加入此空间。仅添加访问入口不会共享文件。
              </p>
              {p.Admin && (
                <button onClick={() => pick("资源")}>关联节点资源</button>
              )}
              <button onClick={() => (location.hash = "/?page=nodes")}>
                节点管理
              </button>
              {attached.some((x) => !x.node) && (
                <p>本节点 · {attached.filter((x) => !x.node).length} 项资源</p>
              )}
              {Object.entries(s.Links || {}).map(([id]) => (
                <article key={id}>
                  {p.Peers?.[id]?.Name || id.slice(-8)} ·{" "}
                  {s.Source
                    ? "已关联"
                    : s.Ack?.[id] !== s.Version
                      ? "待同步"
                      : s.Participants?.[id]
                        ? "已生效"
                        : "未共享资源"}
                  {owner && !s.Blocked?.[id] && (
                    <button
                      onClick={() =>
                        confirm("从该空间移除此节点的全部资源？") &&
                        act("exclude", { Member: id })
                      }
                    >
                      移除关联
                    </button>
                  )}
                </article>
              ))}
            </>
          )}
          {tab === "设置" && (
            <>
              {p.Admin && (
                <button onClick={() => act("pause")}>
                  {s.Paused ? "恢复共享" : "暂停本节点共享"}
                </button>
              )}
              <button
                onClick={() =>
                  confirm("将解除对应的资源授权，保留原文件。确认继续？") &&
                  act(owner ? "dissolve" : p.Admin ? "leave" : "quit")
                }
              >
                {owner ? "解散空间" : p.Admin ? "本节点退出空间" : "退出空间"}
              </button>
            </>
          )}
        </>
      )}
    </section>
  );
}

type Catalog = {
  Nonce: string;
  Resources: Resource[];
  Defaults: Record<string, string> | null;
  Grants: Record<string, Record<string, string>>;
};
function useCatalog(p: Profile | undefined, Space: string) {
  const [catalogs, set] = useState<Record<string, Catalog>>({});
  const [pending, mark] = useState<Record<string, string>>({});
  async function edit(
    Target: string,
    Action: string,
    fields: Record<string, string> = {},
  ) {
    if (!p || !session || session.pub !== p.Me.Terminal) {
      mark((x) => ({ ...x, [Target]: "请重新登录以管理其他节点" }));
      return;
    }
    try {
      const Code = JSON.stringify({
        Node: p.Node,
        Target,
        Space,
        Action,
        Nonce: catalogs[Target]?.Nonce || "",
        ...fields,
      });
      const result = await api<Catalog>(
        "account-remote",
        {},
        {
          Code,
          Cert: session.cert,
          Proof: await sign(session.terminal, "tofo-edit-v2:" + Code),
        },
      );
      set((x) => ({ ...x, [Target]: result }));
      mark((x) => ({ ...x, [Target]: "" }));
    } catch (e) {
      mark((x) => ({ ...x, [Target]: "待确认 · 刷新后重试" }));
      toast(e);
    }
  }
  const ids =
    p?.Admin && p.Rooms[Space]?.Source === "" && Space !== "personal"
      ? Object.keys(p.Peers || {}).filter((id) => p.Owners[id] === p.Me.Account)
      : [];
  const key = ids.join(",");
  useEffect(() => {
    set({});
    mark({});
    ids.forEach((id) => edit(id, "list"));
  }, [key, Space]);
  return { ids, catalogs, pending, edit };
}
