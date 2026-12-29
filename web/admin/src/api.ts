import type {
  CatalogEntry,
  ExtensionInstallRequest,
  ExtensionPatch,
  ExtensionStatus,
  FileContent,
  FileList,
  FileStat,
  Health,
  PreviewResponse,
  SaveResult,
  SymlinkResult,
  UploadResult,
} from "./types";
import { encodeExtensionPath } from "./lib/path";

const STATUS_HINTS: Record<number, string> = {
  400: "The request was rejected. Check the path or file type.",
  401: "Authentication failed. Check that the admin token is configured.",
  403: "You are not allowed to perform this action.",
  404: "The requested item was not found.",
  409: "Conflict: the target changed or already exists.",
  413: "The file is too large for this operation.",
  500: "The server failed to process the request.",
  502: "The upstream service returned an invalid response.",
  503: "The service is unavailable or not configured.",
};

export class ApiError extends Error {
  status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

export function describeError(err: unknown): string {
  if (err instanceof ApiError) {
    return err.status > 0 ? `HTTP ${err.status}: ${err.message}` : err.message;
  }
  if (err instanceof Error) return err.message;
  if (typeof err === "string") return err;
  return "Unexpected error.";
}

export function errorStatus(err: unknown): number | null {
  return err instanceof ApiError && err.status > 0 ? err.status : null;
}

function query(params: Record<string, string>): string {
  return new URLSearchParams(params).toString();
}

async function toApiError(res: Response): Promise<ApiError> {
  let message = "";
  const contentType = res.headers.get("content-type") ?? "";
  try {
    if (contentType.includes("application/json")) {
      const body: unknown = await res.json();
      if (body && typeof body === "object" && "error" in body && typeof body.error === "string") {
        message = body.error;
      }
    } else {
      const text = (await res.text()).trim();
      if (text) message = text.slice(0, 500);
    }
  } catch {
    // Ignore malformed error bodies and use the status hint below.
  }
  if (!message) message = STATUS_HINTS[res.status] ?? `Request failed with HTTP ${res.status}.`;
  return new ApiError(message, res.status);
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, {
      credentials: "same-origin",
      ...init,
      headers: {
        Accept: "application/json",
        ...(init.body !== undefined ? { "Content-Type": "application/json" } : {}),
        ...(init.headers ?? {}),
      },
    });
  } catch {
    throw new ApiError("Network error: the admin API is unreachable.", 0);
  }
  if (!res.ok) throw await toApiError(res);
  if (res.status === 204) return undefined as T;
  const contentType = res.headers.get("content-type") ?? "";
  if (contentType.includes("application/json")) {
    try {
      return (await res.json()) as T;
    } catch {
      throw new ApiError("The server returned an invalid JSON response.", res.status);
    }
  }
  const text = await res.text();
  if (!text) return undefined as T;
  throw new ApiError("The server returned an unexpected response format.", res.status);
}

function jsonBody(method: string, body: unknown): RequestInit {
  return { method, body: JSON.stringify(body) };
}

