import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { ActivityIndicator, KeyboardAvoidingView, Modal, Platform, Pressable, RefreshControl, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native';
import Ionicons from '@expo/vector-icons/Ionicons';
import { palettes, radius, space, type } from './theme';

export const Theme = createContext(palettes.light);
export const Api = createContext(null);

export function Label({ children, size = type.body, muted, bold, danger, numeric, style, ...props }) {
  const p = useContext(Theme);
  return <Text style={[{ color: danger ? p.danger : muted ? p.muted : p.text, fontSize: size, fontWeight: bold ? '600' : '400' },
    numeric && styles.numeric, style]} {...props}>{children}</Text>;
}

export function Title({ children }) {
  return <Label size={type.title} style={{ letterSpacing: -1, fontWeight: '700' }} accessibilityRole="header">{children}</Label>;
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

export function Screen({ children, shortcut, footer, contentStyle, refresh = [], onRefresh }) {
  const p = useContext(Theme);
  const canRefresh = refresh.length > 0 || Boolean(onRefresh);
  const control = canRefresh ? <RefreshControl tintColor={p.accentText} colors={[p.accentText]}
    refreshing={refresh.some(load => load.refreshing)}
    onRefresh={() => { refresh.forEach(load => load.reload()); onRefresh?.(); }} /> : undefined;
  return <KeyboardAvoidingView style={styles.fill} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
    <ScrollView style={styles.fill} keyboardShouldPersistTaps="handled" refreshControl={control}
      contentContainerStyle={[styles.screen, shortcut && styles.withShortcut, contentStyle]}>{children}</ScrollView>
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
  return <NavigationRow title={title} onPress={onPress} outlined>{children}</NavigationRow>;
}

export function NavigationRow({ title, icon, onPress, children, selected, outlined }) {
  const p = useContext(Theme);
  return <Pressable accessibilityRole="button" accessibilityState={selected !== undefined ? { selected } : undefined}
    onPress={onPress} style={({ pressed }) => [styles.navigationRow, outlined && styles.outlined, {
      borderColor: p.border, backgroundColor: selected || pressed ? p.accentSurface : outlined ? p.surface : 'transparent',
    }]}>
    {icon && <View style={[styles.rowIcon, { backgroundColor: p.accentSurface }]} accessible={false}>
      <Ionicons name={icon} size={19} color={p.accentText} />
    </View>}
    <View style={styles.rowBody}>
      <Label bold style={selected ? { color: p.accentText } : undefined}>{title}</Label>
      {children}
    </View>
    <Ionicons name="chevron-forward" size={17} color={selected ? p.accentText : p.muted} accessible={false} />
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

export function Button({ title, onPress, primary, selected, danger, disabled, accessibilityLabel, variant, compact, icon }) {
  const p = useContext(Theme);
  const tone = variant ?? (primary ? 'primary' : danger ? 'danger' : 'secondary');
  return <Pressable accessibilityRole="button" accessibilityLabel={accessibilityLabel} accessibilityState={{ disabled, ...(selected !== undefined && { selected }) }}
    disabled={disabled} onPress={onPress}
    style={({ pressed }) => [styles.button, compact && styles.compact, {
      backgroundColor: tone === 'primary' ? p.accent : selected ? p.accentSurface : tone === 'ghost' ? 'transparent' : p.surface,
      borderColor: tone === 'primary' ? p.accent : (tone === 'ghost' && !compact) || selected ? 'transparent' : p.border,
      opacity: disabled ? 0.45 : pressed ? 0.75 : 1,
    }]}>
    {icon && <Ionicons name={icon} size={19} color={tone === 'primary' ? p.inverse : p.accentText} accessible={false} />}
    <Text style={{ color: tone === 'primary' ? p.inverse : tone === 'danger' ? p.danger : selected ? p.accentText : p.text,
      fontWeight: '600', fontSize: compact ? type.label : 15, flexShrink: 1, textAlign: 'center' }}>{title}</Text>
  </Pressable>;
}

export function IconButton({ icon, label, onPress }) {
  const p = useContext(Theme);
  return <Pressable accessibilityRole="button" accessibilityLabel={label} onPress={onPress}
    style={({ pressed }) => [styles.iconButton, { backgroundColor: pressed ? p.accentSurface : p.background }]}>
    <Ionicons name={{ back: 'arrow-back-outline', sun: 'sunny-outline', moon: 'moon-outline' }[icon] ?? icon}
      size={22} color={p.text} accessible={false} />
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
  const [request, setRequest] = useState({ version: 0, silent: false });
  const [state, setState] = useState({});
  useEffect(() => {
    if (!path) return;
    const controller = new AbortController();
    api(path, { signal: controller.signal }).then(
      data => { if (!controller.signal.aborted) setState({ api, path, version: request.version, refreshKey, data }); },
      error => { if (!controller.signal.aborted) setState({ api, path, version: request.version, refreshKey, error }); },
    );
    return () => controller.abort();
  }, [api, path, request.version, refreshKey]);
  const sameResource = Boolean(path) && state.path === path && state.api === api;
  const current = sameResource && state.version === request.version && state.refreshKey === refreshKey;
  const refreshing = sameResource && !current && state.version !== request.version && !request.silent;
  const reload = () => setRequest(previous => ({ version: previous.version + 1, silent: false }));
  const refresh = () => setRequest(previous => ({ version: previous.version + 1, silent: true }));
  return {
    data: sameResource ? state.data : undefined,
    error: current ? state.error : undefined,
    loading: Boolean(path) && !current,
    refreshing,
    reload,
    refresh,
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

const Confirmation = createContext(null);

export function useConfirm() {
  return useContext(Confirmation);
}

export function ConfirmationProvider({ children }) {
  const palette = useContext(Theme);
  const [dialog, setDialog] = useState(null);
  const pending = useRef(null);
  const confirm = useCallback((title, message, action, options = {}) => {
    if (pending.current) {
      options.onCancel?.();
      return;
    }
    const request = { title, message, action, ...options };
    pending.current = request;
    setDialog(request);
  }, []);
  function close(accepted) {
    const request = pending.current;
    if (!request) return;
    pending.current = null;
    setDialog(null);
    if (accepted) request.action();
    else request.onCancel?.();
  }
  return <Confirmation.Provider value={confirm}>
    {children}
    {dialog && <Modal transparent animationType="fade" onRequestClose={() => close(false)}>
      <View style={styles.dialogOverlay} accessibilityViewIsModal onAccessibilityEscape={() => close(false)}>
        <Pressable accessible={false} onPress={() => close(false)}
          style={[StyleSheet.absoluteFill, { backgroundColor: palette.scrim }]} />
        <View style={styles.dialogContent}>
          <Box>
            <Label bold size={type.section} accessibilityRole="header">{dialog.title}</Label>
            <Label>{dialog.message}</Label>
            <Row>
              <Button title={dialog.cancelTitle ?? 'Vazgeç'} onPress={() => close(false)} />
              <Button title={dialog.confirmTitle ?? 'Onayla'} danger onPress={() => close(true)} />
            </Row>
          </Box>
        </View>
      </View>
    </Modal>}
  </Confirmation.Provider>;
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
  dialogOverlay: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: space.lg },
  dialogContent: { width: '100%', maxWidth: 420 },
  fill: { flex: 1 },
  numeric: { fontVariant: ['tabular-nums'] },
  iconButton: { width: 48, height: 48, borderRadius: 24, alignItems: 'center', justifyContent: 'center' },
  header: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  screen: { paddingHorizontal: 20, paddingTop: space.xl, paddingBottom: space.xxl, gap: space.xl, width: '100%', maxWidth: 640, alignSelf: 'center' },
  withShortcut: { paddingBottom: 84 },
  stack: { gap: space.md },
  row: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: space.sm },
  box: { borderWidth: 1, borderRadius: radius.card, padding: space.lg, gap: space.sm },
  button: { borderWidth: 1, borderRadius: radius.control, minHeight: 48, minWidth: 44, maxWidth: '100%', paddingHorizontal: space.lg, paddingVertical: space.sm,
    flexDirection: 'row', justifyContent: 'center', alignItems: 'center', gap: space.sm },
  navigationRow: { flexDirection: 'row', gap: space.md, alignItems: 'center', minHeight: 54, padding: space.md, borderRadius: radius.control },
  outlined: { borderWidth: 1, borderRadius: radius.card },
  rowIcon: { width: 36, height: 36, borderRadius: 12, alignItems: 'center', justifyContent: 'center' },
  rowBody: { flex: 1, minWidth: 0, gap: space.xs },
  compact: { borderRadius: 22, minHeight: 44 },
  field: { gap: space.sm },
  inputRow: { flexDirection: 'row', alignItems: 'center', borderWidth: 1, borderRadius: radius.control },
  input: { flex: 1, minWidth: 0, minHeight: 50, paddingHorizontal: space.md, paddingVertical: space.sm, fontSize: type.body },
  banner: { borderRadius: radius.control, padding: space.md },
  empty: { paddingVertical: space.sm },
  skeleton: { borderWidth: 1, borderRadius: radius.card, padding: space.lg, gap: space.md },
  placeholder: { height: 12, borderRadius: 6 },
});
