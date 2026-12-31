import { kind, type Item } from "./api";

export function matches(x: Item, page: string) {
  const k = kind(x);
  if (page === "photo") return k === "photo";
  if (page === "media") return k === "video" || k === "audio";
  if (page === "docs") return k === "pdf" || k === "text" || k === "md";
  return true;
}

// v0.1 peers return a flat scan. Keep the directory view during rolling updates.
export function collections(rows: Item[], page: string, alias: string) {
  if (!rows.length || rows[0].Count !== undefined) return rows;
  const groups = new Map<string, Item>();
  for (const file of rows) {
    if (!matches(file, page)) continue;
    const path = file.Path.split("/").slice(0, -1).join("/");
    let folder = groups.get(path);
    if (!folder) {
      folder = {
        ...file,
        Name: path.split("/").at(-1) || alias,
        Path: path,
        Time: 0,
        Size: 0,
        Count: 0,
      };
      groups.set(path, folder);
    }
    folder.Count = (folder.Count ?? 0) + 1;
    folder.Size += file.Size;
    if (file.Time >= folder.Time) {
      folder.Time = file.Time;
      if (page === "photo") folder.Cover = file.Path;
    }
  }
  return [...groups.values()];
}
