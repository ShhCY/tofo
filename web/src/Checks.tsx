import { useState, useEffect } from "react";
import { QRCodeSVG } from "qrcode.react";
import { api, toast } from "./api";
type Run = {
  ID: string;
  URL: string;
  Proof: string;
  Mode: string;
  Deadline: number;
  Start: number;
  Samples: number[] | null;
  Finished: boolean;
};
export const checkID = location.hash.startsWith("#check=")
  ? location.hash.slice(7)
  : "";
const clock = (n: number) =>
  Math.floor(n / 60) + ":" + String(n % 60).padStart(2, "0");
const cache = "tofo.lastCheck";
export function Checks() {
  const [mode, pick] = useState("10"),
    [run, set] = useState<Run>(),
    [now, tick] = useState(Date.now()),
    [error, fail] = useState("");
  const remote = !!checkID;
  useEffect(() => {
    let stopped = false;
    async function observe() {
      const saved = sessionStorage.getItem("probe:" + checkID);
      const x: Run = saved
        ? JSON.parse(saved)
        : await api<Run>("check-join", {}, { ID: checkID });
      if (!saved) {
        x.Start = Date.now() / 1000;
        sessionStorage.setItem("probe:" + checkID, JSON.stringify(x));
      }
      const samples = x.Samples || [];
      const offsets =
        x.Mode === "30"
          ? [60, 240, 540, 1140, 1800]
          : Array.from(
              { length: x.Mode === "2" ? 24 : 40 },
              (_, i) => (i + 1) * (x.Mode === "2" ? 5 : 15),
            );
      const start = x.Start * 1000;
      set({ ...x, Samples: samples });
      const send = (last: boolean) =>
        fetch("/api/check-ping", {
          method: "POST",
          headers: { "X-Tofo": "1" },
          signal: AbortSignal.timeout(4000),
          body: JSON.stringify({
            ID: checkID,
            Proof: x.Proof,
            Samples: samples,
            Finished: last,
          }),
        }).then((r) => {
          if (!r.ok) throw Error("检测已结束");
        });
      for (const t of offsets.slice(samples.length)) {
        await new Promise((res) =>
          setTimeout(res, Math.max(0, start + t * 1000 - Date.now())),
        );
        if (stopped) return;
        const before = Date.now();
        if (before - start > t * 1000 + 4000) samples.push(-1);
        else {
          try {
            await send(false);
            samples.push(Math.max(1, Date.now() - before));
          } catch {
            samples.push(0);
          }
        }
        x.Samples = [...samples];
        x.Finished = samples.length === offsets.length;
        sessionStorage.setItem("probe:" + checkID, JSON.stringify(x));
        localStorage.setItem(cache, JSON.stringify(x));
        set({ ...x });
      }
      await send(true);
    }
    if (remote) observe().catch((e) => fail(String(e)));
    const timer = setInterval(() => tick(Date.now()), 1000);
    return () => {
      stopped = true;
      clearInterval(timer);
    };
  }, []);
  useEffect(() => {
    if (remote || !run?.ID || run.Finished) return;
    const timer = setInterval(
      () =>
        api<Run>("check-status", {}, { ID: run.ID })
          .then((r) => {
            set({ ...r, ID: run.ID, URL: run.URL });
            if (r.Finished) localStorage.setItem(cache, JSON.stringify(r));
          })
          .catch((e) => {
            clearInterval(timer);
            fail(String(e));
          }),
      1500,
    );
    return () => clearInterval(timer);
  }, [run?.ID, run?.Finished]);
  const a = run?.Samples || [],
    bad = a.filter((v) => v === 0).length,
    skip = a.filter((v) => v < 0).length;
  return (
    <section className="settings">
      <h2>
        {!run
          ? "选择检测方式"
          : run.Finished
            ? "检测报告"
            : run.Start
              ? "检测进行中"
              : "等待连接"}
      </h2>
      {error && <p>{error}</p>}
      {!run && !remote && (
        <>
          <button
            onClick={() =>
              fetch("/api/health")
                .then((r) =>
                  toast(r.ok ? "本机自检正常，未验证外部访问" : "本机自检失败"),
                )
                .catch(toast)
            }
          >
            本机检测
          </button>
          <h3>外部访问检测</h3>
          <div>
            {["2", "10", "30"].map((m, i) => (
              <button
                key={m}
                className={mode === m ? "primary" : ""}
                onClick={() => pick(m)}
              >
                {["快速", "标准", "静默"][i]} {m} 分钟
              </button>
            ))}
          </div>
          {mode === "30" && <small>验证长时间无人访问后能否正常连接</small>}
          <button
            className="primary"
            onClick={() =>
              api<Run>("check-new", {}, { Mode: mode })
                .then((x) => set({ ...x, Mode: mode }))
                .catch(toast)
            }
          >
            生成检测链接
          </button>
          {localStorage.getItem(cache) && (
            <button
              onClick={() => set(JSON.parse(localStorage.getItem(cache)!))}
            >
              上次检测报告
            </button>
          )}
        </>
      )}
      {run && !run.Start && (
        <>
          <QRCodeSVG value={run.URL} size={180} marginSize={4} />
          <p>请用另一台设备扫码，连接后计时</p>
          <input readOnly value={run.URL} />
          <button
            onClick={() =>
              navigator.clipboard
                .writeText(run.URL)
                .then(() => toast("已复制"))
                .catch(toast)
            }
          >
            复制链接
          </button>
        </>
      )}
      {run?.Start ? (
        <>
          {!run.Finished && (
            <>
              <strong style={{ fontSize: 40 }}>
                剩余{" "}
                {clock(
                  Math.max(
                    0,
                    Math.ceil(run.Start + Number(run.Mode) * 60 - now / 1000),
                  ),
                )}
              </strong>
              <p>
                {remote
                  ? "保持此页面在前台，避免本机休眠。"
                  : "请将来去切至后台并锁屏，在另一台设备查看进度。"}
              </p>
            </>
          )}
          <div>
            已记录 {a.length}　成功 {a.length - skip - bad}　超时或失败 {bad}
            　漏测 {skip}
          </div>
          <div>
            {a.map((v, i) => (
              <i
                key={i}
                style={{
                  height: 14,
                  flex: 1,
                  background: v > 0 ? "#73b58c" : v === 0 ? "#ce9665" : "#888",
                }}
              />
            ))}
          </div>
          {bad > 0 && (
            <p>
              请求未完成。先确认两端仍在同一网络，再检查被测手机的「允许后台耗电」并重测。
            </p>
          )}
          {skip > 0 && <p>检测网页未按时运行。请保持检测屏幕亮起后重试。</p>}
        </>
      ) : null}
      {!remote && run && (
        <button
          onClick={() => {
            if (!run.Finished)
              api("check-cancel", {}, { ID: run.ID }).catch(toast);
            fail("");
            set(undefined);
          }}
        >
          {run.Finished ? "完成" : "取消检测"}
        </button>
      )}
    </section>
  );
}
