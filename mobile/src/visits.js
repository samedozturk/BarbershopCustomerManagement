import React, { useContext, useEffect, useState } from 'react';
import { money, parseApiTime, query, time } from './api';
import { Api, Box, Button, Feedback, Field, Label, Pagination, Result, Row, Screen, Section, Title, confirm, useAction, useLoad } from './ui';

function phoneDigits(input) {
  let digits = input.replace(/\D/g, '');
  if (input.startsWith('+90') || (digits.length === 12 && digits.startsWith('90'))) digits = digits.slice(2);
  if (digits.startsWith('0')) digits = digits.slice(1);
  return digits;
}

function PhoneField({ value, onChangeText, original = '' }) {
  const normalized = phoneDigits(value);
  const legacy = value === original && !!value && (normalized.length > 10 || !/^(?:\+90|0)?[\d ()-]+$/.test(value));
  const groups = [normalized.slice(0, 3), normalized.slice(3, 6), normalized.slice(6, 8), normalized.slice(8)];
  const display = legacy ? value : groups.filter(Boolean).join(' ');
  const invalid = value !== original && value.length > 0 && !validPhone(value);
  return <>
    <Field label="Telefon (isteğe bağlı)" prefix={legacy ? undefined : '+90'} placeholder="5XX XXX XX XX" keyboardType="phone-pad"
      autoComplete="tel-national" value={display} onChangeText={text => onChangeText(phoneDigits(text).slice(0, 10))} />
    {invalid && <Label size={13} muted>Başında 0 olmadan 10 hane gir.</Label>}
  </>;
}

function validPhone(value) {
  return !value || /^[2-9]\d{9}$/.test(phoneDigits(value));
}

function CustomerSearch({ prefix, select }) {
  const [input, setInput] = useState('');
  const [search, setSearch] = useState('');
  const [page, setPage] = useState(1);
  useEffect(() => {
    const timer = setTimeout(() => { setSearch(input.trim()); setPage(1); }, 300);
    return () => clearTimeout(timer);
  }, [input]);
  const list = useLoad(prefix + '/customers?' + query({ q: search, page }));
  return <>
    <Field label="Müşteri ara" placeholder="Ad veya telefon" value={input} onChangeText={setInput} />
    <Result load={list}>{data => <>
      {!data.items?.length && <Label muted>Müşteri bulunamadı.</Label>}
      {data.items?.map(customer => <Button key={customer.customer_id}
        title={customer.phone ? customer.name + ' · ' + customer.phone : customer.name}
        onPress={() => select(customer)} />)}
      <Pagination data={data} setPage={setPage} />
    </>}</Result>
  </>;
}

export function Customers({ prefix, owner, go, customer }) {
  if (customer) return <CustomerDetail key={customer.customer_id} {...{ prefix, owner, go, customer }} />;
  return <Screen>
    <Title>Müşteriler</Title>
    <CustomerSearch prefix={prefix} select={customer => go('customers', { customer })} />
    <Button title="Yeni müşteriyle ziyaret kaydet" onPress={() => go('form', { startNew: true })} />
  </Screen>;
}

const returnStates = {
  insufficient_history: 'Tahmin için yeterli ziyaret geçmişi yok.',
  missing_records: 'Ziyaret geçmişinde eksik kayıt var.',
  estimate_elapsed: 'Son tahmini dönüş aralığı geçti.',
  unavailable: 'Dönüş tahmini henüz hazır değil.',
};

