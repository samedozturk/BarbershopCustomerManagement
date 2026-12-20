import React, { useCallback, useEffect, useRef, useState } from 'react';
import { StatusBar, useColorScheme } from 'react-native';
import { SafeAreaProvider, SafeAreaView } from 'react-native-safe-area-context';
import { BlurTargetView } from 'expo-blur';
import * as SecureStore from 'expo-secure-store';
import { defaultServer, normalizeServer, request } from './src/api';
import { Api, Button, ConfirmationProvider, Feedback, Field, IconButton, Label, Loading, NavigationRow, Row, Screen, ScreenHeader, Section, Theme, useAction } from './src/ui';
import { DrawerMenu, GlassOverlay, SoftEntrance, WorkspaceBar, useReduceMotion } from './src/chrome';
import { palettes } from './src/theme';
import { Account, BusinessPicker, SignIn } from './src/account';
import { useLocalSessions, resetPushRegistration, unregisterPush, usePushAlert, usePushRegistration } from './src/push';
import { Workspace } from './src/workspace';
import { DiagnosticsScreen, ScreenBoundary } from './src/diagnostic-screen';
import { BackProvider } from './src/navigation';
import { getDiagnostics, recordDiagnostic } from './src/diagnostics';

const sessionKey = 'barber-session-v1';
const themeKey = 'barber-theme';
const serverKey = 'barber-server';

export default function App() {
  return <BackProvider><Application /></BackProvider>;
}

