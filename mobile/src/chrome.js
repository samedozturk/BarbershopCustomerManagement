import React, { useContext, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { AccessibilityInfo, Animated, BackHandler, Easing, KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, View, useWindowDimensions } from 'react-native';
import Ionicons from '@expo/vector-icons/Ionicons';
import { BlurView } from 'expo-blur';
import { SafeAreaView } from 'react-native-safe-area-context';
import { IconButton, Label, NavigationRow, Theme } from './ui';
import { radius, space } from './theme';

const easing = Easing.out(Easing.cubic);

export function useReduceMotion() {
  const [reduced, setReduced] = useState(false);
  useEffect(() => {
    let subscribed = true;
    const subscription = AccessibilityInfo.addEventListener('reduceMotionChanged', setReduced);
    AccessibilityInfo.isReduceMotionEnabled().then(value => { if (subscribed) setReduced(value); }).catch(() => {});
    return () => {
      subscribed = false;
      subscription.remove();
    };
  }, []);
  return reduced;
}

export function SoftEntrance({ children, reduced, style }) {
  const progress = useRef(new Animated.Value(reduced ? 1 : 0)).current;
  useLayoutEffect(() => {
    if (reduced) {
      progress.setValue(1);
      return;
    }
    const animation = Animated.timing(progress, { toValue: 1, duration: 205, easing, useNativeDriver: true });
    animation.start();
    return () => animation.stop();
  }, [progress, reduced]);
  return <Animated.View style={[style, {
    opacity: progress, transform: [{ translateY: progress.interpolate({ inputRange: [0, 1], outputRange: [7, 0] }) }],
  }]}>{children}</Animated.View>;
}

export function BrandMark({ size = 42 }) {
  const p = useContext(Theme);
  return <View accessible={false} style={[styles.mark, {
    width: size, height: size, borderRadius: size * 0.3, backgroundColor: p.accent,
  }]}>
    <Ionicons name="cut-outline" size={size * 0.51} color={p.inverse} />
  </View>;
}

export function WorkspaceBar({ title, onMenu, action }) {
  const p = useContext(Theme);
  return <View style={[styles.bar, { backgroundColor: p.surface, borderBottomColor: p.border }]}>
    <IconButton icon="menu-outline" label="Menüyü aç" onPress={onMenu} />
    <Label bold numberOfLines={1} style={styles.barLabel}>{title}</Label>
    {action ?? <BrandMark size={32} />}
  </View>;
}

export function DrawerMenu({ title, role, items, close }) {
  const p = useContext(Theme);
  return <SafeAreaView edges={['top', 'bottom']} style={styles.flex}>
    <View style={[styles.drawerHeader, { borderBottomColor: p.border }]}>
      <BrandMark />
      <View style={styles.flex}>
        <Label bold size={17}>{title}</Label>
        {role && <Label muted size={13}>{role}</Label>}
      </View>
      <IconButton icon="close-outline" label="Menüyü kapat" onPress={close} />
    </View>
    <ScrollView contentContainerStyle={styles.drawerItems} keyboardShouldPersistTaps="handled">
      {items.map(item => <NavigationRow key={item.title} {...item} />)}
    </ScrollView>
  </SafeAreaView>;
}

export function GlassOverlay({ visible, drawer, sheetSize = 0.82, close, onClosed, target, reduced, children }) {
  const p = useContext(Theme);
  const { width, height } = useWindowDimensions();
  const drawerWidth = Math.min(width * 0.73, 302);
  const progress = useRef(new Animated.Value(0)).current;
  const lastPanel = useRef(null);
  const onClosedRef = useRef(onClosed);
  const [mounted, setMounted] = useState(false);

  useLayoutEffect(() => {
    if (visible) lastPanel.current = { drawer, sheetSize, children };
  }, [visible, drawer, sheetSize, children]);
  useLayoutEffect(() => { onClosedRef.current = onClosed; }, [onClosed]);

  useLayoutEffect(() => {
    function finishClosing() {
      lastPanel.current = null;
      setMounted(false);
      onClosedRef.current?.();
    }
    if (visible) setMounted(true);
    if (reduced) {
      progress.setValue(visible ? 1 : 0);
      if (!visible) finishClosing();
      return;
    }
    const animation = Animated.timing(progress, {
      toValue: visible ? 1 : 0, duration: visible ? 245 : 185, easing, useNativeDriver: true,
    });
    animation.start(({ finished }) => { if (finished && !visible) finishClosing(); });
    return () => animation.stop();
  }, [visible, progress, reduced]);

  const closeRef = useRef(close);
  useLayoutEffect(() => { closeRef.current = close; }, [close]);
  useEffect(() => {
    if (!visible) return;
    const subscription = BackHandler.addEventListener('hardwareBackPress', () => {
      closeRef.current();
      return true;
    });
    return () => subscription.remove();
  }, [visible]);

  const panel = visible ? { drawer, sheetSize, children } : lastPanel.current;
  if ((!visible && !mounted) || !panel) return null;
  const axis = panel.drawer ? 'translateX' : 'translateY';
  const offset = progress.interpolate({ inputRange: [0, 1], outputRange: [panel.drawer ? -drawerWidth : Math.round(height * panel.sheetSize), 0] });
  return <View style={[StyleSheet.absoluteFill, styles.overlay]} accessibilityViewIsModal>
    <Animated.View pointerEvents="none" style={[StyleSheet.absoluteFill, { opacity: progress }]}>
      <BlurView style={StyleSheet.absoluteFill} tint={p.blur} intensity={36}
        blurTarget={target} blurMethod="dimezisBlurViewSdk31Plus" />
      <View style={[StyleSheet.absoluteFill, { backgroundColor: p.scrim }]} />
    </Animated.View>
    <Pressable accessibilityRole="button" accessibilityLabel="Kapat" onPress={visible ? close : undefined} style={StyleSheet.absoluteFill} />
    <KeyboardAvoidingView pointerEvents="box-none" behavior={Platform.OS === 'ios' ? 'padding' : undefined} style={styles.flex}>
      <View pointerEvents="box-none" style={[styles.flex, !panel.drawer && styles.bottom]}>
        <Animated.View pointerEvents={visible ? 'auto' : 'none'}
          style={[styles.panel, panel.drawer ? [styles.drawer, { width: drawerWidth }] : [styles.sheet, { height: (panel.sheetSize * 100) + '%' }], {
            backgroundColor: p.surface, transform: [{ [axis]: offset }],
          }]}>
          {panel.drawer ? panel.children : <SafeAreaView edges={['bottom']} style={styles.flex}>
            <View style={[styles.handle, { backgroundColor: p.border }]} />
            {panel.children}
          </SafeAreaView>}
        </Animated.View>
      </View>
    </KeyboardAvoidingView>
  </View>;
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  mark: { alignItems: 'center', justifyContent: 'center' },
  bar: { minHeight: 61, paddingHorizontal: space.lg, flexDirection: 'row', alignItems: 'center', gap: space.sm, borderBottomWidth: StyleSheet.hairlineWidth },
  barLabel: { flex: 1 },
  overlay: { zIndex: 20 },
  bottom: { justifyContent: 'flex-end', alignItems: 'center' },
  panel: { overflow: 'hidden' },
  drawer: { height: '100%', borderTopRightRadius: radius.card, borderBottomRightRadius: radius.card },
  drawerHeader: { flexDirection: 'row', alignItems: 'center', gap: space.sm, marginHorizontal: space.md, paddingVertical: space.lg, borderBottomWidth: StyleSheet.hairlineWidth },
  drawerItems: { padding: space.md, gap: space.xs },
  sheet: { width: '100%', maxWidth: 640, borderTopLeftRadius: 28, borderTopRightRadius: 28 },
  handle: { alignSelf: 'center', width: 34, height: 4, borderRadius: 2, marginTop: 8 },
});
