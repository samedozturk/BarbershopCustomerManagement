import React, { useContext, useState } from 'react';
import { money, time } from './api';
import { ActionFeedback, Api, Banner, Box, Button, Chip, Divider, Field, Label, Result, Row, Section, useAction, useConfirm, useLoad } from './ui';
import { type } from './theme';
import { servicePicks } from './visit-insights';

export function CustomerInsights({ path, owner, dataVersion, refreshWorkspace }) {
  const card = useLoad(path + '/card', dataVersion);
  const [checking, setChecking] = useState(false);
  const [message, setMessage] = useState('');
  const [editing, setEditing] = useState(false);
  return <Section title="Müşteri kartı">
    <Banner message={message} />
    <Result load={card}>{data => <Box>
      <Label bold>{data.visit_count ? data.visit_count + ' ziyaret · Ortalama harcama ' + money(data.average_spend) : 'Henüz ziyaret yok'}</Label>
      <Label muted>{data.interval_days == null ? 'Sıklık için iki farklı ziyaret günü gerekli.'
        : 'Ortalama ' + data.interval_days.toLocaleString('tr-TR') + ' günde bir geliyor.'}</Label>
      {!!data.last_services.length && <>
        <Divider />
        <Label muted size={type.caption}>Son hizmetler · {time(data.last_visit)}</Label>
        <Label bold>{data.last_services.join(' · ')}</Label>
      </>}
      <Divider />
      <PrivateNote path={path} data={data} editing={editing} setEditing={setEditing}
        saved={() => { setEditing(false); card.refresh(); setMessage('Özel not kaydedildi.'); }} />
    </Box>}</Result>
    {owner && !editing && <Button title={checking ? 'Karşılaştırmayı kapat' : 'Mükerrer misafirleri kontrol et'}
      onPress={() => { setMessage(''); setChecking(!checking); }} />}
    {owner && checking && !editing && <Duplicates path={path} merged={() => {
      setChecking(false);
      setMessage('Misafir geçmişi bu profile aktarıldı.');
      refreshWorkspace();
    }} />}
  </Section>;
}

function PrivateNote({ path, data, editing, setEditing, saved }) {
  const api = useContext(Api);
  const action = useAction();
  const [draft, setDraft] = useState('');
  const [revision, setRevision] = useState(0);
  if (!editing) return <>
    <Label muted size={type.caption}>Özel not · Yalnızca sen görebilirsin</Label>
    {!!data.note && <Label>{data.note}</Label>}
    <Button title={data.note ? 'Notu düzenle' : 'Not ekle'} onPress={() => {
      setRevision(data.revision); setDraft(data.note); setEditing(true); action.clearError();
    }} />
  </>;
  return <>
    <Field label="Özel notum" multiline value={draft} onChangeText={setDraft} editable={!action.busy}
      placeholder="Örneğin yanlar 2 numara" maxLength={Math.max(4000, data.note.length)} />
    <ActionFeedback action={action} />
    <Row>
      <Button title="Vazgeç" disabled={action.busy} onPress={() => setEditing(false)} />
      <Button primary title={draft.trim() ? 'Notu kaydet' : 'Notu sil'}
        disabled={action.busy || action.uncertain || draft === data.note || draft.length > 4000}
        onPress={() => action.run(async () => {
          try {
            await api(path + '/note', { method: 'PUT', body: { note: draft, revision } });
            saved();
          } catch (error) {
            if (error.status === 409) throw new Error('Not değişti. Kartı yenileyip tekrar dene.');
            throw error;
          }
        })} />
    </Row>
  </>;
}

function Duplicates({ path, merged }) {
  const api = useContext(Api);
  const confirm = useConfirm();
  const action = useAction();
  const list = useLoad(path + '/duplicates');
  function merge(item) {
    confirm('İki kayıt aynı kişiye mi ait?',
      item.name + ' kaydının ziyaretleri ve notları ' + item.target_name +
      ' profiline taşınacak. Misafir kaydı kapatılacak ve ona ait yüz örnekleri silinecek. Bu işlem geri alınamaz.',
      () => action.run(async () => {
        try {
          await api(path + '/merge-guest', { method: 'POST', body: {
            guest_id: item.customer_id, version: item.version, confirm: true,
          } });
          merged();
        } catch (error) {
          if ([404, 409].includes(error.status)) {
            list.reload();
            throw new Error('Kayıtlar değişti veya bekleyen oturum ya da yüz kaydı var. İşlemleri tamamladıktan sonra tekrar kontrol et.');
          }
          throw error;
        }
      }), { confirmTitle: 'Birleştir', cancelTitle: 'Vazgeç' });
  }
  return <Box>
    <Label bold>Olası mükerrer kayıtlar</Label>
    <Label muted>En az üç yüz örneği eşleşen misafirler gösterilir. Yalnızca aynı kişi olduğundan eminsen birleştir.</Label>
    <ActionFeedback action={action} checkTitle="Listeyi yenile" onCheck={() => { action.clearError(); list.reload(); }} />
    <Result load={list}>{({ items }) => items.length ? <>
      <Label bold>Kalacak kayıt · {items[0].target_name}</Label>
      <Label>{items[0].target_visits} ziyaret · Son geliş {time(items[0].target_last_visit)}</Label>
      {items.map(item => <React.Fragment key={item.customer_id}>
        <Divider />
        <Label bold>{item.name}</Label>
        <Label>{item.visits} ziyaret · Son geliş {time(item.last_visit)}</Label>
        {!!item.last_services.length && <Label muted>Son hizmetler · {item.last_services.join(' · ')}</Label>}
        <Button title="Bu profile aktar" disabled={action.busy || action.uncertain || list.loading} onPress={() => merge(item)} />
      </React.Fragment>)}
    </> : <Label>Yeterli eşleşme bulunamadı.</Label>}</Result>
  </Box>;
}

export function ServiceSuggestions({ path, catalog, ids, toggle, locked }) {
  const card = useLoad(path + '/card');
  const choices = servicePicks(card.data?.suggestions, catalog);
  if (!choices.length) return null;
  return <Box highlighted>
    <Label bold>Geçmişe göre önerilenler</Label>
    <Label muted size={type.caption}>Son {Math.min(card.data.visit_count, 5)} ziyaretten · Eklemek için dokun</Label>
    <Row>{choices.map(item => <Chip key={item.service_id} selected={ids.includes(item.service_id)}
      disabled={locked} onPress={() => toggle(item.service_id)}
      title={item.name + ' · ' + item.uses + ' kez · ' + money(item.current_price)} />)}</Row>
  </Box>;
}
