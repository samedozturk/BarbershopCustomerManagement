import { dismissalSelection, reviewKey, splitSessions } from './session-notices';
import { quickApproval } from './chair-status';
import React, { useContext, useEffect, useRef, useState } from 'react';
import { AppState, Pressable, StyleSheet, View } from 'react-native';
import Ionicons from '@expo/vector-icons/Ionicons';
import { useIsFocused } from '@react-navigation/native';
import { CustomerInsights, ServiceSuggestions } from './customer-insights';
import { FaceEnrollment } from './cameras';
import { SafeAreaView } from 'react-native-safe-area-context';
import { useAutoRefresh, useDraftGuard } from './navigation';
import { formatPhone, addDays, istanbulDateTime, money, query, time, today, visitHistoryPath, visitTime } from './api';
import { ProbabilityChart } from './charts';
import { ActionFeedback, Api, Banner, Box, Button, Chip, Field, Label, ListItem, Pagination, Result, Row, Screen, Section, Stack, Theme, Title, useConfirm, useAction, useLoad } from './ui';
import { radius, space, type } from './theme';
import { CustomerPeriodFilter, VisitDayFilter } from './visit-filters';
import { FilterDialog, FilterOptions } from './filter-dialog';
import { segmentLabels } from './customer-segments';
import { VisitDateTime } from './visit-date-time';

function phoneDigits(input) {
  let digits = input.replace(/\D/g, '');
  if (input.startsWith('+90') || (digits.length === 12 && digits.startsWith('90'))) digits = digits.slice(2);
  if (digits.startsWith('0')) digits = digits.slice(1);
  return digits;
}

function PhoneField({ value, onChangeText, original = '', editable }) {
  const normalized = phoneDigits(value);
  const legacy = value === original && !!value && (normalized.length > 10 || !/^(?:\+90|0)?[\d ()-]+$/.test(value));
  const groups = [normalized.slice(0, 3), normalized.slice(3, 6), normalized.slice(6, 8), normalized.slice(8)];
  const display = legacy ? value : groups.filter(Boolean).join(' ');
  const invalid = value !== original && value.length > 0 && !validPhone(value);
  return <>
    <Field label="Telefon (isteğe bağlı)" prefix={legacy ? undefined : '+90'} placeholder="5XX XXX XX XX" keyboardType="phone-pad"
      autoComplete="tel-national" editable={editable} value={display} onChangeText={text => onChangeText(phoneDigits(text).slice(0, 10))}
      error={invalid ? 'Başında 0 olmadan 10 hane gir.' : undefined} />
  </>;
}

function CustomerNameField({ value, onChangeText, editable }) {
  return <Field label="Müşteri adı" value={value} onChangeText={onChangeText} editable={editable}
    error={value && !value.trim() ? 'Müşteri adı boş olamaz.' : undefined} />;
}

function validPhone(value) {
  return !value || /^[2-9]\d{9}$/.test(phoneDigits(value));
}

const returnHorizons = [30, 60, 120];
const formatProbability = value => Number(value).toLocaleString('tr-TR', { style: 'percent', maximumFractionDigits: 1 });

function ReturnProbabilities({ probabilities }) {
  if (!probabilities) return <Label muted>Geri dönüş olasılığı için yeterli veri yok.</Label>;
  return <Stack>
    <Label muted>Son ziyaretten itibaren geri dönüş olasılığı</Label>
    <ProbabilityChart rows={returnHorizons.map(days => ({
      label: days + ' gün', value: probabilities[days], detail: formatProbability(probabilities[days]),
    }))} />
  </Stack>;
}

function CustomerSegment({ customer }) {
  const palette = useContext(Theme);
  const label = segmentLabels[customer.segment];
  const days = customer.days_since_last_visit;
  const elapsed = days === 0 ? 'bugün' : days + ' gün önce';
  const timestamp = customer.last_visit_at ? time(customer.last_visit_at) : null;
  const lastVisit = days == null ? 'Henüz ziyaret kaydı yok'
    : 'Son ziyaret · ' + (timestamp && timestamp !== '—' ? timestamp + ' · ' : '') + elapsed;
  return <Stack>
    {label && <View style={[customerStyles.badge, { backgroundColor: palette.accentSurface }]}>
      <Label size={type.caption} bold style={{ color: palette.accentText }}>{label}</Label>
    </View>}
    {customer.segment && <Label muted size={type.caption}>{lastVisit}</Label>}
  </Stack>;
}

const customerSegments = [['', 'Tümü'], ...Object.entries(segmentLabels)];

