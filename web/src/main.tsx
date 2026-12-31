import { useState, useEffect, useRef, lazy, Suspense } from "react";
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
import { Devices } from "./Devices";
import "./style.css";
const Preview = lazy(() => import("./Preview"));
const nav = {
  quick: ["快传区", Send],
  files: ["文件", Folder],
  photo: ["相册", Images],
  media: ["影音", Clapperboard],
  docs: ["文档", FileText],
  task: ["传输任务", ArrowRightLeft],
  trash: ["回收站", Trash2],
  devices: ["设备管理", MonitorSmartphone],
} as const;
type Page = keyof typeof nav;
function Brand() {
  return (
    <div className="brand">
      <img src="/logo.svg" width="34" alt="" />
      来去 <span>Tofo</span>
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
    Object.hasOwn(nav, params.get("page") || "") ? params.get("page") : "quick"
  ) as Page;
  const path = params.get("path") || "",
    files = page === "files",
    quick = page === "quick",
    task = page === "task",
    trash = page === "trash",
    manage = page === "devices";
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
  function go(page: Page, node = "", path = "") {
    navigate({ page, node, path });
    toggle(false);
  }
  const group = JSON.stringify(s.Peers);
  const sources = files
    ? [node]
    : selected && Object.hasOwn(peers, selected)
      ? [node]
      : ids;
  const key = params.toString();
  useEffect(() => {
    search("");
    layout(page === "photo");
    view(undefined);
    menu(undefined);
    toggle(false);
    window.scrollTo(0, 0);
  }, [key]);
  useEffect(() => {
    let live = true;
    const poll = () =>
      ids.forEach(async (id) => {
        let i: Info | null = null;
        try {
          i = await api<Info>("info", { node: id });
        } catch (e) {
          if (live && (e as { status?: number }).status === 403)
            list((old) => ({ ...old, [id]: [] }));
        }
        if (live) status((prev) => ({ ...prev, [id]: i }));
      });
    poll();
    const t = setInterval(poll, 7000);
    return () => {
      live = false;
      clearInterval(t);
    };
  }, [group, rev]);
  const availability = sources
    .map((id) =>
      info[id] === null ? "-" : info[id]?.Shared ? "y" : info[id] ? "n" : "?",
    )
    .join("");
  useEffect(() => {
    let live = true;
    if (manage) return;
    const poll = () =>
      sources.forEach(async (id) => {
        if (!info[id] || (!quick && !task && !info[id].Shared)) return;
        const op = files ? "list" : quick || trash || task ? page : "scan";
        try {
          const v = await api<Item[]>(op, { node: id, path });
          if (live) {
            list((old) => ({
              ...old,
              [id]: v.map((x) => ({
                ...x,
                node: id,
                Time: x.Created || x.Time,
              })),
            }));
            errors((old) => ({ ...old, [id]: "" }));
          }
        } catch (e) {
          if (live && quick && (e as { status?: number }).status === 502) {
            // Preserve visible rows if the source went offline before the availability poll.
            status((old) => ({ ...old, [id]: null }));
            return;
          }
          if (live) list((old) => ({ ...old, [id]: [] }));
          if (live) errors((old) => ({ ...old, [id]: String(e) }));
        }
      });
    poll();
    const t = task || quick ? setInterval(poll, task ? 1500 : 5000) : undefined;
    return () => {
      live = false;
      clearInterval(t);
    };
  }, [key, group, availability, rev]);
  useEffect(() => {
    list({});
    errors({});
  }, [key, group]);
  const writable = info[node]?.Writable,
    canUpload = quick ? s.Owner : files && writable;
  const filtered = sources
    .flatMap((id) =>
      !quick && !task && !info[id]?.Shared ? [] : rows[id] || [],
    )
    .filter((x) => {
      const k = kind(x);
      return (
        x.Name.toLowerCase().includes(filter.toLowerCase()) &&
        (page === "photo"
          ? k === "photo"
          : page === "media"
            ? ["video", "audio"].includes(k)
            : page === "docs"
              ? ["pdf", "text", "md"].includes(k)
              : true)
      );
    })
    .sort(
      (a, b) =>
        Number(!!b.Dir) - Number(!!a.Dir) ||
        (sort === "name"
          ? a.Name.localeCompare(b.Name, "zh")
          : sort === "time"
            ? b.Time - a.Time
            : b.Size - a.Size),
    );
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
    if (trash || task) return more(x);
    if (x.Dir) go("files", x.node, x.Path);
    else view(x);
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
          { node: copy, to: target, source: x.node, ticket },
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
            copy: "目标设备已接收任务",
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
  const blank = filter
    ? "没有匹配的文件"
    : files && !info[node]?.Shared
      ? "暂无共享目录"
      : quick
        ? "还没有快传文件"
        : trash
          ? "回收站为空"
          : task
            ? "暂无传输任务"
            : "这里还没有文件";
  const allowed = ids.filter((id) => info[id]?.Writable);
  const sidebar = (
    <aside>
      <Brand />
      <nav>
        {(Object.keys(nav) as Page[]).map((p) => {
          const [name, Icon] = nav[p];
          return (
            <button
              key={p}
              className={p === page ? "active" : ""}
              onClick={() => go(p)}
            >
              <Icon />
              {name}
              {p === "devices" && pending > 0 && <b>{pending}</b>}
            </button>
          );
        })}
      </nav>
      <div className="groupname">
        <span className="truncate">{s.Group}</span>
        {s.Owner && (
          <button title="添加设备" onClick={() => go("devices")}>
            <Plus />
          </button>
        )}
      </div>
      {ids.map((id) => {
        const Icon = peers[id].Mobile ? Smartphone : Monitor;
        return (
          <button
            key={id}
            className={"node " + (files && id === node ? "active" : "")}
            onClick={() => go("files", id)}
          >
            <Icon />
            <span className="truncate">{device(id)}</span>
            <i className={info[id] ? "online" : ""} />
          </button>
        );
      })}
      <footer>
        <button onClick={logout}>
          <LogOut />
          退出登录
        </button>
        <small>Tofo · v0.1</small>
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
          {!manage && (
            <Button size="icon" variant="ghost" title="刷新" onClick={reload}>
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
            有 {pending} 个设备请求配对，前往确认 →
          </button>
        )}
        {busy && <div className="warn">{busy}，请保持网页打开</div>}
        {manage ? (
          <Devices s={s} info={info} refresh={reload} />
        ) : (
          <>
            {quick && s.Owner && (
              <button
                className={"hero " + (drag ? "over" : "")}
                onClick={() => input.current?.click()}
              >
                <div className="stamp">
                  <Send />
                </div>
                <div>
                  <h2>拖入文件，分享给已配对设备</h2>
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
            {files && (
              <div className="crumb">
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
                <small>{writable ? "读写" : "只读"}</small>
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
              {!files && (
                <select
                  aria-label="来源设备"
                  value={selected}
                  onChange={(e) => go(page, e.target.value)}
                >
                  <option value="">全部设备</option>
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
                  placeholder={files ? "搜索当前目录" : "搜索文件"}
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
            {!grid && (
              <div className="row labels">
                <span>名称 · {filtered.length}</span>
                <span>来源设备</span>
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
            <div className={grid ? "tiles" : ""}>
              {filtered.map((x) => {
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
                        {kind(x) === "photo" && !trash && !off ? (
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
                          {off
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
                      {x.Status ||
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
                      <button
                        title="更多操作"
                        disabled={off}
                        onClick={() => more(x)}
                      >
                        <Ellipsis />
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
            {!filtered.length && (
              <div className="empty">
                <Inbox />
                <h2>{blank}</h2>
                <p>
                  {files && !info[node]?.Shared
                    ? "请在来源设备的客户端选择目录并授权。"
                    : quick
                      ? "在线设备分享的文件会出现在这里。"
                      : ""}
                </p>
                {quick && s.Owner && !ids.slice(1).length && (
                  <button
                    className="text-primary mt-4"
                    onClick={() => go("devices")}
                  >
                    配对另一台设备 →
                  </button>
                )}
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
          {copy ? (
            <>
              <label>
                保存到
                <select value={copy} onChange={(e) => dest(e.target.value)}>
                  {allowed.map((id) => (
                    <option key={id} value={id}>
                      {device(id)}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                目标路径（含文件名，相对共享目录）
                <input
                  value={target}
                  onChange={(e) => change(e.target.value)}
                />
              </label>
              <Button onClick={() => action("copy", item)}>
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
                        dest(allowed[0]);
                      }}
                    >
                      {allowed.length ? "复制到设备…" : "没有可写目录"}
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
                  {!quick && info[item.node]?.Writable && (
                    <>
                      <Button
                        variant="outline"
                        onClick={() => {
                          const to = prompt(
                            "移动或重命名，填写共享目录内的完整相对路径",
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
                            "将「" + item.Name + "」移到来源设备回收站？",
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
const owner = location.hash.startsWith("#owner=") ? location.hash.slice(7) : "",
  invited = location.hash.startsWith("#pair=");
if (owner) history.replaceState(null, "", location.pathname);
function App() {
  const [s, set] = useState<State>(),
    [secret, enter] = useState(""),
    [ready, done] = useState(false);
  const refresh = async () => {
    try {
      set(state.parse(await api("state")));
    } catch {
      set(undefined);
    } finally {
      done(true);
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
    if (owner) login(owner);
    else refresh();
  }, []);
  useEffect(() => {
    if (s?.Owner) {
      const t = setInterval(refresh, 4500);
      return () => clearInterval(t);
    }
  }, [s?.Owner]);
  return (
    <>
      {s ? (
        <Workspace
          s={s}
          refresh={refresh}
          logout={async () => {
            await api("logout", {}, {});
            set(undefined);
          }}
        />
      ) : (
        ready && (
          <div className="login">
            <form
              onSubmit={(e) => {
                e.preventDefault();
                login(secret);
              }}
            >
              <Brand />
              <h2>访问共享文件</h2>
              <p className="hint">
                {invited
                  ? "请在本机 Tofo 的设备管理页粘贴此邀请链接，完成配对。"
                  : "输入来源设备提供的只读口令。管理本机请从客户端打开工作区。"}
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
            </form>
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
