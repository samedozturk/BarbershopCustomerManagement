import React, { useContext, useEffect, useState } from 'react';
import { Pressable, Share, StyleSheet, View } from 'react-native';
import { Account } from './account';
import { useDraftGuard } from './navigation';
import { money, parseApiTime, time } from './api';
import { ActionFeedback, Api, Box, Button, DangerAction, Divider, Feedback, Field, Label, Result, Row, Screen, Section, Stack, Theme, Title, confirm, useAction, useLoad } from './ui';
import { radius, space, type } from './theme';

export function Management({ prefix, owner, business, changeBusiness, signOut, openSettings, section, go }) {
  const api = useContext(Api);
  const deletion = useAction();
  if (section === 'management') return <Screen>
    <Title>Yönetim</Title>
    <Box>
      <Label bold size={type.section}>{business.name}</Label>
      <StatusBadge>{owner ? 'İşletme sahibi' : 'Çalışan'}</StatusBadge>
      <Row><Button title="İşletme değiştir" variant="ghost" onPress={changeBusiness} /></Row>
    </Box>
    <View>
      <ManagementLink title="Hizmetler" onPress={() => go('services')} />
      {owner && <ManagementLink title="Ekip ve davetler" onPress={() => go('team')} />}
      <ManagementLink title="Hesap" onPress={() => go('account')} />
      <ManagementLink title="Ayarlar" onPress={openSettings} />
    </View>
  </Screen>;
  if (section === 'services') return <Services prefix={prefix} owner={owner} />;
  if (section === 'team' && owner) return <Team prefix={prefix} />;

  return <Screen>
    <Title>Hesap</Title>
    {section === 'account' && <>
      <Account business={business} signOut={signOut} openSettings={openSettings}>
        {owner && <DangerAction title="İşletmeyi sil" disabled={deletion.busy || deletion.uncertain} onPress={() => confirm(
          'İşletmeyi sil', business.name + ' ve ilişkili tüm kayıtlar kalıcı olarak silinecek.',
          () => deletion.run(async () => { await api(prefix, { method: 'DELETE' }); changeBusiness(); }),
        )} />}
      </Account>
      <ActionFeedback action={deletion} checkTitle="İşletme listesini kontrol et" onCheck={changeBusiness} />
    </>}
  </Screen>;
}

function ManagementLink({ title, onPress }) {
  return <>
    <Divider />
    <Pressable accessibilityRole="button" onPress={onPress} style={({ pressed }) => [styles.link, pressed && styles.pressed]}>
      <Label bold>{title}</Label>
    </Pressable>
  </>;
}

function StatusBadge({ children, active }) {
  const palette = useContext(Theme);
  return <View style={[styles.badge, { backgroundColor: active ? palette.accentSurface : palette.elevated }]}>
    <Label size={type.caption} bold style={{ color: active ? palette.accentText : palette.muted }}>{children}</Label>
  </View>;
}

function Services({ prefix, owner }) {
  const [editing, setEditing] = useState(null);
  const path = prefix + '/services';
  const list = useLoad(path);
  return <Screen refresh={editing ? [] : [list]}>
    <Title>Hizmetler</Title>
    <Section title="Hizmet kataloğu">
      {editing ? <ServiceForm key={editing.service_id ?? 'new'} service={editing} path={path}
        close={() => setEditing(null)} saved={() => { list.reload(); setEditing(null); }} />
        : owner && <Row><Button title="Hizmet ekle" primary disabled={list.refreshing} onPress={() => setEditing({})} /></Row>}
      <Result load={list} empty="Hizmet bulunmuyor.">{data => data.map(service => <Box key={service.service_id}>
        <View style={styles.cardHeader}>
          <Label bold style={styles.cardTitle}>{service.name}</Label>
          <StatusBadge active={service.active}>{service.active ? 'Aktif' : 'Pasif'}</StatusBadge>
        </View>
        <Label muted numeric>{money(service.current_price)}</Label>
        {owner && !editing && <Row><Button title="Düzenle" disabled={list.loading} onPress={() => setEditing(service)} /></Row>}
      </Box>)}</Result>
    </Section>
  </Screen>;
}

