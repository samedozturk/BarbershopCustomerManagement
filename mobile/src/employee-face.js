import React, { useContext, useEffect, useRef, useState } from 'react';
import { AppState, Linking, StyleSheet, View } from 'react-native';
import { useIsFocused } from '@react-navigation/native';
import { useCameraPermissions } from 'expo-camera';
import { requireNativeView, requireOptionalNativeModule } from 'expo';
import { createGuide, uploadScan } from './face-guide';
import {
  ActionFeedback, Api, Banner, Box, Button, Label, Result, Row, Screen, Title, useAction, useConfirm,
} from './ui';

const GuideView = requireOptionalNativeModule('FaceGuide') ? requireNativeView('FaceGuide') : null;

export function EmployeeFaces({ prefix, faceStatus }) {
  const api = useContext(Api);
  const confirm = useConfirm();
  const removal = useAction();
  const focused = useIsFocused();
  const [permission, requestPermission] = useCameraPermissions();
  const guide = useRef(null);
  const activeScan = useRef(null);
  const [preview, setPreview] = useState(false);
  const [progress, setProgress] = useState(null);
  const [phase, setPhase] = useState('');
  const [message, setMessage] = useState(null);

  function stop() {
    activeScan.current?.abort();
    setPreview(false);
    guide.current = null;
    setPhase('');
  }

  useEffect(() => {
    if (!focused) stop();
    const subscription = AppState.addEventListener('change', state => {
      if (state !== 'active') stop();
    });
    return () => {
      subscription.remove();
      guide.current = null;
      activeScan.current?.abort();
    };
  }, [focused, prefix]);

  async function openCamera() {
    if (!GuideView) {
      setMessage('Canlı tarama için güncel uygulamayı yükle.');
      return;
    }
    setMessage(null);
    try {
      const access = permission?.granted ? permission : await requestPermission();
      if (access.granted) {
        guide.current = createGuide();
        setProgress({ instruction: 'Karşıya bak.', completed: 0 });
        setPreview(true);
      } else {
        setMessage('Yüzünü taramak için kamera izni gerekiyor.');
      }
    } catch {
      setMessage('Kamera izni kontrol edilemedi. Tekrar deneyin.');
    }
  }

  async function observe({ nativeEvent }, revision) {
    if (!guide.current || activeScan.current || !focused) return;
    if (nativeEvent.error) {
      stop();
      setMessage('Kamera veya yüz algılama açılamadı. Kamerayı kullanan uygulamaları kapatıp tekrar dene.');
      return;
    }
    const result = guide.current(nativeEvent, Date.now());
    if (!result.frames) {
      setProgress(result);
      return;
    }
    guide.current = null;
    setPreview(false);
    const controller = new AbortController();
    activeScan.current = controller;
    setPhase('Yüz kaydın doğrulanıyor…');
    try {
      await uploadScan(api, prefix, revision, result.frames, controller.signal);
      if (!controller.signal.aborted) setMessage('Yüz kaydın hazır.');
    } catch (error) {
      if (!controller.signal.aborted) setMessage(error.message);
    } finally {
      activeScan.current = null;
      setPhase('');
      faceStatus.refresh();
    }
  }

  return <Screen refresh={[faceStatus]}>
    <Title>Çalışan yüzü</Title>
    <Banner message={message} />
    <ActionFeedback action={removal} checkTitle="Yüz kaydını kontrol et" onCheck={() => {
      removal.clearError();
      faceStatus.refresh();
    }} />
    <Result load={faceStatus}>{state => <Box>
      {preview && focused ? <>
        <Label bold>{progress.instruction}</Label>
        <View style={styles.preview}>
          <GuideView style={StyleSheet.absoluteFill} onObservation={event => observe(event, state.revision)} />
          <View pointerEvents="none" style={styles.guide} />
        </View>
        <View style={styles.steps}>
          {[0, 1, 2, 3, 4].map(index => <View key={index}
            style={[styles.step, index < progress.completed && styles.done]} />)}
        </View>
        <Label muted>Telefonu dik ve sabit tut. Işık önden gelsin.</Label>
        <Button title="Vazgeç" onPress={stop} />
      </> : <>
        <Label>{state.status === 'ready' ? 'Yüz kaydın hazır.'
          : state.status === 'needs_refresh' ? 'Mevcut yüz kaydı yetersiz veya eski. Yeni bir tarama yap.'
            : 'Koltuk kamerasının seni çalışan olarak tanıması için yüzünü kaydet.'}</Label>
        {phase && <Label>{phase}</Label>}
        <Row>
          <Button primary title={state.has_record ? 'Yüz kaydımı yenile' : 'Yüzümü kaydet'}
            disabled={Boolean(phase) || faceStatus.loading || removal.busy || removal.uncertain} onPress={openCamera} />
          {permission && !permission.granted && !permission.canAskAgain &&
            <Button title="Ayarları aç" onPress={() => Linking.openSettings()} />}
          {state.has_record && <Button title="Yüz kaydımı kaldır" danger
            disabled={Boolean(phase) || faceStatus.loading || removal.busy || removal.uncertain} onPress={() => confirm(
              'Yüz kaydını kaldır', 'Koltuk kamerasının seni tanıması için yeniden yüz kaydı oluşturman gerekecek.',
              () => removal.run(async () => {
                try {
                  await api(prefix + '/employees/me/face-enrollments', { method: 'DELETE' });
                  setMessage('Yüz kaydın kaldırıldı.');
                } finally {
                  faceStatus.refresh();
                }
              }),
            )} />}
        </Row>
      </>}
    </Box>}</Result>
  </Screen>;
}

const styles = StyleSheet.create({
  steps: { flexDirection: 'row', gap: 5 },
  step: { flex: 1, height: 5, borderRadius: 4, backgroundColor: '#92929255' },
  done: { backgroundColor: '#2a985b' },
  preview: { height: 320, aspectRatio: 0.75, alignSelf: 'center', overflow: 'hidden', alignItems: 'center', justifyContent: 'center', borderRadius: 16 },
  guide: { width: '52%', maxWidth: 205, height: '74%', borderRadius: 140, borderWidth: 2, borderColor: '#fff' },
});
