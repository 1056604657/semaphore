import dayjs from 'dayjs';

// The reminder is a local calendar day, independent of time and DST transitions.
export function rotationStatus(key, today) {
  if (key.type === 'none') return 'notApplicable';
  if (!key.rotate_on) return 'unscheduled';
  if (key.rotate_on < today) return 'overdue';
  const upcoming = dayjs(today).add(14, 'day').format('YYYY-MM-DD');
  return key.rotate_on <= upcoming ? 'dueSoon' : 'scheduled';
}

export function matchesCredential(key, search) {
  const query = search.trim().toLowerCase();
  return [key.name, key.custodian, key.purpose]
    .some((value) => value && value.toLowerCase().includes(query));
}
