export function selectLoadState(state, { api, path, version, refreshKey, silent }) {
  const sameResource = Boolean(path) && state.path === path && state.api === api;
  const current = sameResource && state.version === version && state.refreshKey === refreshKey;
  return {
    data: sameResource ? state.data : undefined,
    error: current ? state.error : undefined,
    loading: Boolean(path) && !current,
    refreshing: sameResource && !current && state.version !== version && !silent,
  };
}

export function resultStatus(load, empty) {
  if (load.error) return 'error';
  if (load.data === undefined) return load.loading ? 'loading' : 'idle';
  if (empty && (Array.isArray(load.data) ? !load.data.length : load.data?.total === 0)) return 'empty';
  return 'ready';
}
