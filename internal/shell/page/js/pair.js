var __classPrivateFieldGet = (this && this.__classPrivateFieldGet) || function (receiver, state, kind, f) {
    if (kind === "a" && !f) throw new TypeError("Private accessor was defined without a getter");
    if (typeof state === "function" ? receiver !== state || !f : !state.has(receiver)) throw new TypeError("Cannot read private member from an object whose class did not declare it");
    return kind === "m" ? f : kind === "a" ? f.call(receiver) : f ? f.value : state.get(receiver);
};
var __classPrivateFieldSet = (this && this.__classPrivateFieldSet) || function (receiver, state, value, kind, f) {
    if (kind === "m") throw new TypeError("Private method is not writable");
    if (kind === "a" && !f) throw new TypeError("Private accessor was defined without a setter");
    if (typeof state === "function" ? receiver !== state || !f : !state.has(receiver)) throw new TypeError("Cannot write private member to an object whose class did not declare it");
    return (kind === "a" ? f.call(receiver, value) : f ? f.value = value : state.set(receiver, value)), value;
};
var _Line_instances, _Line_on, _Line_key, _Line_ended, _Line_made, _Line_broke, _Line_wait, _Line_make, _Line_lost, _Line_shown;
// How a screen lets phones steer it, over the names of its public home. Each phone has a namespace of the screen's own,
// with an invitation and a key of its own, and is the first page that comes there. Until the person at the screen has
// allowed it, it is told nothing but a number to compare: no controller's address and no command passes before that.
import { decode, encode, Names, newKey, readKey, secret } from "./names.js";
/** Seconds that a screen and its phone wait for each other when one of them has lost its connection. */
const GRACE = 20;
/** How long a connection may take to answer once the page is shown again. */
const ANSWER = 4000;
/** A page's connection to the names of its public home. When it breaks it is made again, as the same page. */
class Line {
    constructor(on) {
        _Line_instances.add(this);
        _Line_on.set(this, void 0);
        _Line_key.set(this, secret());
        _Line_ended.set(this, false);
        _Line_made.set(this, 0);
        _Line_broke.set(this, 0);
        _Line_wait.set(this, 250);
        // A phone that slept may have a connection that is gone and doesn't know.
        _Line_shown.set(this, () => {
            const names = this.names;
            if (document.hidden || !names)
                return;
            const late = setTimeout(() => { if (names === this.names)
                __classPrivateFieldGet(this, _Line_instances, "m", _Line_lost).call(this); }, ANSWER);
            void names.ask("time").catch(() => { }).then(() => clearTimeout(late));
        });
        __classPrivateFieldSet(this, _Line_on, on, "f");
        document.addEventListener("visibilitychange", __classPrivateFieldGet(this, _Line_shown, "f"));
        void __classPrivateFieldGet(this, _Line_instances, "m", _Line_make).call(this);
    }
    end() {
        __classPrivateFieldSet(this, _Line_ended, true, "f");
        document.removeEventListener("visibilitychange", __classPrivateFieldGet(this, _Line_shown, "f"));
        this.names?.end();
        this.names = undefined;
    }
    /** Sends data on a name to one page: whether it went. */
    tell(name, to, data) {
        return this.names?.send(name, encode(JSON.stringify(data)), { to, json: true }) ?? false;
    }
}
_Line_on = new WeakMap(), _Line_key = new WeakMap(), _Line_ended = new WeakMap(), _Line_made = new WeakMap(), _Line_broke = new WeakMap(), _Line_wait = new WeakMap(), _Line_shown = new WeakMap(), _Line_instances = new WeakSet(), _Line_make = async function _Line_make() {
    for (;;) {
        if (__classPrivateFieldGet(this, _Line_broke, "f")) {
            await new Promise(resolve => setTimeout(resolve, __classPrivateFieldGet(this, _Line_wait, "f")));
            __classPrivateFieldSet(this, _Line_wait, __classPrivateFieldGet(this, _Line_wait, "f") * 2, "f");
        }
        if (__classPrivateFieldGet(this, _Line_ended, "f"))
            return;
        const names = new Names("wss://" + location.host + "/shell/steer", {
            got: m => {
                if (names !== this.names)
                    return;
                let data;
                try {
                    data = JSON.parse(decode(m.data));
                }
                catch {
                    return;
                }
                __classPrivateFieldGet(this, _Line_on, "f").got(data, m);
            },
            who: (at, pages) => { if (names === this.names)
                __classPrivateFieldGet(this, _Line_on, "f").who(at, pages); },
            refused() { },
            lost: () => { if (names === this.names)
                __classPrivateFieldGet(this, _Line_instances, "m", _Line_lost).call(this); },
        });
        const made = await names.start().then(() => names.be(__classPrivateFieldGet(this, _Line_key, "f"))).then(() => names.connected && !__classPrivateFieldGet(this, _Line_ended, "f"), () => false);
        if (made) {
            this.names = names;
            __classPrivateFieldSet(this, _Line_made, Date.now(), "f");
            return __classPrivateFieldGet(this, _Line_on, "f").open(names);
        }
        names.end();
        if (!__classPrivateFieldGet(this, _Line_ended, "f") && (!__classPrivateFieldGet(this, _Line_broke, "f") || Date.now() - __classPrivateFieldGet(this, _Line_broke, "f") > GRACE * 1000)) {
            this.end();
            return __classPrivateFieldGet(this, _Line_on, "f").over();
        }
    }
}, _Line_lost = function _Line_lost() {
    this.names?.end();
    this.names = undefined;
    __classPrivateFieldSet(this, _Line_broke, Date.now(), "f");
    // One that breaks as soon as it is made is made less and less often.
    if (__classPrivateFieldGet(this, _Line_broke, "f") - __classPrivateFieldGet(this, _Line_made, "f") > 10_000)
        __classPrivateFieldSet(this, _Line_wait, 250, "f");
    __classPrivateFieldGet(this, _Line_on, "f").broken();
    void __classPrivateFieldGet(this, _Line_instances, "m", _Line_make).call(this);
};
/** The invitation this page was opened by. All of it is out of the history before it is used, and one without a key is none. */
export function invitation() {
    const [, at, screen, invite, seal] = /^#webapps\.join=(~([\w-]{16})\.\w+):([\w-]{22}):([\w-]{43})$/.exec(location.hash) ?? [];
    history.replaceState(null, "", location.pathname + location.search);
    return at && screen && invite && seal ? { at, screen, invite, seal } : undefined;
}
export function meet({ at, screen, invite, seal }, on) {
    const line = new Line({
        async open(names) {
            try {
                names.seals.set(at, await readKey(seal));
                // What it says of itself is new with each connection, so the screen hears that it came, and says what is on it.
                await Promise.all([names.ask("enter", { at, invite }), names.ask("listen", { names: [at + ".screen"] }), names.ask("who", { at }),
                    names.ask("here", { at, about: Date.now(), keep: GRACE, max: 2 })]);
            }
            catch {
                if (names === line.names)
                    over();
            }
        },
        got(data, m) { if (m.from === screen)
            on.said(data); },
        who(_at, pages) {
            const there = pages.get(screen);
            if (!there)
                over();
            else if (!there.connected)
                on.away();
        },
        broken: () => on.away(),
        over,
    });
    function end() {
        line.names?.ask("here", { at, off: true }).catch(() => { });
        line.end();
    }
    function over() {
        end();
        on.over();
    }
    return { tell: data => line.tell(at + ".phone", screen, data), end };
}
const LIMIT = 8;
/** The longest pause before a screen that couldn't show a picture tries again. */
const PAUSE = 60_000;
// sixDigits is a number to compare, each as likely as another: twenty random
// bits, drawn again when they make a million or more.
export function sixDigits() {
    const bits = new Uint32Array(1);
    for (;;) {
        const n = crypto.getRandomValues(bits)[0] & 0xfffff;
        if (n < 1_000_000)
            return String(n).padStart(6, "0");
    }
}
export function pairing(display) {
    const sessions = new Map();
    let line;
    let pending;
    let visible = false;
    let count = 0;
    let wait = 1000, again = 0;
    const status = (failed = false) => display.status(sessions.size - Number(!!pending), failed);
    const of = (name) => sessions.get(name.split(".")[1] ?? "");
    const tell = (s, data) => line?.tell(`~${line.names?.me}.${s.word}.screen`, s.phone, data) ?? false;
    function offer() {
        clearTimeout(again);
        if (!visible || pending || sessions.size >= LIMIT)
            return;
        const s = pending = { word: "p" + ++count, invite: secret(), seal: newKey(), phone: "", connected: false, approved: false, told: "", timer: 0 };
        sessions.set(s.word, s);
        line ??= new Line({
            open(names) { for (const s of sessions.values())
                void open(names, s); },
            got(data, m) {
                const s = of(m.name);
                if (s?.approved && m.from === s.phone)
                    display.receive(data);
            },
            who,
            broken() { if (pending)
                close(pending, true); },
            over() {
                line = undefined;
                for (const s of sessions.values())
                    close(s, true);
            },
        });
        if (line.names)
            void open(line.names, s);
    }
    /** Lets in the phone that scans the picture, and follows who is there. */
    async function open(names, s) {
        const at = `~${names.me}.${s.word}`;
        try {
            names.seals.set(at, await readKey(s.seal));
            if (!sessions.has(s.word))
                return;
            await Promise.all([names.ask("listen", { names: [at + ".phone"] }), names.ask("who", { at }),
                names.ask("here", { at, keep: GRACE }), names.ask("invite", { at, invite: s.invite })]);
        }
        catch {
            if (names === line?.names)
                close(s, true);
            return;
        }
        if (pending !== s || s.phone)
            return;
        display.picture(`${location.origin}/?steer#webapps.join=${at}:${s.invite}:${s.seal}`);
        s.timer = window.setTimeout(() => close(s), 105_000);
        wait = 1000;
        status();
    }
    function who(at, pages) {
        const s = of(at);
        if (!s)
            return;
        const phone = s.phone ? pages.get(s.phone) : [...pages.values()].find(p => p.id !== line?.names?.me);
        if (!phone)
            return s.phone ? close(s) : undefined;
        s.connected = phone.connected;
        if (s.approved) {
            s.told = "";
            publish(s);
        }
        else if (!s.connected)
            close(s);
        else if (!s.phone)
            compare(s, phone.id);
    }
    function compare(s, phone) {
        s.phone = phone;
        display.picture();
        clearTimeout(s.timer);
        const digits = sixDigits(), deadline = Date.now() + 60_000;
        if (!tell(s, { compare: digits }))
            return close(s, true);
        s.timer = window.setTimeout(() => close(s), 60_000);
        s.dismiss = display.confirm(digits, allow => {
            if (pending !== s)
                return;
            if (!allow || Date.now() >= deadline || document.hidden || !s.connected)
                return close(s);
            clear(s);
            s.approved = true;
            status();
            publish(s);
            offer();
        });
    }
    /** Takes away what the screen shows of a phone that waits. */
    function clear(s) {
        clearTimeout(s.timer);
        s.dismiss?.();
        s.dismiss = undefined;
        if (pending !== s)
            return;
        pending = undefined;
        display.picture();
    }
    /** Tells an approved phone what is on the screen, whole, where it isn't what it was last told. */
    function publish(s) {
        if (!s.approved || !s.connected)
            return;
        const now = display.update(), json = JSON.stringify(now);
        if (s.told !== json)
            s.told = tell(s, now) ? json : "";
    }
    function close(s, failed = false) {
        if (!sessions.delete(s.word))
            return;
        clear(s);
        const names = line?.names;
        if (names) {
            const at = `~${names.me}.${s.word}`;
            for (const asked of [names.ask("here", { at, off: true }), names.ask("invite", { at, invite: s.invite, off: true }),
                names.ask("who", { at, off: true }), names.ask("listen", { names: [at + ".phone"], off: true })])
                asked.catch(() => { });
            names.seals.delete(at);
        }
        status(failed);
        if (!failed)
            offer();
        else if (visible) {
            // Nobody may be at the screen to ask for another picture.
            clearTimeout(again);
            again = window.setTimeout(offer, wait);
            wait = Math.min(PAUSE, 2 * wait);
        }
        if (sessions.size)
            return;
        line?.end();
        line = undefined;
    }
    return {
        show(show) {
            visible = show;
            if (show)
                return offer();
            clearTimeout(again);
            if (pending)
                close(pending);
        },
        publish() {
            for (const s of sessions.values())
                publish(s);
        },
        stop() {
            visible = false;
            clearTimeout(again);
            for (const s of sessions.values())
                close(s);
        },
    };
}