function CustomerDetail({ prefix, owner, go, customer }) {
  const api = useContext(Api);
  const [profile, setProfile] = useState(customer);
  const [editing, setEditing] = useState(false);
  const [name, setName] = useState(customer.name);
  const [phone, setPhone] = useState(customer.phone ?? '');
  const action = useAction();
  const path = prefix + '/customers/' + customer.customer_id;
  const forecast = useLoad(path + '/forecasts/return');
  return <Screen>
    <Row><Button title="Müşterilere dön" onPress={() => go('customers')} /></Row>
    <Title>{profile.name}</Title>
    {profile.phone && <Label muted>{profile.phone}</Label>}
    <Row>
      <Button primary title="Yeni ziyaret" onPress={() => go('form', { customer: profile })} />
      <Button title="Bilgileri düzenle" selected={editing} onPress={() => setEditing(!editing)} />
    </Row>
    {editing && <Box>
      <Field label="Ad" value={name} onChangeText={setName} />
      <PhoneField value={phone} onChangeText={setPhone} original={profile.phone ?? ''} />
      <Button title="Değişiklikleri kaydet" disabled={!name.trim() || (phone !== (profile.phone ?? '') && !validPhone(phone)) || action.busy} onPress={() => action.run(async () => {
        const values = { name: name.trim(), phone: phone === (profile.phone ?? '') ? profile.phone ?? null : phone || null };
        await api(path, { method: 'PUT', body: values });
        setProfile({ ...profile, ...values });
        setEditing(false);
      })} />
    </Box>}
    <Feedback error={action.error} />
    <Section title="Dönüş tahmini">
      <Result load={forecast}>{data => data.forecast ? <Box>
        {data.forecast.estimated_date && <Label>Tahmini tarih · {data.forecast.estimated_date}</Label>}
        <Label>Beklenen aralık · {data.forecast.from} – {data.forecast.through}</Label>
        <Label muted>{data.forecast.method === 'median' ? 'Geçmiş ziyaret aralıklarına göre' : 'Dönüş zamanlama modeline göre'}</Label>
      </Box> : <Label muted>{returnStates[data.status] ?? returnStates.unavailable}</Label>}</Result>
    </Section>
    <Section title="Ziyaret geçmişi"><VisitList prefix={prefix} path={path + '/visits'} go={go} profile={profile} /></Section>
    {owner && <Button title="Müşteri profilini sil" danger disabled={action.busy} onPress={() => confirm(
      'Müşteri profilini sil', 'Ad ve telefon bilgileri silinecek. Ziyaret ve gelir kayıtları korunacak.',
      () => action.run(async () => { await api(path, { method: 'DELETE' }); go('customers'); }),
    )} />}
  </Screen>;
}

export function Visits({ prefix, go, message }) {
  return <Screen>
    <Title>Ziyaretler</Title>
    {message && <Label accessibilityRole="alert">{message}</Label>}
    <Row><Button title="Yeni ziyaret" primary onPress={() => go('form')} /></Row>
    <VisitList prefix={prefix} path={prefix + '/visits'} go={go} />
  </Screen>;
}

function VisitList({ prefix, path, go, profile }) {
  const [page, setPage] = useState(1);
  const list = useLoad(path + '?' + query({ page }));
  return <>
    <Row><Button title="Listeyi yenile" onPress={list.reload} /></Row>
    <Result load={list}>{data => <>
      {!data.items?.length && <Label muted>Henüz ziyaret kaydı yok.</Label>}
      {data.items?.map(visit => <VisitCard key={visit.visit_id} {...{ visit, prefix, profile, go }}
        removed={() => data.items.length === 1 && page > 1 ? setPage(page - 1) : list.reload()} />)}
      <Pagination data={data} setPage={setPage} />
    </>}</Result>
  </>;
}

const ratings = [
  ['low', 'Düşük'], ['medium', 'Orta'], ['high', 'Yüksek'], ['unsure', 'Emin değilim'],
];

