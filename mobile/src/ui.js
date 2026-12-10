import React, { createContext, useContext, useEffect, useRef, useState } from 'react';
import { ActivityIndicator, Alert, Pressable, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native';

export const palettes = {
  light: { background: '#f5f7f9', surface: '#ffffff', text: '#162330', muted: '#526273', border: '#d8e0e7', accent: '#155b4d', accentSurface: '#dcefe9', inverse: '#ffffff', danger: '#a32323' },
  dark: { background: '#101820', surface: '#19242e', text: '#f3f7f8', muted: '#b0c1ce', border: '#354653', accent: '#8cddc5', accentSurface: '#24453e', inverse: '#102820', danger: '#ffa6a6' },
};

export const Theme = createContext(palettes.light);
export const Api = createContext(null);

export function Label({ children, size = 16, muted, bold, danger, style, ...props }) {
  const p = useContext(Theme);
  return <Text style={[{ color: danger ? p.danger : muted ? p.muted : p.text, fontSize: size, fontWeight: bold ? '600' : '400' }, style]} {...props}>{children}</Text>;
}

export function Title({ children }) {
  return <Label size={32} bold style={{ letterSpacing: -0.7 }} accessibilityRole="header">{children}</Label>;
}

export function Section({ title, children }) {
  return <View style={styles.stack}><Label size={20} bold accessibilityRole="header">{title}</Label>{children}</View>;
}

export function Screen({ children }) {
  return <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={styles.screen}>{children}</ScrollView>;
}

export function Row({ children }) {
  return <View style={styles.row}>{children}</View>;
}

export function Box({ children, highlighted }) {
  const p = useContext(Theme);
  return <View style={[styles.box, { borderColor: highlighted ? p.accent : p.border, backgroundColor: highlighted ? p.accentSurface : p.surface }]}>{children}</View>;
}

export function Button({ title, onPress, primary, selected, danger, disabled }) {
  const p = useContext(Theme);
  return <Pressable accessibilityRole="button" accessibilityState={{ disabled, ...(selected !== undefined && { selected }) }}
    disabled={disabled} onPress={onPress}
    style={({ pressed }) => [styles.button, { backgroundColor: primary ? p.accent : selected ? p.accentSurface : p.surface, borderColor: primary ? p.accent : selected ? p.accent : p.border, opacity: disabled ? 0.45 : pressed ? 0.75 : 1 }]}>
    <Text style={{ color: primary ? p.inverse : danger ? p.danger : selected ? p.accent : p.text, fontWeight: '600', fontSize: 15 }}>{title}</Text>
  </Pressable>;
}

export function Field({ label, prefix, ...props }) {
  const p = useContext(Theme);
  const [focused, setFocused] = useState(false);
  return <View style={styles.field}>
    <Label size={14} bold>{label}</Label>
    <View style={[styles.inputRow, { borderColor: focused ? p.accent : p.border, backgroundColor: p.surface }]}>
      {prefix && <Label bold style={{ paddingLeft: 13 }}>{prefix}</Label>}
      <TextInput accessibilityLabel={label} placeholderTextColor={p.muted} selectionColor={p.accent}
        onFocus={() => setFocused(true)} onBlur={() => setFocused(false)}
        style={[styles.input, { color: p.text }]} {...props} />
    </View>
  </View>;
}

export function TabBar({ tabs, selected, onSelect }) {
  const p = useContext(Theme);
  return <View accessibilityRole="tablist" accessibilityLabel="Ana menü"
    style={[styles.tabBar, { backgroundColor: p.surface, borderColor: p.border }]}>
    {tabs.map(([name, title]) => <Pressable key={name} accessibilityRole="tab"
      accessibilityState={{ selected: selected === name }} onPress={() => onSelect(name)}
      style={[styles.tab, { backgroundColor: selected === name ? p.accentSurface : p.surface }]}>
      <Label size={13} bold={selected === name} style={{ color: selected === name ? p.accent : p.muted, textAlign: 'center' }}>{title}</Label>
    </Pressable>)}
  </View>;
}

export function Feedback({ error }) {
  return error ? <Label danger accessibilityRole="alert">{error.message || error}</Label> : null;
}

export function Loading() {
  const p = useContext(Theme);
  return <ActivityIndicator color={p.text} accessibilityLabel="Yükleniyor" />;
}

export function useLoad(path) {
  const api = useContext(Api);
  const [version, setVersion] = useState(0);
  const [state, setState] = useState({});
  useEffect(() => {
    if (!path) return;
    const controller = new AbortController();
    api(path, { signal: controller.signal }).then(
      data => { if (!controller.signal.aborted) setState({ path, version, data }); },
      error => { if (!controller.signal.aborted) setState({ path, version, error }); },
    );
    return () => controller.abort();
  }, [api, path, version]);
  const current = state.path === path && state.version === version;
  return { ...(current ? state : {}), loading: Boolean(path) && !current, reload: () => setVersion(value => value + 1) };
}

export function Result({ load, children }) {
  if (load.loading) return <Loading />;
  if (load.error) return <><Feedback error={load.error} /><Button title="Tekrar yükle" onPress={load.reload} /></>;
  return load.data === undefined ? null : children(load.data);
}

export function useAction() {
  const running = useRef(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(null);
  const [blocked, setBlocked] = useState(false);
  const timer = useRef();
  useEffect(() => () => clearTimeout(timer.current), []);
  async function run(action) {
    if (running.current || blocked) return;
    running.current = true;
    setBusy(true);
    setError(null);
    try {
      await action();
    } catch (failure) {
      setError(failure);
      if (failure.status === 429 && failure.retryAfter > 0) {
        setBlocked(true);
        timer.current = setTimeout(() => setBlocked(false), failure.retryAfter * 1000);
      }
    } finally {
      running.current = false;
      setBusy(false);
    }
  }
  return { run, busy: busy || blocked, error };
}

export function confirm(title, message, action) {
  Alert.alert(title, message, [
    { text: 'Vazgeç', style: 'cancel' },
    { text: 'Onayla', style: 'destructive', onPress: action },
  ]);
}

export function Pagination({ data, setPage }) {
  if (data.total <= data.page_size) return null;
  return <Row>
    <Button title="Önceki" disabled={data.page <= 1} onPress={() => setPage(data.page - 1)} />
    <Label muted>Sayfa {data.page} / {Math.ceil(data.total / data.page_size)}</Label>
    <Button title="Sonraki" disabled={data.page * data.page_size >= data.total} onPress={() => setPage(data.page + 1)} />
  </Row>;
}

const styles = StyleSheet.create({
  screen: { padding: 20, paddingBottom: 32, gap: 20, width: '100%', maxWidth: 640, alignSelf: 'center' },
  stack: { gap: 10 },
  row: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: 8 },
  box: { borderWidth: 1, borderRadius: 16, padding: 16, gap: 9 },
  button: { borderWidth: 1, borderRadius: 12, minHeight: 48, paddingHorizontal: 13, paddingVertical: 10, justifyContent: 'center', alignItems: 'center' },
  field: { gap: 6 },
  inputRow: { flexDirection: 'row', alignItems: 'center', borderWidth: 1, borderRadius: 12 },
  input: { flex: 1, minWidth: 0, minHeight: 50, paddingHorizontal: 13, paddingVertical: 10, fontSize: 16 },
  tabBar: { flexDirection: 'row', gap: 4, padding: 7, borderTopWidth: 1 },
  tab: { flex: 1, minHeight: 46, borderRadius: 10, paddingHorizontal: 3, paddingVertical: 8, justifyContent: 'center' },
});
