import { CameraAlerts, ChairProvider } from './live-chairs';
import { EmployeeFaces } from './employee-face';
import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Ionicons from '@expo/vector-icons/Ionicons';
import { SafeAreaView, useSafeAreaInsets } from 'react-native-safe-area-context';
import { CommonActions, DarkTheme, DefaultTheme, NavigationContainer, StackActions, useNavigationContainerRef, getFocusedRouteNameFromRoute } from '@react-navigation/native';
import { createBottomTabNavigator } from '@react-navigation/bottom-tabs';
import { createNativeStackNavigator } from '@react-navigation/native-stack';
import { Label, Theme, useLoad } from './ui';
import { validDay, weekStart } from './api';
import { useRefreshOnForeground } from './navigation';
import { WorkspaceBar } from './chrome';
import { radius } from './theme';
import { CustomerEdit, CustomerForm, Customers, Sessions, VisitForm, Visits } from './visits';
import { Dashboard } from './dashboard';
import { Reports } from './reporting';
import { AlertBell, Inbox, WeeklyReport, inboxCount } from './alerts';
import { Management, ServiceEdit } from './management';
import { recordDiagnostic } from './diagnostics';

const Tabs = createBottomTabNavigator();
const Stack = createNativeStackNavigator();
const BusinessWorkspace = createContext(null);

const tabs = [
  ['home', 'Özet', 'home-outline'],
  ['visits', 'Ziyaretler', 'calendar-outline'],
  ['customers', 'Müşteriler', 'people-outline'],
  ['reports', 'Raporlar', 'bar-chart-outline'],
  ['management', 'Yönetim', 'settings-outline'],
];

const detailRoutes = ['visits-list', 'customers-list', 'customer-detail', 'customer-edit', 'customer-form', 'form', 'sessions', 'alerts', 'weekly-report', 'services', 'service-edit', 'team', 'cameras', 'account', 'employee-face'];

export function Workspace({ business, changeBusiness, signOut, openSettings, openMenu, pushAlert, consumePushAlert, reduced, dark }) {
  const palette = useContext(Theme);
  const { bottom } = useSafeAreaInsets();
  const theme = dark ? DarkTheme : DefaultTheme;
  const notificationNavigation = useNavigationContainerRef();
  const openedAlert = useRef(null);
  const openPushAlert = useCallback(() => {
    if (!notificationNavigation.isReady() || !pushAlert || openedAlert.current === pushAlert ||
        pushAlert.businessId !== business.business_id || (!pushAlert.sessionID && business.role !== 'owner')) return;
    openedAlert.current = pushAlert;
    notificationNavigation.navigate('home', pushAlert.sessionID
      ? { screen: 'sessions', params: { notifiedSessionID: pushAlert.sessionID, notification: Date.now() }, initial: false }
      : { screen: 'weekly-report', params: { weekStart: pushAlert.weekStart, notified: true }, initial: false });
    consumePushAlert(pushAlert);
  }, [notificationNavigation, pushAlert, business.business_id, business.role, consumePushAlert]);
  useEffect(() => { openPushAlert(); }, [openPushAlert]);
  const [dataVersion, setDataVersion] = useState(0);
  const refreshWorkspace = useCallback(() => setDataVersion(version => version + 1), []);
  const owner = business.role === 'owner';
  const prefix = '/businesses/' + business.business_id;
  const enrollmentJobs = useMemo(() => new Map(), [prefix]);
  const alerts = useLoad(owner ? prefix + '/alerts' : null, dataVersion);
  const faceStatus = useLoad(prefix + '/employees/me/face-status', dataVersion);
  useRefreshOnForeground(alerts, faceStatus);
  const workspace = {
    business, changeBusiness, signOut, openSettings, openMenu, reduced, dataVersion, refreshWorkspace, prefix, owner, alerts, faceStatus, enrollmentJobs,
  };

  useEffect(() => { recordDiagnostic('workspace_ready'); }, []);
  return <BusinessWorkspace.Provider value={workspace}>
    <ChairProvider key={prefix} prefix={prefix} dataVersion={dataVersion}>
      <NavigationContainer ref={notificationNavigation} onReady={openPushAlert} theme={{
        ...theme, colors: { ...theme.colors, background: palette.background, card: palette.surface,
          primary: palette.accentText, text: palette.text, border: palette.border },
      }}>
        <Tabs.Navigator id="WorkspaceTabs" initialRouteName="home" backBehavior="initialRoute"
          screenOptions={({ route }) => ({
            headerShown: false,
            animation: 'fade',
            transitionSpec: reduced ? { animation: 'timing', config: { duration: 0 } } : undefined,
            tabBarLabelPosition: 'below-icon',
            tabBarLabelStyle: styles.tabLabel,
            tabBarActiveTintColor: palette.accentText,
            tabBarInactiveTintColor: palette.muted,
            tabBarHideOnKeyboard: true,
            tabBarStyle: (getFocusedRouteNameFromRoute(route) ?? 'Root') === 'Root'
              ? { backgroundColor: palette.surface, borderTopColor: palette.border, elevation: 0, height: 61 + bottom, paddingTop: 3 } : styles.hidden,
          })}>
          {tabs.map(([name, title, icon]) => <Tabs.Screen key={name} name={name} component={WorkspaceStack}
            options={{ title, tabBarIcon: ({ focused, color }) => <View style={[styles.tabIcon, focused && { backgroundColor: palette.accentSurface }]}>
              <Ionicons name={icon} color={color} size={20} />
            </View> }} />)}
        </Tabs.Navigator>
      </NavigationContainer>
    </ChairProvider>
  </BusinessWorkspace.Provider>;
}

