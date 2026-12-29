export function normalizeRel(input: string): string {
  const parts: string[] = [];
  for (const raw of input.replaceAll("\\", "/").split("/")) {
    if (!raw || raw === ".") continue;
    if (raw === "..") {
      if (parts.length > 0) parts.pop();
      continue;
    }
    parts.push(raw);
  }
  return parts.join("/");
}

export function joinPath(dir: string, name: string): string {
  const cleanName = name.trim();
  if (!cleanName) return normalizeRel(dir);
  return normalizeRel(dir ? `${dir}/${cleanName}` : cleanName);
}

export function basename(rel: string): string {
  const clean = normalizeRel(rel);
  const idx = clean.lastIndexOf("/");
  return idx === -1 ? clean : clean.slice(idx + 1);
}

export function dirname(rel: string): string {
  const clean = normalizeRel(rel);
  const idx = clean.lastIndexOf("/");
  return idx === -1 ? "" : clean.slice(0, idx);
}

/**
 * Returns a target path relative to `fromDir`, using `..` segments when needed.
 * Both arguments are paths relative to the uploads root.
 */
export function relativePath(fromDir: string, target: string): string {
  const fromParts = normalizeRel(fromDir).split("/").filter(Boolean);
  const toParts = normalizeRel(target).split("/").filter(Boolean);
  let shared = 0;
  while (shared < fromParts.length && shared < toParts.length && fromParts[shared] === toParts[shared]) {
    shared++;
  }
  const up = Array.from({ length: fromParts.length - shared }, () => "..");
  const down = toParts.slice(shared);
  return [...up, ...down].join("/");
}

export function encodeExtensionPath(path: string): string {
  return path
    .split("/")
    .filter((segment) => segment.length > 0)
    .map((segment) => encodeURIComponent(segment))
    .join("/");
}
