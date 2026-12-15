import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Modal, Pressable, ScrollView, StatusBar, StyleSheet, View, useColorScheme } from 'react-native';
import { SafeAreaProvider, SafeAreaView } from 'react-native-safe-area-context';
import * as SecureStore from 'expo-secure-store';
import { defaultServer, normalizeServer, request } from './src/api';
import { Api, Button, Feedback, Field, IconButton, Label, Loading, Row, Screen, ScreenHeader, TabBar, Theme, palettes, useAction } from './src/ui';
import { Account, BusinessPicker, SignIn } from './src/account';
import { CustomerForm, Customers, Visits, VisitForm, Sessions } from './src/visits';
import { Dashboard, Reports } from './src/reports';
import { Management } from './src/management';
import { DiagnosticsScreen, ScreenBoundary } from './src/diagnostic-screen';
import { ActiveScreen, BackProvider, useBack, useBackAction } from './src/navigation';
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
  const [pickerMenu, setPickerMenu] = useState(false);
  const [pickerAccount, setPickerAccount] = useState(false);
  const [forcePicker, setForcePicker] = useState(false);
  const [showDiagnostics, setShowDiagnostics] = useState(false);
  const choosing = useRef(false);
  const [notice, setNotice] = useState(null);
  const developmentBuild = (typeof __DEV__ !== 'undefined' && __DEV__)
    || process.env.EXPO_PUBLIC_BARBER_RELEASE?.startsWith('android-test-');
  const activeTheme = theme ?? (system === 'dark' ? 'dark' : 'light');
  const colors = palettes[activeTheme];

  const signOut = useCallback(async () => {
    setToken(null);
    setBusiness(null);
    setForcePicker(false);
    setPickerAccount(false);
    await SecureStore.deleteItemAsync(sessionKey).catch(setError);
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
      await SecureStore.deleteItemAsync(sessionKey);
      setToken(null);
      setBusiness(null);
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
    if (showDiagnostics) setShowDiagnostics(false);
    else if (editingServer) setEditingServer(false);
    else if (pickerAccount) setPickerAccount(false);
    else setSettings(false);
  }

  const diagnosticsButton = <Button title="Tanılama" onPress={openDiagnostics} />;
  const serverButton = <Button title="Sunucu adresi" onPress={() => setEditingServer(true)} />;
  const themeLabel = activeTheme === 'light' ? 'Koyu tema' : 'Açık tema';
  const themeButton = <IconButton icon={activeTheme === 'light' ? 'moon' : 'sun'} label={themeLabel} onPress={changeTheme} />;
  const account = <Account business={business} signOut={signOut} />;

  return <SafeAreaProvider>
    <Theme.Provider value={colors}>
      <Api.Provider value={api}>
        <SafeAreaView style={{ flex: 1, backgroundColor: colors.background }}>
          <StatusBar barStyle={activeTheme === 'dark' ? 'light-content' : 'dark-content'} />
          {booting ? <Screen><Loading /></Screen>
            : error ? <Screen>
              {error.network && <ScreenHeader title="Sunucuya bağlanılamadı" />}
              <Feedback error={error} />
              <Button primary title="Tekrar dene" onPress={() => restore()} />
              {error.network && serverButton}
              <Button title="Ayarlar" onPress={() => setSettings(true)} />
            </Screen>
            : !token ? <SignIn signIn={signIn} themeButton={themeButton} serverButton={developmentBuild ? serverButton : null} notice={notice} />
            : !business ? <>
              <View style={layout.header}><Button title="☰" accessibilityLabel="Menüyü aç" onPress={() => setPickerMenu(true)} /></View>
              <BusinessPicker choose={chooseBusiness} autoSelect={!forcePicker && !pickerAccount && !settings && !pickerMenu} />
              <Drawer visible={pickerMenu} close={() => setPickerMenu(false)} items={[
                ['Ayarlar', () => setSettings(true)], ['Hesap', () => setPickerAccount(true)],
              ]} />
            </>
            : <ScreenBoundary key={business.business_id} onDiagnostics={recoverToDiagnostics} onRecover={changeBusiness}>
              <Workspace business={business} changeBusiness={changeBusiness} signOut={signOut} openSettings={() => setSettings(true)} />
            </ScreenBoundary>}
          <Modal visible={settings || showDiagnostics || editingServer || pickerAccount} animationType="slide"
            onRequestClose={closeOverlay}>
            <SafeAreaView style={{ flex: 1, backgroundColor: colors.background }}>
              {showDiagnostics ? <DiagnosticsScreen close={closeOverlay} />
                : editingServer ? <ServerSettings current={server} save={saveServer} close={closeOverlay} />
                : pickerAccount ? <Screen><ScreenHeader title="Hesap" onBack={closeOverlay} />{account}</Screen>
                : settings ? <Screen>
                  <ScreenHeader title="Ayarlar" onBack={closeOverlay} />
                  <Button title={themeLabel} onPress={changeTheme} />
                  {serverButton}
                  {diagnosticsButton}
                </Screen> : null}
            </SafeAreaView>
          </Modal>
        </SafeAreaView>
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

function Drawer({ visible, close, items }) {
  const palette = React.useContext(Theme);
  return <Modal visible={visible} transparent animationType="fade" onRequestClose={close}>
    <View style={layout.overlay}>
      <SafeAreaView style={[layout.drawer, { backgroundColor: palette.surface }]}>
        <View style={layout.drawerHeader}>
          <Label size={17} bold>Menü</Label>
          <Pressable accessibilityRole="button" accessibilityLabel="Menüyü kapat" onPress={close} style={layout.drawerClose}>
            <Label size={25}>×</Label>
          </Pressable>
        </View>
        <ScrollView keyboardShouldPersistTaps="handled">
          {items.map(([label, action]) => <Pressable key={label} accessibilityRole="button" onPress={() => {
            close();
            action();
          }} style={({ pressed }) => [layout.drawerItem, {
            borderTopColor: palette.border, backgroundColor: pressed ? palette.accentSurface : palette.surface,
          }]}>
            <Label>{label}</Label>
          </Pressable>)}
        </ScrollView>
      </SafeAreaView>
      <Pressable style={{ flex: 1 }} accessible={false} onPress={close} />
    </View>
  </Modal>;
}

const layout = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'center', paddingHorizontal: 14, gap: 12 },
  overlay: { flex: 1, flexDirection: 'row', backgroundColor: 'rgba(0,0,0,0.5)' },
  drawer: { width: '64%', maxWidth: 264 },
  drawerHeader: { minHeight: 56, paddingLeft: 18, paddingRight: 8, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  drawerClose: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center' },
  drawerItem: { minHeight: 49, paddingHorizontal: 18, paddingVertical: 12, borderTopWidth: StyleSheet.hairlineWidth, justifyContent: 'center' },
});

