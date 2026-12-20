// Establish a baseline on login. A temporarily hidden session (return hold)
// must not ring again when it becomes visible.
export function newSessionIDs(seen, sessions) {
  const fresh = new Set();
  for (const { session_id: id, boundary_review: state } of sessions) {
    if (!Number.isSafeInteger(id) || id < 1 || state === 'waiting' || state === 'return_waiting') continue;
    if (!seen.has(id)) fresh.add(id);
  }
  return [...fresh];
}
