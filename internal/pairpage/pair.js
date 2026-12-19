(async function () {
  var h = new URLSearchParams(location.hash.slice(1));
  var r = h.get("r") || "", n = h.get("n") || "";
  function bytes(b64) {
    var s = atob(b64.replace(/-/g, "+").replace(/_/g, "/"));
    var b = new Uint8Array(s.length);
    for (var i = 0; i < s.length; i++) b[i] = s.charCodeAt(i);
    return b;
  }
  // A dedicated pairing edge may have no zone. Always require the two
  // sealed labels, and match the configured suffix when available.
  function validTarget(url) {
    if (!url || url.protocol !== "https:" || url.href !== n || url.username || url.password ||
        url.hostname === location.hostname || url.port === "0" || url.hash || n.indexOf("#") !== -1 ||
        url.pathname !== "/.webapps/pair" || !/^\?code=[A-HJ-NP-Z2-9]{8}$/.test(url.search)) return false;
    var labels = url.hostname.split("."), zone = document.body.dataset.zone;
    return url.hostname.length <= 253 && labels.length >= 3 && /^[a-z2-7]{26}$/.test(labels[0]) &&
      /^[a-z0-9]{8,32}$/.test(labels[1]) && (!zone || labels.slice(2).join(".") === zone) &&
      labels.slice(2).every(function (label) { return /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label); });
  }
  // One DER element at d[at]: its tag, and where its content starts and ends.
  function element(d, at, end) {
    if (at + 2 > end) return null;
    var tag = d[at], len = d[at + 1], start = at + 2;
    if (len & 0x80) {
      var n = len & 0x7f;
      if (n < 1 || n > 2 || start + n > end) return null;
      for (len = 0; n > 0; n--) len = len * 256 + d[start++];
    }
    return start + len <= end ? { tag: tag, start: start, end: start + len } : null;
  }
  // The elements of a constructed one, each with its tag; null if any is cut.
  function inside(d, e, tags) {
    var out = [];
    for (var at = e.start; at < e.end;) {
      var c = element(d, at, e.end);
      if (!c) return null;
      out.push(c);
      at = c.end;
    }
    return !tags || (out.length === tags.length && out.every(function (c, i) { return c.tag === tags[i]; })) ? out : null;
  }
  function same(d, e, want) {
    if (e.end - e.start !== want.length) return false;
    for (var i = 0; i < want.length; i++) if (d[e.start + i] !== want[i]) return false;
    return true;
  }
  // A shell's root vouches for its own names alone: a critical name
  // constraint permits the one domain the link's host is under and no IP
  // address of either family (as the shell makes it). Any other certificate
  // would be trusted for every site, so it is never offered.
  function ownRoot(d, scope) {
    var cert = element(d, 0, d.length), parts = cert && cert.tag === 0x30 && cert.end === d.length && inside(d, cert, [0x30, 0x30, 0x03]);
    var tbs = parts && inside(d, parts[0]), last = tbs && tbs[tbs.length - 1];
    var exts = last && last.tag === 0xa3 && inside(d, last, [0x30]), found = false;
    if (!exts || !(exts = inside(d, exts[0]))) return false;
    for (var x of exts) {
      var f = x.tag === 0x30 && inside(d, x);
      if (!f || f.length < 2 || f[0].tag !== 0x06) return false;
      if (!same(d, f[0], [0x55, 0x1d, 0x1e])) continue; // 2.5.29.30, name constraints
      if (found) return false;
      found = true;
      var c = f.length === 3 && f[1].tag === 0x01 && same(d, f[1], [0xff]) && f[2].tag === 0x04 && inside(d, f[2], [0x30]);
      var nc = c && inside(d, c[0], [0xa0, 0xa1]), permitted = nc && inside(d, nc[0], [0x30]);
      var dns = permitted && inside(d, permitted[0], [0x82]), excluded = nc && inside(d, nc[1]);
      if (!dns || String.fromCharCode.apply(null, d.subarray(dns[0].start, dns[0].end)).toLowerCase() !== scope ||
          !excluded || excluded.length !== 2) return false;
      var families = excluded.map(function (e) {
        var ip = inside(d, e, [0x87]);
        for (var i = ip ? ip[0].start : 0; ip && i < ip[0].end; i++) if (d[i]) return 0;
        return ip ? ip[0].end - ip[0].start : 0;
      });
      if (families.indexOf(8) === -1 || families.indexOf(32) === -1) return false; // 0.0.0.0/0 and ::/0
    }
    return found;
  }
  var der;
  try { der = r.length <= 8192 && /^[a-zA-Z0-9_-]+={0,2}$/.test(r) && bytes(r); } catch (e) { der = null; }
  var next;
  try { next = new URL(n); } catch (e) { next = null; }
  if (!der || !der.length || h.getAll("r").length !== 1 || h.getAll("n").length !== 1 || !validTarget(next) ||
      !ownRoot(der, next.hostname.slice(next.hostname.indexOf(".") + 1))) {
    document.getElementById("fp").textContent = document.body.dataset.incomplete;
    document.body.dataset.bad = "1";
    return;
  }
  function hexOf(d) {
    return Array.prototype.map.call(d, function (x) { return ("0" + x.toString(16)).slice(-2); }).join("");
  }
  var hex = hexOf(new Uint8Array(await crypto.subtle.digest("SHA-256", der)));
  document.getElementById("fp").textContent = hex.toUpperCase().match(/.{4}/g).join(" ");
  var b64 = btoa(String.fromCharCode.apply(null, der));
  function uuid() {
    if (crypto.randomUUID) return crypto.randomUUID().toUpperCase();
    var b = crypto.getRandomValues(new Uint8Array(16));
    b[6] = (b[6] & 15) | 64;
    b[8] = (b[8] & 63) | 128;
    return hexOf(b).toUpperCase().replace(/^(.{8})(.{4})(.{4})(.{4})(.{12})$/, "$1-$2-$3-$4-$5");
  }
  function escaped(s) { return s.replace(/&/g, "&amp;").replace(/</g, "&lt;"); }
  // Keep the profile out of the DOM. Its identifiers stay the same in every
  // distribution: a device finds an installed profile by them.
  var name = escaped(document.body.dataset.name), stem = escaped(document.body.dataset.stem);
  var plist = [
    '<?xml version="1.0" encoding="UTF-8"?>\n<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">\n',
    '<plist version="1.0"><dict><key>PayloadContent</key><array><dict>',
    '<key>PayloadCertificateFileName</key><string>', stem, '-root.cer</string>',
    '<key>PayloadContent</key><data>', b64, '</data>',
    '<key>PayloadDisplayName</key><string>', name, '</string>',
    '<key>PayloadIdentifier</key><string>sh.webapps.root.', hex.slice(0, 16), '</string>',
    '<key>PayloadType</key><string>com.apple.security.root</string>',
    '<key>PayloadUUID</key><string>', uuid(), '</string><key>PayloadVersion</key><integer>1</integer></dict></array>',
    '<key>PayloadDisplayName</key><string>', name, '</string>',
    '<key>PayloadIdentifier</key><string>sh.webapps.profile.', hex.slice(0, 16), '</string>',
    '<key>PayloadType</key><string>Configuration</string>',
    '<key>PayloadUUID</key><string>', uuid(), '</string><key>PayloadVersion</key><integer>1</integer></dict></plist>\n'
  ];
  document.getElementById("ios").href = URL.createObjectURL(new Blob(plist, { type: "application/x-apple-aspen-config" }));
  document.getElementById("crt").href = URL.createObjectURL(new Blob([der], { type: "application/x-x509-ca-cert" }));
  document.getElementById("next").href = next.href;
})();
