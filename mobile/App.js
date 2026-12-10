import React, { useCallback, useEffect, useRef, useState } from 'react';
import { StatusBar, View, useColorScheme } from 'react-native';
import { SafeAreaProvider, SafeAreaView } from 'react-native-safe-area-context';
import * as SecureStore from 'expo-secure-store';
import { defaultServer, normalizeServer, request } from './src/api';
import { Api, Button, Feedback, Field, Loading, Row, Screen, TabBar, Theme, Title, palettes, useAction } from './src/ui';
import { Account, BusinessPicker, SignIn } from './src/account';
import { Customers, Visits, VisitForm, Sessions } from './src/visits';
import { Dashboard, Reports } from './src/reports';
import { Management } from './src/management';
import { DiagnosticsScreen, ScreenBoundary } from './src/diagnostic-screen';
import { recordDiagnostic } from './src/diagnostics';

const sessionKey = 'barber-session-v1';
const themeKey = 'barber-theme';
const serverKey = 'barber-server';

export default function App() {
  const system = useColorScheme();
  const [theme, setTheme] = useState(null);
  const [token, setToken] = useState(null);
  const [booting, setBooting] = useState(true);
  const [error, setError] = useState(null);
  const [business, setBusiness] = useState(null);
  const [server, setServer] = useState(defaultServer);
  const [editingServer, setEditingServer] = useState(false);
  const [showDiagnostics, setShowDiagnostics] = useState(false);
  const choosing = useRef(false);
  const [notice, setNotice] = useState(null);
  const activeTheme = theme ?? (system === 'dark' ? 'dark' : 'light');
  const colors = palettes[activeTheme];

  const signOut = useCallback(async () => {
    setToken(null);
    setBusiness(null);
    await SecureStore.deleteItemAsync(sessionKey).catch(setError);
  }, []);

  const restore = useCallback(async () => {
    setBooting(true);
    setError(null);
    try {
      const [stored, preference, savedServer] = await Promise.all([
        SecureStore.getItemAsync(sessionKey), SecureStore.getItemAsync(themeKey), SecureStore.getItemAsync(serverKey),
      ]);
      if (preference === 'light' || preference === 'dark') setTheme(preference);
      const configured = savedServer ?? defaultServer;
      setServer(configured);
      if (stored && configured) {
        try {
          await request('/auth/me', { token: stored, server: configured });
          setToken(stored);
        } catch (failure) {
          if (failure.status !== 401) throw failure;
          await signOut();
          setNotice('Oturumunuz sona erdi. Tekrar giriş yapın.');
        }
      }
    } catch (failure) {
      setError(failure);
    } finally {
      setBooting(false);
    }
  }, [signOut]);

  useEffect(() => {
    recordDiagnostic('app_started');
    restore();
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
    await SecureStore.setItemAsync(sessionKey, nextToken);
    setNotice(null);
    setToken(nextToken);
  }

  async function changeTheme() {
    const next = activeTheme === 'light' ? 'dark' : 'light';
    setTheme(next);
    await SecureStore.setItemAsync(themeKey, next).catch(setError);
  }

  async function saveServer(nextServer) {
    if (nextServer !== server) {
      await SecureStore.deleteItemAsync(sessionKey);
      setToken(null);
      setBusiness(null);
      await SecureStore.setItemAsync(serverKey, nextServer);
      setServer(nextServer);
      setNotice(null);
    }
    setError(null);
    setEditingServer(false);
  }

  async function chooseBusiness(nextBusiness) {
    if (choosing.current) return;
    choosing.current = true;
    try {
      await recordDiagnostic('business_selected');
      setBusiness(nextBusiness);
    } finally {
      choosing.current = false;
    }
  }

  function openDiagnostics() {
    setShowDiagnostics(true);
  }

  function recoverToDiagnostics() {
    setBusiness(null);
    openDiagnostics();
  }

  const diagnosticsButton = <Button title="Tanılama" onPress={openDiagnostics} />;
  const serverButton = <Button title="Sunucu adresi" onPress={() => setEditingServer(true)} />;
  const themeButton = <Button title={activeTheme === 'light' ? 'Koyu tema' : 'Açık tema'} onPress={changeTheme} />;
  const account = <Account themeButton={themeButton} serverButton={serverButton} diagnosticsButton={business ? diagnosticsButton : undefined} signOut={signOut} />;

  return <SafeAreaProvider>
    <Theme.Provider value={colors}>
      <Api.Provider value={api}>
        <SafeAreaView style={{ flex: 1, backgroundColor: colors.background }}>
          <StatusBar barStyle={activeTheme === 'dark' ? 'light-content' : 'dark-content'} />
          {showDiagnostics ? <DiagnosticsScreen close={() => setShowDiagnostics(false)} />
            : booting ? <Screen><Loading /></Screen>
            : editingServer || !server ? <ServerSettings current={server} save={saveServer} close={server ? () => setEditingServer(false) : undefined} />
            : error ? <Screen><Feedback error={error} /><Button title="Tekrar dene" onPress={restore} />{serverButton}{diagnosticsButton}</Screen>
            : !token ? <SignIn signIn={signIn} themeButton={themeButton} serverButton={serverButton} diagnosticsButton={diagnosticsButton} notice={notice} />
            : !business ? <BusinessPicker choose={chooseBusiness} account={account} diagnostics={diagnosticsButton} />
            : <ScreenBoundary key={business.business_id} onDiagnostics={recoverToDiagnostics} onRecover={() => setBusiness(null)}>
              <Workspace business={business} changeBusiness={() => setBusiness(null)} account={account} />
            </ScreenBoundary>}
        </SafeAreaView>
      </Api.Provider>
    </Theme.Provider>
  </SafeAreaProvider>;
}

function ServerSettings({ current, save, close }) {
  const [address, setAddress] = useState(current ?? '');
  const action = useAction();
  return <Screen>
    <Title>Sunucu adresi</Title>
    <Field label="Go API adresi" placeholder="http://192.168.1.42:8080" keyboardType="url"
      autoCapitalize="none" autoCorrect={false} value={address} onChangeText={setAddress} />
    <Feedback error={action.error} />
    <Row>
      {close && <Button title="Vazgeç" disabled={action.busy} onPress={close} />}
      <Button title="Kaydet" primary disabled={!address.trim() || action.busy} onPress={() => action.run(async () => {
        const server = normalizeServer(address);
        const signal = AbortSignal.timeout(5000);
        const health = await request('/health', { server, signal }).catch(error => {
          if (signal.aborted) throw new Error('Sunucu yanıt vermedi. IP adresini ve Wi-Fi bağlantısını kontrol edin.');
          throw error;
        });
        if (health?.status !== 'ok' || health?.database !== 'ok') throw new Error('Go API sağlık kontrolü başarısız oldu.');
        await save(server);
      })} />
    </Row>
  </Screen>;
}

const tabs = [
  ['home', 'Özet'], ['visits', 'Ziyaretler'], ['customers', 'Müşteriler'], ['manage', 'Yönetim'],
];

function Workspace({ business, changeBusiness, account }) {
  const [route, setRoute] = useState({ name: 'home' });
  useEffect(() => { recordDiagnostic('workspace_ready'); }, []);
  const prefix = '/businesses/' + business.business_id;
  const owner = business.role === 'owner';
  function go(name, details = {}) {
    setRoute({ name, ...details });
  }
  const props = { prefix, owner, go };
  let screen;
  switch (route.name) {
    case 'visits': screen = <Visits {...props} message={route.message} />; break;
    case 'customers': screen = <Customers {...props} customer={route.customer} />; break;
    case 'form':
      screen = <VisitForm {...props} {...route} done={message => setRoute(current => current === route ? { name: 'visits', message } : current)} />;
      break;
    case 'sessions': screen = <Sessions {...props} conflict={route.conflict} />; break;
    case 'reports': screen = <Reports {...props} />; break;
    case 'manage':
      screen = <Management {...props} business={business} changeBusiness={changeBusiness} account={account} />;
      break;
    default: screen = <Dashboard {...props} business={business} />;
  }
  return <View style={{ flex: 1 }}>
    <View style={{ flex: 1 }} key={route.name}>{screen}</View>
    <TabBar tabs={tabs} selected={route.name === 'form' ? 'visits'
      : ['reports', 'sessions'].includes(route.name) ? 'home' : route.name} onSelect={go} />
  </View>;
}