function Workspace({ business, changeBusiness, signOut, openSettings }) {
  const [history, setHistory] = useState([{ name: 'home', id: 0 }]);
  const nextId = useRef(1);
  const [menu, setMenu] = useState(false);
  const back = useBack();
  useEffect(() => { recordDiagnostic('workspace_ready'); }, []);
  const prefix = '/businesses/' + business.business_id;
  const owner = business.role === 'owner';
  const route = history[history.length - 1];
  const tabs = [
    ['home', owner ? 'İstatistik' : 'Özet'], ['visits', 'Ziyaretler'], ['customers', 'Müşteriler'],
  ];

  useBackAction(() => setHistory(current => current.length > 1 ? current.slice(0, -1) : current), history.length > 1);

  function go(name, details = {}) {
    const entry = { name, ...details, id: nextId.current++ };
    setHistory(current => [...current, entry]);
  }

  function selectTab(name) {
    if (route.name === name && !route.customerID) return;
    const entry = { name, id: nextId.current++ };
    setHistory(([home]) => name === 'home' ? [home] : [home, entry]);
  }

  function complete(entry, message) {
    const id = nextId.current++;
    setHistory(current => {
      if (current[current.length - 1]?.id !== entry.id) return current;
      const parent = current[current.length - 2];
      if (!parent) return current;
      return [...current.slice(0, -2), { ...parent, id, message, conflict: message == null }];
    });
  }

  function render(entry) {
    const props = { prefix, owner, go };
    switch (entry.name) {
      case 'visits': return <Visits {...props} message={entry.message} />;
      case 'customers': return <Customers {...props} customerID={entry.customerID} message={entry.message} />;
      case 'customer-form': return <CustomerForm {...props} done={message => complete(entry, message)} />;
      case 'form': return <VisitForm {...props} {...entry} done={message => complete(entry, message)} />;
      case 'sessions': return <Sessions {...props} conflict={entry.conflict} message={entry.message} />;
      case 'reports': return <Reports {...props} />;
      case 'services':
      case 'team':
      case 'account':
        return <Management {...props} section={entry.name} business={business} changeBusiness={changeBusiness} signOut={signOut} />;
      default: return owner ? <Reports {...props} root /> : <Dashboard {...props} business={business} message={entry.message} />;
    }
  }

  const selectedTab = [...history].reverse().find(entry =>
    ['home', 'visits', 'customers'].includes(entry.name))?.name;
  return <View style={{ flex: 1 }}>
    <View style={layout.header}>
      {history.length > 1 && <IconButton icon="back" label="Geri" onPress={back} />}
      <Button title="☰" accessibilityLabel="Menüyü aç" onPress={() => setMenu(true)} />
      <Label muted numberOfLines={1} style={{ flex: 1 }}>{business.name}</Label>
    </View>
    {history.map(entry => <ActiveScreen.Provider key={entry.id} value={entry === route}>
      <View style={{ flex: 1, display: entry === route ? 'flex' : 'none' }}>
        {render(entry)}
      </View>
    </ActiveScreen.Provider>)}
    <TabBar tabs={tabs} selected={selectedTab} onSelect={selectTab} />
    <Drawer visible={menu} close={() => setMenu(false)} items={[
      ['Ayarlar', openSettings], ['Hesap', () => go('account')], ['İşletme değiştir', changeBusiness],
      ['Hizmetler', () => go('services')], ['Bekleyen oturumlar', () => go('sessions')],
      ...(owner ? [['Çalışanlar', () => go('team')]]
        : [['İstatistiklerim', () => go('reports')]]),
    ]} />
  </View>;
}
