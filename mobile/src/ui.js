import React, { createContext, useContext, useEffect, useRef, useState } from 'react';
import { ActivityIndicator, Alert, KeyboardAvoidingView, Platform, Pressable, RefreshControl, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native';
import { palettes, radius, space, type } from './theme';

export const Theme = createContext(palettes.light);
export const Api = createContext(null);

export function Label({ children, size = type.body, muted, bold, danger, numeric, style, ...props }) {
  const p = useContext(Theme);
  return <Text style={[{ color: danger ? p.danger : muted ? p.muted : p.text, fontSize: size, fontWeight: bold ? '600' : '400' },
    numeric && styles.numeric, style]} {...props}>{children}</Text>;
}

export function Title({ children }) {
  return <Label size={type.title} bold style={{ letterSpacing: -0.7 }} accessibilityRole="header">{children}</Label>;
}

export function Stack({ children }) {
  return <View style={styles.stack}>{children}</View>;
}

export function Divider() {
  const p = useContext(Theme);
  return <View style={{ height: StyleSheet.hairlineWidth, backgroundColor: p.border }} />;
}

export function Section({ title, children }) {
  return <Stack><Label size={type.section} bold accessibilityRole="header">{title}</Label>{children}</Stack>;
}

export function Screen({ children, shortcut, footer, refresh = [] }) {
  const p = useContext(Theme);
  const control = refresh.length ? <RefreshControl tintColor={p.accentText} colors={[p.accentText]}
    refreshing={refresh.some(load => load.refreshing)} onRefresh={() => refresh.forEach(load => load.reload())} /> : undefined;
  return <KeyboardAvoidingView style={styles.fill} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
    <ScrollView style={styles.fill} keyboardShouldPersistTaps="handled" refreshControl={control}
      contentContainerStyle={[styles.screen, shortcut && styles.withShortcut]}>{children}</ScrollView>
    {footer}
  </KeyboardAvoidingView>;
}

export function Row({ children }) {
  return <View style={styles.row}>{children}</View>;
}

export function Box({ children, highlighted }) {
  const p = useContext(Theme);
  return <View style={[styles.box, { borderColor: highlighted ? p.accent : p.border, backgroundColor: highlighted ? p.accentSurface : p.surface }]}>{children}</View>;
}

export function StatCard({ label, value, detail }) {
  return <Box highlighted>
    {label && <Label muted>{label}</Label>}
    <Label size={type.title} bold numeric>{value}</Label>
    {detail && <Label muted numeric>{detail}</Label>}
  </Box>;
}

export function ListItem({ title, onPress, children }) {
  return <Pressable accessibilityRole="button" onPress={onPress} style={({ pressed }) => pressed && styles.pressed}>
    <Box><Label bold>{title}</Label>{children}</Box>
  </Pressable>;
}

export function Chip({ title, selected, onPress, disabled }) {
  return <Button title={title} selected={selected} onPress={onPress} disabled={disabled} variant="ghost" compact />;
}

export function DangerList({ children }) {
  const p = useContext(Theme);
  return <View style={{ borderWidth: 1, borderColor: p.border, borderRadius: 12, overflow: 'hidden' }}>{children}</View>;
}

export function DangerAction({ title, onPress, disabled }) {
  return <Pressable accessibilityRole="button" accessibilityState={{ disabled }} disabled={disabled} onPress={onPress}
    style={({ pressed }) => ({ minHeight: 48, paddingHorizontal: 14, paddingVertical: 12, justifyContent: 'center',
      opacity: pressed || disabled ? 0.55 : 1 })}>
    <Label danger>{title}</Label>
  </Pressable>;
}

export function Button({ title, onPress, primary, selected, danger, disabled, accessibilityLabel, variant, compact }) {
  const p = useContext(Theme);
  const tone = variant ?? (primary ? 'primary' : danger ? 'danger' : 'secondary');
  return <Pressable accessibilityRole="button" accessibilityLabel={accessibilityLabel} accessibilityState={{ disabled, ...(selected !== undefined && { selected }) }}
    disabled={disabled} onPress={onPress}
    style={({ pressed }) => [styles.button, compact && styles.compact, {
      backgroundColor: tone === 'primary' ? p.accent : selected ? p.accentSurface : tone === 'ghost' ? 'transparent' : p.surface,
      borderColor: selected || tone === 'primary' ? p.accent : tone === 'ghost' && !compact ? 'transparent' : p.border,
      opacity: disabled ? 0.45 : pressed ? 0.75 : 1,
    }]}>
    <Text style={{ color: tone === 'primary' ? p.inverse : tone === 'danger' ? p.danger : selected ? p.accentText : p.text,
      fontWeight: '600', fontSize: compact ? type.label : 15 }}>{title}</Text>
  </Pressable>;
}

export function IconButton({ icon, label, onPress }) {
  const p = useContext(Theme);
  return <Pressable accessibilityRole="button" accessibilityLabel={label} onPress={onPress}
    style={({ pressed }) => [styles.iconButton, { backgroundColor: pressed ? p.accentSurface : p.background }]}>
    {icon === 'back' ? <View style={styles.iconCanvas}>
      <View style={[styles.arrowLine, { backgroundColor: p.text }]} />
      <View style={[styles.arrowHead, { borderColor: p.text }]} />
    </View> : <View style={styles.iconCanvas}>
      <View style={[styles.themeCircle, { borderColor: p.text, ...(icon === 'sun' && { width: 8, height: 8, borderRadius: 4, left: 6, top: 6 }) }]} />
      {icon === 'sun' ? [0, 45, 90, 135].map(angle =>
        <View key={angle} style={[styles.sunPair, { transform: [{ rotate: angle + 'deg' }] }]}>
          <View style={[styles.ray, { backgroundColor: p.text }]} /><View style={[styles.ray, { backgroundColor: p.text }]} />
        </View>) : <View style={[styles.moonCutout, { backgroundColor: p.background, borderColor: p.text }]} />}
    </View>}
  </Pressable>;
}

export function ScreenHeader({ title, onBack, action }) {
  return <View style={styles.header}>
    {onBack && <IconButton icon="back" label="Geri" onPress={onBack} />}
    <Label size={21} bold accessibilityRole="header" style={{ flex: 1 }}>{title}</Label>
    {action}
  </View>;
}

export function Field({ label, prefix, error, help, onFocus, onBlur, ...props }) {
  const p = useContext(Theme);
  const [focused, setFocused] = useState(false);
  return <View style={styles.field}>
    <Label size={type.label} bold>{label}</Label>
    <View style={[styles.inputRow, { borderColor: error ? p.danger : focused ? p.accent : p.border, backgroundColor: p.surface }]}>
      {prefix && <Label bold style={{ paddingLeft: 13 }}>{prefix}</Label>}
      <TextInput accessibilityLabel={label} placeholderTextColor={p.muted} selectionColor={p.accent}
        onFocus={event => { setFocused(true); onFocus?.(event); }}
        onBlur={event => { setFocused(false); onBlur?.(event); }}
        style={[styles.input, { color: p.text }]} {...props} />
    </View>
    {error ? <Feedback error={error} /> : help ? <Label muted size={type.caption}>{help}</Label> : null}
  </View>;
}

export function Feedback({ error }) {
  return error ? <Label danger accessibilityRole="alert">{error.message || error}</Label> : null;
}

export function Banner({ message, tone = 'success' }) {
  const p = useContext(Theme);
  if (!message) return null;
  return <View style={[styles.banner, { backgroundColor: p.elevated }]}>
    <Label accessibilityRole="alert" style={{ color: p[tone] }}>{message}</Label>
  </View>;
}

export function ActionFeedback({ action, checkTitle, onCheck }) {
  if (!action.uncertain || !onCheck) return <Feedback error={action.error} />;
  return <Stack>
    <Banner message={action.error.network ? 'Bağlantı kesildi. İşlemin sonucu doğrulanamadı.' : 'Sunucu yanıtı okunamadı. İşlemin sonucu doğrulanamadı.'}
      tone="warning" />
    <Row><Button title={checkTitle} onPress={onCheck} disabled={action.busy} /></Row>
  </Stack>;
}

export function EmptyState({ children }) {
  return <Label muted style={styles.empty}>{children}</Label>;
}

function Skeleton() {
  const p = useContext(Theme);
  return <View accessible accessibilityLabel="Yükleniyor" accessibilityState={{ busy: true }}
    style={[styles.skeleton, { backgroundColor: p.surface, borderColor: p.border }]}>
    <View style={[styles.placeholder, { width: '48%', backgroundColor: p.elevated }]} />
    <View style={[styles.placeholder, { width: '72%', backgroundColor: p.elevated }]} />
  </View>;
}

export function Loading() {
  const p = useContext(Theme);
  return <ActivityIndicator color={p.text} accessibilityLabel="Yükleniyor" />;
}

export function useLoad(path, refreshKey = 0) {
  const api = useContext(Api);
  const [version, setVersion] = useState(0);
  const [state, setState] = useState({});
  useEffect(() => {
    if (!path) return;
    const controller = new AbortController();
    api(path, { signal: controller.signal }).then(
      data => { if (!controller.signal.aborted) setState({ api, path, version, refreshKey, data }); },
      error => { if (!controller.signal.aborted) setState({ api, path, version, refreshKey, error }); },
    );
    return () => controller.abort();
  }, [api, path, version, refreshKey]);
  const sameResource = Boolean(path) && state.path === path && state.api === api;
  const current = sameResource && state.version === version && state.refreshKey === refreshKey;
  const refreshing = sameResource && !current && state.version !== version;
  return {
    data: sameResource ? state.data : undefined,
    error: current ? state.error : undefined,
    loading: Boolean(path) && !current,
    refreshing,
    reload: () => setVersion(value => value + 1),
  };
}

export function Result({ load, children, empty }) {
  if (load.error) return <Stack>
    <Feedback error={load.error} />
    <Row><Button title="Tekrar yükle" onPress={load.reload} /></Row>
  </Stack>;
  if (load.loading && load.data === undefined) return <Skeleton />;
  if (empty && (Array.isArray(load.data) ? !load.data.length : load.data?.total === 0)) {
    return <EmptyState>{empty}</EmptyState>;
  }
  return load.data === undefined ? null : children(load.data);
}

export function useAction() {
  const running = useRef(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(null);
  const [blocked, setBlocked] = useState(false);
  const timer = useRef();
  const retryUntil = useRef(0);
  const active = useRef(true);
  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
      clearTimeout(timer.current);
    };
  }, []);
  function releaseWhenAllowed() {
    if (!active.current) return;
    const remaining = retryUntil.current - Date.now();
    if (remaining > 0) timer.current = setTimeout(releaseWhenAllowed, Math.min(remaining, 2147483647));
    else setBlocked(false);
  }
  async function run(action) {
    if (running.current || Date.now() < retryUntil.current) return;
    running.current = true;
    setBusy(true);
    setError(null);
    try {
      await action();
    } catch (failure) {
      if (!active.current) return;
      setError(failure);
      if (failure.status === 429 && failure.retryAfter > 0) {
        clearTimeout(timer.current);
        retryUntil.current = Date.now() + failure.retryAfter * 1000;
        setBlocked(true);
        releaseWhenAllowed();
      }
    } finally {
      running.current = false;
      if (active.current) setBusy(false);
    }
  }
  return { run, pending: busy, busy: busy || blocked, error, uncertain: Boolean(error?.uncertain), clearError: () => setError(null) };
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
  fill: { flex: 1 },
  numeric: { fontVariant: ['tabular-nums'] },
  pressed: { opacity: 0.75 },
  iconButton: { width: 48, height: 48, borderRadius: 24, alignItems: 'center', justifyContent: 'center' },
  iconCanvas: { width: 20, height: 20 },
  arrowLine: { position: 'absolute', left: 3, right: 1, top: 9, height: 2, borderRadius: 1 },
  arrowHead: { position: 'absolute', width: 10, height: 10, left: 4, top: 5, borderBottomWidth: 2, borderLeftWidth: 2, transform: [{ rotate: '45deg' }] },
  themeCircle: { position: 'absolute', left: 2, top: 2, width: 16, height: 16, borderRadius: 8, borderWidth: 1.7 },
  moonCutout: { position: 'absolute', left: 8, top: 0, width: 12, height: 12, borderRadius: 6, borderLeftWidth: 1.5, borderBottomWidth: 1.5 },
  sunPair: { position: 'absolute', width: 20, height: 20, alignItems: 'center', justifyContent: 'space-between' },
  ray: { width: 1.5, height: 3, borderRadius: 1 },
  header: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  screen: { paddingHorizontal: space.lg, paddingTop: space.xl, paddingBottom: space.xxl, gap: space.xl, width: '100%', maxWidth: 640, alignSelf: 'center' },
  withShortcut: { paddingBottom: 84 },
  stack: { gap: space.md },
  row: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: space.sm },
  box: { borderWidth: 1, borderRadius: radius.card, padding: space.lg, gap: space.sm },
  button: { borderWidth: 1, borderRadius: radius.control, minHeight: 48, minWidth: 44, paddingHorizontal: space.md, paddingVertical: space.sm, justifyContent: 'center', alignItems: 'center' },
  compact: { borderRadius: 22, minHeight: 44 },
  field: { gap: space.sm },
  inputRow: { flexDirection: 'row', alignItems: 'center', borderWidth: 1, borderRadius: radius.control },
  input: { flex: 1, minWidth: 0, minHeight: 50, paddingHorizontal: space.md, paddingVertical: space.sm, fontSize: type.body },
  banner: { borderRadius: radius.control, padding: space.md },
  empty: { paddingVertical: space.sm },
  skeleton: { borderWidth: 1, borderRadius: radius.card, padding: space.lg, gap: space.md },
  placeholder: { height: 12, borderRadius: 6 },
});
