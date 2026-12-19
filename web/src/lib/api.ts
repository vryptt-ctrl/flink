export type User = { id: number; username: string; isAdmin: boolean };
export type SessionResponse = { user: User | null; csrfToken: string; setupRequired: boolean };

export type Crumb = { name: string; path: string };
export type FolderItem = { name: string; key: string };
export type FileItem = { name: string; key: string; size: number; modified: string; kind: string };
export type FilesResponse = {
  path: string;
  breadcrumb: Crumb[];
  folders: FolderItem[];
  files: FileItem[];
  query: string;
  truncated: boolean;
  nextToken: string;
};

export type PreviewResponse = { kind: string; url?: string; text?: string; truncated?: boolean };
export type ShareItem = { token: string; key: string; expiresAt: string; createdBy: string };
export type TrashItem = { id: string; originalKey: string; size: number; deletedAt: string; deletedBy: string };
export type AdminUser = { id: number; username: string; isAdmin: boolean; isActive: boolean; createdAt: string };
export type AuditEntry = { time: string; user: string; action: string; detail: string; ip: string };
export type AuditResponse = { entries: AuditEntry[]; page: number; pages: number };

let csrfToken = "";
let unauthorizedHandler: (() => void) | null = null;

export function getCSRFToken() {
  return csrfToken;
}

export function setUnauthorizedHandler(handler: (() => void) | null) {
  unauthorizedHandler = handler;
}

export class ApiError extends Error {
  status: number;

  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init: RequestInit = {}, retried = false): Promise<T> {
  const headers = new Headers(init.headers);
  const method = (init.method ?? "GET").toUpperCase();
  if (method !== "GET" && method !== "HEAD" && csrfToken) {
    headers.set("X-CSRF-Token", csrfToken);
  }

  const res = await fetch(path, { ...init, headers, credentials: "same-origin" });
  if (!res.ok) {
    let message = res.statusText || `HTTP ${res.status}`;
    try {
      const data = (await res.json()) as { error?: string };
      if (data.error) message = data.error;
    } catch {
    }

    if (res.status === 401 && !path.startsWith("/api/login")) {
      unauthorizedHandler?.();
    }

    if (res.status === 403 && !retried && !path.startsWith("/api/login")) {
      try {
        await getMe();
      } catch {
      }
      return request<T>(path, init, true);
    }

    throw new ApiError(res.status, message);
  }

  if (res.status === 204) return undefined as T;
  const type = res.headers.get("content-type") ?? "";
  if (type.includes("application/json")) return (await res.json()) as T;
  return res as unknown as T;
}

function jsonBody(body: unknown): RequestInit {
  return {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  };
}

export async function getMe(): Promise<SessionResponse> {
  const data = await request<SessionResponse>("/api/me");
  csrfToken = data.csrfToken;
  return data;
}

export async function login(username: string, password: string): Promise<SessionResponse> {
  const data = await request<SessionResponse>("/api/login", jsonBody({ username, password }));
  csrfToken = data.csrfToken;
  return data;
}

export async function setupAdmin(username: string, password: string): Promise<SessionResponse> {
  const data = await request<SessionResponse>("/api/setup", jsonBody({ username, password }));
  csrfToken = data.csrfToken;
  return data;
}

export async function logout(): Promise<void> {
  await request("/api/logout", { method: "POST" });
  csrfToken = "";
}

export function listFiles(path: string, query: string, continuation = "") {
  const params = new URLSearchParams();
  if (path) params.set("path", path);
  if (query) params.set("q", query);
  if (continuation) params.set("continuation", continuation);
  return request<FilesResponse>(`/api/files?${params.toString()}`);
}

export function createFolder(path: string, name: string) {
  return request<{ notice: string }>("/api/files/folder", jsonBody({ path, name }));
}

export function renameItem(path: string, key: string, name: string) {
  return request<{ notice: string }>("/api/files/rename", jsonBody({ path, key, name }));
}