function Application() {
  const system = useColorScheme();
  const [theme, setTheme] = useState(null);
  const [token, setToken] = useState(null);
  const [booting, setBooting] = useState(true);
  const [error, setError] = useState(null);
  const [business, setBusiness] = useState(null);
  const [server, setServer] = useState(defaultServer);
  const [editingServer, setEditingServer] = useState(false);
  const [settings, setSettings] = useState(false);
  const [menu, setMenu] = useState(null);
  const [pickerAccount, setPickerAccount] = useState(false);
  const [forcePicker, setForcePicker] = useState(false);
  const [showDiagnostics, setShowDiagnostics] = useState(false);
  const choosing = useRef(false);
  const credentials = useRef({ server, token });
  const signingOut = useRef(Promise.resolve());
  credentials.current = { server, token };
  const menuAction = useRef(null);
  const blurTarget = useRef(null);
  const reduced = useReduceMotion();
  const [notice, setNotice] = useState(null);
  const developmentBuild = (typeof __DEV__ !== 'undefined' && __DEV__)
    || process.env.EXPO_PUBLIC_BARBER_RELEASE?.startsWith('android-test-');
  const activeTheme = theme ?? (system === 'dark' ? 'dark' : 'light');
  const colors = palettes[activeTheme];

  const signOut = useCallback(async () => {
    const current = credentials.current;
    credentials.current = { server: current.server, token: null };
    setToken(null);
    setBusiness(null);
    setForcePicker(false);
    setPickerAccount(false);
    setMenu(null);
    menuAction.current = null;
    signingOut.current = signingOut.current.then(async () => {
      await SecureStore.deleteItemAsync(sessionKey).catch(setError);
      await unregisterPush(current.server, current.token);
      await resetPushRegistration();
    });
    await signingOut.current;
  }, []);

  const restore = useCallback(async (checkPreviousLaunch = false) => {
    setBooting(true);
    setError(null);
    try {
      if (checkPreviousLaunch) {
        const events = await getDiagnostics();
        const lastSelection = events.map(entry => entry.code).lastIndexOf('business_selected');
        const afterSelection = events.slice(lastSelection + 1);
        if (lastSelection >= 0 && !afterSelection.some(entry => ['summary_ready', 'app_started'].includes(entry.code))) {
          setForcePicker(true);
        }
        recordDiagnostic('app_started');
      }
      const [stored, preference, savedServer] = await Promise.all([
        SecureStore.getItemAsync(sessionKey), SecureStore.getItemAsync(themeKey), SecureStore.getItemAsync(serverKey),
      ]);
      if (preference === 'light' || preference === 'dark') setTheme(preference);
      const configured = savedServer ?? defaultServer;
      setServer(configured);
      if (stored && configured) {
        const connection = new AbortController();
        const timeout = setTimeout(() => connection.abort(), 5000);
        try {
          await request('/auth/me', { token: stored, server: configured, signal: connection.signal });
          setToken(stored);
        } catch (failure) {
          if (connection.signal.aborted || failure.network || [502, 503, 504].includes(failure.status)) {
            recordDiagnostic('network_failed');
            throw Object.assign(new Error('İnternet bağlantınızı veya sunucu adresini kontrol edip tekrar deneyin.'), { network: true });
          }
          if (failure.status !== 401) throw failure;
          await signOut();
          setNotice('Oturumunuz sona erdi. Tekrar giriş yapın.');
        } finally {
          clearTimeout(timeout);
        }
      }
    } catch (failure) {
      setError(failure);
    } finally {
      setBooting(false);
    }
  }, [signOut]);

  useEffect(() => {
    restore(true);
    const errors = globalThis.ErrorUtils;
    const previous = errors?.getGlobalHandler?.();
    if (!previous || !errors.setGlobalHandler) return;
    const handler = (failure, fatal) => {
      if (fatal) recordDiagnostic('fatal_js_error', { error: failure });
      previous(failure, fatal);
    };
    errors.setGlobalHandler(handler);
    return () => {
      if (errors.getGlobalHandler() === handler) errors.setGlobalHandler(previous);
    };
  }, [restore]);

  const api = useCallback((path, options) => request(path, {
    ...options, token, server, diagnose: recordDiagnostic,
    expired: () => {
      setNotice('Oturumunuz sona erdi. Tekrar giriş yapın.');
      signOut();
    },
  }), [token, server, signOut]);

  async function signIn(nextToken) {
    await signingOut.current;
    await resetPushRegistration();
    await SecureStore.setItemAsync(sessionKey, nextToken);
    setNotice(null);
    setForcePicker(false);
    setToken(nextToken);
  }

  async function changeTheme() {
    const next = activeTheme === 'light' ? 'dark' : 'light';
    setTheme(next);
    await SecureStore.setItemAsync(themeKey, next).catch(setError);
  }

  async function saveServer(nextServer) {
    if (nextServer !== server) {
      await signOut();
      await SecureStore.setItemAsync(serverKey, nextServer);
      setServer(nextServer);
      setNotice(null);
    }
    const retry = nextServer === server && error?.network;
    setError(null);
    setEditingServer(false);
    if (retry) await restore();
  }

  const chooseBusiness = useCallback(async nextBusiness => {
    if (choosing.current) return;
    choosing.current = true;
    try {
      await recordDiagnostic('business_selected');
      setBusiness(nextBusiness);
      setForcePicker(false);
    } finally {
      choosing.current = false;
    }
  }, []);

  const [memberships, setMemberships] = useState(null);
  useEffect(() => {
    if (!token) return;
    const controller = new AbortController();
    api('/businesses', { signal: controller.signal }).then(items => {
      if (!controller.signal.aborted) setMemberships({ token, items });
    }).catch(() => {});
    return () => controller.abort();
  }, [api, token]);
  const activeMember = Boolean(business || (memberships?.token === token && memberships.items.length));
  const localSessions = usePushRegistration({ api, server, activeMember, sessionToken: token });
  useLocalSessions(api, business?.business_id, localSessions);
  const [pushAlert, consumePushAlert] = usePushAlert(api, token, chooseBusiness);

  function openDiagnostics() {
    setShowDiagnostics(true);
  }

  function changeBusiness() {
    setForcePicker(true);
    setBusiness(null);
  }

  function recoverToDiagnostics() {
    changeBusiness();
    openDiagnostics();
  }

  function closeOverlay() {
    if (menu) setMenu(null);
    else if (showDiagnostics) setShowDiagnostics(false);
    else if (editingServer) setEditingServer(false);
    else if (settings) setSettings(false);
    else setPickerAccount(false);
  }

  const serverButton = <Button title="Sunucu adresi" onPress={() => setEditingServer(true)} />;
  const themeLabel = activeTheme === 'light' ? 'Koyu tema' : 'Açık tema';
  const themeButton = <IconButton icon={activeTheme === 'light' ? 'moon' : 'sun'} label={themeLabel} onPress={changeTheme} />;
  const account = <Account business={business} signOut={signOut} />;
  const sheet = showDiagnostics ? 'diagnostics' : editingServer ? 'server' : settings ? 'settings' : pickerAccount ? 'account' : null;
  const overlayVisible = Boolean(menu || sheet);

  return <SafeAreaProvider>
    <Theme.Provider value={colors}>
      <Api.Provider value={api}>
        <ConfirmationProvider>
        <BlurTargetView ref={blurTarget} style={{ flex: 1 }} accessibilityElementsHidden={overlayVisible}
          importantForAccessibility={overlayVisible ? 'no-hide-descendants' : 'auto'}>
          <SafeAreaView edges={business && token && !booting && !error ? ['left', 'right'] : undefined}
            style={{ flex: 1, backgroundColor: colors.background }}>
            <StatusBar barStyle={activeTheme === 'dark' ? 'light-content' : 'dark-content'} />
            {booting ? <Screen><Loading /></Screen>
              : error ? <Screen>
                {error.network && <ScreenHeader title="Sunucuya bağlanılamadı" />}
                <Feedback error={error} />
                <Button primary title="Tekrar dene" onPress={() => restore()} />
                {error.network && serverButton}
                <Button title="Ayarlar" onPress={() => setSettings(true)} />
              </Screen>
              : !token ? <SignIn signIn={signIn} themeButton={themeButton} serverButton={developmentBuild ? serverButton : null} notice={notice} reduced={reduced} />
              : !business ? <>
                <WorkspaceBar title="İşletmeler" onMenu={() => setMenu({ title: 'Berber Yönetimi', items: [
                  { title: 'Hesap', icon: 'person-outline', onPress: () => setPickerAccount(true) },
                  { title: 'Ayarlar', icon: 'settings-outline', onPress: () => setSettings(true) },
                ] })} />
                <BusinessPicker choose={chooseBusiness} autoSelect={!forcePicker && !overlayVisible && !menuAction.current} />
              </>
              : <ScreenBoundary key={business.business_id} onDiagnostics={recoverToDiagnostics} onRecover={changeBusiness}>
                <Workspace business={business} changeBusiness={changeBusiness} signOut={signOut} openSettings={() => setSettings(true)}
                  openMenu={setMenu} pushAlert={pushAlert} consumePushAlert={consumePushAlert} reduced={reduced} dark={activeTheme === 'dark'} />
              </ScreenBoundary>}
          </SafeAreaView>
        </BlurTargetView>
        <GlassOverlay visible={overlayVisible} drawer={Boolean(menu)} sheetSize={sheet === 'settings' || sheet === 'server' ? 0.6 : undefined}
          close={closeOverlay} target={blurTarget} reduced={reduced}
          onClosed={() => {
            const action = menuAction.current;
            menuAction.current = null;
            action?.();
          }}>
          {menu ? <DrawerMenu title={menu.title} role={menu.role} close={closeOverlay}
            items={menu.items.map(item => ({ ...item, onPress: () => {
              menuAction.current = item.onPress;
              setMenu(null);
            } }))} />
            : <SoftEntrance key={sheet} reduced={reduced} style={{ flex: 1 }}>
              {sheet === 'diagnostics' ? <DiagnosticsScreen close={closeOverlay} />
                : sheet === 'server' ? <ServerSettings current={server} save={saveServer} close={closeOverlay} />
                : sheet === 'settings' ? <Screen>
                    <ScreenHeader title="Ayarlar" onBack={closeOverlay} />
                    <Section title="Görünüm">
                      <NavigationRow title={themeLabel} icon={activeTheme === 'dark' ? 'sunny-outline' : 'moon-outline'} onPress={changeTheme} />
                    </Section>
                    <Section title="Bağlantı">
                      <NavigationRow title="Sunucu adresi" icon="server-outline" onPress={() => setEditingServer(true)}>
                        <Label muted size={13}>{server || 'Ayarlanmadı'}</Label>
                      </NavigationRow>
                      <NavigationRow title="Tanılama" icon="pulse-outline" onPress={openDiagnostics} />
                    </Section>
                  </Screen>
                  : sheet === 'account' ? <Screen><ScreenHeader title="Hesap" onBack={closeOverlay} />{account}</Screen> : null}
            </SoftEntrance>}
        </GlassOverlay>
        </ConfirmationProvider>
      </Api.Provider>
    </Theme.Provider>
  </SafeAreaProvider>;
}

function ServerSettings({ current, save, close }) {
  const [address, setAddress] = useState(current ?? '');
  const action = useAction();
  return <Screen>
    <ScreenHeader title="Sunucu adresi" onBack={action.busy ? null : close} />
    <Field label="Go API adresi" placeholder="http://192.168.1.42:8080" keyboardType="url"
      autoCapitalize="none" autoCorrect={false} value={address} onChangeText={setAddress} />
    <Feedback error={action.error} />
    <Row>
      <Button title="Kaydet" primary disabled={!address.trim() || action.busy} onPress={() => action.run(async () => {
        const server = normalizeServer(address);
        const connection = new AbortController();
        const timeout = setTimeout(() => connection.abort(), 5000);
        try {
          const health = await request('/health', { server, signal: connection.signal });
          if (health?.status !== 'ok' || health?.database !== 'ok') throw new Error('Go API sağlık kontrolü başarısız oldu.');
        } catch (error) {
          if (connection.signal.aborted) throw new Error('Sunucu yanıt vermedi. IP adresini ve Wi-Fi bağlantısını kontrol edin.');
          throw error;
        } finally {
          clearTimeout(timeout);
        }
        await save(server);
      })} />
    </Row>
  </Screen>;
}
