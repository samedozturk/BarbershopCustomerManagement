import React, { useContext, useEffect, useState } from 'react';
import { Pressable, Share, StyleSheet, View } from 'react-native';
import Ionicons from '@expo/vector-icons/Ionicons';
import { CameraAssignments } from './cameras';
import { Account } from './account';
import { useAutoRefresh, useDraftGuard } from './navigation';
import { money, parseApiTime, time } from './api';
import { ActionFeedback, Api, Banner, Box, Button, ActionRow, Divider, Feedback, Field, Label, NavigationRow, Result, Row, Screen, Section, Stack, Theme, Title, useConfirm, useAction, useLoad } from './ui';
import { radius, space, type } from './theme';

export function Management({ prefix, owner, business, changeBusiness, signOut, openSettings, section, go, message, dataVersion }) {
  const confirm = useConfirm();
  const api = useContext(Api);
  const deletion = useAction();
  if (section === 'management') return <ManagementHome {...{ prefix, owner, business, changeBusiness, openSettings, go }} />;
  if (section === 'services') return <Services {...{ prefix, owner, go, message, dataVersion }} />;
  if (section === 'cameras' && owner) return <CameraAssignments prefix={prefix} />;
  if (section === 'team' && owner) return <Team prefix={prefix} />;

  return <Screen>
    <Title>Hesap</Title>
    {section === 'account' && <>
      <Account business={business} signOut={signOut}>
        {owner && <ActionRow title="İşletmeyi sil" danger disabled={deletion.busy || deletion.uncertain} onPress={() => confirm(
          'İşletmeyi sil', business.name + ' ve ilişkili tüm kayıtlar kalıcı olarak silinecek.',
          () => deletion.run(async () => { await api(prefix, { method: 'DELETE' }); changeBusiness(); }),
        )} />}
      </Account>
      <ActionFeedback action={deletion} checkTitle="İşletme listesini kontrol et" onCheck={changeBusiness} />
    </>}
  </Screen>;
}

function ManagementHome({ prefix, owner, business, changeBusiness, openSettings, go }) {
  const employeeFaceRequest = useLoad(prefix + '/employees/me/face-enrollment-request');
  useAutoRefresh(employeeFaceRequest);
  return <Screen refresh={[employeeFaceRequest]}>
    <Title>Yönetim</Title>
    {employeeFaceRequest.data?.requested && <Banner message="İşletme sahibi çalışan yüz kaydını tamamlamanı istiyor." />}
    <Box>
      <Label bold size={type.section}>{business.name}</Label>
      <StatusBadge>{owner ? 'İşletme sahibi' : 'Çalışan'}</StatusBadge>
      <Row><Button title="İşletme değiştir" variant="ghost" onPress={changeBusiness} /></Row>
    </Box>
    <View>
      <Divider />
      <NavigationRow title="Hizmetler" icon="cut-outline" onPress={() => go('services')} />
      {owner && <><Divider /><NavigationRow title="Ekip ve davetler" icon="people-outline" onPress={() => go('team')} /></>}
      <Divider /><NavigationRow title="Çalışan yüzü" icon="person-circle-outline" onPress={() => go('employee-face')} />
      {owner && <><Divider /><NavigationRow title="Kamera atamaları" icon="videocam-outline" onPress={() => go('cameras')} /></>}
      <Divider />
      <NavigationRow title="Hesap" icon="person-outline" onPress={() => go('account')} />
      <Divider />
      <NavigationRow title="Ayarlar" icon="options-outline" onPress={openSettings} />
    </View>
  </Screen>;

}

function StatusBadge({ children, active }) {
  const palette = useContext(Theme);
  return <View style={[styles.badge, { backgroundColor: active ? palette.accentSurface : palette.elevated }]}>
    <Label size={type.caption} bold style={{ color: active ? palette.accentText : palette.muted }}>{children}</Label>
  </View>;
}

function Services({ prefix, owner, go, message, dataVersion }) {
  const [adding, setAdding] = useState(false);
  const path = prefix + '/services';
  const list = useLoad(path, dataVersion);
  useAutoRefresh(adding ? null : list);
  return <Screen refresh={adding ? [] : [list]}>
    <Title>Hizmetler</Title>
    <Banner message={message} />
    <Section title="Hizmet kataloğu">
      {adding ? <ServiceForm service={{}} path={path}
        close={() => setAdding(false)} saved={() => { list.reload(); setAdding(false); }} />
        : owner && <Row><Button title="Hizmet ekle" primary disabled={list.refreshing} onPress={() => setAdding(true)} /></Row>}
      <Result load={list} empty="Hizmet bulunmuyor.">{data => data.map(service => <Box key={service.service_id}>
        <View style={styles.cardHeader}>
          <Label bold style={styles.cardTitle}>{service.name}</Label>
          <StatusBadge active={service.active}>{service.active ? 'Aktif' : 'Pasif'}</StatusBadge>
        </View>
        <Label muted numeric>{money(service.current_price)}</Label>
        {owner && !adding && <Row><Button title="Düzenle" disabled={list.loading} onPress={() => go('service-edit', { service })} /></Row>}
      </Box>)}</Result>
    </Section>
  </Screen>;
}

