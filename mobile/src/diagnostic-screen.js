import React, { useEffect, useState } from 'react';
import { Platform, Share } from 'react-native';
import { Box, Button, Feedback, Label, Row, Screen, Title, useAction } from './ui';
import { clearDiagnostics, getDiagnostics, recordDiagnostic } from './diagnostics';

export class ScreenBoundary extends React.Component {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  componentDidCatch(error) {
    recordDiagnostic('render_error', { error });
  }

  render() {
    if (!this.state.failed) return this.props.children;
    return <Screen>
      <Title>Ekran açılamadı</Title>
      <Label muted>Tanılama kaydını paylaşabilir veya işletmelere dönebilirsin.</Label>
      <Button primary title="Tanılama" onPress={this.props.onDiagnostics} />
      <Button title="İşletmelere dön" onPress={this.props.onRecover} />
    </Screen>;
  }
}

export function DiagnosticsScreen({ close }) {
  const [entries, setEntries] = useState([]);
  const action = useAction();

  useEffect(() => {
    let active = true;
    getDiagnostics().then(value => { if (active) setEntries(value); });
    return () => { active = false; };
  }, []);

  const build = process.env.EXPO_PUBLIC_BARBER_RELEASE ?? 'geliştirme';
  const lines = entries.map(entry => [
    entry.at, entry.code, entry.status, entry.kind, entry.reason, entry.position,
  ].filter(Boolean).join(' · '));
  return <Screen>
    <Title>Tanılama</Title>
    <Label muted>Son uygulama olayları bu cihazda tutulur. Parola, müşteri bilgisi ve sunucu adresi kayda eklenmez.</Label>
    <Row>
      <Button title="Geri" onPress={close} />
      <Button title="Paylaş" primary disabled={!lines.length || action.busy} onPress={() => action.run(() => Share.share({
        message: ['Berber Yönetimi · Tanılama', 'Sürüm ' + build, Platform.OS + ' ' + Platform.Version, ...lines].join('\n'),
      }))} />
      <Button title="Temizle" disabled={!lines.length || action.busy} onPress={() => action.run(async () => {
        await clearDiagnostics();
        setEntries(await getDiagnostics());
      })} />
    </Row>
    <Feedback error={action.error} />
    <Box>{lines.length ? lines.map((line, index) => <Label key={index} selectable size={13}>{line}</Label>)
      : <Label muted>Henüz tanılama kaydı yok.</Label>}</Box>
    <Label size={13} muted>Sürüm {build}</Label>
  </Screen>;
}
