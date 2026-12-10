import React, { createContext, useCallback, useContext, useEffect, useRef } from 'react';
import { BackHandler } from 'react-native';

const BackActions = createContext(null);
export const ActiveScreen = createContext(true);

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
    back,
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
  const active = useContext(ActiveScreen);
  const latest = useRef(callback);
  latest.current = callback;
  useEffect(() => {
    if (enabled && active) return navigation?.register(priority, () => latest.current());
  }, [navigation, active, enabled, priority]);
}

export function useBack() {
  return useContext(BackActions)?.back;
}
