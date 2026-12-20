// Establish a baseline on login. A temporarily hidden session (return hold)
// must not ring again when it becomes visible.
export function newSessionIDs(seen, sessions) {
  const fresh = new Set();
  for (const { session_id: id, boundary_review: state, review_reason } of sessions) {
    if (review_reason || !Number.isSafeInteger(id) || id < 1 || state === 'waiting' || state === 'return_waiting') continue;
    if (!seen.has(id)) fresh.add(id);
  }
  return [...fresh];
}

export function splitSessions(rows = []) {
  const pending = [], review = [];
  for (const row of rows) (row.review_reason ? review : pending).push(row);
  return { pending, review };
}

export const reviewKey = row => row.session_id + ':' + row.session_revision;

export function dismissalSelection(rows, keys) {
  return rows.filter(row => row.review_reason && keys.includes(reviewKey(row)))
    .slice(0, 100).map(({ session_id, session_revision }) => ({ session_id, session_revision }));
}
