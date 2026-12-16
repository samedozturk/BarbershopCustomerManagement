import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Ionicons from '@expo/vector-icons/Ionicons';
import { SafeAreaView } from 'react-native-safe-area-context';
import { CommonActions, DarkTheme, DefaultTheme, NavigationContainer, StackActions, getFocusedRouteNameFromRoute } from '@react-navigation/native';
import { createBottomTabNavigator } from '@react-navigation/bottom-tabs';
import { createNativeStackNavigator } from '@react-navigation/native-stack';
import { Theme } from './ui';
import { CustomerForm, Customers, Sessions, VisitForm, Visits } from './visits';
import { Dashboard } from './dashboard';
import { Reports } from './reports';
import { WeeklyAlerts } from './alerts';
import { Management } from './management';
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

const detailRoutes = ['visits-list', 'customers-list', 'customer-detail', 'customer-form', 'form', 'sessions', 'alerts', 'services', 'team', 'account'];

export function Workspace({ business, changeBusiness, signOut, openSettings, dark }) {
  const palette = useContext(Theme);
  const theme = dark ? DarkTheme : DefaultTheme;
  const [dataVersion, setDataVersion] = useState(0);
  const refreshWorkspace = useCallback(() => setDataVersion(version => version + 1), []);
  const workspace = useMemo(() => ({
    business, changeBusiness, signOut, openSettings, dataVersion, refreshWorkspace,
    prefix: '/businesses/' + business.business_id, owner: business.role === 'owner',
  }), [business, changeBusiness, signOut, openSettings, dataVersion, refreshWorkspace]);

  useEffect(() => { recordDiagnostic('workspace_ready'); }, []);
  return <BusinessWorkspace.Provider value={workspace}>
    <NavigationContainer theme={{
      ...theme, colors: { ...theme.colors, background: palette.background, card: palette.surface,
        primary: palette.accentText, text: palette.text, border: palette.border },
    }}>
      <Tabs.Navigator id="WorkspaceTabs" initialRouteName="home" backBehavior="initialRoute"
        screenOptions={({ route }) => ({
          headerShown: false,
          tabBarLabelPosition: 'below-icon',
          tabBarLabelStyle: styles.tabLabel,
          tabBarActiveTintColor: palette.accentText,
          tabBarInactiveTintColor: palette.muted,
          tabBarHideOnKeyboard: true,
          tabBarStyle: (getFocusedRouteNameFromRoute(route) ?? 'Root') === 'Root' ? undefined : styles.hidden,
        })}>
        {tabs.map(([name, title, icon]) => <Tabs.Screen key={name} name={name} component={WorkspaceStack}
          options={{ title, tabBarIcon: ({ color, size }) => <Ionicons name={icon} color={color} size={size} /> }} />)}
      </Tabs.Navigator>
    </NavigationContainer>
  </BusinessWorkspace.Provider>;
}

function WorkspaceStack({ route }) {
  const { business } = useContext(BusinessWorkspace);
  return <Stack.Navigator screenOptions={{ title: business.name, headerBackButtonDisplayMode: 'minimal' }}>
    <Stack.Screen name="Root" component={WorkspaceRoot} initialParams={{ tab: route.name }} options={{ headerShown: false }} />
    {detailRoutes.map(name => <Stack.Screen key={name} name={name} component={WorkspaceScreen} />)}
  </Stack.Navigator>;
}

function WorkspaceRoot(props) {
  return <SafeAreaView edges={['top']} style={styles.scene}>
    <WorkspaceScreen {...props} />
  </SafeAreaView>;
}

function WorkspaceScreen({ route, navigation }) {
  const workspace = useContext(BusinessWorkspace);
  const params = route.params ?? {};
  const page = route.name === 'Root' ? params.tab : route.name;
  const { notice } = params;

  function go(target, details = {}) {
    if (target === 'reports' || target === 'visits-tab') {
      navigation.getParent('WorkspaceTabs').navigate(target === 'visits-tab' ? 'visits' : 'reports');
      return;
    }
    const destination = target === 'customers' ? (details.customerID ? 'customer-detail' : 'customers-list')
      : target === 'visits' ? 'visits-list' : target;
    navigation.push(destination, details);
  }

  function complete(message, { returnToCustomers = false } = {}) {
    const state = navigation.getState();
    const parent = state.routes[state.index - 1];
    if (!parent || !navigation.isFocused()) return;
    const notice = { message, conflict: message == null, revision: route.key };
    const fromSessions = params.session && parent.name === 'sessions';
    if (message || fromSessions) workspace.refreshWorkspace();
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
  const revision = notice?.revision;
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
    case 'sessions':
      return <Sessions key={revision} {...props} conflict={notice?.conflict} />;
    case 'alerts':
      return workspace.owner ? <WeeklyAlerts {...props} /> : null;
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
      <Ionicons name="add" size={30} color={palette.inverse} />
    </Pressable>
  </View>;
}

const styles = StyleSheet.create({
  scene: { flex: 1 },
  hidden: { display: 'none' },
  tabLabel: { fontSize: 11 },
  shortcut: {
    position: 'absolute', right: 16, bottom: 12, width: 56, height: 56, borderRadius: 28,
    alignItems: 'center', justifyContent: 'center', elevation: 3,
  },
});
