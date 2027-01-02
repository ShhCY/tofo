import { AddNode, readLinks, type Shortcut } from "./NodeAccess";
import { bindToken } from "./Account";
import { VideoPoster } from "./Video";
import { useState, useEffect, useRef, useMemo, lazy, Suspense } from "react";
import { createRoot } from "react-dom/client";
import { HashRouter, useSearchParams } from "react-router-dom";
import {
  Send,
  Images,
  FileText,
  File,
  Folder,
  Clapperboard,
  Music,
  Monitor,
  Smartphone,
  List,
  LayoutGrid,
  ArrowUpDown,
  Download,
  Search,
  Plus,
  Ellipsis,
  RefreshCw,
  Trash2,
  Menu,
  X,
  FolderPlus,
  Upload,
  ArrowRightLeft,
  LogOut,
  HardDrive,
  ChevronRight,
  Inbox,
  MonitorSmartphone,
  Image as Photo,
  Check,
} from "lucide-react";
import {
  type State,
  type Info,
  type Item,
  api,
  url,
  state,
  toast,
  useToast,
  link,
  size,
  kind,
  join,
} from "./api";
import { Button } from "./components/ui/button";
import { collections, matches } from "./library";
import { Overview } from "./Devices";
import {
  Security,
  Switcher,
  forgetSession,
  refreshRoutes,
  Login,
  Spaces,
} from "./Account";
import { House, Star, History, Users, Activity, KeyRound } from "lucide-react";
import "./style.css";
const Preview = lazy(() => import("./Preview"));
const nav = {
  home: ["首页", House],
  favorites: ["收藏", Star],
  recent: ["最近", History],
  spaces: ["空间管理", Users],
  security: ["账号与安全", KeyRound],
  quick: ["快传", Send],
  device: ["节点概览", Monitor],
  nodes: ["节点管理", Monitor],
  tasks: ["传输任务", Upload],
  files: ["文件", Folder],
  photo: ["相册", Images],
  media: ["影音", Clapperboard],
  docs: ["文档", FileText],
  trash: ["回收站", Trash2],
} as const;
type Page = keyof typeof nav;
function Brand() {
  return (
    <div className="brand">
      <img src="/logo.svg" width="34" alt="" />
      来去
    </div>
  );
}
function Toast() {
  const msg = useToast((s) => s.msg);
  return msg ? (
    <div role="status" className="toast">
      {msg}
    </div>
  ) : null;
}
function Modal({
  children,
  close,
}: {
  children: React.ReactNode;
  close: () => void;
}) {
  return (
    <div
      className="shade"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) close();
      }}
    >
      <section role="dialog" className="modal">
        <Button
          size="icon"
          variant="ghost"
          className="absolute right-4 top-4"
          title="关闭"
          onClick={close}
        >
          <X />
        </Button>
        {children}
      </section>
    </div>
  );
}
function Workspace({
  s,
  refresh,
  logout,
}: {
  s: State;
  refresh: () => void;
  logout: () => void;
}) {
  const [params, navigate] = useSearchParams();
  const me = s.Me.ID,
    peers = { ...s.Peers, [me]: s.Me },
    ids = [me, ...Object.keys(s.Peers)],
    selected = params.get("node") || "",
    node = Object.hasOwn(peers, selected) ? selected : me;
  const page = (
    Object.hasOwn(nav, params.get("page") || "") ? params.get("page") : "home"
  ) as Page;
  const path = params.get("path") || "",
    files = page === "files",
    quick = page === "quick",
    trash = page === "trash",
    overview = page === "device",
    category = page === "photo" || page === "media" || page === "docs",
    inside = category && params.has("folder"),
    flat = category && params.has("all"),
    folders = category && !inside && !flat;
  const extra = [
    "home",
    "recent",
    "favorites",
    "spaces",
    "security",
    "nodes",
    "tasks",
  ].includes(page);
  const scope =
    "tofo:" +
    s.Me.ID +
    ":" +
    (s.Account || s.Visitor ? s.Instance?.slice(40) : "guest");
  const storageKey = scope + ":links";
  const [links, setLinks] = useState<Shortcut[]>(() => readLinks(storageKey));
  const [adding, add] = useState(false);
  function storeLinks(next: Shortcut[]) {
    try {
      localStorage.setItem(storageKey, JSON.stringify(next));
      setLinks(next);
      return true;
    } catch {
      toast("无法保存，请检查浏览器存储权限");
      return false;
    }
  }
  function addNode() {
    toggle(false);
    add(true);
  }
  useEffect(() => {
    function escape(e: KeyboardEvent) {
      if (e.key === "Escape") add(false);
    }
    if (adding) window.addEventListener("keydown", escape);
    return () => window.removeEventListener("keydown", escape);
  }, [adding]);
  function saved(k: string): Item[] {
    return JSON.parse(localStorage.getItem(scope + k) || "[]");
  }
  function mark(k: string, x: Item) {
    const old = saved(k),
      next = old.filter((t) => t.Path !== x.Path || t.node !== x.node);
    if (k === "recent" || old.length === next.length) next.unshift(x);
    localStorage.setItem(scope + k, JSON.stringify(next.slice(0, 200)));
  }
  const [limit, showMore] = useState(80);
  const sentinel = useRef<HTMLDivElement>(null);
  const manual = useRef(false);
  const failures = useRef<Record<string, number>>({});

  const [info, status] = useState<Record<string, Info | null>>({}),
    [rows, list] = useState<Record<string, Item[]>>({}),
    [rev, bump] = useState(0),
    [filter, search] = useState(""),
    [grid, layout] = useState(page === "photo"),
    [sort, order] = useState("time"),
    [drawer, toggle] = useState(false),
    [drag, dragging] = useState(false),
    [busy, progress] = useState(""),
    [preview, view] = useState<Item>(),
    [item, menu] = useState<Item>(),
    [failed, errors] = useState<Record<string, string>>({});
  const input = useRef<HTMLInputElement>(null);
  const reload = () => {
    refresh();
    bump((v) => v + 1);
  };
  function go(page: Page, node = "", path = "", mode = "") {
    navigate({
      page,
      ...(node ? { node } : {}),
      ...(path ? { path } : {}),
      ...(mode ? { [mode]: "1" } : {}),
    });
    toggle(false);
  }
  const group = JSON.stringify(s.Peers);
  const missing = !!selected && !Object.hasOwn(peers, selected);
  const sources = missing ? [] : selected ? [node] : ids;
  useEffect(() => {
    if (missing) go("files");
  }, [missing]);
  const grouping = folders || page === "photo";
  const key = params.toString();
  useEffect(() => {
    search("");
    layout(grouping);
    view(undefined);
    menu(undefined);
    toggle(false);
    window.scrollTo(0, 0);
  }, [key]);
  useEffect(() => {
    let live = true;
    const checks = new Map<string, AbortController>();
    const check = async (id: string) => {
      if (checks.has(id)) return;
      const controller = new AbortController();
      checks.set(id, controller);
      const timeout = setTimeout(() => controller.abort(), 10000);
      let i: Info | null = null;
      try {
        i = await api<Info>("info", { node: id }, undefined, controller.signal);
        if (!live) return;
        failures.current[id] = 0;
      } catch (e) {
        if (!live) return;
        const denied = (e as { status?: number }).status === 403;
        if (denied) list((old) => ({ ...old, [id]: [] }));
        const n = (failures.current[id] = (failures.current[id] || 0) + 1);
        if (!denied && n < 2) return;
      } finally {
        clearTimeout(timeout);
        checks.delete(id);
      }
      status((old) =>
        JSON.stringify(old[id]) === JSON.stringify(i)
          ? old
          : { ...old, [id]: i },
      );
    };
    const poll = () => {
      if (!document.hidden) ids.forEach(check);
    };
    poll();
    const t = setInterval(poll, 6500);
    document.addEventListener("visibilitychange", poll);
    window.addEventListener("online", poll);
    return () => {
      live = false;
      checks.forEach((c) => c.abort());
      clearInterval(t);
      document.removeEventListener("visibilitychange", poll);
      window.removeEventListener("online", poll);
    };
  }, [group, rev]);
  const availability = sources
    .map((id) =>
      info[id] === null ? "-" : info[id]?.Shared ? "y" : info[id] ? "n" : "?",
    )
    .join("");
  useEffect(() => {
    let live = true;
    if (extra || overview) return;
    const fresh = manual.current;
    manual.current = false;
    const controllers = new Map<string, AbortController>();
    async function read(id: string, retry = false) {
      if (!info[id] || (!quick && !info[id].Shared) || controllers.has(id))
        return;
      const op = files || inside ? "list" : quick || trash ? page : "scan";
      const controller = new AbortController();
      controllers.set(id, controller);
      try {
        let v = await api<Item[]>(
          op,
          {
            node: id,
            path,
            ...(category
              ? {
                  kind: page,
                  mode: folders ? "folders" : "all",
                  fresh: fresh ? "1" : "0",
                }
              : {}),
          },
          undefined,
          controller.signal,
        );
        if (folders) v = collections(v, page, info[id]!.Alias);
        if (live) {
          list((old) => ({
            ...old,
            [id]: v.map((x) => ({ ...x, node: id, Time: x.Created || x.Time })),
          }));
          errors((old) => ({ ...old, [id]: "" }));
        }
      } catch (e) {
        if (!live) return;
        if ((e as { status?: number }).status === 502) {
          errors((old) => ({ ...old, [id]: "连接中断，正在重试…" }));
          if (retry) status((old) => ({ ...old, [id]: null }));
          else
            setTimeout(() => {
              if (live) void read(id, true);
            }, 1200);
          return;
        }
        list((old) => ({ ...old, [id]: [] }));
        errors((old) => ({
          ...old,
          [id]: e instanceof Error ? e.message : "加载失败",
        }));
      } finally {
        controllers.delete(id);
      }
    }
    const poll = () => {
      if (!document.hidden) sources.forEach((id) => read(id));
    };
    poll();
    const t = quick ? setInterval(poll, 6000) : undefined;
    document.addEventListener("visibilitychange", poll);
    return () => {
      live = false;
      controllers.forEach((c) => c.abort());
      clearInterval(t);
      document.removeEventListener("visibilitychange", poll);
    };
  }, [key, group, availability, rev]);
  useEffect(() => {
    list({});
    errors({});
  }, [key, group]);
  function canWrite(id: string, value: string) {
    const meta = info[id];
    return meta?.Mounts?.length
      ? meta.Mounts.some((m) => m.Writable && m.Alias === value.split("/")[0])
      : meta?.Writable;
  }
  const writable = !missing && sources.length === 1 && canWrite(node, path),
    canUpload = quick
      ? s.Quick || s.Personal
      : files &&
        (writable ||
          (sources.length === 1 &&
            !!info[node]?.Mounts?.some(
              (m) => m.Upload && m.Alias === path.split("/")[0],
            )));
  const loading = sources.some(
    (id) =>
      info[id] === undefined ||
      (!!info[id] &&
        (quick || info[id].Shared) &&
        rows[id] === undefined &&
        !failed[id]),
  );
  const filtered = useMemo(
    () =>
      sources
        .flatMap((id) => (!quick && !info[id]?.Shared ? [] : rows[id] || []))
        .filter(
          (x) =>
            x.Name.toLowerCase().includes(filter.toLowerCase()) &&
            (folders ? x.Count !== undefined : matches(x, page)),
        )
        .sort(
          (a, b) =>
            Number(!!b.Dir) - Number(!!a.Dir) ||
            (sort === "name"
              ? a.Name.localeCompare(b.Name, "zh")
              : sort === "time"
                ? b.Time - a.Time
                : b.Size - a.Size),
        ),
    [rows, availability, key, filter, sort, group],
  );
  useEffect(() => showMore(80), [key, filter, sort]);
  useEffect(() => {
    if (!sentinel.current) return;
    const more = new IntersectionObserver(
      ([e]) => {
        if (e.isIntersecting) showMore((n) => n + 80);
      },
      { rootMargin: "420px" },
    );
    more.observe(sentinel.current);
    return () => more.disconnect();
  }, [limit, filtered.length, key]);
  const offline = sources.filter((id) => info[id] === null);
  type Job = { id: number; name: string; destination: string; status: string };
  const [jobs, setJobs] = useState<Job[]>([]);
  const seq = useRef(0),
    transfer = useRef<XMLHttpRequest | null>(null);
  useEffect(() => () => transfer.current?.abort(), []);
  async function upload(batch: File[]) {
    if (!canUpload || transfer.current || !batch.length) return;
    const queue = batch.map((f) => ({
      id: ++seq.current,
      name: f.name,
      destination: quick
        ? s.Me.Name + " / 快传"
        : peers[node].Name + " / " + path,
      status: "等待中",
    }));
    setJobs((old) => [...queue, ...old.slice(0, 100)]);
    const update = (id: number, status: string) =>
      setJobs((old) => old.map((j) => (j.id === id ? { ...j, status } : j)));
    let failures = 0;
    try {
      for (const [index, f] of batch.entries()) {
        const id = queue[index].id;
        progress("上传 " + (index + 1) + "/" + batch.length + " · " + f.name);
        const xhr = new XMLHttpRequest();
        transfer.current = xhr;
        update(id, "上传中");
        try {
          await new Promise<void>((resolve, reject) => {
            xhr.open(
              "POST",
              url(quick ? "drop" : "upload", {
                node: quick ? me : node,
                path: quick ? f.name : join(path, f.name),
              }),
            );
            xhr.setRequestHeader("X-Tofo", "1");
            xhr.upload.onprogress = (e) => {
              if (e.lengthComputable && e.total)
                update(
                  id,
                  Math.floor((100 * e.loaded) / e.total) + "% · 等待确认",
                );
            };
            xhr.onload = () =>
              xhr.status >= 200 && xhr.status < 300
                ? resolve()
                : reject(Error(xhr.responseText.slice(0, 140) || "上传失败"));
            xhr.onerror = () => reject(Error("网络中断，请核对目标目录"));
            xhr.onabort = () =>
              reject(new DOMException("已取消", "AbortError"));
            xhr.send(f);
          });
          update(id, "已完成");
        } catch (e) {
          if (e instanceof DOMException && e.name === "AbortError") {
            for (const item of queue.slice(index)) update(item.id, "已取消");
            toast("已停止本批上传，请核对已发送的文件");
            return;
          }
          failures++;
          update(id, "失败 · " + String(e));
        }
      }
      toast(failures ? failures + " 项失败，请查看传输任务" : "上传完成");
    } finally {
      transfer.current = null;
      progress("");
      reload();
    }
  }
  function open(x: Item) {
    if (folders) return go(page, x.node, x.Path, "folder");
    if (trash) return more(x);
    if (x.Dir) go("files", x.node, x.Path);
    else {
      mark("recent", x);
      view(x);
    }
  }
  function more(x: Item) {
    menu(x);
  }
  async function action(op: string, x: Item, to = "") {
    try {
      await api(op, { node: x.node, path: x.ID || x.Path || "", to }, {});
      menu(undefined);
      toast(
        (
          {
            publish: "已添加引用，获准成员可读取此文件",
            delete: "已移至回收站",
          } as Record<string, string>
        )[op] || "操作成功",
      );
      reload();
    } catch (e) {
      toast(e);
    }
  }
  const device = (id: string) =>
    (peers[id]?.Name || "已移除") +
    (id === me
      ? " · 本机"
      : ids.some((k) => k !== id && peers[k].Name === peers[id]?.Name)
        ? " · " + id.slice(0, 6)
        : "");
  const blank = loading
    ? "正在加载…"
    : filter
      ? "没有匹配的文件"
      : files && !sources.some((id) => info[id]?.Shared)
        ? "暂无资源"
        : quick
          ? "还没有快传文件"
          : trash
            ? "回收站为空"
            : "这里还没有文件";
  function linkTo(p: Page) {
    const [name, Icon] = nav[p];
    return (
      <button
        key={p}
        aria-current={p === page ? "page" : undefined}
        className={p === page ? "active" : ""}
        onClick={() => go(p)}
      >
        <Icon />
        {name}
      </button>
    );
  }
  const onlyQuick = !!(s.Visitor && s.Quick && info[me] && !info[me]?.Shared);
  const sidebar = (
    <aside>
      <Brand />
      {s.Account && <Switcher />}
      <nav>
        {linkTo("home")}
        {!onlyQuick && (
          <>
            {linkTo("favorites")}
            {linkTo("recent")}
            <div className="groupname">视图</div>
            {linkTo("files")}
            {linkTo("photo")}
            {linkTo("media")}
            {linkTo("docs")}
          </>
        )}
      </nav>
      <div className="groupname nodeHeading">
        节点
        <button aria-label="添加节点" title="添加节点" onClick={addNode}>
          <Plus size={19} />
        </button>
      </div>
      <div className="nodeList">
        {ids.map((id) => {
          const Icon = peers[id].Mobile ? Smartphone : Monitor;
          return (
            <button
              key={id}
              className={
                "node " +
                ((overview || (files && !!selected)) && id === node
                  ? "active"
                  : "")
              }
              onClick={() =>
                go(
                  !info[id]?.Shared && id === me && s.Quick ? "quick" : "files",
                  id,
                )
              }
            >
              <Icon />
              <span className="truncate">{device(id)}</span>
              <i
                title={info[id] ? "在线" : "未连接"}
                className={info[id] ? "online" : ""}
              />
            </button>
          );
        })}
        {links.map((x) => (
          <a
            className="node"
            key={x.url}
            href={x.url}
            title={x.url}
            target="_blank"
            rel="noopener noreferrer"
          >
            <Monitor />
            <span className="truncate">{x.name}</span>
            <small>↗</small>
          </a>
        ))}
      </div>
      <nav>
        {(s.Quick || s.Personal) && <div className="groupname">工具</div>}
        {(s.Quick || s.Personal) && linkTo("quick")}{" "}
        <div className="groupname">管理</div>
        {linkTo("nodes")}
        {linkTo("tasks")}
        {s.Account && (
          <>
            {linkTo("spaces")}
            {linkTo("security")}
          </>
        )}
        {s.Personal && linkTo("trash")}
      </nav>
      <footer>
        <button onClick={logout}>
          <LogOut />
          {s.Account ? "退出或切换账号" : "结束访问"}
        </button>
        <small>Tofo · 0.7.0 α3</small>
      </footer>
    </aside>
  );
  return (
    <div className={drawer ? "app drawer" : "app"}>
      {sidebar}
      {adding && (
        <Modal close={() => add(false)}>
          <AddNode
            known={[
              location.origin,
              ...ids.map((id) => peers[id].Addr),
              ...links.map((x) => x.url),
            ]}
            save={(x) => {
              if (!storeLinks([...links, x])) return;
              add(false);
              go("nodes");
              window.open(x.url, "_blank", "noopener,noreferrer");
            }}
          />
        </Modal>
      )}
      {drawer && <div className="scrim" onClick={() => toggle(false)} />}
      <main
        onDragOver={(e) => {
          e.preventDefault();
          if (canUpload) dragging(true);
        }}
        onDragLeave={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node))
            dragging(false);
        }}
        onDrop={(e) => {
          e.preventDefault();
          dragging(false);
          upload([...e.dataTransfer.files]);
        }}
      >
        <input
          ref={input}
          type="file"
          multiple
          hidden
          onChange={(e) => {
            upload([...e.target.files!]);
            e.target.value = "";
          }}
        />
        <header className="top">
          <Button
            className="md:hidden"
            variant="ghost"
            size="icon"
            title="菜单"
            onClick={() => toggle(true)}
          >
            <Menu />
          </Button>
          <h1>
            {files && selected
              ? peers[selected]?.Name || "节点不可用"
              : nav[page][0]}
          </h1>
          {page === "nodes" && (
            <Button onClick={addNode}>
              <Plus />
              添加节点
            </Button>
          )}
          <div className="flex-1" />
          {!extra && (
            <Button
              size="icon"
              variant="ghost"
              title="刷新"
              onClick={() => {
                manual.current = true;
                reload();
              }}
            >
              <RefreshCw />
            </Button>
          )}
          {files && writable && (
            <Button
              variant="outline"
              title="新建文件夹"
              onClick={() => {
                const name = prompt("新建文件夹");
                if (name)
                  action("mkdir", { node, Path: join(path, name) } as Item);
              }}
            >
              <FolderPlus />
              <span className="hidden sm:inline">新建文件夹</span>
            </Button>
          )}
          {canUpload && (
            <Button disabled={!!busy} onClick={() => input.current?.click()}>
              <Upload />
              上传文件
            </Button>
          )}
        </header>
        {busy && (
          <div className="warn">
            {busy}　<button onClick={() => go("tasks")}>查看进度</button>　
            <button onClick={() => transfer.current?.abort()}>取消本批</button>
          </div>
        )}
        {extra ? (
          <div className="dashboard">
            {page === "tasks" ? (
              <section className="nodeManager">
                <h2>本页上传记录</h2>
                <small>刷新后记录清空。下载进度请在浏览器中查看。</small>
                {!jobs.length && <p>暂无上传任务</p>}
                {jobs.map((j) => (
                  <div className="nearRow" key={j.id}>
                    <span>
                      {j.name}
                      <small>{j.destination}</small>
                    </span>
                    {j.status}
                  </div>
                ))}
                {jobs.length > 0 && !busy && (
                  <button onClick={() => setJobs([])}>清空记录</button>
                )}
              </section>
            ) : page === "nodes" ? (
              <section className="nodeManager">
                <h2>当前可访问的节点</h2>
                {ids.map((id) => (
                  <div className="nearRow" key={id}>
                    {peers[id].Mobile ? <Smartphone /> : <Monitor />}
                    <span>
                      <b>{peers[id].Name}</b>
                      <small>
                        {id === me ? "当前入口 · " : ""}
                        {info[id] === null
                          ? "离线或权限已失效"
                          : info[id]
                            ? (info[id]?.Mounts?.length || 0) + " 个共享资源"
                            : "连接中"}
                      </small>
                    </span>
                    <button onClick={() => go("device", id)}>详情</button>
                    <button
                      onClick={() =>
                        go(
                          !info[id]?.Shared && id === me && s.Quick
                            ? "quick"
                            : "files",
                          id,
                        )
                      }
                    >
                      文件
                    </button>
                  </div>
                ))}
                <h2>快捷入口</h2>
                {links.map((x) => (
                  <div key={x.url} className="nearRow">
                    <Monitor />
                    <span>
                      <b>{x.name}</b>
                      <small>{x.url}</small>
                    </span>
                    <a target="_blank" rel="noopener noreferrer" href={x.url}>
                      打开 ↗
                    </a>
                    <button
                      onClick={() => {
                        if (
                          confirm("仅移除此浏览器的快捷入口，原节点授权不变。")
                        )
                          storeLinks(links.filter((y) => y !== x));
                      }}
                    >
                      移除
                    </button>
                  </div>
                ))}
                {!links.length && (
                  <button className="nearRow" onClick={addNode}>
                    <Plus size={18} />
                    添加附近节点或输入地址
                  </button>
                )}
                <h2>在多台设备上使用同一账号</h2>
                <p>
                  在新节点的客户端打开「所属空间 →
                  关联账号」，使用已有账号登录。两端开启网络发现后，同一账号的节点可自动出现在「我的空间」。
                </p>
                {s.Account && (
                  <button
                    className="nearRow"
                    onClick={() => go("security", "", "", "authorize")}
                  >
                    <KeyRound />
                    授权新终端登录
                  </button>
                )}
              </section>
            ) : page === "security" && s.Account ? (
              <Security />
            ) : page === "spaces" && s.Account ? (
              <Spaces />
            ) : (
              <>
                {page === "home" && (
                  <>
                    <section className="welcome">
                      <img width="62" src="/logo.svg" />
                      <h1>{s.Me.Name}</h1>
                      <div>{ids.filter((i) => info[i]).length} 个节点在线</div>
                      <button
                        className="primary"
                        onClick={() =>
                          info[me]?.Shared
                            ? go("files", me)
                            : s.Quick || s.Personal
                              ? go("quick")
                              : addNode()
                        }
                      >
                        {info[me]?.Shared
                          ? "浏览文件"
                          : s.Quick || s.Personal
                            ? "打开快传"
                            : "添加节点"}
                      </button>
                    </section>
                    {!onlyQuick && (
                      <div className="shortcuts">
                        {linkTo("photo")}
                        {linkTo("media")}
                        {linkTo("docs")}
                      </div>
                    )}
                    <button className="homeAdd" onClick={addNode}>
                      <Plus size={17} />
                      添加节点
                    </button>
                    {!onlyQuick && <h2>最近打开</h2>}
                  </>
                )}
                {saved(page === "favorites" ? "favorites" : "recent").length ===
                  0 && <p className="hint">暂无记录</p>}
                {saved(page === "favorites" ? "favorites" : "recent").map(
                  (x) => (
                    <div className="saved" key={x.node + x.Path}>
                      <button onClick={() => open(x)}>{x.Name}</button>
                      <span>{peers[x.node]?.Name}</span>
                      <button onClick={() => more(x)}>
                        <Ellipsis />
                      </button>
                    </div>
                  ),
                )}
              </>
            )}
          </div>
        ) : overview ? (
          <Overview id={selected} go={go} s={s} info={info} refresh={reload} />
        ) : (
          <>
            {quick && (s.Quick || s.Personal) && (
              <button
                className={"hero " + (drag ? "over" : "")}
                onClick={() => input.current?.click()}
              >
                <div className="stamp">
                  <Send />
                </div>
                <div>
                  <h2>拖入文件，添加到本机快传区</h2>
                  <p>
                    副本保存在 {s.Me.Name}
                    {s.Personal
                      ? "，可随时撤回。已有文件也可从「文件」添加。"
                      : "，所有获准使用快传的访客均可下载，请勿上传敏感文件。"}
                  </p>
                </div>
                <svg className="route" viewBox="0 0 202 82" fill="none">
                  <path
                    d="M1 65C47 66 90 10 95 35S53 62 77 31Q95 8 154 36"
                    stroke="#fdba74"
                    strokeWidth="2"
                    strokeDasharray="5 5"
                  />
                  <g transform="rotate(10 158 32)">
                    <path fill="#fb923c" d="m119 27 76-22-26 59-16-19z" />
                    <path fill="#ea580c" d="m147 39 48-34-42 40-8 11z" />
                    <path fill="#fdba74" d="m145 56 8-11 7 8z" />
                  </g>
                </svg>
              </button>
            )}
            {category && !inside && (
              <div className="seg libraryMode">
                <button
                  aria-pressed={folders}
                  onClick={() => go(page, selected)}
                >
                  按目录
                </button>
                <button
                  aria-pressed={flat}
                  onClick={() => go(page, selected, "", "all")}
                >
                  全部{page === "photo" ? "照片" : nav[page][0]}
                </button>
              </div>
            )}
            {inside && (
              <div className="crumb">
                <button onClick={() => go(page)}>全部目录</button>
                <ChevronRight />
                <span>{device(node)}</span>
                <ChevronRight />
                {path || info[node]?.Alias}
              </div>
            )}
            {files && (selected || path) && (
              <div className="crumb">
                <button onClick={() => go("files")}>全部节点</button>
                <ChevronRight />
                <button onClick={() => go("files", node)}>
                  <HardDrive />
                  {device(node)} / {info[node]?.Alias}
                </button>
                {path &&
                  path.split("/").map((p, i, a) => (
                    <span key={i}>
                      <ChevronRight />
                      <button
                        onClick={() =>
                          go("files", node, a.slice(0, i + 1).join("/"))
                        }
                      >
                        {p}
                      </button>
                    </span>
                  ))}
                {(!info[node]?.Mounts?.length || path) && (
                  <small>{writable ? "读写" : "只读"}</small>
                )}
              </div>
            )}
            {offline.length > 0 && (
              <div className="warn">
                {offline.map(device).join("、")}{" "}
                离线或未获授权。请检查配对、地址与热点隔离。
              </div>
            )}
            {sources.map(
              (id) =>
                failed[id] && (
                  <div key={id} className="warn">
                    {device(id)} · {failed[id]}
                  </div>
                ),
            )}
            <div className="toolbar">
              {!inside && !path && (
                <select
                  aria-label="来源节点"
                  value={selected}
                  onChange={(e) =>
                    go(page, e.target.value, "", flat ? "all" : "")
                  }
                >
                  <option value="">全部节点</option>
                  {ids.map((id) => (
                    <option key={id} value={id}>
                      {device(id)}
                    </option>
                  ))}
                </select>
              )}
              <label className="search">
                <Search />
                <input
                  value={filter}
                  onChange={(e) => search(e.target.value)}
                  placeholder={
                    folders
                      ? "搜索目录"
                      : files || inside
                        ? "搜索当前目录"
                        : "搜索文件"
                  }
                />
              </label>
              <div className="flex-1" />
              <label className="sort" title="排序">
                <ArrowUpDown />
                <select
                  aria-label="排序"
                  value={sort}
                  onChange={(e) => order(e.target.value)}
                >
                  <option value="time">最新优先</option>
                  <option value="name">名称</option>
                  <option value="size">大小</option>
                </select>
              </label>
              <div className="switch">
                <button
                  title="列表"
                  className={!grid ? "chosen" : ""}
                  onClick={() => layout(false)}
                >
                  <List />
                </button>
                <button
                  title="网格"
                  className={grid ? "chosen" : ""}
                  onClick={() => layout(true)}
                >
                  <LayoutGrid />
                </button>
              </div>
            </div>
            {!grid && !folders && (
              <div className="row labels">
                <span>名称 · {filtered.length}</span>
                <span>来源节点</span>
                <span>大小</span>
                <span>
                  {quick ? "分享时间" : trash ? "删除时间" : "修改时间"}
                </span>
              </div>
            )}
            <div
              className={
                folders
                  ? grid
                    ? "albumGrid"
                    : "albumList"
                  : grid
                    ? "tiles"
                    : ""
              }
            >
              {filtered.slice(0, limit).map((x) => {
                if (folders) {
                  const Cover =
                    page === "media"
                      ? Clapperboard
                      : page === "photo"
                        ? Images
                        : FileText;
                  const parent = x.Path.split("/").slice(0, -1).join("/");
                  return (
                    <button
                      className={"album " + page}
                      key={x.node + x.Path}
                      onClick={() => open(x)}
                      title={device(x.node) + " / " + x.Path}
                    >
                      <span className="cover">
                        {!(page === "media" && x.Cover) && <Cover />}
                        {x.Cover && page === "media" ? (
                          <VideoPoster x={{ ...x, Path: x.Cover }} />
                        ) : (
                          x.Cover && (
                            <img
                              loading="lazy"
                              decoding="async"
                              alt=""
                              onError={(e) => (e.currentTarget.hidden = true)}
                              src={link({ ...x, Path: x.Cover }, "thumb")}
                            />
                          )
                        )}
                      </span>
                      <span className="min-w-0">
                        <b className="truncate block">{x.Name}</b>
                        <small className="truncate">
                          {device(x.node)}
                          {parent && " / " + parent}
                        </small>
                      </span>
                      <small>{x.Count} 项</small>
                    </button>
                  );
                }
                const Icon =
                  (
                    {
                      folder: Folder,
                      audio: Music,
                      video: Clapperboard,
                      photo: Photo,
                    } as Record<string, typeof File>
                  )[kind(x)] || FileText;
                const off = !info[x.node];
                return (
                  <div
                    className={"row " + (off ? "muted" : "")}
                    key={x.node + (x.ID || x.Path)}
                  >
                    <button
                      disabled={off}
                      onClick={() => open(x)}
                      className="entry"
                    >
                      <div className={"glyph " + kind(x)}>
                        {kind(x) === "video" && !trash && !off ? (
                          <VideoPoster x={x} />
                        ) : kind(x) === "photo" && !trash && !off ? (
                          <img
                            loading="lazy"
                            src={link(x, "thumb")}
                            alt="图片"
                          />
                        ) : (
                          <Icon />
                        )}
                      </div>
                      <span className="min-w-0">
                        <b className="truncate block">{x.Name}</b>
                        <small>
                          {x.Mount
                            ? canWrite(x.node, x.Path)
                              ? "可读写"
                              : "只读"
                            : off
                              ? "来源离线"
                              : quick
                                ? x.Ref
                                  ? "引用"
                                  : "副本"
                                : x.Original || (!files ? x.Path : "")}
                          <span className="mobile-meta">
                            {" "}
                            {device(x.node)} {!x.Dir && size(x.Size)}
                          </span>
                        </small>
                      </span>
                    </button>
                    <span className="truncate">{device(x.node)}</span>
                    <span>{x.Dir ? "—" : size(x.Size)}</span>
                    <span>
                      {x.Mount
                        ? "—"
                        : x.Status ||
                          new Date(x.Time).toLocaleString("zh-CN", {
                            month: "2-digit",
                            day: "2-digit",
                            hour: "2-digit",
                            minute: "2-digit",
                          })}
                    </span>
                    <div className="actions">
                      {!x.Dir && !off && !trash && (
                        <a title="下载" href={link(x, "file", "1")}>
                          <Download />
                        </a>
                      )}
                      {x.Mount ? (
                        <button title="打开目录" onClick={() => open(x)}>
                          <ChevronRight />
                        </button>
                      ) : (
                        <button
                          title="更多操作"
                          disabled={off}
                          onClick={() => more(x)}
                        >
                          <Ellipsis />
                        </button>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
            {filtered.length > limit && (
              <div ref={sentinel} className="py-4 text-center">
                正在加载…
              </div>
            )}
            {!filtered.length && (
              <div className="empty">
                <Inbox />
                <h2>{blank}</h2>
                <p>
                  {loading
                    ? ""
                    : files && !sources.some((id) => info[id]?.Shared)
                      ? "请在来源节点的客户端选择目录并授权。"
                      : quick
                        ? "在线节点分享的文件会出现在这里。"
                        : ""}
                </p>
              </div>
            )}
          </>
        )}
      </main>
      {item && (
        <Modal close={() => menu(undefined)}>
          <h2 className="break-all pr-8">{item.Name}</h2>
          <p className="hint break-all">
            {device(item.node)} · {!item.Dir && size(item.Size)}{" "}
            {new Date(item.Time).toLocaleString()}
            <br />
            {item.Original || (!quick && item.Path)}
          </p>
          {trash ? (
            <Button
              onClick={() => {
                const to = prompt(
                  "恢复路径，可修改文件夹或名称",
                  item.Original,
                );
                if (to) action("restore", item, to);
              }}
            >
              恢复到…
            </Button>
          ) : (
            <>
              {!item.Dir && (
                <Button
                  variant="ghost"
                  onClick={() => {
                    mark("favorites", item);
                    menu(undefined);
                  }}
                >
                  <Star />
                  {saved("favorites").some(
                    (t) => t.node === item.node && t.Path === item.Path,
                  )
                    ? "取消收藏"
                    : "收藏"}
                </Button>
              )}
              {!item.Dir && (
                <Button asChild variant="outline">
                  <a href={link(item, "file", "1")}>下载到浏览器</a>
                </Button>
              )}
              {item.node === me &&
                s.Personal &&
                (quick ? (
                  <Button
                    variant="outline"
                    onClick={() =>
                      confirm("撤回此条目？已保存的文件不受影响。") &&
                      action("withdraw", item)
                    }
                  >
                    撤回快传
                  </Button>
                ) : (
                  !item.Dir && (
                    <Button
                      variant="outline"
                      onClick={() =>
                        confirm(
                          "添加引用后，所有获准快传成员都可以读取此文件。继续？",
                        ) && action("publish", item)
                      }
                    >
                      添加到快传区
                    </Button>
                  )
                ))}
              {!quick && !item.Mount && canWrite(item.node, item.Path) && (
                <>
                  <Button
                    variant="outline"
                    onClick={() => {
                      const to = prompt(
                        "移动或重命名，填写资源内的完整相对路径",
                        item.Path,
                      );
                      if (to && to !== item.Path) action("move", item, to);
                    }}
                  >
                    移动或重命名
                  </Button>
                  <Button
                    variant="ghost"
                    className="text-red-700"
                    onClick={() =>
                      confirm("将「" + item.Name + "」移到来源节点回收站？") &&
                      action("delete", item)
                    }
                  >
                    移至回收站
                  </Button>
                </>
              )}
            </>
          )}
        </Modal>
      )}
      {preview && (
        <Suspense fallback={<div className="toast">正在打开…</div>}>
          <Preview
            scope={scope}
            key={preview.node + preview.Path}
            x={preview}
            close={() => view(undefined)}
            step={(d) => {
              const photos = filtered.filter(
                (x) => kind(x) === "photo" && info[x.node],
              );
              const i = photos.findIndex(
                (x) => x.node === preview.node && x.Path === preview.Path,
              );
              view(photos[(i + d + photos.length) % photos.length]);
            }}
          />
        </Suspense>
      )}
    </div>
  );
}
function App() {
  const [s, set] = useState<State>(),
    [ready, done] = useState(false);
  const latest = useRef(0);
  const refresh = async () => {
    const current = ++latest.current;
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 4000);
    try {
      const next = state.parse(
        await api("state", {}, undefined, controller.signal),
      );
      if (current !== latest.current) return;
      if (next.Account && location.hash.startsWith("#join=")) {
        sessionStorage.setItem("tofo.invitation", location.href);
        location.hash = "/?page=spaces&action=join";
        window.dispatchEvent(new Event("space-action"));
      }
      set((old) => (JSON.stringify(old) === JSON.stringify(next) ? old : next));
    } catch (e) {
      if (current !== latest.current) return;
      if ((e as { status?: number }).status === 401) set(undefined);
      else toast("服务暂时无响应，正在重连…");
    } finally {
      clearTimeout(timeout);
      if (current === latest.current) done(true);
    }
  };
  useEffect(() => {
    const receive = () => {
      refresh();
    };
    window.addEventListener("tofo-login", receive);
    if (bindToken) done(true);
    else refresh();
    return () => window.removeEventListener("tofo-login", receive);
  }, []);
  useEffect(() => {
    if (s) {
      const poll = () => {
        if (!document.hidden) {
          if (s?.Account) refreshRoutes().catch(() => {});
          refresh();
        }
      };
      const t = setInterval(poll, 4500);
      document.addEventListener("visibilitychange", poll);
      return () => {
        clearInterval(t);
        document.removeEventListener("visibilitychange", poll);
      };
    }
  }, [s?.Account]);
  return (
    <>
      {s ? (
        <Workspace
          key={s.Instance}
          s={s}
          refresh={refresh}
          logout={async () => {
            try {
              await api("logout", {}, {});
            } catch (e) {
              toast(e);
              return;
            }
            forgetSession();
            location.hash = "";
            latest.current++;
            set(undefined);
          }}
        />
      ) : (
        ready && (
          <div className="login">
            <div className="welcomeLogin">
              <Login local={!!bindToken} />
            </div>
          </div>
        )
      )}
      <Toast />
    </>
  );
}
createRoot(document.getElementById("root")!).render(
  <HashRouter>
    <App />
  </HashRouter>,
);
