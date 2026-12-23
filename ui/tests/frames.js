// Whether a shown frame gets its page only once it is laid out in its place, as Chrome needs it (dom.ts). Imported by a
// fixture before the page's own modules run.
let laid;
const placed = new WeakSet();
const { getBoundingClientRect } = Element.prototype;
Element.prototype.getBoundingClientRect = function () {
  laid = this;
  return getBoundingClientRect.call(this);
};
const src = Object.getOwnPropertyDescriptor(HTMLIFrameElement.prototype, "src");
Object.defineProperty(HTMLIFrameElement.prototype, "src", { ...src, set(url) {
  if (this.isConnected && laid === this) placed.add(this);
  else placed.delete(this);
  src.set.call(this, url);
} });

export function checkFrames() {
  for (const frame of document.querySelectorAll("iframe[src]:not([hidden], [hidden] *)")) {
    if (!placed.has(frame)) throw new Error("a frame got its page before it was laid out in its place: " + frame.outerHTML);
  }
}
