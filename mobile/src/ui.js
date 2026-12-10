import React, { createContext, useContext, useEffect, useRef, useState } from 'react';
import { ActivityIndicator, Alert, Pressable, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native';

export const palettes = {
  light: { background: '#ffffff', surface: '#f5f5f5', text: '#171717', muted: '#575757', border: '#d4d4d4', inverse: '#ffffff', danger: '#a32323' },
  dark: { background: '#151515', surface: '#202020', text: '#f4f4f4', muted: '#b8b8b8', border: '#444444', inverse: '#151515', danger: '#ffa6a6' },
};

export const Theme = createContext(palettes.light);
export const Api = createContext(null);

export function Label({ children, size = 16, muted, bold, danger, style, ...props }) {
  const p = useContext(Theme);
  return <Text style={[{ color: danger ? p.danger : muted ? p.muted : p.text, fontSize: size, fontWeight: bold ? '600' : '400' }, style]} {...props}>{children}</Text>;
}

export function Title({ children }) {
  return <Label size={30} bold accessibilityRole="header">{children}</Label>;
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

export function Box({ children }) {
  const p = useContext(Theme);
  return <View style={[styles.box, { borderColor: p.border, backgroundColor: p.surface }]}>{children}</View>;
}

export function Button({ title, onPress, primary, selected, danger, disabled }) {
  const p = useContext(Theme);
  const filled = primary || selected;
  return <Pressable accessibilityRole="button" accessibilityState={{ disabled, ...(selected !== undefined && { selected }) }}
    disabled={disabled} onPress={onPress}
    style={({ pressed }) => [styles.button, { backgroundColor: filled ? p.text : p.surface, borderColor: filled ? p.text : p.border, opacity: disabled ? 0.45 : pressed ? 0.75 : 1 }]}>
    <Text style={{ color: filled ? p.inverse : danger ? p.danger : p.text, fontWeight: '600', fontSize: 15 }}>{title}</Text>
  </Pressable>;
}

export function Field({ label, ...props }) {
  const p = useContext(Theme);
  return <View style={styles.field}>
    <Label size={14} bold>{label}</Label>
    <TextInput accessibilityLabel={label} placeholderTextColor={p.muted} selectionColor={p.muted}
      style={[styles.input, { color: p.text, borderColor: p.border, backgroundColor: p.surface }]} {...props} />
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
  screen: { padding: 20, paddingBottom: 32, gap: 18, width: '100%', maxWidth: 640, alignSelf: 'center' },
  stack: { gap: 10 },
  row: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: 8 },
  box: { borderWidth: 1, borderRadius: 10, padding: 14, gap: 9 },
  button: { borderWidth: 1, borderRadius: 8, minHeight: 46, paddingHorizontal: 13, paddingVertical: 10, justifyContent: 'center', alignItems: 'center' },
  field: { gap: 6 },
  input: { minHeight: 48, borderWidth: 1, borderRadius: 8, paddingHorizontal: 12, paddingVertical: 10, fontSize: 16 },
});
