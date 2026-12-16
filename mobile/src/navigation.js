import React, { createContext, useCallback, useContext, useEffect, useRef } from 'react';
import { Alert, AppState, BackHandler } from 'react-native';
import { useFocusEffect, useNavigation, usePreventRemove } from '@react-navigation/native';

const BackActions = createContext(null);

export function BackProvider({ children }) {
  const handlers = useRef(new Map());
  const back = useCallback(() => {
    const handler = [...handlers.current.values()].sort((a, b) => b.priority - a.priority)[0];
    if (!handler) return false;
    handler.callback();
    return true;
  }, []);
  useEffect(() => {
    const subscription = BackHandler.addEventListener('hardwareBackPress', back);
    return () => subscription.remove();
  }, [back]);
  const value = useRef({
    register(priority, callback) {
      const key = Symbol();
      handlers.current.set(key, { priority, callback });
      return () => handlers.current.delete(key);
    },
  }).current;
  return <BackActions.Provider value={value}>{children}</BackActions.Provider>;
}

export function useBackAction(callback, enabled, priority = 10) {
  const navigation = useContext(BackActions);
  const latest = useRef(callback);
  latest.current = callback;
  useEffect(() => {
    if (enabled) return navigation?.register(priority, () => latest.current());
  }, [navigation, enabled, priority]);
}

export function useRefreshOnFocus(...loads) {
  const latest = useRef(loads);
  latest.current = loads;
  const firstFocus = useRef(true);
  useFocusEffect(useCallback(() => {
    if (firstFocus.current) {
      firstFocus.current = false;
      return;
    }
    latest.current.forEach(load => load?.refresh?.());
  }, []));
}

export function useRefreshOnForeground(...loads) {
  const latest = useRef(loads);
  latest.current = loads;
  useEffect(() => {
    let previous = AppState.currentState;
    const subscription = AppState.addEventListener('change', next => {
      if (previous.match(/inactive|background/) && next === 'active') {
        latest.current.forEach(load => load?.refresh?.());
      }
      previous = next;
    });
    return () => subscription.remove();
  }, []);
}

export function useAutoRefresh(...loads) {
  useRefreshOnFocus(...loads);
  useRefreshOnForeground(...loads);
}

export function useDraftGuard(dirty, busy) {
  const navigation = useNavigation();
  const saved = useRef(false);
  const prompting = useRef(false);

  function discard(leave) {
    if (busy || prompting.current) return;
    if (!dirty) {
      leave();
      return;
    }
    prompting.current = true;
    const dismiss = () => { prompting.current = false; };
    Alert.alert('Değişiklikler kaydedilmedi', 'Bu ekrandaki değişiklikleri silmek istiyor musunuz?', [
      { text: 'Düzenlemeye devam et', style: 'cancel', onPress: dismiss },
      { text: 'Değişiklikleri sil', style: 'destructive', onPress: () => { dismiss(); leave(); } },
    ], { cancelable: true, onDismiss: dismiss });
  }

  usePreventRemove(dirty || busy, ({ data }) => {
    const leave = () => navigation.dispatch(data.action);
    if (saved.current) leave();
    else discard(leave);
  });

  return {
    discard,
    finish(action) {
      saved.current = true;
      try { action(); }
      finally { saved.current = false; }
    },
  };
}
