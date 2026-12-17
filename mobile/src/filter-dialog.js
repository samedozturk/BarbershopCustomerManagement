import React, { useContext } from 'react';
import { KeyboardAvoidingView, Modal, Platform, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { Box, Button, Label, NavigationRow, Theme } from './ui';
import { space, type } from './theme';

export function FilterDialog({ title, onClose, children }) {
  const palette = useContext(Theme);
  const insets = useSafeAreaInsets();
  return <Modal transparent onRequestClose={onClose}>
    <KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : undefined} accessibilityViewIsModal onAccessibilityEscape={onClose}
      style={[styles.overlay, { paddingTop: insets.top + space.md, paddingBottom: insets.bottom + space.md }]}>
      <Pressable accessible={false} onPress={onClose}
        style={[StyleSheet.absoluteFill, { backgroundColor: palette.scrim }]} />
      <View style={styles.content}>
        <ScrollView keyboardShouldPersistTaps="handled">
          <Box>
            <Label size={type.section} bold accessibilityRole="header">{title}</Label>
            {children}
            <Button title="Vazgeç" onPress={onClose} />
          </Box>
        </ScrollView>
      </View>
    </KeyboardAvoidingView>
  </Modal>;
}

export function FilterOptions({ options, value, onChange }) {
  return options.map(([key, label]) => <NavigationRow key={key} title={label} selected={value === key}
    onPress={() => onChange(key)} />);
}

const styles = StyleSheet.create({
  overlay: { flex: 1, alignItems: 'center', justifyContent: 'center', paddingHorizontal: space.lg },
  content: { width: '100%', maxWidth: 420, flexShrink: 1 },
});
