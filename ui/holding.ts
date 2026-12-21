// What a device's home keeps open: the page of each app whose operations the device may serve (seat.go), each in a
// frame of its own, on the app's own origin. Each time, the home asks for the whole of it, and converges: it opens
// what it should keep and doesn't have, closes what it no longer should, and opens again a page that hasn't served
// for a while since it last opened, because it closed or stopped answering.

/** The frames the home holds, one an app. */
export interface Frames {
  /** Opens app's page; false when it can't yet, to try at the next turn. */
  open(app: string): boolean;
  /** Opens app's page again. */
  reload(app: string): void;
  close(app: string): void;
}

/** What the home keeps open now, and what of that a page serves. */
export interface Held {
  serve: string[];
  serving: string[];
}

/**
 * Holds what ask says, asking every few seconds; a page gets grace after it opens before it must serve. Returns
 * what stops it and closes every frame.
 */
export function hold(frames: Frames, ask: () => Promise<Held>, every = 10_000, grace = 30_000): () => void {
  const opened = new Map<string, number>(); // app -> when its page last opened
  let timer: ReturnType<typeof setTimeout> | undefined;
  let stopped = false;
  const turn = async (): Promise<void> => {
    try {
      const { serve, serving } = await ask();
      if (stopped) return;
      const now = Date.now();
      for (const app of [...opened.keys()]) {
        if (serve.includes(app)) continue;
        frames.close(app);
        opened.delete(app);
      }
      for (const app of serve) {
        const at = opened.get(app);
        if (at === undefined) {
          if (frames.open(app)) opened.set(app, now);
        } else if (!serving.includes(app) && now - at >= grace) {
          frames.reload(app);
          opened.set(app, now);
        }
      }
    } catch {
      // Unreachable for now: the next turn asks again, and the frames stay as they are.
    }
    if (!stopped) timer = setTimeout(() => void turn(), every);
  };
  void turn();
  return () => {
    stopped = true;
    clearTimeout(timer);
    for (const app of opened.keys()) frames.close(app);
    opened.clear();
  };
}