function VisitCard({ visit, prefix, profile, go, removed }) {
  const api = useContext(Api);
  const action = useAction();
  const [expanded, setExpanded] = useState(false);
  const [rating, setRating] = useState(null);
  const path = prefix + '/visits/' + visit.visit_id;
  const canEdit = visit.can_edit ?? true;
  const canRate = visit.can_rate_return ?? true;
  return <Box>
    <Label bold>{visit.customer_name}</Label>
    <Label muted>{time(visit.visited_at)}</Label>
    <Label>{visit.services?.map(service => service.name).join(', ')} · {money(visit.total_amount)}</Label>
    {(canEdit || canRate) && <Row><Button title={expanded ? 'İşlemleri gizle' : 'İşlemler'} onPress={() => setExpanded(!expanded)} /></Row>}
    {expanded && <>
      {canEdit && <Row>
        <Button title="Düzenle" onPress={() => go('form', { visit, customer: profile })} />
        <Button title="Ziyareti iptal et" danger disabled={action.busy} onPress={() => confirm('Ziyareti iptal et', 'Bu ziyaret geçmişten ve gelir toplamından çıkarılacak.', () => action.run(async () => {
          await api(path, { method: 'DELETE' });
          removed();
        }))} />
      </Row>}
      {canRate && <>
      <Label bold>30 gün içinde dönme ihtimali</Label>
      <Row>{ratings.map(([key, label]) => <Button key={key} title={label} selected={rating === key} disabled={action.busy}
        onPress={() => action.run(async () => {
          await api(path + '/return-rating', { method: 'PUT', body: { likelihood: key } });
          setRating(key);
        })} />)}</Row>
      {rating && <Label size={14} muted>Değerlendirme kaydedildi.</Label>}
      </>}
      <Feedback error={action.error} />
    </>}
  </Box>;
}

function visitTime(value) {
  const date = parseApiTime(value);
  if (!date) return '';
  return new Date(date.getTime() + 3 * 60 * 60 * 1000).toISOString().slice(0, 16).replace('T', ' ');
}

export function VisitForm({ prefix, go, customer, visit, session, startNew, done }) {
  const api = useContext(Api);
  const services = useLoad(prefix + '/services');
  const action = useAction();
  const [selected, setSelected] = useState(customer ?? (visit ? { customer_id: visit.customer_id, name: visit.customer_name } : session?.suggested_customer_id && session?.suggested_customer_name
    ? { customer_id: session.suggested_customer_id, name: session.suggested_customer_name } : null));
  const [isNew, setIsNew] = useState(Boolean(startNew));
  const [name, setName] = useState('');
  const [phone, setPhone] = useState('');
  const [date, setDate] = useState(visitTime(visit?.visited_at));
  const [ids, setIds] = useState(visit?.services.map(service => service.service_id) ?? []);
  const existing = visit?.services ?? [];
  const catalog = services.data ?? [];
  const options = [...catalog.filter(service => service.active || existing.some(item => item.service_id === service.service_id)),
    ...existing.filter(item => !catalog.some(service => service.service_id === item.service_id)).map(item => ({ ...item, active: false }))];
  const total = ids.reduce((sum, id) => sum + Math.round(Number(existing.find(s => s.service_id === id)?.price ?? options.find(s => s.service_id === id)?.current_price ?? 0) * 100), 0);
  const canSave = (isNew ? name.trim() && validPhone(phone) : selected || visit) && ids.length && !services.loading && !services.error;
  const uncertain = action.error?.uncertain;
  const back = () => go(session ? 'sessions' : 'visits');

  function submit() {
    return action.run(async () => {
      if (visit) {
        const body = {};
        if (selected && selected.customer_id !== visit.customer_id) body.customer_id = selected.customer_id;
        if (date !== visitTime(visit.visited_at)) {
          const timestamp = date.trim().replace(' ', 'T') + ':00+03:00';
          if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:00\+03:00$/.test(timestamp)
            || !Number.isFinite(Date.parse(timestamp)) || visitTime(timestamp) !== date.trim()) {
            throw new Error('Tarih ve saati YYYY-AA-GG SS:DD biçiminde girin.');
          }
          body.visited_at = timestamp;
        }
        if (ids.length !== existing.length || ids.some(id => !existing.some(s => s.service_id === id))) body.service_ids = ids;
        if (!Object.keys(body).length) throw new Error('Kaydedilecek bir değişiklik yok.');
        await api(prefix + '/visits/' + visit.visit_id, { method: 'PATCH', body });
        done('Ziyaret güncellendi.');
      } else {
        const body = isNew ? { new_customer: { name: name.trim(), phone: phone || null } } : { customer_id: selected.customer_id };
        const path = session ? '/service-sessions/' + session.session_id + '/confirm' : '/visits';
        try {
          await api(prefix + path, { method: 'POST', body: { ...body, service_ids: ids } });
          done(session ? 'Hizmet oturumu onaylandı.' : 'Ziyaret kaydedildi.');
        } catch (error) {
          if (session && error.status === 409) { go('sessions', { conflict: true }); return; }
          throw error;
        }
      }
    });
  }

  return <Screen>
    <Row><Button title="Geri" disabled={action.busy} onPress={back} /></Row>
    <Title>{visit ? 'Ziyareti düzenle' : session ? 'Oturumu onayla' : 'Yeni ziyaret'}</Title>
    <Section title="Müşteri">
      {!visit && <Row>
        <Button title="Mevcut müşteri" selected={!isNew} onPress={() => setIsNew(false)} />
        <Button title="Yeni müşteri" selected={isNew} onPress={() => setIsNew(true)} />
      </Row>}
      {isNew ? <>
        <Field label="Müşteri adı" value={name} onChangeText={setName} />
        <PhoneField value={phone} onChangeText={setPhone} />
      </> : selected ? <Box>
        <Label bold>{selected.name}</Label>
        <Row><Button title="Müşteriyi değiştir" onPress={() => setSelected(null)} /></Row>
      </Box> : <CustomerSearch prefix={prefix} select={setSelected} />}
    </Section>
    {visit && <Field label="Ziyaret zamanı (İstanbul)" placeholder="YYYY-AA-GG SS:DD" value={date} onChangeText={setDate} />}
    {session && <Label muted>Oturum bitişi · {time(session.ended_at)}</Label>}
    <Section title="Hizmetler">
      <Result load={services}>{() => options.length ? options.map(service => {
        const id = service.service_id;
        const selected = ids.includes(id);
        const previous = existing.find(item => item.service_id === id);
        return <Button key={id} selected={selected} disabled={!service.active && !selected && !previous}
          title={service.name + ' · ' + money(previous?.price ?? service.current_price) + (service.active ? '' : ' · Pasif')}
          onPress={() => setIds(ids => selected ? ids.filter(value => value !== id) : [...ids, id])} />;
      }) : <Label muted>Aktif hizmet yok. İşletme sahibi Yönetim bölümünden hizmet ekleyebilir.</Label>}</Result>
    </Section>
    <Label bold>Toplam · {money(total / 100)}</Label>
    <Feedback error={action.error} />
    {uncertain && <Button title="Ziyaret listesini kontrol et" onPress={() => go('visits')} />}
    <Button primary title={action.busy ? 'Kaydediliyor…' : 'Kaydet'} disabled={!canSave || action.busy || uncertain} onPress={submit} />
  </Screen>;
}