export const adminApi = {
  health(): Promise<Health> {
    return request<Health>("/api/health");
  },

  listFiles(path: string): Promise<FileList> {
    return request<FileList>(`/api/files?${query({ path })}`);
  },

  statFile(path: string): Promise<FileStat> {
    return request<FileStat>(`/api/files/stat?${query({ path })}`);
  },

  readFile(path: string): Promise<FileContent> {
    return request<FileContent>(`/api/file?${query({ path })}`);
  },

  saveFile(input: { path: string; content: string; expectedMtime: string; expectedSize: number }): Promise<SaveResult> {
    return request<SaveResult>(`/api/file?${query({ path: input.path })}`, jsonBody("PUT", {
      content: input.content,
      expectedMtime: input.expectedMtime,
      expectedSize: input.expectedSize,
    }));
  },

  createFile(path: string, content = ""): Promise<SaveResult> {
    return request<SaveResult>("/api/files/create", jsonBody("POST", { path, content }));
  },

  makeDirectory(path: string): Promise<unknown> {
    return request<unknown>("/api/files/mkdir", jsonBody("POST", { path }));
  },

  renamePath(from: string, to: string): Promise<unknown> {
    return request<unknown>("/api/files/rename", jsonBody("POST", { from, to }));
  },

  deletePath(path: string, recursive: boolean): Promise<void> {
    return request<void>(`/api/files?${query({ path, recursive: recursive ? "true" : "false" })}`, { method: "DELETE" });
  },

  uploadFile(
    path: string,
    file: File,
    overwrite: boolean,
    onProgress?: (loaded: number, total: number) => void,
    signal?: AbortSignal,
  ): Promise<UploadResult> {
    return new Promise<UploadResult>((resolve, reject) => {
      if (signal?.aborted) {
        reject(new ApiError("Upload cancelled.", 0));
        return;
      }
      const xhr = new XMLHttpRequest();
      xhr.open("POST", `/api/files/upload?${query({ path, overwrite: overwrite ? "true" : "false" })}`);
      xhr.setRequestHeader("Accept", "application/json");
      xhr.setRequestHeader("Content-Type", file.type || "application/octet-stream");

      const abortHandler = () => xhr.abort();
      signal?.addEventListener("abort", abortHandler, { once: true });
      const cleanup = () => signal?.removeEventListener("abort", abortHandler);

      xhr.upload.onprogress = (event) => {
        if (event.lengthComputable && onProgress) onProgress(event.loaded, event.total);
      };
      xhr.onload = () => {
        cleanup();
        if (xhr.status >= 200 && xhr.status < 300) {
          try {
            resolve(JSON.parse(xhr.responseText) as UploadResult);
          } catch {
            reject(new ApiError("Upload succeeded but the response was invalid.", xhr.status));
          }
          return;
        }
        let message = "";
        try {
          const parsed: unknown = JSON.parse(xhr.responseText);
          if (parsed && typeof parsed === "object" && "error" in parsed && typeof parsed.error === "string") {
            message = parsed.error;
          }
        } catch {
          // Ignore malformed error bodies.
        }
        if (!message) message = STATUS_HINTS[xhr.status] ?? `Upload failed with HTTP ${xhr.status}.`;
        reject(new ApiError(message, xhr.status));
      };
      xhr.onerror = () => {
        cleanup();
        reject(new ApiError("Network error while uploading the file.", 0));
      };
      xhr.onabort = () => {
        cleanup();
        reject(new ApiError("Upload cancelled.", 0));
      };
      xhr.send(file);
    });
  },

  downloadUrl(path: string): string {
    return `/api/files/download?${query({ path })}`;
  },

  createSymlink(path: string, target: string): Promise<SymlinkResult> {
    return request<SymlinkResult>("/api/files/symlink", jsonBody("POST", { path, target }));
  },

  deleteSymlink(path: string): Promise<void> {
    return request<void>(`/api/files/symlink?${query({ path })}`, { method: "DELETE" });
  },

  getPreview(path: string): Promise<PreviewResponse> {
    return request<PreviewResponse>(`/api/preview?${query({ path })}`);
  },

  listExtensions(): Promise<ExtensionStatus[]> {
    return request<ExtensionStatus[]>("/api/extensions");
  },

  getExtension(path: string): Promise<ExtensionStatus> {
    return request<ExtensionStatus>(`/api/extensions/item/${encodeExtensionPath(path)}`);
  },

  patchExtension(path: string, patch: ExtensionPatch): Promise<ExtensionStatus> {
    return request<ExtensionStatus>(`/api/extensions/item/${encodeExtensionPath(path)}`, jsonBody("PATCH", patch));
  },

  installExtension(payload: ExtensionInstallRequest): Promise<ExtensionStatus> {
    return request<ExtensionStatus>("/api/extensions/install", jsonBody("POST", payload));
  },

  updateExtension(payload: ExtensionInstallRequest): Promise<ExtensionStatus> {
    return request<ExtensionStatus>("/api/extensions/update", jsonBody("POST", payload));
  },

  listCatalog(source: "native" | "community", pin: string): Promise<CatalogEntry[]> {
    return request<CatalogEntry[]>(`/api/extensions/catalog?${query({ source, pin })}`);
  },
};
