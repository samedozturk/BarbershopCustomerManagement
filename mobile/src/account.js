import React, { useContext, useEffect, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { useBackAction } from './navigation';
import { ActionFeedback, Api, Banner, Button, DangerAction, DangerList, Divider, Feedback, Field, Label, Result, Row, Screen, ScreenHeader, Section, Stack, Theme, Title, confirm, useAction, useLoad } from './ui';

export function SignIn({ signIn, themeButton, serverButton, notice }) {
  const request = useContext(Api);
  const [mode, setMode] = useState('welcome');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [info, setInfo] = useState(null);
  const titles = { login: 'Giriş yap', register: 'Kayıt ol', request: 'Şifremi unuttum', reset: 'Yeni parola belirle' };
  function change(next) {
    setPassword('');
    setCode('');
    setInfo(null);
    setMode(next);
  }

  function back() {
    change(mode === 'reset' ? 'request' : mode === 'request' ? 'login' : 'welcome');
  }
  useBackAction(back, mode !== 'welcome');

  if (mode === 'welcome') return <Screen>
    <View style={pickerStyles.topRight}>{themeButton}</View>
    <Title>Berber Yönetimi</Title>
    {notice && <Label muted>{notice}</Label>}
    <Button primary title="Giriş yap" onPress={() => change('login')} />
    <Button title="Kayıt ol" onPress={() => change('register')} />
    {serverButton && <Row>{serverButton}</Row>}
  </Screen>;

  return <Screen>
    <ScreenHeader title={titles[mode]} onBack={back} />
    {notice && <Label muted>{notice}</Label>}
    <Banner message={info} />
    <Credentials key={mode} {...{ mode, email, setEmail, password, setPassword, code, setCode }}
      title={titles[mode]}
      onCheck={mode === 'login' ? undefined : () => change(mode === 'request' ? 'reset' : 'login')}
      submit={async () => {
        const address = email.trim();
        if (mode === 'request') {
          await request('/auth/password/reset/request', { method: 'POST', body: { email: address } });
          change('reset');
          setInfo('Hesap kayıtlıysa e-postanıza bir kod gönderilir.');
        } else if (mode === 'reset') {
          await request('/auth/password/reset', { method: 'POST', body: { email: address, code: code.trim(), new_password: password } });
          change('login');
          setInfo('Parolanız güncellendi. Tekrar giriş yapın.');
        } else {
          const result = await request('/auth/' + mode, { method: 'POST', body: { email: address, password } });
          await signIn(result.token);
        }
      }} />
    {mode === 'login' && <Row><Button title="Şifremi unuttum" onPress={() => change('request')} /></Row>}
  </Screen>;
}

function Credentials({ mode, title, email, setEmail, password, setPassword, code, setCode, submit, onCheck }) {
  const action = useAction();
  const valid = email.trim() && (mode === 'request' || (password.length >= (mode === 'login' ? 1 : 12) && (mode !== 'reset' || code.trim())));
  return <View style={pickerStyles.form}>
    <Field label="E-posta" keyboardType="email-address" autoCapitalize="none" autoComplete="email" value={email} onChangeText={setEmail} />
    {mode === 'reset' && <Field label="Doğrulama kodu" autoCapitalize="none" autoCorrect={false} autoComplete="one-time-code" value={code} onChangeText={setCode} />}
    {mode !== 'request' && <Field label={mode === 'reset' ? 'Yeni parola' : 'Parola'} secureTextEntry autoCapitalize="none" autoComplete={mode === 'login' ? 'current-password' : 'new-password'} value={password} onChangeText={setPassword} />}
    {(mode === 'register' || mode === 'reset') && <Label muted size={14}>En az 12 karakter kullanın.</Label>}
    <ActionFeedback action={action} checkTitle={mode === 'request' ? 'Doğrulama kodu gir' : 'Giriş ekranına dön'} onCheck={onCheck} />
    <Button primary title={mode === 'request' ? 'Kod iste' : title}
      disabled={!valid || action.busy || (action.uncertain && Boolean(onCheck))} onPress={() => action.run(submit)} />
  </View>;
}

export function BusinessPicker({ choose, autoSelect }) {
  const api = useContext(Api);
  const businesses = useLoad('/businesses');
  const create = useAction();
  const join = useAction();
  const [name, setName] = useState('');
  const [invitation, setInvitation] = useState('');
  const [setup, setSetup] = useState(null);
  const [showSetup, setShowSetup] = useState(false);
  useBackAction(() => {
    if (setup) setSetup(null);
    else setShowSetup(false);
  }, Boolean(setup || showSetup), 20);
  useEffect(() => {
    if (autoSelect && !businesses.loading && !create.busy && !join.busy && businesses.data?.length === 1) choose(businesses.data[0]);
  }, [autoSelect, businesses.data, businesses.loading, choose, create.busy, join.busy]);

  function checkBusinesses(action) {
    setSetup(null);
    action.clearError();
    businesses.reload();
  }

  return <Screen refresh={create.busy || join.busy ? [] : [businesses]}>
    <Title>{businesses.data?.length === 0 ? 'İşletme kurulumu' : 'İşletme seç'}</Title>
    <Result load={businesses} empty="Henüz bir işletmeye bağlı değilsiniz.">{data => data.map(business =>
      <BusinessCard key={business.business_id} business={business} onPress={() => choose(business)} />
    )}</Result>
    {Boolean(businesses.data?.length) && <Row><Button title="İşletme ekle" selected={showSetup} onPress={() => setShowSetup(!showSetup)} /></Row>}
    {(showSetup || businesses.data?.length === 0) && <Row>
      <Button title="İşletme oluştur" selected={setup === 'create'} onPress={() => setSetup(setup === 'create' ? null : 'create')} />
      <Button title="Davetle katıl" selected={setup === 'join'} onPress={() => setSetup(setup === 'join' ? null : 'join')} />
    </Row>}
    {(showSetup || businesses.data?.length === 0) && setup === 'create' && <Stack>
      <Field label="İşletme adı" value={name} onChangeText={setName} />
      <ActionFeedback action={create} checkTitle="İşletme listesini kontrol et" onCheck={() => checkBusinesses(create)} />
      <Button primary title="Oluştur" disabled={!name.trim() || create.busy || create.uncertain || businesses.loading} onPress={() => create.run(async () => {
        const business = await api('/businesses', { method: 'POST', body: { name: name.trim() } });
        await choose(business);
      })} />
    </Stack>}
    {(showSetup || businesses.data?.length === 0) && setup === 'join' && <Stack>
      <Field label="Davet kodu" autoCapitalize="none" autoCorrect={false} value={invitation} onChangeText={setInvitation} />
      <ActionFeedback action={join} checkTitle="İşletme listesini kontrol et" onCheck={() => checkBusinesses(join)} />
      <Button primary title="Daveti kabul et" disabled={!invitation.trim() || join.busy || join.uncertain || businesses.loading} onPress={() => join.run(async () => {
        try {
          await api('/invitations/accept', { method: 'POST', body: { token: invitation.trim() } });
        } catch (error) {
          if (error.status === 409) businesses.reload();
          throw error;
        }
        setInvitation('');
        setSetup(null);
        businesses.reload();
      })} />
    </Stack>}
  </Screen>;
}

function BusinessCard({ business, onPress }) {
  const palette = useContext(Theme);
  const name = business.name;
  const role = business.role === 'owner' ? 'İşletme sahibi' : 'Çalışan';
  const initials = name.trim().split(/\s+/).slice(0, 2)
    .map(word => Array.from(word)[0] ?? '').join('').toLocaleUpperCase('tr-TR');
  return <Pressable accessibilityRole="button" accessibilityLabel={name + ', ' + role}
    onPress={onPress} style={({ pressed }) => [pickerStyles.card, {
      borderColor: pressed ? palette.accent : palette.border, backgroundColor: palette.surface,
    }]}>
    <View accessible={false} style={[pickerStyles.initials, { backgroundColor: palette.accentSurface }]}>
      <Label bold style={{ color: palette.accent }}>{initials || '•'}</Label>
    </View>
    <View style={pickerStyles.info}>
      <Label bold size={18}>{name}</Label>
      <Label muted size={14}>{role}</Label>
    </View>
    <Label size={26} muted>›</Label>
  </Pressable>;
}

const pickerStyles = StyleSheet.create({
  form: { gap: 12 },
  topRight: { alignSelf: 'flex-end' },
  card: { flexDirection: 'row', alignItems: 'center', gap: 14, padding: 16, minHeight: 82, borderRadius: 18, borderWidth: 1 },
  initials: { width: 46, height: 46, borderRadius: 14, alignItems: 'center', justifyContent: 'center' },
  info: { flex: 1, minWidth: 0, gap: 5 },
});

export function Account({ business, signOut, children }) {
  const api = useContext(Api);
  const action = useAction();
  const [deleting, setDeleting] = useState(false);
  const [password, setPassword] = useState('');
  return <>
    <Stack>
      {business && <Label muted>{business.role === 'owner' ? 'İşletme sahibi' : 'Çalışan berber'}</Label>}
      <Row><Button title="Çıkış yap" onPress={signOut} /></Row>
    </Stack>
    <Section title="Kalıcı işlemler">
      <DangerList>
        <DangerAction title="Hesabı sil" onPress={() => setDeleting(true)} disabled={action.busy} />
        {children && <><Divider />{children}</>}
      </DangerList>
      {deleting && <Stack>
        <Field label="Mevcut parola" secureTextEntry value={password} onChangeText={setPassword} />
        {action.error?.status === 409
          ? <Feedback error="Sahibi olduğunuz işletmelerde aktif çalışanlar varken hesap silinemez." />
          : <ActionFeedback action={action} checkTitle="Yeniden giriş yap" onCheck={signOut} />}
        <Row>
          <Button title="Vazgeç" disabled={action.busy} onPress={() => { setDeleting(false); setPassword(''); }} />
          <Button title="Hesabı kalıcı sil" danger disabled={!password || action.busy || action.uncertain} onPress={() => confirm('Hesabı sil', 'Hesabınız kalıcı olarak silinecek.', () => action.run(async () => {
            await api('/auth/me', { method: 'DELETE', body: { password } });
            await signOut();
          }))} />
        </Row>
      </Stack>}
    </Section>
  </>;
}
