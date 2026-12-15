import React, { useContext, useState } from 'react';
import { Share } from 'react-native';
import { Account } from './account';
import { useDraftGuard } from './navigation';
import { money, time } from './api';
import { Api, Box, Button, DangerAction, Feedback, Field, Label, Result, Row, Screen, Section, Stack, Title, confirm, useAction, useLoad } from './ui';

export function Management({ prefix, owner, business, changeBusiness, signOut, section }) {
  const api = useContext(Api);
  const deletion = useAction();

  return <Screen>
    <Title>{{ services: 'Hizmetler', team: 'Çalışanlar', account: 'Hesap' }[section]}</Title>
    {section === 'services' && <Services prefix={prefix} owner={owner} />}
    {section === 'team' && owner && <Team prefix={prefix} />}
    {section === 'account' && <>
      <Account business={business} signOut={signOut}>
        {owner && <DangerAction title="İşletmeyi sil" disabled={deletion.busy} onPress={() => confirm(
          'İşletmeyi sil', business.name + ' ve ilişkili tüm kayıtlar kalıcı olarak silinecek.',
          () => deletion.run(async () => { await api(prefix, { method: 'DELETE' }); changeBusiness(); }),
        )} />}
      </Account>
      <Feedback error={deletion.error} />
    </>}
  </Screen>;
}

function Services({ prefix, owner }) {
  const [editing, setEditing] = useState(null);
  const path = prefix + '/services';
  const list = useLoad(path);
  return <Section title="Hizmet kataloğu">
    {editing ? <ServiceForm key={editing.service_id ?? 'new'} service={editing} path={path}
      close={() => setEditing(null)} saved={() => { list.reload(); setEditing(null); }} />
      : owner && <Row><Button title="Hizmet ekle" primary onPress={() => setEditing({})} /></Row>}
    <Result load={list}>{data => data?.length ? data.map(service => <Box key={service.service_id}>
      <Label bold>{service.name}</Label>
      <Label muted>{money(service.current_price)}{service.active ? '' : ' · Pasif'}</Label>
      {owner && !editing && <Row><Button title="Düzenle" onPress={() => setEditing(service)} /></Row>}
    </Box>) : <Label muted>Hizmet bulunmuyor.</Label>}</Result>
  </Section>;
}

function ServiceForm({ service, path, close, saved }) {
  const api = useContext(Api);
  const action = useAction();
  const [name, setName] = useState(service.name ?? '');
  const [price, setPrice] = useState(String(service.current_price ?? '').replace('.', ','));
  const [active, setActive] = useState(service.active ?? true);
  const dirty = name !== (service.name ?? '') || price !== String(service.current_price ?? '').replace('.', ',') || active !== (service.active ?? true);
  const draft = useDraftGuard(dirty && !action.error?.uncertain, action.busy);

  return <Stack>
    <Field label="Hizmet adı" value={name} onChangeText={setName} />
    <Field label="Fiyat (TL)" value={price} onChangeText={setPrice} keyboardType="decimal-pad" />
    {service.service_id && <Row>
      <Button title="Aktif" selected={active} onPress={() => setActive(true)} />
      <Button title="Pasif" selected={!active} onPress={() => setActive(false)} />
    </Row>}
    <Feedback error={action.error} />
    <Row>
      <Button title={action.error?.uncertain ? 'Kataloğu kontrol et' : 'Vazgeç'} disabled={action.busy}
        onPress={action.error?.uncertain ? saved : () => draft.discard(close)} />
      <Button title="Kaydet" primary disabled={action.busy || !name.trim() || !price.trim() || action.error?.uncertain} onPress={() => action.run(async () => {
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
        <Button title="Daveti iptal et" danger disabled={inviteAction.busy} onPress={() => confirm(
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

  return <>
    <Section title="Ekip">
      <Feedback error={employeeAction.error} />
      <Result load={employees}>{data => data?.length ? data.map(employee => <Box key={employee.membership_id}>
        <Label bold>{employee.email}</Label>
        <Row><Button title="Ekipten çıkar" danger disabled={employeeAction.busy} onPress={() => confirm(
          'Çalışanı ekipten çıkar', 'Çalışan bu işletmeye erişemeyecek. Geçmiş ziyaretleri korunacak.',
          () => employeeAction.run(async () => {
            await api(prefix + '/employees/' + employee.membership_id, { method: 'DELETE' });
            employees.reload();
          }),
        )} /></Row>
      </Box>) : <Label muted>Aktif çalışan yok.</Label>}</Result>
    </Section>
    <Section title="Davetler">
      <Feedback error={inviteAction.error} />
      <Row><Button title="Davet oluştur" primary disabled={inviteAction.busy || inviteAction.error?.uncertain} onPress={() => inviteAction.run(async () => {
        setCreated(null);
        try { setCreated(await api(prefix + '/invitations', { method: 'POST' })); }
        finally { invitations.reload(); }
      })} /></Row>
      {created && !invitations.data && renderInvitation({ ...created, status: 'pending' })}
      <Result load={invitations}>{data => data?.length ? data.map(renderInvitation)
        : <Label muted>Davet kaydı yok.</Label>}</Result>
    </Section>
  </>;
}
