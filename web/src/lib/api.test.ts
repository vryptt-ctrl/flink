import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { listFiles, renameItem, setUnauthorizedHandler } from "./api";

function jsonResponse(body: unknown, status = 200) {
  return {
    ok: status >= 200 && status < 300,
    status,
    statusText: "",
    headers: new Headers({ "content-type": "application/json" }),
    json: async () => body,
  } as unknown as Response;
}

describe("api client", () => {
  const fetchMock = vi.fn();

  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    setUnauthorizedHandler(null);
  });

  it("notifies the unauthorized handler on 401", async () => {
    const handler = vi.fn();
    setUnauthorizedHandler(handler);
    fetchMock.mockResolvedValue(jsonResponse({ error: "authentication required" }, 401));

    await expect(listFiles("", "")).rejects.toThrow("authentication required");
    expect(handler).toHaveBeenCalled();
  });

  it("refreshes the CSRF token and retries once on 403", async () => {
    let actionCalls = 0;
    fetchMock.mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.startsWith("/api/me")) {
        return jsonResponse({ user: null, csrfToken: "fresh-token", setupRequired: false });
      }
      actionCalls++;
      if (actionCalls === 1) return jsonResponse({ error: "invalid CSRF token" }, 403);
      return jsonResponse({ notice: "ok" });
    });

    await expect(renameItem("", "a.txt", "b.txt")).resolves.toMatchObject({ notice: "ok" });
    expect(actionCalls).toBe(2);

    const retryInit = fetchMock.mock.calls.at(-1)?.[1] as RequestInit;
    const headers = new Headers(retryInit.headers);
    expect(headers.get("X-CSRF-Token")).toBe("fresh-token");
  });
});
