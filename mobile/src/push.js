import { useCallback, useEffect, useState } from 'react';
import { AppState, Platform } from 'react-native';
import { newSessionIDs } from './session-notices';
import Constants from 'expo-constants';
import * as Notifications from 'expo-notifications';
import * as SecureStore from 'expo-secure-store';
import { request, validDay, weekStart } from './api';

const registrationKey = 'barber-push-registration-v1';
const platform = Platform.OS;
const projectId = process.env.EXPO_PUBLIC_EAS_PROJECT_ID?.trim()
  || Constants.expoConfig?.extra?.eas?.projectId;
const enabled = Constants.executionEnvironment !== 'storeClient'
  && (platform === 'ios' || platform === 'android');

if (enabled) {
  Notifications.setNotificationHandler({
    handleNotification: async () => ({
      shouldShowBanner: true, shouldShowList: true, shouldPlaySound: true, shouldSetBadge: false,
    }),
  });
}

async function savedRegistration() {
  const value = await SecureStore.getItemAsync(registrationKey);
  return value ? JSON.parse(value) : null;
}

export function resetPushRegistration() {
  return SecureStore.deleteItemAsync(registrationKey).catch(() => {});
}

export async function unregisterPush(server, sessionToken) {
  try {
    const registration = await savedRegistration();
    if (registration?.server === server && sessionToken) {
      const controller = new AbortController();
      const timeout = setTimeout(() => controller.abort(), 3000);
      try {
        await request('/push-tokens', {
          server, token: sessionToken, method: 'DELETE', body: { token: registration.token }, signal: controller.signal,
        });
      } finally {
        clearTimeout(timeout);
      }
    }
  } catch {
    // Registration is best effort. The next login can move the device token.
  }
}

export function usePushRegistration({ api, server, activeMember, sessionToken }) {
  const [localToken, setLocalToken] = useState(null);
  useEffect(() => {
    setLocalToken(null);
    if (!enabled || !sessionToken || !activeMember) return;
    const controller = new AbortController();
    const { signal } = controller;
    async function register() {
      if (platform === 'android') {
        await Notifications.setNotificationChannelAsync('alerts', {
          name: 'Haftalık uyarılar', importance: Notifications.AndroidImportance.HIGH,
        });
        await Notifications.setNotificationChannelAsync('sessions', {
          name: 'Bekleyen oturumlar', importance: Notifications.AndroidImportance.HIGH,
        });
      }
      const saved = projectId ? await savedRegistration() : null;
      let permissions = await Notifications.getPermissionsAsync();
      if (!permissions.granted && permissions.canAskAgain && !signal.aborted) {
        permissions = await Notifications.requestPermissionsAsync();
      }
      if (signal.aborted) return;
      if (!permissions.granted) {
        if (saved?.server === server) {
          await api('/push-tokens', { method: 'DELETE', body: { token: saved.token }, signal });
          await resetPushRegistration();
        }
        return;
      }
      if (!projectId) {
        setLocalToken(sessionToken);
        return;
      }
      const registration = await Notifications.getExpoPushTokenAsync({ projectId }).catch(() => null);
      if (!registration) {
        if (!signal.aborted) setLocalToken(sessionToken);
        return;
      }
      const { data: token } = registration;
      if (signal.aborted || (saved?.server === server && saved.projectId === projectId && saved.token === token)) return;
      if (saved?.server === server && saved.token !== token) {
        await api('/push-tokens', { method: 'DELETE', body: { token: saved.token }, signal });
      }
      try {
        await api('/push-tokens', { method: 'POST', body: { platform, token }, signal });
      } catch {
        if (!signal.aborted) setLocalToken(sessionToken);
        return;
      }
      if (!signal.aborted) {
        await SecureStore.setItemAsync(registrationKey, JSON.stringify({ server, projectId, token }));
      }
    }
    register().catch(() => {});
    return () => controller.abort();
  }, [api, server, activeMember, sessionToken]);
  return !!sessionToken && localToken === sessionToken;
}

// Test builds without Expo credentials can still notify while JS is active.
export function useLocalSessions(api, businessID, enabledLocal) {
  useEffect(() => {
    if (!enabledLocal || !businessID) return;
    const seen = new Set();
    let initialized = false, timer, current;
    function pause() {
      clearTimeout(timer);
      current?.abort();
      current = null;
    }
    async function poll() {
      const controller = new AbortController();
      current = controller;
      const timeout = setTimeout(() => controller.abort(), 8000);
      try {
        const rows = await api('/businesses/' + businessID + '/service-sessions', { signal: controller.signal });
        if (controller.signal.aborted) return;
        // A card restored by the barber is not a new session.
        for (const row of rows) if (row.review_reason) seen.add(row.session_id);
        const ids = newSessionIDs(seen, rows);
        if (!initialized) {
          ids.forEach(id => seen.add(id));
          initialized = true;
          return;
        }
        for (const id of ids) {
          if (controller.signal.aborted) return;
          await Notifications.scheduleNotificationAsync({
            identifier: 'session-' + businessID + '-' + id,
            content: {
              title: 'Yeni oturum', body: 'Onay bekleyen bir oturumun var.', sound: 'default',
              data: { type: 'service_session', business_id: businessID, session_id: id },
            },
            trigger: platform === 'android' ? { channelId: 'sessions' } : null,
          });
          seen.add(id);
        }
      } catch {
        // Keep the previous snapshot on connection loss.
      } finally {
        clearTimeout(timeout);
        if (current === controller) timer = setTimeout(poll, 10000);
      }
    }
    function onState(state) {
      pause();
      if (state === 'active') poll();
    }
    const subscription = AppState.addEventListener('change', onState);
    onState(AppState.currentState ?? 'active');
    return () => { pause(); subscription.remove(); };
  }, [api, businessID, enabledLocal]);

}

export function usePushAlert(api, sessionToken, chooseBusiness) {
  const [alert, setAlert] = useState(null);
  useEffect(() => {
    setAlert(null);
    if (!enabled || !sessionToken) return;
    const controller = new AbortController();
    const { signal } = controller;
    let handled;
    async function open(response) {
      const notification = response?.notification;
      const data = notification?.request.content.data;
      const id = notification?.request.identifier;
      if (!id || id === handled || !Number.isSafeInteger(data?.business_id)) return;
      const session = data.type === 'service_session';
      if (session ? !Number.isSafeInteger(data.session_id) || data.session_id < 1
          : !validDay(data.week_start) || weekStart(data.week_start) !== data.week_start) return;
      handled = id;
      const businesses = await api('/businesses', { signal });
      if (signal.aborted) return;
      const business = businesses.find(item => item.business_id === data.business_id && (session || item.role === 'owner'));
      if (business) {
        await chooseBusiness(business);
        if (signal.aborted) return;
        setAlert({ businessId: business.business_id, weekStart: data.week_start, sessionID: session ? data.session_id : undefined, sessionToken });
      }
      Notifications.clearLastNotificationResponse();
    }
    const receive = response => open(response).catch(() => { handled = undefined; });
    const subscription = Notifications.addNotificationResponseReceivedListener(receive);
    receive(Notifications.getLastNotificationResponse());
    return () => {
      controller.abort();
      subscription.remove();
    };
  }, [api, sessionToken, chooseBusiness]);
  const consume = useCallback(expected => setAlert(current => current === expected ? null : current), []);
  return [alert?.sessionToken === sessionToken ? alert : null, consume];
}