function CustomerSearch({ prefix, select, header, disabled, dataVersion }) {
  const [input, setInput] = useState('');
  const [search, setSearch] = useState('');
  const [page, setPage] = useState(1);
  const [segment, setSegment] = useState('');
  const [guestsOnly, setGuestsOnly] = useState(false);
  const [choosingSegment, setChoosingSegment] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => { setSearch(input.trim()); setPage(1); }, 300);
    return () => clearTimeout(timer);
  }, [input]);
  const list = useLoad(prefix + '/customers?' + query({ q: search, segment, page, is_guest: guestsOnly ? 'true' : undefined }), dataVersion);
  useAutoRefresh(list);
  const contents = <>
    <Field label="Müşteri ara" placeholder="Ad veya telefon" editable={!disabled} value={input} onChangeText={setInput} />
    {header && <Row><Button title={segmentLabels[segment] ?? 'Tümü'} icon="filter-outline"
      accessibilityLabel={'Müşteri segmenti, ' + (segmentLabels[segment] ?? 'Tümü')}
      onPress={() => setChoosingSegment(true)} />
      <Chip title="Misafirler" selected={guestsOnly} onPress={() => { setGuestsOnly(!guestsOnly); setPage(1); }} />
    </Row>}
    {choosingSegment && <FilterDialog title="Müşteri segmenti" onClose={() => setChoosingSegment(false)}>
      <FilterOptions options={customerSegments} value={segment} onChange={value => {
        setSegment(value);
        setPage(1);
        setChoosingSegment(false);
      }} />
    </FilterDialog>}
    <Result load={list} empty="Müşteri bulunamadı.">{data => <>
      {data.items?.map(customer => header
        ? <ListItem key={customer.customer_id} title={customer.name} onPress={() => select(customer)}>
            {customer.phone && <Label muted>{formatPhone(customer.phone)}</Label>}
            <CustomerSegment customer={customer} />
          </ListItem>
        : <Button key={customer.customer_id}
            title={customer.phone ? customer.name + ' · ' + formatPhone(customer.phone) : customer.name}
            disabled={disabled} onPress={() => select(customer)} />)}
      <Pagination data={data} setPage={setPage} />
    </>}</Result>
  </>;
  if (!header) return contents;
  return <Screen refresh={[list]}>{header}{contents}</Screen>;
}

export function Customers({ prefix, owner, go, customerID, message, done, dataVersion, refreshWorkspace, enrollmentJobs, allowCreate = true }) {
  const detail = useLoad(customerID ? prefix + '/customers/' + customerID : null, dataVersion);
  useAutoRefresh(customerID ? detail : null);
  if (customerID) return <Screen refresh={[detail]} onRefresh={refreshWorkspace}>
    <Result load={detail}>{customer => <CustomerDetail key={customer.customer_id}
      {...{ prefix, owner, go, customer, message, done, refreshWorkspace, dataVersion, enrollmentJobs }} reload={detail.reload} refreshing={detail.loading} />}</Result>
  </Screen>;
  return <CustomerSearch prefix={prefix} dataVersion={dataVersion} header={<>
    <Title>Müşteriler</Title>
    <Banner message={message} />
    {allowCreate && <Row><Button primary icon="person-add-outline" title="Yeni müşteri" onPress={() => go('customer-form')} /></Row>}
  </>} select={customer => go('customers', { customerID: customer.customer_id })} />;
}

export function CustomerForm({ prefix, go, done }) {
  const api = useContext(Api);
  const action = useAction();
  const [name, setName] = useState('');
  const [phone, setPhone] = useState('');
  const [isGuest, setIsGuest] = useState(false);
  const locked = action.busy || action.uncertain;
  const draft = useDraftGuard(Boolean(isGuest || name || phone) && !action.uncertain, action.busy);
  return <Screen>
    <Title>Müşteri ekle</Title>
    <Row><Chip title="Misafir olarak kaydet" selected={isGuest} disabled={locked} onPress={() => setIsGuest(!isGuest)} /></Row>
    {isGuest ? <Label muted>Ad ve telefon olmadan bir profil açılır. Ziyaret eklenmez.</Label> : <>
      <CustomerNameField value={name} onChangeText={setName} editable={!locked} />
      <PhoneField value={phone} onChangeText={setPhone} editable={!locked} />
    </>}
    <ActionFeedback action={action} checkTitle="Müşteri listesini kontrol et" onCheck={() => go('customers')} />
    <Button primary title={action.pending ? 'Kaydediliyor…' : 'Kaydet'}
      disabled={locked || (!isGuest && (!name.trim() || !validPhone(phone)))}
      onPress={() => action.run(async () => {
        const body = isGuest ? { create_guest: true } : { name: name.trim(), phone: phone || null };
        const created = await api(prefix + '/customers', { method: 'POST', body });
        if (isGuest) {
          draft.finish(() => done('Misafir eklendi.', { customerID: created.customer_id, transient: true }));
          return;
        }
        draft.finish(() => done('Müşteri eklendi.', { transient: true }));
      })} />
  </Screen>;
}

