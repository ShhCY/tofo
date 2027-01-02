import { create } from "zustand";
import { z } from "zod";
const peer = z.object({
  Name: z.string(),
  ID: z.string(),
  Mobile: z.boolean(),
  Access: z.string(),
  Addr: z.string(),
});
export const state = z.object({
  Instance: z.string().optional(),
  Me: peer,
  Owner: z.boolean(),
  Personal: z.boolean().optional(),
  Quick:z.boolean().optional(),
  Visitor: z.boolean().optional(),
  Account: z.boolean().optional(),
  Peers: z.record(z.string(), peer).default({}),
  Group: z.string().default("只读访问"),
  Guest: z.string().optional(),
  Pending: z.record(z.string(), z.object({ Peer: peer })).default({}),
  URLs: z.array(z.string()).default([]),
});
export type State = z.infer<typeof state>;
export type Peer = z.infer<typeof peer>;
export type Info = {
  Mounts?: {
    Alias: string;
    Upload?: boolean;
    Writable: boolean;
    Indexed: boolean;
    Capacity: number[];
  }[];
  Shared: boolean;
  Writable: boolean;
  Alias: string;
  Access: string;
  Capacity: number[];
};
export type Item = {
  Mount?: boolean;
  ReadOnly?: boolean;
  Name: string;
  Path: string;
  Dir: boolean;
  Size: number;
  Time: number;
  Ref: boolean;
  Original?: string;
  node: string;
  Status?: string;
  Done?: number;
  ID?: string;
  Created?: number;
  Count?: number;
  Cover?: string;
};
type Params = Record<string, string>;
export function url(action: string, params: Params = {}) {
  return "/api/" + action + "?" + new URLSearchParams(params);
}
export function link(x: Item, action = "file", dl = "") {
  return url(action, { node: x.node, path: x.Path, dl });
}
export async function api<T = unknown>(
  action: string,
  params: Params = {},
  body?: File | Params,
  signal?: AbortSignal,
) {
  const res = await fetch(
    url(action, params),
    body === undefined
      ? { signal }
      : {
          method: "POST",
          headers: { "X-Tofo": "1" },
          body: body instanceof File ? body : JSON.stringify(body),
        },
  );
  if (!res.ok)
    throw Object.assign(new Error((await res.text()).trim() || "请求未完成"), {
      status: res.status,
    });
  return (await res.json()) as T;
}
export function size(n: number) {
  let i = 0;
  while (n >= 1024 && i < 4) {
    n /= 1024;
    i++;
  }
  return n.toFixed(i ? 1 : 0) + " " + ["B", "KB", "MB", "GB", "TB"][i];
}
export function kind(x: Item) {
  if (x.Dir) return "folder";
  const ext = x.Name.split(".").pop()?.toLowerCase() || "-";
  for (const [k, v] of Object.entries({
    photo: "png jpg jpeg webp gif bmp avif",
    video: "mp4 webm m4v ogv mov mkv avi",
    audio: "mp3 ogg wav flac m4a",
    text: "txt yaml yml css js ts json csv log xml html ini go py rs java",
    md: "md markdown",
    pdf: "pdf",
  }))
    if (v.split(" ").includes(ext)) return k;
  return "file";
}
export const useToast = create<{ msg: string }>(() => ({ msg: "" }));
let timer: number;
export function toast(msg: unknown) {
  clearTimeout(timer);
  useToast.setState({ msg: String(msg instanceof Error ? msg.message : msg) });
  timer = window.setTimeout(() => useToast.setState({ msg: "" }), 3800);
}
export const join = (...parts: string[]) => parts.filter(Boolean).join("/");
