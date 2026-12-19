import React, { useContext, useEffect, useRef, useState } from 'react';
import { AppState, Linking, StyleSheet, View } from 'react-native';
import { useIsFocused } from '@react-navigation/native';
import { CameraView, useCameraPermissions } from 'expo-camera';
import { manipulateAsync, SaveFormat } from 'expo-image-manipulator';
import { File } from 'expo-file-system';
import {
  ActionFeedback, Api, Banner, Box, Button, Label, Result, Row, Screen, Title, useAction, useConfirm,
} from './ui';

const poses = [
  'Karşıya bak.', 'Karşıya bak ve telefonu sabit tut.',
  'Başını hafifçe sağa çevir.', 'Başını hafifçe sola çevir.', 'Tekrar karşıya bak.',
];

function delay(ms) {
  return new Promise(resolve => setTimeout(resolve, ms));
}

export function EmployeeFaces({ prefix, faceStatus }) {
  const api = useContext(Api);
  const confirm = useConfirm();
  const removal = useAction();
  const focused = useIsFocused();
  const [permission, requestPermission] = useCameraPermissions();
  const camera = useRef(null);
  const activeScan = useRef(null);
  const [preview, setPreview] = useState(false);
  const [ready, setReady] = useState(false);
  const [phase, setPhase] = useState('');
  const [message, setMessage] = useState(null);

  function stop() {
    activeScan.current?.abort();
    setPreview(false);
    setReady(false);
    setPhase('');
  }

  useEffect(() => {
    if (!focused) stop();
    const subscription = AppState.addEventListener('change', state => {
      if (state !== 'active') stop();
    });
    return () => {
      subscription.remove();
      activeScan.current?.abort();
    };
  }, [focused, prefix]);

  async function openCamera() {
    setMessage(null);
    try {
      const access = permission?.granted ? permission : await requestPermission();
      if (access.granted) {
        setReady(false);
        setPreview(true);
      } else {
        setMessage('Yüzünü taramak için kamera izni gerekiyor.');
      }
    } catch {
      setMessage('Kamera izni kontrol edilemedi. Tekrar deneyin.');
    }
  }

  async function scan(revision) {
    if (activeScan.current || !ready) return;
    const controller = new AbortController();
    activeScan.current = controller;
    const files = new Set();
    function checkActive() {
      if (controller.signal.aborted) throw new Error('Tarama iptal edildi.');
    }
    const body = new FormData();
    body.append('revision', String(revision));
    try {
      for (let i = 0; i < poses.length; i += 1) {
        for (let countdown = 2; countdown > 0; countdown -= 1) {
          checkActive();
          setPhase(`${i + 1}/5 · ${poses[i]} ${countdown}`);
          await delay(700);
        }
        checkActive();
        const photo = await camera.current.takePictureAsync({ quality: 0.8, exif: false });
        files.add(photo.uri);
        checkActive();
        const resize = photo.width >= photo.height
          ? { width: Math.min(photo.width, 1280) }
          : { height: Math.min(photo.height, 1280) };
        const frame = await manipulateAsync(photo.uri, [{ resize }], { compress: 0.7, format: SaveFormat.JPEG });
        files.add(frame.uri);
        checkActive();
        body.append('frame', { uri: frame.uri, name: `frame-${i + 1}.jpg`, type: 'image/jpeg' });
      }
      setPreview(false);
      setPhase('Görüntüler kontrol ediliyor…');
      await api(prefix + '/employees/me/face-scan', { method: 'POST', body, signal: controller.signal });
      if (!controller.signal.aborted) setMessage('Yüz kaydın hazır.');
    } catch (error) {
      if (!controller.signal.aborted) setMessage(error.message || 'Kamera görüntüsü alınamadı.');
    } finally {
      for (const path of files) {
        try { new File(path).delete(); } catch { /* File may already have been removed by the OS. */ }
      }
      activeScan.current = null;
      if (!controller.signal.aborted) {
        setPreview(false);
        setPhase('');
        setReady(false);
      }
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
        <Label>Yüzünü ortala, ışık önden gelsin ve kadrajda yalnız sen ol.</Label>
        <View style={styles.preview}>
          <CameraView ref={camera} facing="front" mode="picture" mute style={StyleSheet.absoluteFill}
            onCameraReady={() => setReady(true)} onMountError={() => {
              stop();
              setMessage('Kamera açılamadı. Kamerayı kullanan diğer uygulamaları kapatıp tekrar deneyin.');
            }} />
          <View pointerEvents="none" style={styles.guide} />
        </View>
        {phase && <Label>{phase}</Label>}
        <Row>
          <Button primary title="Taramayı başlat" disabled={!ready || Boolean(phase)} onPress={() => scan(state.revision)} />
          <Button title="Vazgeç" onPress={stop} />
        </Row>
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
  preview: { height: 320, overflow: 'hidden', alignItems: 'center', justifyContent: 'center', borderRadius: 16 },
  guide: { width: '52%', maxWidth: 205, height: '74%', borderRadius: 140, borderWidth: 2, borderColor: '#fff' },
});
