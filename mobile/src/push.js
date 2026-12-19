import { useCallback, useEffect, useState } from 'react';
import { Platform } from 'react-native';
import Constants from 'expo-constants';
import * as Notifications from 'expo-notifications';
import * as SecureStore from 'expo-secure-store';
import { request, validDay, weekStart } from './api';

const registrationKey = 'barber-push-registration-v1';
const platform = Platform.OS;
const projectId = process.env.EXPO_PUBLIC_EAS_PROJECT_ID?.trim()
  || Constants.expoConfig?.extra?.eas?.projectId;
const enabled = Boolean(projectId) && Constants.executionEnvironment !== 'storeClient'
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
  useEffect(() => {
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
      const saved = await savedRegistration();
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
      const { data: token } = await Notifications.getExpoPushTokenAsync({ projectId });
      if (signal.aborted || (saved?.server === server && saved.projectId === projectId && saved.token === token)) return;
      if (saved?.server === server && saved.token !== token) {
        await api('/push-tokens', { method: 'DELETE', body: { token: saved.token }, signal });
      }
      await api('/push-tokens', { method: 'POST', body: { platform, token }, signal });
      if (!signal.aborted) {
        await SecureStore.setItemAsync(registrationKey, JSON.stringify({ server, projectId, token }));
      }
    }
    register().catch(() => {});
    return () => controller.abort();
  }, [api, server, activeMember, sessionToken]);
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
