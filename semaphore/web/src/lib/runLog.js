// Friendly navigation over a completed terminal log. Never used for audit or task status.
function plain(record) {
  // eslint-disable-next-line no-control-regex
  return (record.output || '').replace(/\u001b\[[\d;]*m/g, '');
}

export function recap(records) {
  const hosts = new Map();
  let collecting = false;
  records.forEach((record) => {
    plain(record).split('\n').forEach((line) => {
      if (/^\s*PLAY RECAP\s*\*/.test(line)) collecting = true;
      if (!collecting) return;
      const match = line.match(/^\s*(\S+)\s*:\s+ok=(\d+)\s+changed=(\d+)\s+unreachable=(\d+)\s+failed=(\d+)/);
      if (match) {
        const [, name, ok, changed, unreachable, failed] = match;
        hosts.set(name, {
          name, ok, changed, unreachable, failed, issue: +failed > 0 || +unreachable > 0,
        });
      }
    });
  });
  return [...hosts.values()].sort((a, b) => Number(b.issue) - Number(a.issue));
}

export function logMatches(records, search, issues) {
  const q = search.trim().toLowerCase();
  if (!q && !issues) return records;
  return records.filter((item) => {
    const line = plain(item);
    return (!q || line.toLowerCase().includes(q))
      && (!issues || /fatal:|failed:|unreachable!|error[!:]|\[error\]|(failed|unreachable)=[1-9]/i.test(line));
  });
}

// Successful setup may print the same "no requirements" message for every
// discovery path. Keep all other context, especially pre-play errors.
export function withoutSetupNoise(records) {
  return records.filter((r) => !/^No .+requirements\.ya?ml file found[.] Skip galaxy install process[.]$/i
    .test(plain(r).trim()));
}
