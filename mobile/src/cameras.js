import React, { useContext, useEffect, useState } from 'react';
import { AppState } from 'react-native';
import { useIsFocused } from '@react-navigation/native';
import { randomUUID } from 'expo-crypto';
import { useDraftGuard } from './navigation';
import {
  ActionFeedback, Api, Banner, Box, Button, Chip, Field, Label, Result, Row, Screen, Section, Title,
  useAction, useConfirm, useLoad,
} from './ui';

export function CameraAssignments({ prefix }) {
  const api = useContext(Api);
  const confirm = useConfirm();
  const list = useLoad(prefix + '/service-chairs');
  const [selected, setSelected] = useState(null);
  const [address, setAddress] = useState('');
  const [notice, setNotice] = useState(null);
  const action = useAction();
  const chair = list.data?.find(item => item.membership_id === selected);
  const canEdit = Boolean(chair) && !action.busy && !list.loading;
  useDraftGuard(Boolean(chair) && address !== (chair.stream_url ?? ''), action.busy);

  async function save(remove) {
    setNotice(null);
    const path = prefix + '/service-chairs/' + selected;
    try {
      if (remove) {
        await api(path + '?assignment_id=' + chair.assignment_id, { method: 'DELETE' });
        setAddress('');
      } else {
        const saved = await api(path, {
          method: 'PUT', body: { stream_url: address, assignment_id: chair.assignment_id },
        });
        setAddress(saved.stream_url);
      }
      setNotice(remove ? 'Kamera ataması kaldırıldı.' : 'Kamera adresi kaydedildi.');
      list.reload();
    } catch (error) {
      if (error.code === 'assignment_changed' || error.uncertain) list.refresh();
      throw error;
    }
  }

  return <Screen refresh={[list]}>
    <Title>Kamera atamaları</Title>
    <Banner message={notice} />
    <ActionFeedback action={action} checkTitle="Kamera atamalarını kontrol et" onCheck={() => {
      action.clearError();
      list.reload();
    }} />
    <Result load={list} empty="Aktif üye yok.">{items => <Box>
      <Label bold>Üye</Label>
      <Row>{items.map(item => <Chip key={item.membership_id} title={item.email}
        selected={selected === item.membership_id} disabled={action.busy}
        onPress={() => {
          setSelected(item.membership_id);
          setAddress(item.stream_url ?? '');
          setNotice(null);
          action.clearError();
        }} />)}</Row>
      {chair && <>
        {chair.camera_key && !chair.stream_url && <Label muted>Adres gerekli</Label>}
        <Field label="Kamera IP veya yayın adresi" value={address} editable={canEdit} autoCapitalize="none"
          autoCorrect={false} placeholder="192.168.1.50" help="IP Webcam için IP adresi yeterli. Özel port örneği 192.168.1.50:9000" onChangeText={setAddress} />
        <Row>
          <Button primary title="Kaydet" disabled={!canEdit || !address.trim()} onPress={() => action.run(() => save(false))} />
          {chair.assignment_id && <Button title="Kaldır" danger disabled={!canEdit} onPress={() => confirm(
            'Kamera atamasını kaldır', 'Üyenin kamera ataması kaldırılacak.', () => action.run(() => save(true)),
          )} />}
        </Row>
      </>}
    </Box>}</Result>
  </Screen>;
}

const enrollmentErrors = {
  camera_offline: 'Kamera yayını alınamadı.',
  no_face: 'Kamerada yüz bulunamadı.',
  ambiguous_face: 'Koltukta tek kişi olduğundan emin olun.',
  low_quality: 'Işığı ve kamera açısını kontrol edin.',
  model_unavailable: 'Yüz modeli şu anda kullanılamıyor.',
  assignment_changed: 'Kamera ataması değişti.',
  expired: 'Yüz kaydı için ayrılan süre doldu.',
};

export function FaceEnrollment({ prefix, customerID, jobs }) {
  const api = useContext(Api);
  const sources = useLoad(prefix + '/face-enrollment-sources');
  const path = prefix + '/customers/' + customerID + '/face-enrollments';
  const isFocused = useIsFocused();
  const [appState, setAppState] = useState(AppState.currentState);
  const [entry, setEntry] = useState(() => jobs.get(path));
  const [selected, setSelected] = useState(null);
  const [pollError, setPollError] = useState(null);
  const [retry, setRetry] = useState(0);
  const action = useAction();

  useEffect(() => {
    const listener = AppState.addEventListener('change', setAppState);
    return () => listener.remove();
  }, []);

  const pending = entry?.status === 'pending' || entry?.status === 'uncertain';
  const jobID = entry?.id;
  useEffect(() => {
    if (!pending || !isFocused || (appState && appState !== 'active')) return;
    const controller = new AbortController();
    let timer;
    async function poll() {
      try {
        const job = await api(path + '/' + jobID, { signal: controller.signal });
        if (controller.signal.aborted) return;
        jobs.set(path, job);
        setEntry(job);
        setPollError(null);
        if (job.status === 'pending') timer = setTimeout(poll, 2000);
      } catch (error) {
        if (controller.signal.aborted) return;
        setPollError(error.message);
        if (!(error.status >= 400 && error.status < 500 && error.status !== 429)) {
          timer = setTimeout(poll, 2000);
        }
      }
    }
    void poll();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [api, appState, isFocused, jobID, jobs, path, pending, retry]);

  if (sources.error?.status === 404) return null;
  return <Section title="Yüz kaydı">
    <Result load={sources} empty="Önce kamera atanmalı.">{items => {
      const assignment = items.length === 1 ? items[0].assignment_id : selected;
      async function start(previous) {
        const job = previous ?? { id: randomUUID(), assignment, status: 'uncertain' };
        try {
          const saved = await api(path, {
            method: 'POST', body: { assignment_id: job.assignment, request_id: job.id },
          });
          jobs.set(path, saved);
          setEntry(saved);
          setPollError(null);
        } catch (error) {
          if (error.uncertain) {
            jobs.set(path, job);
            setEntry(job);
          }
          throw error;
        }
      }
      return <Box>
        <Label muted>Koltukta tek kişi olsun ve kameraya bakın.</Label>
        {items.length > 1 && <Row>{items.map(item => <Chip key={item.assignment_id} title={item.label}
          selected={assignment === item.assignment_id} disabled={pending || action.busy}
          onPress={() => setSelected(item.assignment_id)} />)}</Row>}
        {pending && <Label>Yüz kaydı bekleniyor.</Label>}
        {entry?.status === 'succeeded' && <Banner message="Yüz kaydı tamamlandı." />}
        {['failed', 'expired'].includes(entry?.status) && <Banner tone="warning"
          message={enrollmentErrors[entry.error_code] ?? 'Yüz kaydı tamamlanamadı.'} />}
        {pollError && <Banner tone="warning" message={pollError} />}
        <ActionFeedback action={action} checkTitle="Kayıt durumunu kontrol et" onCheck={() => {
          action.clearError();
          setRetry(value => value + 1);
        }} />
        {entry?.status === 'uncertain' && pollError && <Button title="Aynı kaydı tekrar gönder"
          disabled={action.busy} onPress={() => action.run(() => start(entry))} />}
        <Button title="Kameradan yüz kaydet" disabled={!assignment || pending || action.busy}
          onPress={() => action.run(() => start(null))} />
      </Box>;
    }}</Result>
  </Section>;
}
