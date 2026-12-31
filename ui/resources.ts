// Local app mounts. The shell still decides what the authenticated app owns,
// what it may import and which calls need a person's approval.

export type Mount =
  | { kind: "document" }
  | { kind: "folder"; folder: string }
  | { kind: "service" | "graph"; tool: string; instance?: string };

function component(value: string): boolean {
  return typeof value === "string" && !!value && value !== "." && value !== ".." && !/[/\\\0]/.test(value);
}

/** Open mounts by their app-local aliases. HTTP operations return Response,
 * including the document's ETag, 412 conflicts and a turn's event stream. */
export function resources<T extends Record<string, Mount>>(token: string, mounts: T) {
  const origin = location.origin;
  const app = /^http:\/\/([a-z0-9][a-z0-9-]{0,62})(?:\.[a-z0-9-]+)?\.localhost(?::\d+)?$/.exec(origin)?.[1];
  if (!app || typeof token !== "string" || !token || /\s/.test(token)) throw new Error("local app token required");
  const controller = new AbortController();
  const { signal } = controller;

  function active() {
    signal.throwIfAborted();
    if (location.origin !== origin) throw new Error("app origin changed");
  }

  function request(path: string, method = "GET", body: BodyInit | null = null, headers: Record<string, string> = {}) {
    active();
    return fetch(origin + path, {
      method, body, signal, mode: "same-origin", credentials: "omit", redirect: "error", referrerPolicy: "strict-origin",
      headers: { Authorization: "Bearer " + token, ...headers },
    });
  }

  const json = { "Content-Type": "application/json" };
  function document() {
    const path = "/shell/apps/" + app + "/state";
    return {
      read: () => request(path),
      write(value: unknown, etag: string) {
        const body = JSON.stringify(value);
        if (body === undefined || typeof etag !== "string" || !etag) throw new Error("document and ETag required");
        return request(path, "PUT", body, { ...json, "If-Match": etag });
      },
    };
  }

  function folder(name: string) {
    if (!component(name) || [...name].length > 128) throw new Error("invalid folder name");
    const root = "/shell/folders/" + app + "/" + encodeURIComponent(name);
    const file = (op: string, path: string) => {
      if (!(op === "list" && path === "") && !path.split("/").every(component)) throw new Error("invalid folder path");
      return root + "?" + new URLSearchParams({ op, path });
    };
    return {
      list: (path = "") => request(file("list", path)),
      read: (path: string) => request(file("read", path)),
      write: (path: string, data: BodyInit) => request(file("write", path), "POST", data),
      mkdir: (path: string) => request(file("mkdir", path), "POST"),
      remove: () => request(root, "DELETE"),
    };
  }

  function agent(tool: string, instance?: string) {
    if (typeof tool !== "string" || !tool) throw new Error("tool name required");
    if (instance !== undefined && (typeof instance !== "string" || !instance)) throw new Error("invalid connector instance");
    return {
      /** The turn goes to the first driver in the person's Settings that can run. An earlier form named a driver
       * first, turn(driver, prompt): that name is ignored. */
      turn(...args: [prompt: string] | [driver: string, prompt: string]) {
        const prompt = args.at(-1);
        if (typeof prompt !== "string" || !prompt.trim()) throw new Error("prompt required");
        const body = JSON.stringify({ app, prompt, tools: [{ name: tool, instance, mode: "ask" }] });
        return request("/shell/turns", "POST", body, { ...json, Accept: "text/event-stream" });
      },
    };
  }

  type Handles = {
    document: ReturnType<typeof document>;
    folder: ReturnType<typeof folder>;
    service: ReturnType<typeof agent>;
    graph: ReturnType<typeof agent>;
  };
  type Handle = Handles[keyof Handles];
  const table = new Map<string, () => Handle>();
  for (const [name, target] of Object.entries(mounts)) {
    switch (target.kind) {
      case "document": table.set(name, document); break;
      case "folder": table.set(name, folder.bind(null, target.folder)); break;
      case "service":
      case "graph": table.set(name, agent.bind(null, target.tool, target.instance)); break;
      default: throw new Error("unknown mount type");
    }
  }
  return {
    async open<K extends keyof T & string>(name: K): Promise<Handles[T[K]["kind"]]> {
      active();
      const open = table.get(name);
      if (!open) throw new Error("unknown mount");
      return open() as Handles[T[K]["kind"]];
    },
    close() { controller.abort(); },
  };
}