export function CustomerEdit({ prefix, profile, done }) {
  const api = useContext(Api);
  const action = useAction();
  const originalPhone = profile.phone ?? '';
  const [name, setName] = useState(profile.name);
  const [phone, setPhone] = useState(originalPhone);
  const locked = action.busy || action.uncertain;
  const dirty = name !== profile.name || phone !== originalPhone;
  const draft = useDraftGuard(dirty && !action.uncertain, action.busy);
  return <Screen>
    <Title>Profil bilgilerini düzenle</Title>
    <CustomerNameField value={name} onChangeText={setName} editable={!locked} />
    <PhoneField value={phone} onChangeText={setPhone} original={originalPhone} editable={!locked} />
    <ActionFeedback action={action} checkTitle="Profili kontrol et" onCheck={() => draft.finish(() => done(''))} />
    <Button title={action.pending ? 'Kaydediliyor…' : 'Değişiklikleri kaydet'} primary
      disabled={locked || !dirty || !name.trim() || (phone !== originalPhone && !validPhone(phone))}
      onPress={() => action.run(async () => {
        await api(prefix + '/customers/' + profile.customer_id, {
          method: 'PUT', body: { name: name.trim(), phone: phone || null },
        });
        draft.finish(() => done('Müşteri profili güncellendi.', { transient: true }));
      })} />
  </Screen>;
}

const returnStates = {
  insufficient_history: 'Tahmin için yeterli ziyaret geçmişi yok.',
  missing_records: 'Ziyaret geçmişinde eksik kayıt var.',
  estimate_elapsed: 'Son tahmini dönüş aralığı geçti.',
  unavailable: 'Dönüş tahmini henüz hazır değil.',
};

function CustomerDetail({ prefix, owner, go, customer: profile, message, reload, refreshing, done, refreshWorkspace, dataVersion, enrollmentJobs }) {
  const confirm = useConfirm();
  const api = useContext(Api);
  const action = useAction();
  const path = prefix + '/customers/' + profile.customer_id;
  const forecast = useLoad(path + '/forecasts/return', dataVersion);
  useAutoRefresh(forecast);
  const feedback = <ActionFeedback action={action} checkTitle="Profili yeniden yükle" onCheck={() => {
    action.clearError();
    reload();
  }} />;
  return <>
    <Banner message={message} />
    <Box>
      <Title>{profile.name}</Title>
      {profile.phone && <Label muted>{formatPhone(profile.phone)}</Label>}
      <CustomerSegment customer={profile} />
      <Row>
        <Button primary title="Yeni ziyaret" disabled={action.pending} onPress={() => go('form', { customer: profile })} />
        <Button title="Profil bilgilerini düzenle"
          disabled={action.busy || action.uncertain || refreshing} onPress={() => go('customer-edit', { profile })} />
      </Row>
      {owner && <Button title="Müşteri profilini sil" danger disabled={action.busy || action.uncertain || refreshing} onPress={() => confirm(
        'Müşteri profilini sil', 'Ad ve telefon bilgileri silinecek. Ziyaret ve gelir kayıtları korunacak.',
        () => action.run(async () => {
          await api(path, { method: 'DELETE' });
          done('Müşteri silindi.', { returnToCustomers: true });
        }),
      )} />}
    </Box>
    {feedback}
    <CustomerInsights {...{ path, owner, dataVersion, refreshWorkspace }} />
    {enrollmentJobs && <FaceEnrollment prefix={prefix} customerID={profile.customer_id} jobs={enrollmentJobs} />}
    <Section title="Dönüş tahmini">
      {forecast.error?.status === 404 ? <Label muted>{returnStates.unavailable}</Label>
        : <Result load={forecast} retry={false}>{data => data.forecast ? <Box>
          {data.forecast.estimated_date && <Label>Tahmini tarih · {data.forecast.estimated_date}</Label>}
          <Label>Beklenen aralık · {data.forecast.from} – {data.forecast.through}</Label>
          <Label muted>{data.forecast.method === 'median' ? 'Geçmiş ziyaret aralıklarına göre' : 'Dönüş zamanlama modeline göre'}</Label>
          <ReturnProbabilities probabilities={data.forecast.probabilities} />
        </Box> : <Label muted>{returnStates[data.status] ?? returnStates.unavailable}</Label>}</Result>}
    </Section>
    <Section title="Ziyaret geçmişi"><CustomerVisitHistory prefix={prefix} path={path + '/visits'} go={go} profile={profile}
      refreshWorkspace={refreshWorkspace} dataVersion={dataVersion} /></Section>
  </>;
}

const customerStyles = StyleSheet.create({
  badge: { alignSelf: 'flex-start', borderRadius: radius.control, paddingHorizontal: space.sm, paddingVertical: space.xs },
});

export function Visits({ prefix, go, message, shortcut, dataVersion, refreshWorkspace }) {
  const [date, setDate] = useState('');
  return <VisitList key={date} date={date} prefix={prefix} path={prefix + '/visits'} go={go} dataVersion={dataVersion}
    refreshWorkspace={refreshWorkspace} shortcut={shortcut} header={<>
    <Title>Ziyaretler</Title>
    <Banner message={message} />
    <VisitDayFilter value={date} onChange={setDate} />
  </>} />;
}

function CustomerVisitHistory(props) {
  const [period, setPeriod] = useState('');
  return <>
    <CustomerPeriodFilter value={period} onChange={setPeriod} />
    <VisitList key={period} period={period} {...props} />
  </>;
}

