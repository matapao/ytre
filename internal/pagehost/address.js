// Whose this address is, in the start page and in the worker (host.go).

// A home keeps its key pair and the computer it paired with, and an app at most its computer and home. Do not cache
// grants. The code kept is one already used here.
function identity(value, attempt) {
  return new Promise((resolve, reject) => {
    const open = indexedDB.open("webapps.device", 1)
    open.onupgradeneeded = () => open.result.createObjectStore("device")
    open.onerror = () => reject(open.error)
    open.onsuccess = () => {
      const db = open.result
      const tx = db.transaction("device", value ? "readwrite" : "readonly")
      const store = tx.objectStore("device")
      const result = store.get("identity")
      if (value) result.onsuccess = () => {
        const old = result.result
        if (attempt && old?.attempt !== attempt) return
        if (old && (old.pin !== value.pin || old.name !== value.name)) tx.abort()
        else store.put(value, "identity")
      }
      tx.oncomplete = () => resolve(result.result)
      tx.onabort = () => reject(tx.error)
      db.close()
    }
  })
}

// An app's address that begins so says whose it is (AppLabel): the rest is a digest of what a link to it has, a salt, its
// computer's key and its home's address. No link leads it to another computer, not the first time it opens either. An
// address an earlier version gave says nothing, and belongs to the computer that opened it here first.
const saysWhose = () => location.hostname.startsWith("a2222")
async function belongs({k, n, o, s}) {
  if (!saysWhose()) {
    const saved = await identity()
    return !saved || saved.pin === k && saved.name === n && saved.parent === o
  }
  let bits = ""
  const given = new TextEncoder().encode(["WebApps app address v1", s, k, o].join("\0"))
  for (const byte of new Uint8Array(await crypto.subtle.digest("SHA-256", given))) bits += byte.toString(2).padStart(8, "0")
  return location.hostname.slice(5, 27) === bits.slice(0, 110).replace(/.{5}/g, five => "abcdefghijklmnopqrstuvwxyz234567"[parseInt(five, 2)])
}
