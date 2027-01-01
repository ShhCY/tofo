import { Deposit, ticket, Receive } from "./Inbox";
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
import { Devices, Overview, AddDevice } from "./Devices";
import { Access } from "./Access";
import {
  Security,
  Switcher,
  forgetSession,
  refreshRoutes,
  Login,
  Spaces,
} from "./Account";
import { Checks, checkID } from "./Checks";
import { House, Star, History, Users, Activity, KeyRound } from "lucide-react";
import "./style.css";
const Preview = lazy(() => import("./Preview"));
const nav = {
  home: ["首页", House],
  favorites: ["收藏", Star],
  recent: ["最近", History],
  spaces: ["空间管理", Users],
  security: ["账号与安全", KeyRound],
  access: ["当前访问", Users],
  belongs: ["所属空间", House],
  checks: ["后台运行检测", Activity],
  account: ["账号", KeyRound],
  quick: ["快传", Send],
  device: ["节点概览", Monitor],
  files: ["文件", Folder],
  photo: ["相册", Images],
  media: ["影音", Clapperboard],
  docs: ["文档", FileText],
  task: ["传输任务", ArrowRightLeft],
  trash: ["回收站", Trash2],
  devices: ["节点管理", MonitorSmartphone],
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
    task = page === "task",
    trash = page === "trash",
    manage = page === "devices",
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
    "access",
    "belongs",
    "account",
    "checks",
  ].includes(page);
  const scope =
    "tofo:" +
    s.Me.ID +
    ":" +
    (s.Account || s.Visitor
      ? s.Instance?.slice(40)
      : s.Owner
        ? "local"
        : "guest");
  function saved(k: string): Item[] {
    return JSON.parse(localStorage.getItem(scope + k) || "[]");
  }
  function mark(k: string, x: Item) {
    const old = saved(k),
      next = old.filter((t) => t.Path !== x.Path || t.node !== x.node);
    if (k === "recent" || old.length === next.length) next.unshift(x);
    localStorage.setItem(scope + k, JSON.stringify(next.slice(0, 200)));
  }
  const [mount, chooseMount] = useState("");
  const [adding, add] = useState(false),
    [limit, showMore] = useState(80);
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
    [copy, dest] = useState(""),
    [target, change] = useState(""),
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
  const openAdd = () => {
    toggle(false);
    add(true);
  };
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
    if (extra || manage || overview) return;
    const fresh = manual.current;
    manual.current = false;
    const controllers = new Map<string, AbortController>();
    async function read(id: string, retry = false) {
      if (
        !info[id] ||
        (!quick && !task && !info[id].Shared) ||
        controllers.has(id)
      )
        return;
      const op =
        files || inside ? "list" : quick || trash || task ? page : "scan";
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
    const t = task || quick ? setInterval(poll, task ? 2000 : 6000) : undefined;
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
      ? s.Owner || s.Personal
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
        (quick || task || info[id].Shared) &&
        rows[id] === undefined &&
        !failed[id]),
  );
  const filtered = useMemo(
    () =>
      sources
        .flatMap((id) =>
          !quick && !task && !info[id]?.Shared ? [] : rows[id] || [],
        )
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
  const offline = sources.filter((id) => info[id] === null),
    pending = Object.keys(s.Pending).length;
  async function upload(batch: File[]) {
    if (!canUpload || busy || !batch.length) return;
    try {
      for (const f of batch) {
        progress("正在上传 " + f.name);
        await api(
          quick ? "drop" : "upload",
          {
            node: quick ? me : node,
            path: quick ? f.name : join(path, f.name),
          },
          f,
        );
      }
      toast(quick ? "已添加到本机快传区" : "上传完成");
      if (quick && selected && selected !== me) go("quick");
    } catch (e) {
      toast(e);
    } finally {
      progress("");
      reload();
    }
  }
  function open(x: Item) {
    if (folders) return go(page, x.node, x.Path, "folder");
    if (trash || task) return more(x);
    if (x.Dir) go("files", x.node, x.Path);
    else {
      mark("recent", x);
      view(x);
    }
  }
  function more(x: Item) {
    menu(x);
    dest("");
    change(x.Name);
  }
  async function action(op: string, x: Item, to = "") {
    try {
      if (op === "copy") {
        const ticket = await api<string>(
          "grant",
          { node: x.node, path: x.Path, dest: copy },
          {},
        );
        await api(
          "copy",
          { node: copy, to: join(mount, target), source: x.node, ticket },
          {},
        );
        go("task");
      } else
        await api(op, { node: x.node, path: x.ID || x.Path || "", to }, {});
      menu(undefined);
      toast(
        (
          {
            publish: "已添加引用，获准成员可读取此文件",
            delete: "已移至回收站",
            copy: "目标节点已接收任务",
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
            : task
              ? "暂无传输任务"
              : "这里还没有文件";
  const allowed = ids.filter((id) => info[id]?.Writable);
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
        {p === "devices" && pending > 0 && <b>{pending}</b>}
      </button>
    );
  }
  const sidebar = (
    <aside>
      <Brand />
      {s.Account && <Switcher />}
      <nav>
        {linkTo("home")}
        {linkTo("favorites")}
        {linkTo("recent")}
        <div className="groupname">内容</div>
        {linkTo("files")}
        {linkTo("photo")}
        {linkTo("media")}
        {linkTo("docs")}
      </nav>
      <div className="groupname">节点</div>
      <div className="nodeList">
        {ids.map((id) => {
          const Icon = peers[id].Mobile ? Smartphone : Monitor;
          return (
            <button
              key={id}
              className={"node " + (overview && id === node ? "active" : "")}
              onClick={() => go("device", id)}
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
      </div>
      <nav>
        <div className="groupname">工具</div>
        {!s.Visitor && (!s.Account || s.Personal) && linkTo("quick")}{" "}
        {s.Account && (
          <>
            {linkTo("spaces")}
            {linkTo("security")}
            <button onClick={logout}>切换账号</button>
          </>
        )}
        {s.Personal && linkTo("trash")}
      </nav>
      {s.Owner && (
        <nav>
          <div className="groupname">管理</div>
          {linkTo("task")}
          {linkTo("trash")}
          {linkTo("access")}
          {linkTo("belongs")}
          {linkTo("devices")}
          {linkTo("account")}
          {linkTo("checks")}
        </nav>
      )}
      <footer>
        <button onClick={logout}>
          <LogOut />
          退出登录
        </button>
        <small>Tofo · 0.7.0 α2</small>
      </footer>
    </aside>
  );
  return (
    <div className={drawer ? "app drawer" : "app"}>
      {sidebar}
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
          <h1>{nav[page][0]}</h1>
          <div className="flex-1" />
          {!extra && !manage && (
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
        {pending > 0 && !manage && (
          <button className="warn" onClick={() => go("devices")}>
            有 {pending} 个节点请求配对，前往确认 →
          </button>
        )}
        {busy && <div className="warn">{busy}，请保持网页打开</div>}
        {extra ? (
          <div className="dashboard">
            {page === "security" && s.Account ? (
              <Security />
            ) : page === "access" || page === "belongs" ? (
              s.Owner && <Access spaces={page === "belongs"} />
            ) : page === "spaces" ? (
              <Spaces />
            ) : page === "account" ? (
              <Login local />
            ) : page === "checks" ? (
              <Checks />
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
                        onClick={() => go("files", me)}
                      >
                        浏览资源 →
                      </button>
                    </section>
                    <div className="shortcuts">
                      {linkTo("photo")}
                      {linkTo("media")}
                      {linkTo("docs")}
                    </div>
                    <h2>最近打开</h2>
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
        ) : manage ? (
          <Devices s={s} info={info} refresh={reload} go={go} add={openAdd} />
        ) : (
          <>
            {quick && s.Owner && <Receive />}
            {quick && (s.Owner || s.Personal) && (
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
                    ，可随时撤回。已有文件也可从「文件」添加。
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
              {!task && (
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
              )}
            </div>
            {!grid && !folders && (
              <div className="row labels">
                <span>名称 · {filtered.length}</span>
                <span>来源节点</span>
                <span>大小</span>
                <span>
                  {task
                    ? "状态"
                    : quick
                      ? "分享时间"
                      : trash
                        ? "删除时间"
                        : "修改时间"}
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
                        {kind(x) === "video" && !trash && !task && !off ? (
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
                                : task
                                  ? x.Status
                                  : x.Original || (!files ? x.Path : "")}
                          <span className="mobile-meta">
                            {" "}
                            {device(x.node)} {!x.Dir && size(x.Size)}
                          </span>
                        </small>
                        {task && x.Status === "复制中" && (
                          <progress value={x.Done} max={x.Size || 1} />
                        )}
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
                      {!x.Dir && !off && !task && !trash && (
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
                {!loading &&
                  (files || quick) &&
                  s.Owner &&
                  !ids.slice(1).length && (
                    <button
                      className="text-primary mt-4"
                      onClick={() => go("account")}
                    >
                      登录账号以访问我的空间 →
                    </button>
                  )}
              </div>
            )}
          </>
        )}
      </main>
      {adding && (
        <Modal close={() => add(false)}>
          <AddDevice
            key={s.Me.ID}
            s={s}
            refresh={reload}
            close={() => add(false)}
          />
        </Modal>
      )}
      {item && (
        <Modal close={() => menu(undefined)}>
          <h2 className="break-all pr-8">{item.Name}</h2>
          <p className="hint break-all">
            {device(item.node)} · {!item.Dir && size(item.Size)}{" "}
            {new Date(item.Time).toLocaleString()}
            <br />
            {item.Original || (!quick && item.Path)}
          </p>
          {copy ? (
            <>
              <label>
                保存到
                <select
                  value={copy}
                  onChange={(e) => {
                    dest(e.target.value);
                    chooseMount(
                      info[e.target.value]?.Mounts?.find((m) => m.Writable)
                        ?.Alias || "",
                    );
                  }}
                >
                  {allowed.map((id) => (
                    <option key={id} value={id}>
                      {device(id)}
                    </option>
                  ))}
                </select>
              </label>
              {!!info[copy]?.Mounts?.length && (
                <label>
                  资源
                  <select
                    value={mount}
                    onChange={(e) => chooseMount(e.target.value)}
                  >
                    {info[copy]?.Mounts?.filter((m) => m.Writable).map((m) => (
                      <option key={m.Alias}>{m.Alias}</option>
                    ))}
                  </select>
                </label>
              )}
              <label>
                目标路径（含文件名，相对资源）
                <input
                  value={target}
                  onChange={(e) => change(e.target.value)}
                />
              </label>
              <Button
                disabled={
                  !allowed.includes(copy) ||
                  (!!info[copy]?.Mounts?.length && !canWrite(copy, mount))
                }
                onClick={() => action("copy", item)}
              >
                <Check />
                开始复制
              </Button>
            </>
          ) : (
            <>
              {task ? (
                <>
                  <p>
                    {item.Status} · {size(item.Done || 0)} / {size(item.Size)}
                  </p>
                  {["准备中", "复制中"].includes(item.Status!) && (
                    <Button
                      variant="outline"
                      onClick={() => action("cancel", item)}
                    >
                      取消任务
                    </Button>
                  )}
                </>
              ) : trash ? (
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
                  {!item.Dir && s.Owner && (
                    <Button
                      variant="outline"
                      disabled={!allowed.length}
                      onClick={() => {
                        change(
                          !quick && allowed[0] === item.node
                            ? "副本-" + item.Name
                            : item.Name,
                        );
                        chooseMount(
                          info[allowed[0]]?.Mounts?.find((m) => m.Writable)
                            ?.Alias || "",
                        );
                        dest(allowed[0]);
                      }}
                    >
                      {allowed.length ? "复制到节点…" : "没有可写目录"}
                    </Button>
                  )}
                  {item.node === me &&
                    s.Owner &&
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
                          confirm(
                            "将「" + item.Name + "」移到来源节点回收站？",
                          ) && action("delete", item)
                        }
                      >
                        移至回收站
                      </Button>
                    </>
                  )}
                </>
              )}
            </>
          )}
        </Modal>
      )}
      {preview && (
        <Suspense fallback={<div className="toast">正在打开…</div>}>
          <Preview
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
const owner = location.hash.startsWith("#owner=")
    ? location.hash.slice(7).split("&")[0]
    : "",
  invited = location.hash.startsWith("#pair=");
if (owner)
  history.replaceState(
    null,
    "",
    location.pathname +
      (location.hash.includes("&page=")
        ? "#/?page=" + location.hash.split("&page=")[1]
        : ""),
  );
function App() {
  const [s, set] = useState<State>(),
    [secret, enter] = useState(""),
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
  async function login(Secret: string) {
    try {
      await api("login", {}, { Secret });
      enter("");
    } catch (e) {
      toast(e);
    }
    await refresh();
  }
  useEffect(() => {
    const receive = () => {
      refresh();
    };
    window.addEventListener("tofo-login", receive);
    if (owner) {
      forgetSession();
      login(owner);
    } else refresh();
    return () => window.removeEventListener("tofo-login", receive);
  }, []);
  useEffect(() => {
    if (s || location.hostname === "127.0.0.1") {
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
  }, [s?.Owner, s?.Account]);
  return (
    <>
      {s ? (
        <Workspace
          key={s.Instance}
          s={s}
          refresh={refresh}
          logout={async () => {
            await api("logout", {}, {});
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
              <Login local={false} />
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  login(secret);
                }}
              >
                <Brand />
                <details>
                  <summary>旧版只读访问</summary>
                  <p className="hint">
                    {invited
                      ? "请在本机 Tofo 的节点管理页粘贴此邀请链接，完成配对。"
                      : "输入来源节点提供的只读口令。管理本机请从客户端开始来去。"}
                  </p>
                  <input
                    type="password"
                    autoComplete="current-password"
                    required
                    placeholder="访问口令"
                    value={secret}
                    onChange={(e) => enter(e.target.value)}
                  />
                  <Button>登录</Button>
                </details>
              </form>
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
    {ticket ? (
      <div className="login">
        <Deposit />
        <Toast />
      </div>
    ) : checkID ? (
      <div className="login">
        <Checks />
        <Toast />
      </div>
    ) : (
      <App />
    )}
  </HashRouter>,
);