function VisitList({ dataVersion, ...props }) {
  return <PaginatedVisitList key={props.profile ? dataVersion : undefined} refreshKey={dataVersion} {...props} />;
}

const visitDayLabel = new Intl.DateTimeFormat('tr-TR', {
  timeZone: 'UTC', day: 'numeric', month: 'long', year: 'numeric',
});

function PaginatedVisitList({ prefix, path, go, profile, refreshWorkspace, header, shortcut, date, period, refreshKey = 0 }) {
  const palette = useContext(Theme);
  const [pagination, setPagination] = useState({ page: 1, previous: [] });
  const list = useLoad(visitHistoryPath(path, { page: pagination.page, date, period }), refreshKey);
  useAutoRefresh(list);
  const visits = [...new Map([...pagination.previous, ...(list.data?.items ?? [])]
    .map(visit => [visit.visit_id, visit])).values()];
  const currentDay = today();
  const yesterday = addDays(currentDay, -1);
  function refresh() {
    setPagination({ page: 1, previous: [] });
    list.reload();
  }

  const contents = <>
    {visits.map((visit, index) => {
      const day = visitTime(visit.visited_at).slice(0, 10);
      const previousDay = index ? visitTime(visits[index - 1].visited_at).slice(0, 10) : null;
      const card = <VisitCard {...{ visit, prefix, profile, go }} removed={() => {
        refresh();
        refreshWorkspace();
      }} />;
      return <React.Fragment key={visit.visit_id}>
        {day !== previousDay && <Label bold accessibilityRole="header">
          {day === currentDay ? 'Bugün' : day === yesterday ? 'Dün' : day ? visitDayLabel.format(new Date(day + 'T00:00:00Z')) : 'Tarih belirtilmemiş'}
        </Label>}
        {profile ? <View style={{ flexDirection: 'row', gap: space.sm }}>
          <View accessible={false} style={{ alignItems: 'center', paddingTop: space.lg }}>
            <View style={{ width: 12, height: 12, borderRadius: 6, backgroundColor: palette.accent }} />
            <View style={{ width: 2, flex: 1, backgroundColor: palette.border }} />
          </View>
          <View style={{ flex: 1 }}>{card}</View>
        </View> : card}
      </React.Fragment>;
    })}
    <Result load={list} empty={visits.length ? undefined : date ? 'Seçilen günde ziyaret kaydı yok.' : period ? 'Seçilen dönemde ziyaret kaydı yok.' : 'Henüz ziyaret kaydı yok.'}>{data =>
      data.page * data.page_size < data.total && <Row>
        <Button title="Daha fazla yükle" disabled={list.loading}
          onPress={() => setPagination({ page: data.page + 1, previous: visits })} />
      </Row>
    }</Result>
  </>;
  return header ? <Screen shortcut={shortcut} refresh={[{ ...list, reload: refresh }]}>{header}{contents}</Screen> : contents;
}

function VisitCard({ visit, prefix, profile, go, removed }) {
  const confirm = useConfirm();
  const api = useContext(Api);
  const palette = useContext(Theme);
  const action = useAction();
  const [expanded, setExpanded] = useState(false);
  const path = prefix + '/visits/' + visit.visit_id;
  const canEdit = visit.can_edit ?? true;
  const services = visit.services ?? [];
  const remaining = Math.max(0, services.length - 2);
  const visibleServices = expanded ? services : services.slice(0, 2);
  return <Box>
    <Pressable accessibilityRole="button" accessibilityState={{ expanded }}
      accessibilityHint={expanded ? 'Ziyaret ayrıntılarını kapatır' : 'Tüm hizmetleri ve ziyaret ayrıntılarını açar'}
      onPress={() => setExpanded(value => !value)} style={visitCardStyles.content}>
      <View style={visitCardStyles.line}>
        <Label bold numberOfLines={1} style={visitCardStyles.name}>{profile ? visitTime(visit.visited_at).slice(11) : visit.customer_name}</Label>
        <Label bold numeric>{money(visit.total_amount)}</Label>
        <Ionicons name={expanded ? 'chevron-up' : 'chevron-down'} size={17} color={palette.muted} accessible={false} />
      </View>
      {!profile && <Label size={13} muted>{visitTime(visit.visited_at).slice(11) || '—'}</Label>}
      {visibleServices.map((service, index) => <View key={service.service_id} style={visitCardStyles.line}>
        <Label size={13} muted numberOfLines={expanded ? undefined : 1} style={visitCardStyles.name}>{service.name}</Label>
        {expanded && service.price != null && <Label size={13} muted>{money(service.price)}</Label>}
        {!expanded && remaining > 0 && index === visibleServices.length - 1 &&
          <Label size={12} bold muted accessibilityLabel={remaining + ' hizmet daha'}>+{remaining}</Label>}
      </View>)}
    </Pressable>
    {expanded && canEdit && <>
      <Row>
        <Button title="Düzenle" onPress={() => go('form', { visit, customer: profile })} />
        <Button title="Ziyareti iptal et" danger disabled={action.busy || action.uncertain} onPress={() => confirm('Ziyareti iptal et', 'Bu ziyaret geçmişten ve gelir toplamından çıkarılacak.', () => action.run(async () => {
          await api(path, { method: 'DELETE' });
          removed();
        }))} />
      </Row>
      <ActionFeedback action={action} checkTitle="Ziyaret listesini kontrol et" onCheck={() => go('visits')} />
    </>}
    {expanded && !canEdit && <Label muted>Bu ziyareti düzenleme veya iptal etme yetkiniz yok.</Label>}
  </Box>;
}