export function ServiceEdit({ prefix, service, done, close }) {
  return <Screen>
    <Title>Hizmeti düzenle</Title>
    <ServiceForm service={service} path={prefix + '/services'} close={close}
      saved={() => done('Hizmet güncellendi.', { transient: true })} onCheck={() => done('')} />
  </Screen>;
}

function ServiceForm({ service, path, close, saved, onCheck = saved }) {
  const api = useContext(Api);
  const action = useAction();
  const originalName = service.name ?? '';
  const originalPrice = String(service.current_price ?? '').replace('.', ',');
  const originalActive = service.active ?? true;
  const [name, setName] = useState(originalName);
  const [price, setPrice] = useState(originalPrice);
  const [active, setActive] = useState(originalActive);
  const validPrice = /^\d{1,8}([.,]\d{1,2})?$/.test(price.trim());
  const locked = action.busy || action.uncertain;
  const dirty = name !== originalName || price !== originalPrice || active !== originalActive;
  const draft = useDraftGuard(dirty && !action.uncertain, action.busy);

  return <Stack>
    <Field label="Hizmet adı" value={name} onChangeText={setName} editable={!locked}
      error={name && !name.trim() ? 'Hizmet adı boş olamaz.' : undefined} />
    <Field label="Fiyat (TL)" value={price} onChangeText={setPrice} keyboardType="decimal-pad" editable={!locked}
      error={price.trim() && !validPrice ? 'En fazla iki ondalık basamaklı geçerli bir fiyat girin.' : undefined} />
    {service.service_id && <Row>
      <Button title="Aktif" selected={active} disabled={locked} onPress={() => setActive(true)} />
      <Button title="Pasif" selected={!active} disabled={locked} onPress={() => setActive(false)} />
    </Row>}
    <ActionFeedback action={action} checkTitle="Kataloğu kontrol et" onCheck={() => draft.finish(onCheck)} />
    <Row>
      {!action.uncertain && <Button title="Vazgeç" disabled={action.busy} onPress={() => draft.discard(() => draft.finish(close))} />}
      <Button title={action.pending ? 'Kaydediliyor…' : 'Kaydet'} primary
        disabled={locked || !dirty || !name.trim() || !validPrice} onPress={() => action.run(async () => {
        const current_price = Number(price.trim().replace(',', '.'));
        const body = { name: name.trim(), current_price };
        if (service.service_id) await api(path + '/' + service.service_id, { method: 'PUT', body: { ...body, active } });
        else await api(path, { method: 'POST', body });
        draft.finish(saved);
      })} />
    </Row>
  </Stack>;
}

const invitationStatuses = { pending: 'Bekliyor', expired: 'Süresi doldu', accepted: 'Kullanıldı' };

