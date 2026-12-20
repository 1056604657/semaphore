// One snapshot per task dialog. Never persist host data or share it across users.
// Read only after the API authorizes the request and returns the current revision.
export function createPreviewCache() {
  let entries = [];
  let revision;
  return {
    read(key, now = Date.now()) {
      if (key !== revision) return [];
      return entries.filter((b) => now >= b.loaded && now - b.loaded < 60000)
        .map((b) => ({ ...b, pending: true }));
    },
    write(key, batches) {
      revision = key;
      entries = batches.filter((b) => !b.failed && !b.pending);
    },
  };
}

// Retain arrival order, including during revalidation, so rows do not jump
// under the pointer. Recompute conflicts across sources after each replacement.
export function mergeSources(batches) {
  const hosts = batches.flatMap((b) => b.hosts.map((h) => ({ ...h, pending: !!b.pending })));
  const names = new Map();
  const ips = new Map();
  hosts.forEach(({ hostname, ip }) => {
    const name = hostname.toLowerCase();
    names.set(name, (names.get(name) || 0) + 1);
    ips.set(ip, (ips.get(ip) || 0) + 1);
  });
  return hosts.map((h) => {
    const name = h.hostname.toLowerCase();
    if (!h.blocked && (names.get(name) > 1 || ips.get(h.ip) > 1
      || names.has(h.ip) || ips.has(name))) return { ...h, blocked: 'duplicate' };
    return h;
  });
}

// A network chunk can split a line or UTF-8 character. Never treat a broken
// response as a completed refresh, even if some sources have already arrived.
export async function readSources(reader, retry, onStart, onBatch) {
  const decoder = new TextDecoder();
  let buffer = '';
  let header;
  let finished = false;
  const seen = new Set();
  const invalid = new Error('Incomplete BCC response');
  const accept = (line) => {
    const msg = JSON.parse(line);
    if (finished) throw invalid;
    if (!header) {
      if (!msg.revision || !Number.isInteger(msg.total) || msg.total < 1
        || (retry && msg.revision !== retry.revision)) throw invalid;
      header = msg;
      onStart(msg);
    } else if (msg.done) {
      if (seen.size !== (retry ? 1 : header.total)) throw invalid;
      finished = true;
    } else {
      const { index, hosts } = msg;
      if (!Number.isInteger(index) || index < 0 || index >= header.total || seen.has(index)
        || (retry && index !== retry.index) || (hosts != null && !Array.isArray(hosts))
        || hosts?.some((h) => h.provider && h.provider !== 'bcc')) throw invalid;
      seen.add(index);
      onBatch({ ...msg, hosts: msg.failed ? [] : hosts || [], loaded: Date.now() });
    }
  };
  for (;;) {
    // eslint-disable-next-line no-await-in-loop
    const { done, value } = await reader.read();
    buffer += decoder.decode(value, { stream: !done });
    const lines = buffer.split('\n');
    buffer = lines.pop();
    lines.filter(Boolean).forEach(accept);
    if (done) break;
  }
  if (buffer.trim()) accept(buffer);
  if (!finished) throw invalid;
}