const visitCardStyles = StyleSheet.create({
  content: { gap: 5 },
  line: { flexDirection: 'row', alignItems: 'flex-start', gap: 8 },
  name: { flex: 1, minWidth: 0 },
});

function sessionMatchLabel(session) {
  if (session.suggested_customer_name) return 'Önerilen müşteri · ' + session.suggested_customer_name;
  if (session.candidates?.length) return 'Müşteri seçimi gerekiyor';
  if (session.match_reason === 'insufficient_samples') return 'Yeterli yüz örneği alınamadı';
  if (session.match_reason === 'match_unavailable') return 'Eşleştirme servisine ulaşılamadı';
  return 'Eşleşme bulunamadı';
}

export function VisitForm({ prefix, customer, visit, session, startNew, done, onCheck }) {
  const api = useContext(Api);
  const palette = useContext(Theme);
  const services = useLoad(prefix + '/services');
  const action = useAction();
  const initialCustomer = customer ?? (visit ? { customer_id: visit.customer_id, name: visit.customer_name } : session?.suggested_customer_id && session?.suggested_customer_name
    ? { customer_id: session.suggested_customer_id, name: session.suggested_customer_name } : null);
  const [selected, setSelected] = useState(initialCustomer);
  const [isNew, setIsNew] = useState(Boolean(startNew));
  const [isGuest, setIsGuest] = useState(false);
  const [showCandidates, setShowCandidates] = useState(Boolean(session?.candidates?.length));
  const [name, setName] = useState('');
  const [phone, setPhone] = useState('');
  const originalTime = visitTime(visit?.visited_at);
  const [date, setDate] = useState(originalTime);
  const [ids, setIds] = useState(visit?.services.map(service => service.service_id) ?? []);
  const existing = visit?.services ?? [];
  const catalog = services.data ?? [];
  const options = [...catalog.filter(service => service.active || existing.some(item => item.service_id === service.service_id)),
    ...existing.filter(item => !catalog.some(service => service.service_id === item.service_id)).map(item => ({ ...item, active: false }))];
  const total = ids.reduce((sum, id) => sum + Math.round(Number(existing.find(s => s.service_id === id)?.price ?? options.find(s => s.service_id === id)?.current_price ?? 0) * 100), 0);
  const changedTime = date !== originalTime;
  const [day, clock] = date.split(' ');
  const updatedTime = clock ? istanbulDateTime(day, clock) : null;
  const uncertain = action.uncertain;
  const locked = action.busy || uncertain;
  const changedServices = ids.length !== existing.length || ids.some(id => !existing.some(s => s.service_id === id));
  const changedCustomer = Boolean(selected && selected.customer_id !== initialCustomer?.customer_id);
  const changedVisit = changedCustomer || changedTime || changedServices;
  const canSave = (isGuest || (isNew ? name.trim() && validPhone(phone) : selected || visit)) &&
    (!visit || changedVisit) && (!changedTime || updatedTime) && ids.length && !services.loading && !services.error;
  const dirty = isGuest || name || phone || isNew !== Boolean(startNew) || selected?.customer_id !== initialCustomer?.customer_id || changedVisit;
  const draft = useDraftGuard(Boolean(dirty) && !uncertain, action.busy);

  function submit() {
    return action.run(async () => {
      if (visit) {
        const body = {};
        if (selected && selected.customer_id !== visit.customer_id) body.customer_id = selected.customer_id;
        if (changedTime) body.visited_at = updatedTime;
        if (changedServices) body.service_ids = ids;
        await api(prefix + '/visits/' + visit.visit_id, { method: 'PATCH', body });
        draft.finish(() => done('Ziyaret güncellendi.'));
      } else {
        const body = isGuest ? { create_guest: true } : isNew ? { new_customer: { name: name.trim(), phone: phone || null } } : { customer_id: selected.customer_id };
        const path = session ? '/service-sessions/' + session.session_id + '/confirm' : '/visits';
        try {
          const result = await api(prefix + path, { method: 'POST', body: { ...body, service_ids: ids, ...(session && { session_revision: session.session_revision ?? 0 }) } });
          const message = session && (isGuest || isNew)
            ? result?.face_saved
              ? 'Ziyaret ve yüz kaydedildi. Sonraki oturumda bu müşteri önerilebilir.'
              : 'Ziyaret kaydedildi. Sonraki eşleşme için müşteri kartından yüz kaydı alabilirsin.'
            : session ? 'Hizmet oturumu onaylandı.' : 'Ziyaret kaydedildi.';
          draft.finish(() => done(message));
        } catch (error) {
          if (session && error.status === 409 && !error.duplicatePhone) { draft.finish(() => done(null)); return; }
          throw error;
        }
      }
    });
  }

  const footer = <SafeAreaView edges={['bottom']} style={{ backgroundColor: palette.surface, borderTopColor: palette.border, borderTopWidth: StyleSheet.hairlineWidth }}>
    <View style={visitFormStyles.footer}>
      <Label bold numeric>Toplam · {money(total / 100)}</Label>
      <ActionFeedback action={action} checkTitle={session ? 'Bekleyen oturumları kontrol et' : 'Ziyaret listesini kontrol et'}
        onCheck={() => draft.finish(onCheck)} />
      <Button primary title={action.pending ? 'Kaydediliyor…' : 'Kaydet'} disabled={!canSave || locked} onPress={submit} />
    </View>
  </SafeAreaView>;

  return <Screen footer={footer}>
    <Title>{visit ? 'Ziyareti düzenle' : session ? 'Oturumu onayla' : 'Yeni ziyaret'}</Title>
    <Section title="Müşteri">
      {session && <Label muted>{sessionMatchLabel(session)}</Label>}
      {!visit && <Row>
        <Chip title="Mevcut müşteri" selected={!isNew && !isGuest} disabled={locked} onPress={() => { setIsNew(false); setIsGuest(false); }} />
        <Chip title="Yeni müşteri" selected={isNew} disabled={locked} onPress={() => { setIsNew(true); setIsGuest(false); }} />
        <Chip title="Misafir olarak kaydet" selected={isGuest} disabled={locked}
          onPress={() => { setIsGuest(true); setIsNew(false); }} />
      </Row>}
      {isGuest ? <Label muted>{!session ? 'Ziyaret için yeni bir misafir profili açılır.' : session.samples_available ? 'Yeni misafir profiline bu oturumun yüz örnekleri bağlanır.' : 'Yüz örneği bulunamadı. Kaydı daha sonra müşteri kartından alabilirsin.'}</Label> : isNew ? <>
        {session && <Label muted>{session.samples_available ? 'Oturumun yüz örnekleri yeni müşteri profiline kaydedilir.' : 'Yüz örneği bulunamadı. Kaydı daha sonra müşteri kartından alabilirsin.'}</Label>}
        <CustomerNameField value={name} onChangeText={setName} editable={!locked} />
        <PhoneField value={phone} onChangeText={setPhone} editable={!locked} />
      </> : selected ? <Box>
        <Label bold>{selected.name}</Label>
        {session?.match_reason === 'strong' && session.samples_available && selected.customer_id === session.suggested_customer_id &&
          <Label muted>Onayladığında kayıtla uyumlu bir yüz örneği profile eklenebilir.</Label>}
        {session && selected.customer_id !== session.suggested_customer_id &&
          <Label muted>Bu seçim yüz kaydını değiştirmez. İlk yüz kaydını müşteri kartından yapabilirsin.</Label>}
        {selected.phone && <Label muted>{formatPhone(selected.phone)}</Label>}
        <Row><Button title="Müşteriyi değiştir" disabled={locked} onPress={() => setSelected(null)} /></Row>
      </Box> : showCandidates ? <Box>
        <Label bold>Müşterin hangisiydi?</Label>
        {session.candidates.map(candidate => <Button key={candidate.customer_id} title={candidate.name}
          disabled={locked} onPress={() => setSelected(candidate)} />)}
        <Button title="Hiçbiri" disabled={locked} onPress={() => setShowCandidates(false)} />
      </Box> : <CustomerSearch prefix={prefix} select={setSelected} disabled={locked} />}
    </Section>
    {visit && <VisitDateTime value={date} onChange={setDate} disabled={locked}
      error={changedTime && !updatedTime ? 'İstanbul için geçerli bir tarih ve saat seçin.' : undefined} />}
    {session && <Label muted>Oturum bitişi · {time(session.ended_at)}</Label>}
    <Section title="Hizmetler">
      {!visit && !isNew && !isGuest && selected?.customer_id && <ServiceSuggestions
        key={selected.customer_id} path={prefix + '/customers/' + selected.customer_id}
        catalog={catalog} ids={ids} locked={locked} toggle={id => setIds(old => old.includes(id) ? old.filter(x => x !== id) : [...old, id])} />}
      <Result load={services}>{() => options.length ? <Row>{options.map(service => {
        const id = service.service_id;
        const selected = ids.includes(id);
        const previous = existing.find(item => item.service_id === id);
        return <Chip key={id} selected={selected} disabled={locked || (!service.active && !selected && !previous)}
          title={service.name + ' · ' + money(previous?.price ?? service.current_price) + (service.active ? '' : ' · Pasif')}
          onPress={() => setIds(ids => selected ? ids.filter(value => value !== id) : [...ids, id])} />;
      })}</Row> : <Label muted>Aktif hizmet yok. İşletme sahibi Yönetim bölümünden hizmet ekleyebilir.</Label>}</Result>
    </Section>
  </Screen>;
}

