// A conversation with the person's own Claude Code or Codex, as they set it up, kept in sessionStorage, each
// message a turn (POST /shell/turns, read as a stream): the assistant's, and each app's editor's. Claude Code's own
// permission questions come as calls of the turn's "permission" function, asked here and answered with the
// person's word; the page's own functions (what the assistant may do in this window) are answered by the page.
import { w } from "./words.js";
import { api, errorMessage, errorStatus, isRecord, listIn, parseReview, profileKey, stream, text } from "./api.js";
import { byId as $, h, icon, notePlaces, timeEl, refreshTimes, reconcile, reveal, settled } from "./dom.js";
import { icons } from "./icons.js";
import { appendDecision, describeActions, networkCard, permissionTitle, reviewInput } from "./permissions.js";
import { replyText } from "./reply.js";
import { questionCard, questionHistory } from "./questions.js";
import { subagentCount, elapsed, eventDetails, progressLabel, Timeline } from "./progress.js";
// ----------------------------------------------------------------- gen ---
// Whether gen has a driver that can run now (GET /shell/runtimes). A turn's first record names the one that answers.
let available = false;
/** The runtimes that can run now, by the names Settings shows. With several, the person chooses who answers. */
let runtimes = [];
let chosen = "";
let availableKnown = false;
let availableError = "";
let availableAt = 0;
let loadingAvailable = false;
const conversations = new Set();
async function loadAvailable() {
    if (loadingAvailable)
        return;
    loadingAvailable = true;
    try {
        const got = await api("/shell/runtimes");
        available = isRecord(got) && got.available === true;
        runtimes = listIn(got, "runtimes").filter((r) => r.on === true && r.found === true)
            .map((r) => ({ id: text(r.runtime), name: text(r.name) }));
        try {
            chosen ||= localStorage.getItem(profileKey("runtime")) ?? "";
        }
        catch { /* Private window. */ }
        availableKnown = true;
        availableError = "";
    }
    catch (err) {
        if (errorStatus(err) === 401)
            return;
        availableError = errorMessage(err);
    }
    finally {
        loadingAvailable = false;
    }
    availableAt = Date.now();
    for (const c of conversations)
        c.availableChanged();
}
/** The runtime a new conversation goes to: the only one, or the one the person chose. */
function chosenRuntime() {
    return runtimes.length === 1 ? runtimes[0] : runtimes.find((r) => r.id === chosen);
}
function chooseRuntime(id) {
    chosen = id;
    try {
        localStorage.setItem(profileKey("runtime"), id);
    }
    catch { /* Private window. */ }
    for (const c of conversations)
        c.availableChanged();
}
/** Shows each card in the conversation whose turn waits on it, when that one is on screen. Returns the others. */
export function holdInConversations(cards) {
    const shown = new Set();
    for (const c of conversations)
        for (const el of c.hold(cards))
            shown.add(el);
    return cards.filter((card) => !shown.has(card.el)).map((card) => card.el);
}
/** The person changed a driver in Settings: every conversation looks again whether one can run. */
export function agentsChanged() {
    void loadAvailable();
}
/** How a turn's done event says it ended. */
function endOf(d) {
    return { ok: d.ok === true, cancelled: Boolean(d.cancelled), text: text(d.text), error: text(d.error),
        ...(typeof d.durationMs === "number" && { durationMs: d.durationMs }),
        session: text(d.session), revision: text(d.revision), savedApp: text(d.savedApp), savedBuild: text(d.savedBuild) };
}
/** A turn's stream from after its event `after`, to attach to it again. */
function reattach(turn, after) {
    return (onEvent, signal, onOpen) => stream(`/shell/turns?turn=${encodeURIComponent(turn)}&after=${encodeURIComponent(after)}`, { onEvent, signal, onOpen });
}
// -------------------------------------------------------- conversation ---
function forget(key) {
    try {
        sessionStorage.removeItem(key);
    }
    catch {
        // Browser storage is unavailable.
    }
}
export function forgetConversation(key) {
    forget(key);
    forget(key + "/messages");
}
function copyMessage(value) {
    const button = h("button", { type: "button", class: "icon-button copy-message", title: w("aiCopy"),
        "aria-label": w("aiCopy"), "aria-live": "polite" }, icon(icons.copy));
    button.onclick = async () => {
        try {
            await navigator.clipboard.writeText(value);
            button.textContent = w("aiCopied");
        }
        catch {
            button.textContent = w("copyManually");
        }
        button.setAttribute("aria-label", w("aiCopy") + " · " + button.textContent);
    };
    return button;
}
export class Conversation {
    constructor(els, o) {
        this.answering = new Set();
        this.busy = false;
        this.disconnected = false;
        this.clock = h("span", { class: "turn-clock", "aria-hidden": "true" });
        this.storageWarning = h("p", { class: "conv-note warn", role: "alert", text: w("historyFull"), hidden: true });
        this.picker = h("div", { class: "runtime-pick", role: "group", "aria-label": w("chooseRuntime"), hidden: true });
        this.timer = 0;
        this.painted = 0;
        this.timeline = new Timeline();
        this.savedMessages = 0;
        /** This window kept no session or turn of it. */
        this.fresh = false;
        /** Reads turns from before this window. Until the last of them nothing is stored, so a reload reads them all again. */
        this.rereading = false;
        /** What the status line says when nothing waits. */
        this.doing = "";
        /** The runtime the turns named: a session goes on with the one that started it. */
        this.runtime = "";
        this.els = els;
        this.o = o;
        this.state = this.load();
        this.runtime = text([...this.state.messages].reverse().find((m) => m.by)?.by);
        conversations.add(this);
        for (const [el, key] of [
            [els.newButton, "newConversation"],
            [els.send, "send"],
            [els.stop, "stop"],
        ]) {
            el.setAttribute("aria-label", w(key));
            el.title = w(key);
        }
        els.note.id ||= "conv-note-" + o.key;
        els.messages.setAttribute("aria-label", w("conversation"));
        els.messages.id ||= "messages-" + o.key;
        els.send.append(icon(icons.send));
        els.stop.append(icon(icons.stop));
        this.retryButton = h("button", { type: "button", class: "button", text: w("retry"), hidden: true, onclick: () => void this.retry() });
        this.requestButton = h("button", { type: "button", class: "button jump-request", text: w("seeRequest"),
            "aria-controls": els.messages.id, hidden: true, onclick: () => this.focusRequest() });
        els.status.append(this.clock, this.requestButton, this.retryButton);
        els.note.after(this.storageWarning);
        els.form.before(this.picker);
        this.latest = h("button", { type: "button", class: "jump-latest", "aria-controls": els.messages.id,
            "aria-label": w("jumpLatest"), text: "↓ " + w("jumpLatest"), hidden: true, onclick: () => {
                els.messages.scrollTop = els.messages.scrollHeight;
                els.messages.focus({ preventScroll: true });
            } });
        els.messages.after(h("div", { class: "jump-place" }, this.latest));
        els.messages.addEventListener("scroll", () => { this.latest.hidden = this.nearEnd(); });
        els.messages.tabIndex = 0;
        els.newButton.append(icon(icons.newChat));
        const expand = h("button", { type: "button", class: "icon-button expand-chat" });
        const showWidth = (wide) => {
            expand.title = w(wide ? "restoreChat" : "expandChat");
            expand.setAttribute("aria-label", expand.title);
            expand.replaceChildren(icon(wide ? icons.exitFullscreen : icons.fullscreen));
        };
        showWidth(false);
        expand.onclick = () => {
            const panel = expand.closest(".chat-drawer, .editor-side");
            const follow = this.nearEnd();
            showWidth(!!panel?.classList.toggle("wide"));
            if (follow)
                els.messages.scrollTop = els.messages.scrollHeight;
        };
        els.newButton.before(expand);
        els.form.addEventListener("submit", (e) => {
            e.preventDefault();
            void this.send();
        });
        els.stop.addEventListener("click", () => void this.stop());
        els.newButton.addEventListener("click", () => {
            if (this.busy)
                return;
            this.state = { messages: [], running: null, asks: [] };
            this.runtime = "";
            this.storageWarning.hidden = true;
            this.save();
            this.renderNote();
            this.renderMessages();
            els.input.focus();
        });
        els.input.addEventListener("keydown", (e) => {
            if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
                e.preventDefault();
                void this.send();
            }
            else if (e.key === "Escape" && this.busy) {
                e.preventDefault();
                void this.stop();
            }
        });
        els.input.addEventListener("input", () => {
            this.autosize();
            this.updateComposer();
        });
    }
    /** Shows what it has, and attaches again to a turn that ran when the page reloaded. */
    start() {
        this.renderMessages();
        this.updateComposer();
        if (availableKnown)
            this.availableChanged();
        else
            void loadAvailable();
        const r = this.state.running;
        if (r && r.turn) {
            void this.follow(reattach(r.turn, r.lastId || "0"));
            for (const reply of r.replies ?? [])
                void this.deliver(r, reply);
            if (r.stopping)
                void this.sendStop(r);
        }
        else if (r) {
            this.finish({ ok: false, error: w("notStarted") });
        }
        else if (this.fresh && this.o.body.make)
            void this.resume();
    }
    /** A window without the conversation, opened after another was closed: the last one the shell still has of the app. */
    async resume() {
        const before = this.state;
        const count = before.messages.length;
        const { make, installation } = this.o.body;
        const found = await api("/shell/turns?app=shell").catch(() => undefined);
        const turns = listIn(found, "turns")
            .filter((t) => t.folder === "make:" + make && t.installation === installation);
        // Without the list, or once the person went on, what is shown stays, and Retry with it.
        if (!found || this.state !== before || before.messages.length !== count || before.running && !this.rereading ||
            this.o.isStopped() || !conversations.has(this))
            return;
        const last = turns.at(-1);
        if (!last) {
            const lost = this.rereading;
            this.rereading = this.disconnected = false;
            if (lost)
                this.finish({ ok: false, error: w("turnGone") });
            return;
        }
        const state = this.state = { messages: [], running: null, asks: [] };
        this.renderMessages();
        for (const t of turns.filter((t) => t === last || t.session && t.session === last?.session)) {
            if (state.running || this.o.isStopped() || !conversations.has(this))
                return;
            this.rereading = t !== last;
            if (t.session)
                state.session = text(t.session);
            this.add("user", text(t.prompt), { at: text(t.startedAt) });
            state.running = { turn: text(t.turn), lastId: "", past: !!t.endedAt };
            this.save();
            await this.follow(reattach(text(t.turn), "0"));
        }
    }
    /** It came on screen: whether a driver can run looked at again when a while has passed, and the times aged. */
    shown() {
        if (Date.now() - availableAt > 15000)
            void loadAvailable();
        refreshTimes(this.els.messages);
        notePlaces(this.els.messages.querySelectorAll(".ask-card"));
        this.latest.hidden = this.nearEnd();
        this.autosize(); // a draft put there before it showed
        this.updateComposer();
    }
    /** An editor for a retired installation must never resume or save another message. */
    dispose() {
        conversations.delete(this);
        this.reader?.abort();
        this.endProposals();
        window.clearInterval(this.timer);
        this.state.running = null;
        forgetConversation(this.o.key);
    }
    load() {
        // Page actions belong to this live document. Never replay them into a new port.
        if (this.o.body?.app)
            return { messages: [], running: null, asks: [] };
        try {
            const key = this.o.key;
            const stored = parseReview(sessionStorage.getItem(key) || "null");
            const s = isRecord(stored) ? stored : {};
            // Older versions saved the message history with the turn. Migrate it on the next save.
            const messages = s.messages ?? JSON.parse(sessionStorage.getItem(key + "/messages") || "[]");
            if (Array.isArray(messages)) {
                this.fresh = !stored;
                this.savedMessages = s.messages ? -1 : messages.length;
                return { session: text(s.session) || undefined, running: s.running ?? null,
                    asks: s.asks ?? [], messages };
            }
        }
        catch {
            // start afresh
        }
        return { messages: [], running: null, asks: [] };
    }
    /** The replay cursor and any pending replies must fit together even in a long conversation. */
    save() {
        if (!conversations.has(this))
            return false;
        if (this.o.body?.app || this.rereading)
            return true;
        const { messages, ...checkpoint } = this.state;
        const key = this.o.key;
        try {
            sessionStorage.setItem(key, JSON.stringify(checkpoint));
        }
        catch {
            // Never resume an older cursor after a call we couldn't record.
            forget(key);
            this.storageWarning.hidden = false;
            return false;
        }
        if (messages.length !== this.savedMessages) {
            try {
                sessionStorage.setItem(key + "/messages", JSON.stringify(messages));
            }
            catch {
                this.storageWarning.hidden = false;
            }
            this.savedMessages = messages.length;
        }
        return true;
    }
    availableChanged() {
        this.renderNote();
    }
    renderNote() {
        const { note } = this.els;
        note.replaceChildren();
        note.className = "conv-note";
        const manual = !!this.o.body.app && availableKnown && !available && !this.busy;
        this.els.form.hidden = manual;
        const blocked = this.o.blocked?.() ?? "";
        if (blocked) {
            note.append(blocked);
            note.classList.add("warn");
        }
        else if (manual) {
            note.append(w("manualOnly"));
        }
        else if (availableError) {
            note.append(w("agentsError") + availableError);
            note.classList.add("bad");
        }
        else if (availableKnown && !available) {
            note.append(w("noAgents"));
            note.classList.add("warn");
        }
        note.hidden = !note.firstChild;
        this.updateComposer();
    }
    /** Something it hangs on changed (a lock): the note and the composer again. */
    refresh() {
        this.renderNote();
    }
    // ---------------------------------------------------------- messages ---
    add(role, msg, extra = {}) {
        const named = isRecord(extra.progress?.details) ? text(extra.progress.details.runtime) : "";
        if (named && named !== this.runtime) {
            this.runtime = named;
            this.updateComposer();
        }
        const by = role === "user" ? "" : this.runtime;
        this.state.messages.push({ role, text: msg, at: new Date().toISOString(), ...(by && { by }), ...extra });
        this.save();
        this.renderMessages();
    }
    /** The runtime this conversation's turns named, or else `otherwise`. */
    who(otherwise = w("agent")) {
        return this.runtime || otherwise;
    }
    nearEnd() {
        const list = this.els.messages;
        return list.scrollHeight - list.scrollTop - list.clientHeight < 40;
    }
    // Focus the request itself so Enter cannot approve the next operation.
    focusRequest() {
        const { messages } = this.els;
        const card = messages.querySelector(".ask-card button:enabled")?.closest(".ask-card")
            ?? messages.querySelector(".ask-card");
        if (!card)
            return this.els.input.focus();
        card.focus({ preventScroll: true });
        card.scrollIntoView({ block: "start" });
    }
    renderMessages() {
        const list = this.els.messages;
        const atBottom = this.nearEnd();
        const { messages, asks } = this.state;
        // Keep unanswered cards in place while other requests arrive or finish.
        // Rebuilding one here would close its details and discard focus and scroll.
        const cards = new Map(Array.from(list.querySelectorAll(".ask-card"), (card) => [card.dataset.ask, card]));
        if (!messages.length && !asks.length)
            list.replaceChildren(this.o.empty());
        else if (!this.painted && !cards.size)
            list.replaceChildren();
        const before = list.querySelector(".ask-card");
        for (const m of messages.slice(this.painted)) {
            if (m.role === "user" || m.progress?.event === "done")
                this.timeline.reset();
            if (m.exchange) {
                list.insertBefore(questionHistory(m.by || w("agent"), m.exchange), before);
                continue;
            }
            if (m.progress && m.role === "note") {
                this.timeline.append(list, before, m.progress, m.by || w("agent"));
                continue;
            }
            const allowed = m.allowed;
            if (m.role === "note" && typeof allowed === "boolean") {
                appendDecision(list, before, m.text, m.at, allowed);
                continue;
            }
            const names = { user: w("you"), agent: m.by || w("agent"), error: w("didntFinish"), note: "" };
            const who = names[m.role] ?? "";
            list.insertBefore(h("div", { class: "msg " + m.role }, who || m.at ? h("div", { class: "msg-meta" }, m.role === "agent" && icon(icons.assistant), who ? h("span", { text: who }) : null, m.at ? timeEl(m.at) : null, m.progress && eventDetails(m.progress), m.role === "agent" && copyMessage(m.text)) : null, h("div", { class: "msg-text" }, m.role === "agent" ? replyText(m.text) : m.text)), before);
        }
        this.painted = messages.length;
        for (const a of asks) {
            const card = cards.get(a.id) ?? reveal(this.askCard(a));
            if (!card.parentElement) {
                describeActions(card, `ask-${this.o.key}-${a.id}`);
                list.append(card);
            }
            const disabled = !!this.state.running?.stopping || this.answering.has(a.id);
            for (const control of card.querySelectorAll("button, input, textarea")) {
                // Disabling the focused control would otherwise drop focus onto the page.
                if (disabled && control === document.activeElement)
                    card.focus({ preventScroll: true });
                control.disabled = disabled;
            }
            cards.delete(a.id);
        }
        const focused = Array.from(cards.values()).some((card) => card.contains(document.activeElement));
        for (const card of cards.values())
            card.remove();
        notePlaces(list.querySelectorAll(".ask-card"));
        if (focused)
            this.focusRequest();
        const reviewing = before && list.querySelector(".ask-card:focus-within, .ask-card details[open]");
        if (!reviewing && atBottom) {
            const last = list.lastElementChild;
            // Start long new replies at their first line so the reader can follow them.
            if (last && last.clientHeight > list.clientHeight && last.matches(".agent, .ask-card")) {
                list.scrollTop += last.getBoundingClientRect().top - list.getBoundingClientRect().top - 10;
            }
            else
                list.scrollTop = list.scrollHeight;
        }
        this.latest.hidden = this.nearEnd();
    }
    /** Allow or deny just this call. The server keeps the original input. */
    askCard(a) {
        const answer = (allow, answers) => {
            if (settled(card))
                void this.answerAsk(a, allow, answers);
        };
        let card;
        if (a.network) {
            card = networkCard(a.input, answer);
            card.dataset.ask = a.id;
            return card;
        }
        if (a.question) {
            card = questionCard(a.input, a.question === "native", (answers) => answer(!!answers, answers)) ??
                h("div", { role: "group" }, reviewInput(a.tool, a.input), h("button", { class: "button", type: "button", text: w("skipQuestion"), onclick: () => answer(false, null) }));
            card.classList.add("ask-card");
            card.dataset.ask = a.id;
            card.tabIndex = -1;
            const label = this.who() + " · " + w("questionForYou");
            card.setAttribute("aria-label", label);
            card.prepend(h("div", { class: "question-source", text: label }));
            return card;
        }
        const title = permissionTitle(this.who(), a.tool);
        title.id = `ask-${this.o.key}-${a.id}`;
        const disabled = this.answering.has(a.id);
        card = h("div", { class: "ask-card", dataset: { ask: a.id }, role: "group", tabindex: -1, "aria-labelledby": title.id }, title, reviewInput(a.tool, a.input), h("div", { class: "ask-actions" }, h("button", { type: "button", disabled, class: "button primary", text: w("allowOnce"), onclick: () => answer(true) }), h("button", { type: "button", disabled, class: "button", text: w("deny"), onclick: () => answer(false) })));
        return card;
    }
    async answerAsk(a, allow, answers) {
        const running = this.state.running;
        if (!running || running.stopping || this.answering.has(a.id) || !this.state.asks.includes(a) || this.o.isStopped())
            return;
        this.answering.add(a.id);
        if (a.question) {
            a.submitted = answers ?? null;
            this.save();
        }
        this.renderMessages();
        const result = allow ? { behavior: "allow", ...(a.question === "native" && { answers }) } :
            { behavior: "deny", message: "The person said no." };
        const response = a.network ? { result: allow } : a.question === "shared"
            ? answers ? { result: Object.values(answers)[0] } : { error: "Skipped" }
            : { result };
        let gone = false;
        let problem;
        try {
            await api("/shell/turns/answer", { method: "POST", body: { id: a.id, ...response } });
        }
        catch (err) {
            if (errorStatus(err) === 404)
                gone = true;
            else
                problem = errorMessage(err);
        }
        if (this.state.running !== running || !this.state.asks.includes(a) || this.o.isStopped())
            return;
        if (problem !== undefined) {
            this.answering.delete(a.id);
            return this.add("error", problem);
        }
        // A call_end receipt is ordered before later dialogue and done, even on
        // replay or when the driver finishes before this POST returns.
        if (running.callReceipts)
            return;
        if (gone)
            return this.settle(a, "expired");
        if (a.question)
            return this.settle(a, allow ? "answered" : "skipped");
        this.settle(a, allow ? "allowed" : "denied");
    }
    settle(a, state) {
        this.answering.delete(a.id);
        this.state.asks = this.state.asks.filter((x) => x !== a);
        if (!this.disconnected && !this.state.running?.stopping)
            this.status(w("working"));
        if (a.network) {
            const app = isRecord(a.input) ? text(a.input.app) : "";
            const label = state === "expired" ? w("requestEnded") : w(state === "allowed" ? "networkAllowed" : "networkDenied", app);
            return this.add("note", "", { progress: { name: label, event: "review_network",
                    kind: "network", state, details: a.input } });
        }
        if (a.question)
            return this.add("note", "", {
                exchange: { input: a.input, ...(state === "skipped" && { answers: null }),
                    ...(state === "answered" && { answers: a.submitted ?? {} }) }
            });
        if (state === "allowed" || state === "denied") {
            const allow = state === "allowed";
            return this.add("note", w(allow ? "allowed" : "denied", a.tool), { allowed: allow });
        }
        this.add("note", w("requestEnded"));
    }
    endProposals(id) {
        if (!this.proposals)
            return;
        for (const [key, controller] of this.proposals) {
            if (id !== undefined && key !== id)
                continue;
            this.proposals.delete(key);
            controller.abort();
        }
    }
    /** Keep one answer per call across disconnects. Never repeat a handler's side effects. */
    async answerPage(running, id, name, args) {
        if (this.state.running !== running || running.stopping || this.o.isStopped())
            return;
        const replies = running.replies ??= [];
        if (replies.some((r) => r.id === id))
            return;
        const reply = { id, error: "The page reloaded while handling this call." };
        replies.push(reply);
        if (!this.save()) {
            reply.error = "The browser couldn't save this call. No action was taken.";
            return this.deliver(running, reply);
        }
        const proposal = this.o.body?.app ? new AbortController() : undefined;
        if (proposal)
            (this.proposals ??= new Map()).set(id, proposal);
        try {
            const fn = this.o.functions?.find((f) => f.name === name);
            if (!fn)
                throw new Error("This window has no function " + name);
            reply.result = await fn.run(args, proposal?.signal);
            delete reply.error;
        }
        catch (err) {
            reply.error = errorMessage(err);
        }
        finally {
            this.proposals?.delete(id);
        }
        if (proposal?.signal.aborted || this.state.running !== running || this.o.isStopped())
            return;
        this.save();
        await this.deliver(running, reply);
    }
    async deliver(running, reply) {
        let delay = 500;
        while (this.state.running === running && !this.o.isStopped()) {
            try {
                await api("/shell/turns/answer", { method: "POST", body: reply });
                break;
            }
            catch (err) {
                if (this.state.running !== running || this.o.isStopped())
                    return;
                if (errorStatus(err) === 404)
                    break; // already answered or the call ended
                if (errorStatus(err) > 0 && errorStatus(err) < 500 && errorStatus(err) !== 429) {
                    this.add("error", errorMessage(err));
                    return;
                }
                await new Promise((resolve) => setTimeout(resolve, delay));
                delay = Math.min(delay * 2, 10000);
            }
        }
        if (this.state.running !== running)
            return;
        running.replies = (running.replies ?? []).filter((r) => r !== reply);
        this.save();
    }
    /** Takes the cards its turn waits on, while it is on screen. */
    hold(cards) {
        const { held, messages } = this.els;
        const turn = this.state.running?.turn;
        const mine = turn && messages.offsetParent ? cards.filter((card) => card.turn === turn).map((card) => card.el) : [];
        const before = held.childElementCount;
        reconcile(held, mine);
        held.hidden = !mine.length;
        if (mine.length !== before)
            this.status(this.doing);
        return mine;
    }
    status(msg, priority = false) {
        const { asks, running } = this.state;
        this.doing = msg;
        const held = this.els.held.childElementCount;
        const waiting = asks.length + held > 0 && !this.disconnected && !running?.stopping;
        if (running?.stopping && !this.disconnected)
            msg = w("stopping");
        if (waiting && !priority) {
            msg = asks.length + held === 1 ? w(asks[0]?.question ? "answerNeeded" : "approvalNeeded") : w("waiting", String(asks.length + held));
        }
        if (msg && running?.activeAgents && !priority && !running.stopping && !this.disconnected) {
            msg += " · " + subagentCount(running.activeAgents);
        }
        if (!waiting && document.activeElement === this.requestButton)
            this.els.input.focus();
        this.requestButton.hidden = !waiting || !asks.length; // a card it holds shows right above
        this.els.status.classList.toggle("waiting", waiting);
        if (this.els.messages.id === "messages") {
            const open = document.getElementById("to-chat");
            open?.classList.toggle("needs-reply", waiting);
            if (waiting)
                open?.setAttribute("aria-describedby", this.els.statusText.id);
            else
                open?.removeAttribute("aria-describedby");
        }
        this.els.status.hidden = !msg;
        if (this.els.statusText.textContent !== msg)
            this.els.statusText.textContent = msg;
        if (!running?.startedAt || waiting) {
            window.clearInterval(this.timer);
            this.timer = 0;
            this.clock.textContent = "";
        }
        else if (!this.timer) {
            const start = Date.parse(running.startedAt);
            if (!Number.isFinite(start))
                return;
            const tick = () => { this.clock.textContent = elapsed(Date.now() - start); };
            tick();
            this.timer = window.setInterval(tick, 1000);
        }
    }
    /** Whether its turns go on in a session, with the runtime that started it. */
    settled() {
        return !!this.state.session && !this.o.body.app;
    }
    renderPicker() {
        const { picker } = this;
        picker.hidden = runtimes.length < 2 || this.busy || this.settled() || this.els.form.hidden;
        if (picker.hidden)
            return;
        const now = chosenRuntime()?.id;
        const focused = picker.querySelector(":focus")?.dataset.runtime;
        picker.replaceChildren(h("span", { text: w("chooseRuntime") }), ...runtimes.map((r) => h("button", { type: "button", dataset: { runtime: r.id }, "aria-pressed": String(r.id === now),
            text: r.name, onclick: () => { chooseRuntime(r.id); this.els.input.focus(); } })));
        if (focused)
            picker.querySelector(`[data-runtime="${CSS.escape(focused)}"]`)?.focus();
    }
    canSend() {
        return (this.settled() || runtimes.length < 2 || !!chosenRuntime()) && !this.busy && !this.o.isStopped() && !this.o.blocked?.() && !availableError &&
            available && !!this.els.input.value.trim();
    }
    updateComposer() {
        const { send, stop, input, newButton } = this.els;
        const active = document.activeElement;
        if ((active === send && this.busy) || (active === stop && (!this.busy || this.state.running?.stopping)) ||
            (active === this.retryButton && !this.disconnected))
            input.focus();
        send.hidden = this.busy;
        stop.hidden = !this.busy;
        this.retryButton.hidden = !this.disconnected;
        stop.disabled = Boolean(this.state.running?.stopping);
        send.disabled = !this.canSend();
        input.disabled = Boolean(this.o.blocked?.());
        input.placeholder = w("askAgent", this.settled() ? this.who() : chosenRuntime()?.name ?? w("agent"));
        this.renderPicker();
        newButton.disabled = this.busy;
    }
    setBusy(on) {
        this.busy = on;
        if (!on)
            this.status("");
        this.updateComposer();
    }
    // ------------------------------------------------------------- turns ---
    appPrompt(prompt) {
        const previous = this.state.recent;
        return previous?.length ? JSON.stringify({ previous, request: prompt }) : prompt;
    }
    async send() {
        if (!this.canSend())
            return;
        const input = this.els.input;
        const prompt = input.value.trim();
        input.value = "";
        this.autosize();
        this.add("user", prompt);
        // A scoped conversation ends with its page port. Home and Creator may reconnect.
        const body = { app: "shell", ...this.o.body, prompt, keep: !this.o.body.app };
        if (this.o.body.app)
            body.prompt = this.appPrompt(prompt);
        else
            body.reviewNetwork = true;
        const session = this.state.session;
        if (session && !this.o.body.app)
            body.session = session;
        else {
            const r = chosenRuntime();
            this.runtime = r?.name ?? "";
            if (r)
                body.runtime = r.id;
        }
        if (this.o.functions?.length)
            body.functions = this.o.functions.map(({ name, description, input }) => ({ name, description, input }));
        this.state.running = { turn: "", lastId: "" };
        this.save();
        await this.follow((onEvent, signal) => stream("/shell/turns", { body, onEvent, signal }));
    }
    async retry() {
        const r = this.state.running;
        if (this.disconnected && this.rereading)
            await this.resume();
        else if (this.disconnected && r?.turn)
            await this.follow(reattach(r.turn, r.lastId || "0"));
    }
    /** Reads one turn's stream until its done event, attaching again if it drops. */
    async follow(open) {
        const active = this.state.running;
        if (!active)
            return;
        const { signal } = this.reader = new AbortController();
        this.disconnected = false;
        this.setBusy(true);
        this.status(w(active.turn ? "reconnecting" : "starting"), true);
        let finished = false;
        let attempts = 0;
        const onEvent = (ev) => {
            const running = this.state.running;
            if (finished || running !== active)
                return;
            if (ev.id && (!/^[1-9]\d*$/.test(ev.id) || !Number.isSafeInteger(Number(ev.id))))
                throw new Error("Invalid turn event ID");
            if (ev.id && Number(ev.id) <= Number(running.lastId))
                return;
            const d = ev.data;
            if (!isRecord(d))
                throw new Error("Invalid turn event");
            if (ev.id) {
                running.lastId = ev.id;
                attempts = 0;
            }
            switch (ev.event) {
                case "turn":
                    running.turn = text(d.turn) || running.turn;
                    running.startedAt = text(d.startedAt);
                    running.callReceipts = d.callReceipts === true;
                    if (running.stopping)
                        void this.sendStop(running);
                    else
                        this.status(w("working"));
                    break;
                case "session": {
                    const session = text(d.session);
                    if (session)
                        this.state.session = session;
                    break;
                }
                case "progress": {
                    const at = text(d.at) || new Date().toISOString();
                    if (d.event === "display_limit")
                        running.activeAgents = 0;
                    else if (typeof d.activeAgents === "number")
                        running.activeAgents = d.activeAgents;
                    if (d.kind === "message" && text(d.text)) {
                        if (!isRecord(d.details) || !d.details.parent_id)
                            running.lastReply = this.state.messages.length;
                        const { text: body, ...progress } = d;
                        this.add("agent", text(body), { at, progress });
                    }
                    else {
                        this.add("note", "", { at, progress: d });
                    }
                    if (!running.stopping)
                        this.status(d.kind === "tool" && d.state === "started" ?
                            progressLabel(d, this.who()) : w("working"));
                    return;
                }
                case "activity":
                    if (text(d.text))
                        this.add("note", d.held ? w("approvalNeeded") : text(d.text));
                    return;
                case "tool":
                    if (text(d.name))
                        this.add("note", w("used", text(d.name)));
                    break;
                case "ask":
                    this.add("note", "", { progress: { kind: "status", event: "ask", state: d.state,
                            name: w("asking", text(d.node) || w("anotherAgent")), text: text(d.question) || text(d.text) || text(d.error) } });
                    break;
                case "call": {
                    const id = text(d.id);
                    const args = isRecord(d.arguments) ? d.arguments : {};
                    if (id && (d.name === "permission" || d.name === "ask_user" || d.name === "review_network")) {
                        if (!this.state.asks.some((a) => a.id === id)) {
                            const shared = d.name === "ask_user";
                            const network = d.name === "review_network";
                            const tool = shared || network ? text(d.name) : text(args.tool_name) || "?";
                            const ask = { id, tool, input: shared || network ? args : args.input, network };
                            if (shared)
                                ask.question = "shared";
                            else if (tool === "AskUserQuestion")
                                ask.question = "native";
                            this.state.asks.push(ask);
                        }
                        this.renderMessages();
                        this.status(w("working"));
                    }
                    else if (id) {
                        void this.answerPage(running, id, text(d.name), args);
                        return; // answerPage records this event together with its pending reply.
                    }
                    break;
                }
                case "call_end": {
                    this.endProposals(text(d.id));
                    const ask = this.state.asks.find((a) => a.id === d.id);
                    if (ask)
                        this.settle(ask, text(d.state));
                    break;
                }
                case "done":
                    finished = true;
                    this.finish(endOf(d));
                    return;
            }
            this.save();
        };
        let current = open;
        while (!finished && this.state.running === active && !signal.aborted) {
            try {
                await current(onEvent, signal, () => {
                    if (this.state.running === active && !signal.aborted)
                        this.status(w("working"));
                });
            }
            catch (err) {
                if (finished || signal.aborted || this.state.running !== active)
                    return;
                const known = Boolean(this.state.running?.turn);
                const code = errorStatus(err);
                // The shell refused the turn, or no longer keeps it: nothing to attach to.
                if (code === 404 || (code !== 0 && !known)) {
                    finished = true;
                    if (!known)
                        void loadAvailable(); // Settings may have changed in another window.
                    this.finish({ ok: false, error: code === 404 && known ? w("turnGone") : errorMessage(err) });
                    break;
                }
            }
            if (finished || this.o.isStopped() || signal.aborted || this.state.running !== active)
                break;
            this.endProposals();
            // The stream ended without done: attach to the turn again from the last event.
            const turn = this.state.running?.turn;
            if (!turn) {
                this.finish({ ok: false, error: w("notStarted") });
                return;
            }
            if (attempts >= 4) {
                // A kept turn outlives its readers. The cursor, replies and permission
                // cards still belong to it, and Stop must still address that same turn.
                this.disconnected = true;
                this.status(w("lostConnection"));
                this.updateComposer();
                return;
            }
            attempts++;
            this.status(w("reconnecting"), true);
            await new Promise((resolve) => setTimeout(resolve, 600 * attempts));
            current = reattach(turn, this.state.running?.lastId || "0");
        }
    }
    /** A result may repeat the last assistant block or all blocks of one message. */
    repeatedFinal(index, value) {
        if (index === undefined)
            return false;
        const messages = this.state.messages;
        const last = messages[index];
        if (!last)
            return false;
        if (last.text === value)
            return true;
        const id = last.progress?.id;
        if (!id)
            return false;
        let start = index;
        while (start > 0) {
            const prev = messages[start - 1];
            if (prev?.role !== "agent" || prev.progress?.id !== id)
                break;
            start--;
        }
        const blocks = messages.slice(start, index + 1).map((m) => m.text);
        return ["", "\n", "\n\n"].some((sep) => blocks.join(sep) === value);
    }
    finish(d) {
        this.endProposals();
        const lastReply = this.state.running?.lastReply;
        const past = this.state.running?.past;
        if (this.o.body?.app && d.ok && !d.cancelled && d.text) {
            const request = [...this.state.messages].reverse().find((m) => m.role === "user")?.text;
            if (request) {
                const recent = this.state.recent ??= [];
                recent.push({ request, reply: d.text });
                while (recent.length > 6 || recent.reduce((n, p) => n + p.request.length + p.reply.length, 0) > 32768)
                    recent.shift();
            }
        }
        if (d.session)
            this.state.session = d.session;
        this.state.running = null;
        this.hold([]);
        const pending = this.state.asks;
        this.answering.clear();
        this.state.asks = []; // the run is over: nothing waits on them
        for (const a of pending) {
            if (a.question)
                this.add("note", "", { exchange: { input: a.input } });
            else
                this.add("note", a.tool + " · " + w("requestEnded"));
        }
        if (d.text && !this.repeatedFinal(lastReply, d.text)) {
            this.add("agent", d.text);
        }
        if (d.cancelled)
            this.add("note", w("stopped"));
        else if (!d.ok)
            this.add("error", d.error || w("didntFinish"));
        else if (!d.text && lastReply === undefined)
            this.add("agent", w("noAnswer"));
        if (d.durationMs !== undefined)
            this.add("note", "", { progress: {
                    event: "done", kind: "status", name: this.who(), state: d.cancelled ? "stopped" : d.ok ? "completed" : "failed",
                    details: { duration_ms: d.durationMs },
                } });
        this.save();
        this.renderMessages();
        this.setBusy(this.rereading);
        if (past)
            return; // What it changed is on screen already.
        this.o.onDone?.(d);
        if (d.ok && !d.cancelled && d.savedApp && d.savedBuild && this.o.onAppSaved) {
            const state = this.state;
            const reader = this.reader;
            void this.o.onAppSaved(d.savedApp).catch(() => undefined).then((app) => {
                // A later turn may have started and finished while the home refreshed.
                if (this.state !== state || this.reader !== reader || this.o.isStopped())
                    return;
                if (app?.name && app.id === d.savedApp && app.build === d.savedBuild)
                    this.add("note", w("appSaved", app.name));
            });
        }
    }
    async stop() {
        const running = this.state.running;
        if (!this.busy || !running || running.stopping)
            return;
        // Kept turns survive reader disconnect. Queue Stop until the stream gives us its ID.
        running.stopping = true;
        this.endProposals();
        this.save();
        this.renderMessages();
        this.status(w("stopping"));
        this.updateComposer();
        if (running.turn)
            await this.sendStop(running);
    }
    async sendStop(running) {
        try {
            await api("/shell/turns/stop", { method: "POST", body: { turn: running.turn } });
            // Only the turn's done event confirms cancellation.
            if (this.state.running === running && this.disconnected)
                void this.retry();
        }
        catch (err) {
            if (this.state.running !== running)
                return;
            running.stopping = false;
            this.save();
            this.renderMessages();
            this.updateComposer();
            if (this.disconnected && errorStatus(err) === 404)
                return void this.retry();
            const message = w("cantStop") + errorMessage(err);
            this.add("error", message);
            this.status(message, true);
        }
    }
    /** Puts a request in the composer and sends it. Not ready, or with a draft there, it waits for the person to send it. */
    ask(message) {
        const { input } = this.els;
        const draft = input.value.trim();
        input.value = draft ? draft + "\n\n" + message : message;
        this.autosize();
        this.updateComposer();
        input.focus();
        if (!draft)
            void this.send();
    }
    /** Puts text in the composer under a line for the person's own words. They send it. */
    draft(text) {
        const { input } = this.els;
        input.value = "\n\n" + text;
        input.setSelectionRange(0, 0);
        this.updateComposer();
    }
    autosize() {
        const input = this.els.input;
        input.style.height = "auto";
        input.style.height = Math.min(input.scrollHeight, 200) + "px";
    }
}
/** The same controls for every conversation. Editors use a key for their own field IDs. */
export function conversationDom(key) {
    const inputId = key ? "input-" + key : "chat-input";
    const els = {
        newButton: h("button", { class: "icon-button", type: "button" }),
        note: h("p", { class: "conv-note", hidden: true }),
        messages: h("div", { class: "messages", role: "log", "aria-live": "polite", "aria-relevant": "additions" }),
        held: h("div", { class: "cards conv-held", role: "group", "aria-label": w("approvalNeeded"), hidden: true }),
        status: h("div", { class: "status-line", hidden: true }),
        statusText: h("span", { role: "status", "aria-atomic": "true" }),
        form: h("form", { class: "composer" }),
        input: h("textarea", { id: inputId, rows: 2, autocomplete: "off" }),
        send: h("button", { class: "send", type: "submit" }),
        stop: h("button", { class: "send stop", type: "button", hidden: true }),
    };
    els.status.append(h("span", { class: "pulse", "aria-hidden": "true" }), els.statusText);
    els.form.append(h("label", { class: "visually-hidden", for: inputId, text: w("message") }), els.input, els.send, els.stop);
    const header = h("div", { class: "conv-head" }, h("span", { class: "conv-head-gap" }), els.newButton);
    const root = h("div", { class: "conv" }, header, els.note, els.messages, els.held, els.status, els.form);
    return { root, header, els };
}
// ---------------------------------------------------------------- chat ---
/** The same welcome in the home overlay and an editor's side panel. */
export function emptyConversation(title, hint) {
    return h("div", { class: "chat-empty" }, icon(icons.assistant, "chat-emblem"), h("h3", { text: title }), h("p", { text: hint }));
}
function chatEmpty() {
    const intro = emptyConversation(w("chatIntro"), w("chatEmptyOwn"));
    intro.append(h("p", { class: "small", text: w("chatEmptyOwnMore") }));
    return intro;
}
/** The chat, in the page's own pane. */
export function setupChat(opts) {
    const { root, header, els } = conversationDom();
    root.id = "pane-chat";
    header.prepend(h("h2", { id: "chat-title", text: w("chat") }));
    header.append($("chat-close"));
    els.messages.after($("held"));
    els.newButton.id = "chat-new";
    els.note.id = "chat-note";
    els.messages.id = "messages";
    els.status.id = "chat-status";
    els.statusText.id = "chat-status-text";
    els.form.id = "composer";
    els.send.id = "chat-send";
    els.stop.id = "chat-stop";
    $("chat-drawer").append(root);
    return new Conversation(els, { key: profileKey("chat"), body: { folder: "chat" }, empty: chatEmpty, ...opts });
}