function WorkspaceStack({ route }) {
  const { business, reduced } = useContext(BusinessWorkspace);
  const palette = useContext(Theme);
  return <Stack.Navigator screenOptions={({ route }) => ({
    title: business.name, headerBackButtonDisplayMode: 'minimal', headerShadowVisible: false,
    headerStyle: { backgroundColor: palette.surface }, headerTintColor: palette.text,
    contentStyle: { backgroundColor: palette.background },
    animation: reduced ? 'none' : ['form', 'customer-form', 'customer-edit', 'service-edit'].includes(route.name) ? 'fade_from_bottom' : 'default',
    animationDuration: 250,
  })}>
    <Stack.Screen name="Root" component={WorkspaceRoot} initialParams={{ tab: route.name }} options={{ headerShown: false }} />
    {detailRoutes.map(name => <Stack.Screen key={name} name={name} component={WorkspaceScreen} />)}
  </Stack.Navigator>;
}

function WorkspaceRoot(props) {
  const { offline, unmatched } = useContext(CameraAlerts);
  const { business, owner, openMenu, openSettings, changeBusiness, alerts, faceStatus } = useContext(BusinessWorkspace);
  const palette = useContext(Theme);
  const active = props.route.params.tab;
  function showMenu() {
    const tabNavigation = props.navigation.getParent('WorkspaceTabs');
    openMenu({
      title: business.name,
      role: owner ? 'İşletme sahibi' : 'Çalışan',
      items: [
        ...tabs.map(([name, title, icon]) => ({ title, icon, selected: active === name, onPress: () => tabNavigation.navigate(name) })),
        { title: 'Ayarlar', icon: 'options-outline', onPress: openSettings },
        { title: 'İşletme değiştir', icon: 'swap-horizontal-outline', onPress: changeBusiness },
      ],
    });
  }
  return <SafeAreaView edges={['top']} style={[styles.scene, { backgroundColor: palette.surface }]}>
    <WorkspaceBar title={tabs.find(([name]) => name === active)?.[1]} onMenu={showMenu}
      action={<AlertBell count={offline.length + Number(unmatched > 0) + inboxCount(owner, alerts.data, faceStatus.data)} onPress={() => {
        if (owner) alerts.refresh();
        faceStatus.refresh();
        props.navigation.push('alerts');
      }} />} />
    <View style={[styles.scene, { backgroundColor: palette.background }]}><WorkspaceScreen {...props} /></View>
  </SafeAreaView>;
}