export function copyItems(keys: string[], dest: string) {
  return request<{ notice: string }>("/api/files/copy", jsonBody({ keys, dest }));
}

export function moveItems(keys: string[], dest: string) {
  return request<{ notice: string }>("/api/files/move", jsonBody({ keys, dest }));
}

export function deleteItems(keys: string[]) {
  return request<{ notice: string }>("/api/files/delete", jsonBody({ keys }));
}

export function getPreview(key: string) {
  return request<PreviewResponse>(`/api/files/preview?key=${encodeURIComponent(key)}`);
}

export function downloadHref(key: string) {
  return `/api/files/download?key=${encodeURIComponent(key)}`;
}

export async function downloadZip(keys: string[]): Promise<void> {
  const res = await fetch("/api/files/zip", {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken },
    body: JSON.stringify({ keys }),
  });
  if (!res.ok) {
    let message = `HTTP ${res.status}`;
    try {
      const data = (await res.json()) as { error?: string };
      if (data.error) message = data.error;
    } catch {
    }
    throw new ApiError(res.status, message);
  }

  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = "flink-files.zip";
  anchor.click();
  URL.revokeObjectURL(url);
}

export function uploadFile(
  path: string,
  file: File,
  onProgress: (fraction: number) => void,
  signal?: AbortSignal,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", "/api/files/upload");
    xhr.setRequestHeader("X-CSRF-Token", csrfToken);

    const onAbort = () => xhr.abort();
    signal?.addEventListener("abort", onAbort, { once: true });
    const cleanup = () => signal?.removeEventListener("abort", onAbort);

    xhr.upload.addEventListener("progress", (event) => {
      if (event.lengthComputable) onProgress(event.loaded / event.total);
    });
    xhr.addEventListener("load", () => {
      cleanup();
      if (xhr.status >= 200 && xhr.status < 300) {
        resolve();
        return;
      }
      let message = `HTTP ${xhr.status}`;
      try {
        const data = JSON.parse(xhr.responseText) as { error?: string };
        if (data.error) message = data.error;
      } catch {
      }
      reject(new ApiError(xhr.status, message));
    });
    xhr.addEventListener("error", () => {
      cleanup();
      reject(new Error("network error"));
    });
    xhr.addEventListener("abort", () => {
      cleanup();
      reject(new DOMException("Upload canceled", "AbortError"));
    });

    const form = new FormData();
    form.append("path", path);
    form.append("file", file);
    xhr.send(form);
  });
}

export function listShares() {
  return request<{ items: ShareItem[] }>("/api/shares");
}

export function createShare(key: string, expires: string) {
  return request<{ token: string; expiresAt: string }>("/api/shares", jsonBody({ key, expires }));
}

export function revokeShare(token: string) {
  return request<{ notice: string }>("/api/shares/revoke", jsonBody({ token }));
}

export function listTrash() {
  return request<{ items: TrashItem[] }>("/api/trash");
}

export function restoreTrash(id: string) {
  return request<{ notice: string }>("/api/trash/restore", jsonBody({ id }));
}

export function purgeTrash(id: string) {
  return request<{ notice: string }>("/api/trash/purge", jsonBody({ id }));
}

export function emptyTrash() {
  return request<{ notice: string }>("/api/trash/empty", { method: "POST" });
}

export function listUsers() {
  return request<{ users: AdminUser[] }>("/api/admin/users");
}

export function createUser(username: string, password: string, isAdmin: boolean) {
  return request<{ user: AdminUser }>("/api/admin/users", jsonBody({ username, password, isAdmin }));
}

export function resetPassword(id: number, password: string) {
  return request<{ notice: string }>(`/api/admin/users/${id}/password`, jsonBody({ password }));
}

export function toggleUser(id: number) {
  return request<{ notice: string }>(`/api/admin/users/${id}/toggle`, { method: "POST" });
}

export function listAudit(page: number) {
  return request<AuditResponse>(`/api/admin/audit?page=${page}`);
}