function ServiceForm({ service, path, close, saved }) {
  const api = useContext(Api);
  const action = useAction();
  const [name, setName] = useState(service.name ?? '');
  const [price, setPrice] = useState(String(service.current_price ?? '').replace('.', ','));
  const [active, setActive] = useState(service.active ?? true);
  const validPrice = /^\d{1,8}([.,]\d{1,2})?$/.test(price.trim());
  const locked = action.busy || action.uncertain;
  const dirty = name !== (service.name ?? '') || price !== String(service.current_price ?? '').replace('.', ',') || active !== (service.active ?? true);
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
    <ActionFeedback action={action} checkTitle="Kataloğu kontrol et" onCheck={saved} />
    <Row>
      {!action.uncertain && <Button title="Vazgeç" disabled={action.busy} onPress={() => draft.discard(close)} />}
      <Button title={action.pending ? 'Kaydediliyor…' : 'Kaydet'} primary
        disabled={locked || !name.trim() || !validPrice} onPress={() => action.run(async () => {
        const current_price = Number(price.trim().replace(',', '.'));
        const body = { name: name.trim(), current_price };
        if (service.service_id) await api(path + '/' + service.service_id, { method: 'PUT', body: { ...body, active } });
        else await api(path, { method: 'POST', body });
        saved();
      })} />
    </Row>
  </Stack>;
}

const invitationStatuses = { pending: 'Bekliyor', expired: 'Süresi doldu', revoked: 'İptal edildi' };

function Team({ prefix }) {
  const api = useContext(Api);
  const employees = useLoad(prefix + '/employees');
  const invitations = useLoad(prefix + '/invitations');
  const employeeAction = useAction();
  const inviteAction = useAction();
  const shareAction = useAction();
  const [issued, setIssued] = useState({});
  const [latestCreated, setLatestCreated] = useState(null);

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
    return <Box key={invite.invitation_id}>
      <View style={styles.cardHeader}>
        <Label style={styles.cardTitle} bold>{token ? 'Davet kodu' : 'Davet'}</Label>
        <StatusBadge active={status === 'pending'}>{invitationStatuses[status] ?? status}</StatusBadge>
      </View>
      {token && <Label bold numeric selectable>{token}</Label>}
      <Label muted>Geçerlilik · {time(invite.expires_at)}</Label>
      {status === 'pending' && <Row>
        {token && <Button title="Kodu paylaş" disabled={shareAction.busy || inviteAction.busy || inviteAction.uncertain}
          onPress={() => shareAction.run(() => Share.share({ message: token }))} />}
        <Button title="Daveti iptal et" danger disabled={inviteAction.busy || inviteAction.uncertain || invitations.loading} onPress={() => confirm(
          'Daveti iptal et', 'Bu davet koduyla işletmeye katılmak artık mümkün olmayacak.',
          () => inviteAction.run(async () => {
            await api(prefix + '/invitations/' + invite.invitation_id, { method: 'DELETE' });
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
    </Box>;
  }

  const newInvite = (invitations.loading || invitations.error) && latestCreated
    && !invitations.data?.some(item => item.invitation_id === latestCreated.invitation_id) ? latestCreated : null;
  return <Screen refresh={[employees, invitations]}>
    <Title>Ekip ve davetler</Title>
    <Section title="Ekip">
      <ActionFeedback action={employeeAction} checkTitle="Çalışan listesini kontrol et" onCheck={() => {
        employees.reload();
        employeeAction.clearError();
      }} />
      <Result load={employees} empty="Aktif çalışan yok.">{data => data.map(employee => <Box key={employee.membership_id}>
        <Label bold>{employee.email}</Label>
        <Row><Button title="Ekipten çıkar" danger disabled={employeeAction.busy || employeeAction.uncertain || employees.loading} onPress={() => confirm(
          'Çalışanı ekipten çıkar', 'Çalışan bu işletmeye erişemeyecek. Geçmiş ziyaretleri korunacak.',
          () => employeeAction.run(async () => {
            await api(prefix + '/employees/' + employee.membership_id, { method: 'DELETE' });
            employees.reload();
          }),
        )} /></Row>
      </Box>)}</Result>
    </Section>
    <Section title="Davetler">
      <Feedback error={shareAction.error} />
      <ActionFeedback action={inviteAction} checkTitle="Davet listesini kontrol et" onCheck={() => {
        invitations.reload();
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
      <Result load={invitations} empty={newInvite ? undefined : 'Davet kaydı yok.'}>{data => data.map(renderInvitation)}</Result>
    </Section>
  </Screen>;
}

const styles = StyleSheet.create({
  link: { minHeight: 48, justifyContent: 'center', paddingHorizontal: space.sm },
  pressed: { opacity: 0.65 },
  cardHeader: { flexDirection: 'row', alignItems: 'flex-start', gap: space.sm },
  cardTitle: { flex: 1 },
  badge: { alignSelf: 'flex-start', borderRadius: radius.control, paddingHorizontal: space.sm, paddingVertical: space.xs },
});