export function Sessions({ prefix, go, conflict }) {
  const api = useContext(Api);
  const list = useLoad(prefix + '/service-sessions');
  const action = useAction();
  return <Screen>
    <Row><Button title="Özete dön" onPress={() => go('home')} /></Row>
    <Title>Bekleyen oturumlar</Title>
    {conflict && <Label muted>Oturum başka bir işlemde sonuçlandı. Liste güncellendi.</Label>}
    <Feedback error={action.error} />
    <Row><Button title="Listeyi yenile" onPress={list.reload} /></Row>
    <Result load={list}>{data => data?.length ? data.map(session => <Box key={session.session_id}>
      <Label bold>{session.suggested_customer_name ?? 'Müşteri seçilmedi'}</Label>
      <Label muted>{time(session.started_at)} – {time(session.ended_at)}</Label>
      <Row>
        <Button title="İncele" onPress={() => go('form', { session })} />
        <Button title="Reddet" danger disabled={action.busy} onPress={() => confirm('Oturumu reddet', 'Oturum onay listesinden çıkarılacak.', () => action.run(async () => {
          try { await api(prefix + '/service-sessions/' + session.session_id + '/dismiss', { method: 'POST' }); }
          finally { list.reload(); }
        }))} />
      </Row>
    </Box>) : <Label muted>Onay bekleyen oturum yok.</Label>}</Result>
  </Screen>;
}