const visitFormStyles = StyleSheet.create({
  footer: { width: '100%', maxWidth: 640, alignSelf: 'center', paddingHorizontal: space.lg, paddingVertical: space.md, gap: space.sm },
});

export function Sessions({ prefix, go, conflict, message, dataVersion, refreshWorkspace, notifiedSessionID }) {
  const api = useContext(Api);
  const list = useLoad(prefix + '/service-sessions', dataVersion);
  const [tab, setTab] = useState('pending');
  const archive = useLoad(tab === 'archive' ? prefix + '/service-sessions?archived=true' : null, dataVersion);
  useAutoRefresh(list, archive);
  const confirm = useConfirm();
  const [selection, setSelection] = useState(null);
  const action = useAction();
  const focused = useIsFocused();
  const latest = useRef(null);
  const openedNotification = useRef(false);
  const { pending, review } = splitSessions(list.data);
  const visibleList = tab === 'archive' ? archive : { ...list, data: list.data && (tab === 'review' ? review : pending) };
  const rows = visibleList.data ?? [];
  const selected = dismissalSelection(rows, selection ?? []);
  const locked = action.busy || action.uncertain || visibleList.loading;
  function switchTab(value) {
    setTab(value);
    setSelection(null);
    setSuccess('');
  }
  const notifiedSession = list.data?.find(item => item.session_id === notifiedSessionID);
  latest.current = { list, action };
  useEffect(() => {
    if (!focused || !notifiedSession || openedNotification.current) return;
    openedNotification.current = true;
    if (notifiedSession.review_reason) {
      switchTab('review');
      return;
    }
    if (!['waiting', 'return_waiting', 'review'].includes(notifiedSession.boundary_review)) {
      go('form', { session: notifiedSession });
    }
  }, [focused, go, notifiedSession]);
  useEffect(() => {
    if (!focused) return;
    const timer = setInterval(() => {
      const current = latest.current;
      if (AppState.currentState === 'active' && !current.list.loading && !current.action.busy && !current.action.uncertain) {
        current.list.refresh();
      }
    }, 10000);
    return () => clearInterval(timer);
  }, [focused]);
  const [success, setSuccess] = useState('');
  function approve(session, preview) {
    action.run(async () => {
      setSuccess('');
      try {
        await api(prefix + '/service-sessions/' + session.session_id + '/confirm', { method: 'POST', body: preview.body });
        setSuccess('Oturum onaylandı · ' + money(preview.total));
      } catch (error) {
        if (error.status === 409) throw new Error('Oturum veya hizmetler değişti. Güncel bilgileri incele.');
        throw error;
      } finally {
        refreshWorkspace();
      }
    });
  }
  function restore(session) {
    action.run(async () => {
      setSuccess('');
      try {
        const path = prefix + '/service-sessions/' + session.session_id + '/restore?session_revision=' + session.session_revision;
        await api(path, { method: 'POST' });
        switchTab('pending');
        setSuccess('Oturum bekleyenlere taşındı. Müşteriyi ve hizmeti inceleyebilirsin.');
      } catch (error) {
        if (error.status === 409) throw new Error('Oturum değişti. Güncel listeyi kontrol et.');
        throw error;
      } finally {
        refreshWorkspace();
      }
    });
  }
  function dismissSelected() {
    const sessions = selected;
    confirm('Seçilen oturumlar reddedilsin mi?', sessions.length + ' kayıt hizmet verilmedi olarak işaretlenecek. Bu işlem geri alınamaz.', () => {
      action.run(async () => {
        setSuccess('');
        try {
          await api(prefix + '/service-sessions/dismiss-batch', { method: 'POST', body: { sessions } });
          setSuccess(sessions.length + ' oturum reddedildi.');
        } catch (error) {
          if (error.status === 409) throw new Error('Liste değişti. Hiçbir kayıt reddedilmedi. Seçimini yenile.');
          throw error;
        } finally {
          setSelection(null);
          refreshWorkspace();
        }
      });
    }, { confirmTitle: 'Reddet' });
  }
  const [dismissal, setDismissal] = useState(null);
  function dismiss(reason) {
    const session = dismissal;
    setDismissal(null);
    setSuccess('');
    action.run(async () => {
      try {
        const path = prefix + '/service-sessions/' + session.session_id + '/dismiss?session_revision=' + (session.session_revision ?? 0);
        await api(path + (reason ? '&reason=no_service' : ''), { method: 'POST' });
      } catch (error) {
        if (error.status === 409) throw new Error('Oturum güncellendi. Listeyi yenileyip tekrar incele.');
        throw error;
      } finally {
        refreshWorkspace();
      }
    });
  }
  const footer = selection && <SafeAreaView edges={['bottom']} style={{ padding: space.md }}>
    <Row>
      <Button title="Vazgeç" disabled={action.busy} onPress={() => setSelection(null)} />
      <Button danger title={'Seçilenleri reddet · ' + selected.length} disabled={locked || !selected.length} onPress={dismissSelected} />
    </Row>
  </SafeAreaView>;
  return <Screen refresh={tab === 'archive' ? [list, archive] : [list]} footer={footer}>
    {dismissal && <FilterDialog title="Oturumu neden reddediyorsun?" onClose={() => setDismissal(null)}>
      <Label muted numeric>{time(dismissal.started_at)} – {time(dismissal.ended_at)}</Label>
      <Button danger title="Hizmet verilmedi" onPress={() => dismiss(true)} />
      <Button title="Diğer neden" onPress={() => dismiss(false)} />
    </FilterDialog>}
    <Title>Bekleyen oturumlar</Title>
    <Row>
      <Chip title={'Bekleyen · ' + pending.length} selected={tab === 'pending'} onPress={() => switchTab('pending')} />
      <Chip title={'Şüpheli · ' + review.length} selected={tab === 'review'} onPress={() => switchTab('review')} />
      <Chip title="Arşiv" selected={tab === 'archive'} onPress={() => switchTab('archive')} />
    </Row>
    {tab !== 'pending' && <>
      <Label muted>{tab === 'archive' ? 'Gerçek bir hizmeti bekleyenlere geri taşıyabilirsin.'
        : '5 dakikadan kısa şüpheli kayıtlar, bitişten 15 dakika sonra arşive taşınır.'}</Label>
      {!!rows.length && (selection ? <Row>
        <Button compact title={rows.length > 100 ? 'İlk 100’ü seç' : 'Tümünü seç'}
          onPress={() => setSelection(rows.filter(row => row.review_reason).slice(0, 100).map(reviewKey))} />
        <Button compact title="Seçimi temizle" onPress={() => setSelection([])} />
      </Row> : <Button title="Toplu reddet" disabled={locked} onPress={() => setSelection([])} />)}
    </>}
    <Banner message={success} />
    {notifiedSessionID && list.data && !list.loading && !notifiedSession && !openedNotification.current
      ? <Banner message="Oturum şu anda onaya açık değil." /> : null}
    <Banner message={message} />
    {conflict && <Banner tone="warning" message="Oturum güncellendi. Listeyi yenileyip tekrar incele." />}
    <ActionFeedback action={action} checkTitle="Bekleyen oturumları kontrol et" onCheck={() => {
      action.clearError();
      refreshWorkspace();
    }} />
    <Result load={visibleList} empty={tab === 'archive' ? 'Arşiv boş.' : tab === 'review' ? 'Şüpheli oturum yok.' : 'Onay bekleyen oturum yok.'}>{data => data.map(session => {
      if (session.review_reason) {
        const key = reviewKey(session);
        const checked = selection?.includes(key);
        return <Box key={session.session_id} highlighted={checked}>
          <Label bold>{session.review_reason === 'break' ? 'Mola sırasında kısa kayıt' : 'Ayakta bekleme olasılığı'}</Label>
          <Label muted numeric>#{session.session_id} · {time(session.started_at)} – {time(session.ended_at)}</Label>
          <Label muted>{session.review_reason === 'break'
            ? 'Önceki müşteri geri döndü. Bu aralıkta hizmet verildiği doğrulanamadı.'
            : 'Kişi çoğunlukla ayakta göründü. Yakında bir berber tespit edilemedi.'}</Label>
          {selection ? <Button selected={checked} title={checked ? '✓ Seçildi' : 'Seç'}
            disabled={locked || (!checked && selected.length >= 100)}
            onPress={() => setSelection(current => checked ? current.filter(id => id !== key) : [...current, key])} /> : <>
            <Button primary title="Bekleyenlere taşı" disabled={locked} onPress={() => restore(session)} />
            <Button danger title="Reddet" disabled={locked} onPress={() => setDismissal(session)} />
          </>}
        </Box>;
      }
      const preview = quickApproval(session);
      return <Box key={session.session_id}>
        <Label bold>{sessionMatchLabel(session)}</Label>
        <Label muted numeric>{time(session.started_at)} – {time(session.ended_at)}</Label>
        {preview && <>
          <Label muted size={type.caption}>Son ziyarete göre · Güncel fiyatlar</Label>
          {session.quick_services.map(item => <Label key={item.service_id}>{item.name} · {money(item.price)}</Label>)}
          <Button primary title={'Onayla · ' + money(preview.total)} disabled={action.busy || action.uncertain || list.loading}
            onPress={() => approve(session, preview)} />
        </>}
        <Row>
          <Button title="İncele" disabled={action.busy || action.uncertain || list.loading} onPress={() => go('form', { session })} />
          <Button title="Reddet" danger disabled={action.busy || action.uncertain || list.loading} onPress={() => setDismissal(session)} />
        </Row>
      </Box>;
    })}</Result>
  </Screen>;
}
