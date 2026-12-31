// How a screen lets phones steer it, over the names of its public home. Each phone has a namespace of the screen's own,
// with an invitation and a key of its own, and is the first page that comes there. Until the person at the screen has
// allowed it, it is told nothing but a number to compare: no controller's address and no command passes before that.
import { decode, encode, type Got, type Here, Names, newKey, readKey, secret } from "./names.js";

/** Seconds that a screen and its phone wait for each other when one of them has lost its connection. */
const GRACE = 20;
/** How long a connection may take to answer once the page is shown again. */
const ANSWER = 4000;

interface On {
  /** There is a connection, the first or another: whoever has it tells all anew, and sees to what fails. */
  open(names: Names): void;
  got(data: unknown, m: Got): void;
  who(at: string, pages: Map<string, Here>): void;
  /** It broke, and is being made again. */
  broken(): void;
  /** It can't be made, or wasn't again in time. */
  over(): void;
}

/** A page's connection to the names of its public home. When it breaks it is made again, as the same page. */
class Line {
  /** undefined while there is none. */
  names: Names | undefined;
  #on: On;
  #key = secret();
  #ended = false;
  #made = 0;
  #broke = 0;
  #wait = 250;

  constructor(on: On) {
    this.#on = on;
    document.addEventListener("visibilitychange", this.#shown);
    void this.#make();
  }

  end(): void {
    this.#ended = true;
    document.removeEventListener("visibilitychange", this.#shown);
    this.names?.end();
    this.names = undefined;
  }

  /** Sends data on a name to one page: whether it went. */
  tell(name: string, to: string, data: unknown): boolean {
    return this.names?.send(name, encode(JSON.stringify(data)), { to, json: true }) ?? false;
  }

  async #make(): Promise<void> {
    for (;;) {
      if (this.#broke) {
        await new Promise(resolve => setTimeout(resolve, this.#wait));
        this.#wait *= 2;
      }
      if (this.#ended) return;
      const names: Names = new Names("wss://" + location.host + "/shell/steer", {
        got: m => {
          if (names !== this.names) return;
          let data: unknown;
          try {
            data = JSON.parse(decode(m.data));
          } catch {
            return;
          }
          this.#on.got(data, m);
        },
        who: (at, pages) => { if (names === this.names) this.#on.who(at, pages); },
        refused() {},
        lost: () => { if (names === this.names) this.#lost(); },
      });
      const made = await names.start().then(() => names.be(this.#key)).then(() => names.connected && !this.#ended, () => false);
      if (made) {
        this.names = names;
        this.#made = Date.now();
        return this.#on.open(names);
      }
      names.end();
      if (!this.#ended && (!this.#broke || Date.now() - this.#broke > GRACE * 1000)) {
        this.end();
        return this.#on.over();
      }
    }
  }

  #lost(): void {
    this.names?.end();
    this.names = undefined;
    this.#broke = Date.now();
    // One that breaks as soon as it is made is made less and less often.
    if (this.#broke - this.#made > 10_000) this.#wait = 250;
    this.#on.broken();
    void this.#make();
  }

  // A phone that slept may have a connection that is gone and doesn't know.
  #shown = (): void => {
    const names = this.names;
    if (document.hidden || !names) return;
    const late = setTimeout(() => { if (names === this.names) this.#lost(); }, ANSWER);
    void names.ask("time").catch(() => {}).then(() => clearTimeout(late));
  };
}

// ---------------------------------------------------------- the phone ---

/** What a screen's picture says: the namespace it is to, the screen's own number in that, its secret and its key. */
interface Invitation { at: string; screen: string; invite: string; seal: string }

/** The invitation this page was opened by. All of it is out of the history before it is used, and one without a key is none. */
export function invitation(): Invitation | undefined {
  const [, at, screen, invite, seal] = /^#webapps\.join=(~([\w-]{16})\.\w+):([\w-]{22}):([\w-]{43})$/.exec(location.hash) ?? [];
  history.replaceState(null, "", location.pathname + location.search);
  return at && screen && invite && seal ? { at, screen, invite, seal } : undefined;
}

/** What a phone hears of the screen whose picture it scanned. */
interface Meets {
  /** The number to compare, and once its person has allowed this phone, what is on the screen, now and as it changes. */
  said(data: unknown): void;
  /** One of the two has no connection for now. */
  away(): void;
  /** The screen is gone, or doesn't let this phone in. */
  over(): void;
}

export function meet({ at, screen, invite, seal }: Invitation, on: Meets): { tell(data: unknown): boolean; end(): void } {
  const line = new Line({
    async open(names) {
      try {
        names.seals.set(at, await readKey(seal));
        // What it says of itself is new with each connection, so the screen hears that it came, and says what is on it.
        await Promise.all([names.ask("enter", { at, invite }), names.ask("listen", { names: [at + ".screen"] }), names.ask("who", { at }),
          names.ask("here", { at, about: Date.now(), keep: GRACE, max: 2 })]);
      } catch {
        if (names === line.names) over();
      }
    },
    got(data, m) { if (m.from === screen) on.said(data); },
    who(_at, pages) {
      const there = pages.get(screen);
      if (!there) over();
      else if (!there.connected) on.away();
    },
    broken: () => on.away(),
    over,
  });
  function end(): void {
    line.names?.ask("here", { at, off: true }).catch(() => {});
    line.end();
  }
  function over(): void {
    end();
    on.over();
  }
  return { tell: data => line.tell(at + ".phone", screen, data), end };
}

// --------------------------------------------------------- the screen ---

interface Display {
  picture: (url?: string) => void;
  confirm: (digits: string, decide: (allow: boolean) => void) => () => void;
  status: (phones: number, failed: boolean) => void;
  update: () => unknown;
  receive: (data: unknown) => void;
}

/** One phone's, from the picture it scans until it is gone. */
interface Session {
  /** The last word of its namespace. */
  word: string;
  invite: string;
  seal: string;
  /** The page that came, by its number, and whether it is connected. */
  phone: string;
  connected: boolean;
  approved: boolean;
  /** What it was last told of the screen. */
  told: string;
  timer: number;
  dismiss?: (() => void) | undefined;
}

const LIMIT = 8;
/** The longest pause before a screen that couldn't show a picture tries again. */
const PAUSE = 60_000;

// sixDigits is a number to compare, each as likely as another: twenty random
// bits, drawn again when they make a million or more.
export function sixDigits(): string {
  const bits = new Uint32Array(1);
  for (;;) {
    const n = crypto.getRandomValues(bits)[0]! & 0xfffff;
    if (n < 1_000_000) return String(n).padStart(6, "0");
  }
}

export function pairing(display: Display) {
  const sessions = new Map<string, Session>();
  let line: Line | undefined;
  let pending: Session | undefined;
  let visible = false;
  let count = 0;
  let wait = 1000, again = 0;
  const status = (failed = false) => display.status(sessions.size - Number(!!pending), failed);
  const of = (name: string) => sessions.get(name.split(".")[1] ?? "");
  const tell = (s: Session, data: unknown) => line?.tell(`~${line.names?.me}.${s.word}.screen`, s.phone, data) ?? false;

  function offer(): void {
    clearTimeout(again);
    if (!visible || pending || sessions.size >= LIMIT) return;
    const s = pending = { word: "p" + ++count, invite: secret(), seal: newKey(), phone: "", connected: false, approved: false, told: "", timer: 0 };
    sessions.set(s.word, s);
    line ??= new Line({
      open(names) { for (const s of sessions.values()) void open(names, s); },
      got(data, m) {
        const s = of(m.name);
        if (s?.approved && m.from === s.phone) display.receive(data);
      },
      who,
      broken() { if (pending) close(pending, true); },
      over() {
        line = undefined;
        for (const s of sessions.values()) close(s, true);
      },
    });
    if (line.names) void open(line.names, s);
  }

  /** Lets in the phone that scans the picture, and follows who is there. */
  async function open(names: Names, s: Session): Promise<void> {
    const at = `~${names.me}.${s.word}`;
    try {
      names.seals.set(at, await readKey(s.seal));
      if (!sessions.has(s.word)) return;
      await Promise.all([names.ask("listen", { names: [at + ".phone"] }), names.ask("who", { at }),
        names.ask("here", { at, keep: GRACE }), names.ask("invite", { at, invite: s.invite })]);
    } catch {
      if (names === line?.names) close(s, true);
      return;
    }
    if (pending !== s || s.phone) return;
    display.picture(`${location.origin}/?steer#webapps.join=${at}:${s.invite}:${s.seal}`);
    s.timer = window.setTimeout(() => close(s), 105_000);
    wait = 1000;
    status();
  }

  function who(at: string, pages: Map<string, Here>): void {
    const s = of(at);
    if (!s) return;
    const phone = s.phone ? pages.get(s.phone) : [...pages.values()].find(p => p.id !== line?.names?.me);
    if (!phone) return s.phone ? close(s) : undefined;
    s.connected = phone.connected;
    if (s.approved) {
      s.told = "";
      publish(s);
    } else if (!s.connected) close(s);
    else if (!s.phone) compare(s, phone.id);
  }

  function compare(s: Session, phone: string): void {
    s.phone = phone;
    display.picture();
    clearTimeout(s.timer);
    const digits = sixDigits(), deadline = Date.now() + 60_000;
    if (!tell(s, { compare: digits })) return close(s, true);
    s.timer = window.setTimeout(() => close(s), 60_000);
    s.dismiss = display.confirm(digits, allow => {
      if (pending !== s) return;
      if (!allow || Date.now() >= deadline || document.hidden || !s.connected) return close(s);
      clear(s);
      s.approved = true;
      status();
      publish(s);
      offer();
    });
  }

  /** Takes away what the screen shows of a phone that waits. */
  function clear(s: Session): void {
    clearTimeout(s.timer);
    s.dismiss?.();
    s.dismiss = undefined;
    if (pending !== s) return;
    pending = undefined;
    display.picture();
  }

  /** Tells an approved phone what is on the screen, whole, where it isn't what it was last told. */
  function publish(s: Session): void {
    if (!s.approved || !s.connected) return;
    const now = display.update(), json = JSON.stringify(now);
    if (s.told !== json) s.told = tell(s, now) ? json : "";
  }

  function close(s: Session, failed = false): void {
    if (!sessions.delete(s.word)) return;
    clear(s);
    const names = line?.names;
    if (names) {
      const at = `~${names.me}.${s.word}`;
      for (const asked of [names.ask("here", { at, off: true }), names.ask("invite", { at, invite: s.invite, off: true }),
        names.ask("who", { at, off: true }), names.ask("listen", { names: [at + ".phone"], off: true })]) asked.catch(() => {});
      names.seals.delete(at);
    }
    status(failed);
    if (!failed) offer();
    else if (visible) {
      // Nobody may be at the screen to ask for another picture.
      clearTimeout(again);
      again = window.setTimeout(offer, wait);
      wait = Math.min(PAUSE, 2 * wait);
    }
    if (sessions.size) return;
    line?.end();
    line = undefined;
  }

  return {
    show(show: boolean) {
      visible = show;
      if (show) return offer();
      clearTimeout(again);
      if (pending) close(pending);
    },
    publish() {
      for (const s of sessions.values()) publish(s);
    },
    stop() {
      visible = false;
      clearTimeout(again);
      for (const s of sessions.values()) close(s);
    },
  };
}