function Team({ prefix }) {
  const palette = useContext(Theme);
  const confirm = useConfirm();
  const api = useContext(Api);
  const employees = useLoad(prefix + '/employees');
  const invitations = useLoad(prefix + '/invitations');
  useAutoRefresh(employees, invitations);
  const employeeAction = useAction();
  const inviteAction = useAction();
  const shareAction = useAction();
  const [issued, setIssued] = useState({});
  const [latestCreated, setLatestCreated] = useState(null);
  const [revoked, setRevoked] = useState(new Set());
  const [expandedInvite, setExpandedInvite] = useState(null);
  const visibleInvites = (invitations.data ?? []).filter(invite => invite.status !== 'revoked' && !revoked.has(invite.invitation_id));
  const latestAccepted = new Map();
  for (const invite of visibleInvites) {
    const id = invite.employee?.membership_id;
    const previous = latestAccepted.get(id);
    if (invite.status === 'accepted' && id != null && (!previous || parseApiTime(invite.accepted_at) > parseApiTime(previous.accepted_at))) {
      latestAccepted.set(id, invite);
    }
  }

  function removeEmployee(membershipID) {
    return <Row><Button title="Ekipten çıkar" danger disabled={employeeAction.busy || employeeAction.uncertain || employees.loading}
      onPress={() => confirm('Çalışanı ekipten çıkar', 'Çalışan bu işletmeye erişemeyecek. Geçmiş ziyaretleri korunacak.',
        () => employeeAction.run(async () => {
          await api(prefix + '/employees/' + membershipID, { method: 'DELETE' });
          employees.reload();
        }),
      )} /></Row>;
  }

  useEffect(() => {
    if (invitations.loading || !invitations.data) return;
    const pendingIds = new Set(invitations.data.filter(invite => invite.status === 'pending').map(invite => String(invite.invitation_id)));
    setIssued(previous => {
      const entries = Object.entries(previous);
      const pending = entries.filter(([id]) => pendingIds.has(id));
      return pending.length === entries.length ? previous : Object.fromEntries(pending);
    });
    setLatestCreated(null);
  }, [invitations.loading, invitations.data]);

  function renderInvitation(invite) {
    const expiresAt = parseApiTime(invite.expires_at);
    const status = invite.status === 'pending' && expiresAt && expiresAt.getTime() <= Date.now() ? 'expired' : invite.status;
    const token = status === 'pending' ? issued[invite.invitation_id]?.token : null;
    const memberID = invite.employee?.membership_id;
    const canRemove = memberID != null && latestAccepted.get(memberID)?.invitation_id === invite.invitation_id
      && employees.data?.some(employee => employee.membership_id === memberID);
    const expanded = expandedInvite === invite.invitation_id;
    return <Box key={invite.invitation_id}>
      <Pressable accessibilityRole="button" accessibilityState={{ expanded }} style={styles.cardHeader}
        onPress={() => setExpandedInvite(expanded ? null : invite.invitation_id)}>
        <View style={styles.cardTitle}>
          <Label bold>{token ? 'Davet kodu' : 'Davet'}</Label>
          {invite.created_at && <Label muted size={type.caption}>{time(invite.created_at)}</Label>}
        </View>
        <StatusBadge active={status === 'pending' || status === 'accepted'}>{invitationStatuses[status] ?? status}</StatusBadge>
        <Ionicons name={expanded ? 'chevron-up' : 'chevron-down'} size={17} color={palette.muted} accessible={false} />
      </Pressable>
      {expanded && <>
        {token && <Label bold numeric selectable>{token}</Label>}
        {status === 'accepted' ? <>
          <Label bold>{invite.employee?.email ?? 'Hesap bilgisi mevcut değil'}</Label>
          <Label muted>Kullanım zamanı · {time(invite.accepted_at)}</Label>
          {canRemove && removeEmployee(memberID)}
        </> : <Label muted>Geçerlilik · {time(invite.expires_at)}</Label>}
        {status === 'pending' && <Row>
          {token && <Button title="Kodu paylaş" disabled={shareAction.busy || inviteAction.busy || inviteAction.uncertain}
            onPress={() => shareAction.run(() => Share.share({ message: token }))} />}
          <Button title="Daveti iptal et" danger disabled={inviteAction.busy || inviteAction.uncertain || invitations.loading} onPress={() => confirm(
            'Daveti iptal et', 'Bu davet koduyla işletmeye katılmak artık mümkün olmayacak.',
            () => inviteAction.run(async () => {
              await api(prefix + '/invitations/' + invite.invitation_id, { method: 'DELETE' });
              setRevoked(previous => new Set([...previous, invite.invitation_id]));
              setIssued(previous => {
                const remaining = { ...previous };
                delete remaining[invite.invitation_id];
                return remaining;
              });
              setLatestCreated(previous => previous?.invitation_id === invite.invitation_id ? null : previous);
              invitations.reload();
            }),
          )} />
        </Row>}
      </>}
    </Box>;
  }

  const newInvite = (invitations.loading || invitations.error) && latestCreated
    && !invitations.data?.some(item => item.invitation_id === latestCreated.invitation_id) ? latestCreated : null;
  const standaloneEmployees = (employees.data ?? []).filter(employee => !latestAccepted.has(employee.membership_id));
  return <Screen refresh={[employees, invitations]}>
    <Title>Ekip ve davetler</Title>
    <ActionFeedback action={employeeAction} checkTitle="Çalışan listesini kontrol et" onCheck={() => {
      employees.reload();
      employeeAction.clearError();
    }} />
    {(employees.loading || employees.error || standaloneEmployees.length > 0) && <Section title="Ekip">
      <Result load={employees}>{() => standaloneEmployees.map(employee => <Box key={employee.membership_id}>
        <Label bold>{employee.email}</Label>
        {removeEmployee(employee.membership_id)}
      </Box>)}</Result>
    </Section>}
    <Section title="Davetler">
      <Feedback error={shareAction.error} />
      <ActionFeedback action={inviteAction} checkTitle="Davet listesini kontrol et" onCheck={() => {
        invitations.reload();
        employees.reload();
        inviteAction.clearError();
      }} />
      <Row><Button title={inviteAction.pending ? 'İşleniyor…' : 'Davet oluştur'}
        primary disabled={inviteAction.busy || inviteAction.uncertain || invitations.loading || Boolean(invitations.error)} onPress={() => inviteAction.run(async () => {
        try {
          const invite = await api(prefix + '/invitations', { method: 'POST' });
          setIssued(previous => ({ ...previous, [invite.invitation_id]: invite }));
          setLatestCreated({ ...invite, status: 'pending' });
        }
        finally { invitations.reload(); }
      })} /></Row>
      {newInvite && renderInvitation(newInvite)}
      <Result load={invitations} empty={newInvite ? undefined : 'Davet kaydı yok.'}>{() => visibleInvites.length
        ? visibleInvites.map(renderInvitation) : !newInvite && <Label muted>Davet kaydı yok.</Label>}</Result>
    </Section>
  </Screen>;
}

const styles = StyleSheet.create({
  cardHeader: { flexDirection: 'row', alignItems: 'flex-start', gap: space.sm },
  cardTitle: { flex: 1 },
  badge: { alignSelf: 'flex-start', borderRadius: radius.control, paddingHorizontal: space.sm, paddingVertical: space.xs },
});
