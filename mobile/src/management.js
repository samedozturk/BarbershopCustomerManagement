import React, { useContext, useState } from 'react';
import { Share } from 'react-native';
import { Account } from './account';
import { useDraftGuard } from './navigation';
import { money, time } from './api';
import { ActionFeedback, Api, Box, Button, DangerAction, Field, Label, Result, Row, Screen, Section, Stack, Title, confirm, useAction, useLoad } from './ui';

export function Management({ prefix, owner, business, changeBusiness, signOut, openSettings, section }) {
  const api = useContext(Api);
  const deletion = useAction();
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
      <Label bold>{service.name}</Label>
      <Label muted>{money(service.current_price)}{service.active ? '' : ' · Pasif'}</Label>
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
  const dirty = name !== (service.name ?? '') || price !== String(service.current_price ?? '').replace('.', ',') || active !== (service.active ?? true);
  const draft = useDraftGuard(dirty && !action.uncertain, action.busy);

  return <Stack>
    <Field label="Hizmet adı" value={name} onChangeText={setName} />
    <Field label="Fiyat (TL)" value={price} onChangeText={setPrice} keyboardType="decimal-pad" />
    {service.service_id && <Row>
      <Button title="Aktif" selected={active} onPress={() => setActive(true)} />
      <Button title="Pasif" selected={!active} onPress={() => setActive(false)} />
    </Row>}
    <ActionFeedback action={action} checkTitle="Kataloğu kontrol et" onCheck={saved} />
    <Row>
      {!action.uncertain && <Button title="Vazgeç" disabled={action.busy} onPress={() => draft.discard(close)} />}
      <Button title={action.pending ? 'Kaydediliyor…' : 'Kaydet'} primary
        disabled={action.busy || !name.trim() || !price.trim() || action.uncertain} onPress={() => action.run(async () => {
        const current_price = Number(price.trim().replace(',', '.'));
        if (!/^\d{1,8}([.,]\d{1,2})?$/.test(price.trim())) throw new Error('En fazla iki ondalık basamaklı geçerli bir fiyat girin.');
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
  const [created, setCreated] = useState(null);
  function renderInvitation(invite) {
    const token = invite.status === 'pending' && created?.invitation_id === invite.invitation_id ? created.token : null;
    return <Box key={invite.invitation_id}>
      <Label bold>{invitationStatuses[invite.status] ?? invite.status}</Label>
      <Label muted>Geçerlilik · {time(invite.expires_at)}</Label>
      {token && <Label selectable>{token}</Label>}
      {invite.status === 'pending' && <Row>
        {token && <Button title="Kodu paylaş" onPress={() => inviteAction.run(() => Share.share({ message: token }))} />}
        <Button title="Daveti iptal et" danger disabled={inviteAction.busy || inviteAction.uncertain || invitations.loading} onPress={() => confirm(
          'Daveti iptal et', 'Bu davet koduyla işletmeye katılmak artık mümkün olmayacak.',
          () => inviteAction.run(async () => {
            await api(prefix + '/invitations/' + invite.invitation_id, { method: 'DELETE' });
            if (created?.invitation_id === invite.invitation_id) setCreated(null);
            invitations.reload();
          }),
        )} />
      </Row>}
    </Box>;
  }

  return <Screen refresh={[employees, invitations]}>
    <Title>Çalışanlar</Title>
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
      <ActionFeedback action={inviteAction} checkTitle="Davet listesini kontrol et" onCheck={() => {
        invitations.reload();
        inviteAction.clearError();
      }} />
      <Row><Button title="Davet oluştur" primary disabled={inviteAction.busy || inviteAction.uncertain || invitations.loading || Boolean(invitations.error)} onPress={() => inviteAction.run(async () => {
        setCreated(null);
        try { setCreated(await api(prefix + '/invitations', { method: 'POST' })); }
        finally { invitations.reload(); }
      })} /></Row>
      {created && (invitations.loading || invitations.error) &&
        !invitations.data?.some(invitation => invitation.invitation_id === created.invitation_id) &&
        renderInvitation({ ...created, status: 'pending' })}
      <Result load={invitations} empty={created ? undefined : 'Davet kaydı yok.'}>{data => data.map(renderInvitation)}</Result>
    </Section>
  </Screen>;
}