function WorkspaceScreen({ route, navigation }) {
  const workspace = useContext(BusinessWorkspace);
  const params = route.params ?? {};
  const page = route.name === 'Root' ? params.tab : route.name;
  const { notice } = params;
  useEffect(() => {
    if (!notice?.transient) return;
    const clear = () => navigation.setParams({ notice: undefined });
    const timeout = setTimeout(clear, 5000);
    const unsubscribe = navigation.addListener('blur', clear);
    return () => {
      clearTimeout(timeout);
      unsubscribe();
    };
  }, [navigation, notice]);

  function go(target, details = {}) {
    if (target === 'reports' || target === 'visits-tab') {
      const tabs = navigation.getParent('WorkspaceTabs');
      if (target === 'visits-tab') tabs.navigate('visits', { screen: 'Root', pop: true });
      else tabs.navigate('reports');
      return;
    }
    const destination = target === 'customers' ? (details.customerID ? 'customer-detail' : 'customers-list')
      : target === 'visits' ? 'visits-list' : target;
    navigation.push(destination, details);
  }

  function complete(message, { customerID, returnToCustomers = false, transient = false } = {}) {
    const state = navigation.getState();
    const parent = state.routes[state.index - 1];
    if (!parent || !navigation.isFocused()) return;
    const notice = { message, conflict: message == null, revision: route.key, transient };
    const fromSessions = params.session && parent.name === 'sessions';
    if (message || fromSessions || page === 'customer-edit' || page === 'service-edit') workspace.refreshWorkspace();
    if (page === 'customer-form' && customerID) {
      navigation.replace('customer-detail', { customerID, notice });
      return;
    }
    const root = state.routes[0];
    if (message && fromSessions && root.params?.tab === 'home') {
      navigation.dispatch({ ...StackActions.popTo(root.name, { ...root.params, notice }), source: route.key, target: state.key });
      return;
    }
    const fromCustomerList = parent.name === 'customers-list' || parent.name === 'Root' && parent.params?.tab === 'customers';
    const customerTab = returnToCustomers && !fromCustomerList ? navigation.getParent('WorkspaceTabs') : null;
    if (!customerTab) {
      navigation.dispatch({ ...CommonActions.setParams({ notice }), source: parent.key, target: state.key });
    }
    navigation.goBack();
    customerTab?.navigate('customers', { screen: 'Root', params: { tab: 'customers', notice } });
  }

  const props = { ...workspace, go, message: notice?.message };
  const revision = notice?.transient ? undefined : notice?.revision;
  switch (page) {
    case 'home':
      return <WithVisitShortcut go={go}><Dashboard {...props} noticeRevision={revision} shortcut /></WithVisitShortcut>;
    case 'visits':
      return <WithVisitShortcut go={go}><Visits {...props} shortcut /></WithVisitShortcut>;
    case 'visits-list':
      return <Visits key={revision} {...props} />;
    case 'customers':
      return <Customers {...props} done={complete} />;
    case 'customers-list':
      return <Customers key={revision} {...props} done={complete} allowCreate={false} />;
    case 'customer-detail':
      return <Customers key={revision} {...props} customerID={params.customerID} done={complete} />;
    case 'customer-edit':
      return <CustomerEdit {...props} profile={params.profile} done={complete} />;
    case 'customer-form':
      return <CustomerForm {...props} done={complete} />;
    case 'form':
      return <VisitForm {...props} {...params} done={complete} onCheck={() => {
        const state = navigation.getState();
        const parent = state.routes[state.index - 1];
        workspace.refreshWorkspace();
        if (params.session || parent?.name === 'visits-list' || parent?.params?.tab === 'visits') navigation.goBack();
        else navigation.replace('visits-list');
      }} />;
    case 'employee-face':
      return <EmployeeFaces {...props} />;
    case 'sessions':
      return <Sessions key={params.notification ?? revision} {...props} notifiedSessionID={params.notifiedSessionID} conflict={notice?.conflict} />;
    case 'service-edit':
      return workspace.owner && params.service
        ? <ServiceEdit {...props} service={params.service} done={complete} close={() => navigation.goBack()} />
        : null;
    case 'alerts':
      return <Inbox {...props} />;
    case 'weekly-report':
      return workspace.owner && validDay(params.weekStart) && weekStart(params.weekStart) === params.weekStart
        ? <WeeklyReport key={params.weekStart} {...props} weekStart={params.weekStart} notified={params.notified} />
        : null;
    case 'reports':
      return <Reports {...props} />;
    default:
      return <Management {...props} section={page} />;
  }
}

function WithVisitShortcut({ go, children }) {
  const palette = useContext(Theme);
  return <View style={styles.scene}>
    {children}
    <Pressable accessibilityRole="button" accessibilityLabel="Yeni ziyaret" onPress={() => go('form')}
      style={({ pressed }) => [styles.shortcut, { backgroundColor: palette.accent, opacity: pressed ? 0.8 : 1 }]}>
      <Ionicons name="add" size={22} color={palette.inverse} />
      <Label bold size={14} style={{ color: palette.inverse }}>Yeni ziyaret</Label>
    </Pressable>
  </View>;
}

const styles = StyleSheet.create({
  scene: { flex: 1 },
  hidden: { display: 'none' },
  tabLabel: { fontSize: 10, fontWeight: '600' },
  tabIcon: { width: 42, height: 25, alignItems: 'center', justifyContent: 'center', borderRadius: radius.control },
  shortcut: {
    position: 'absolute', right: 20, bottom: 12, minHeight: 51, maxWidth: '84%', paddingHorizontal: 17, paddingVertical: 10, borderRadius: 28,
    flexDirection: 'row', gap: 7, alignItems: 'center', justifyContent: 'center', elevation: 3,
  },
});
