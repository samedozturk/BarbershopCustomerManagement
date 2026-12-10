import React, { useContext, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { Api, Box, Button, Feedback, Field, Label, Result, Row, Screen, Section, Theme, Title, confirm, useAction, useLoad } from './ui';

export function SignIn({ signIn, themeButton, serverButton, diagnosticsButton, notice }) {
  const request = useContext(Api);
  const [mode, setMode] = useState('login');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [info, setInfo] = useState(null);
  const titles = { login: 'Giriş yap', register: 'Hesap oluştur', request: 'Şifremi unuttum', reset: 'Yeni parola belirle' };
  function change(next) {
    setPassword('');
    setCode('');
    setInfo(null);
    setMode(next);
  }

  return <Screen>
    <Title>Berber Yönetimi</Title>
    {notice && <Label muted>{notice}</Label>}
    {info && <Label muted>{info}</Label>}
    <Credentials key={mode} {...{ mode, email, setEmail, password, setPassword, code, setCode }}
      title={titles[mode]}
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
    <Row>
      {mode !== 'login' && <Button title="Girişe dön" onPress={() => change('login')} />}
      {mode === 'login' && <>
        <Button title="Hesap oluştur" onPress={() => change('register')} />
        <Button title="Şifremi unuttum" onPress={() => change('request')} />
      </>}
    </Row>
    <Row>{themeButton}{serverButton}{diagnosticsButton}</Row>
  </Screen>;
}

function Credentials({ mode, title, email, setEmail, password, setPassword, code, setCode, submit }) {
  const action = useAction();
  const valid = email.trim() && (mode === 'request' || (password.length >= (mode === 'login' ? 1 : 12) && (mode !== 'reset' || code.trim())));
  return <Section title={title}>
    <Field label="E-posta" keyboardType="email-address" autoCapitalize="none" autoComplete="email" value={email} onChangeText={setEmail} />
    {mode === 'reset' && <Field label="Doğrulama kodu" autoCapitalize="none" autoCorrect={false} autoComplete="one-time-code" value={code} onChangeText={setCode} />}
    {mode !== 'request' && <Field label={mode === 'reset' ? 'Yeni parola' : 'Parola'} secureTextEntry autoCapitalize="none" autoComplete={mode === 'login' ? 'current-password' : 'new-password'} value={password} onChangeText={setPassword} />}
    {(mode === 'register' || mode === 'reset') && <Label muted size={14}>En az 12 karakter kullanın.</Label>}
    <Feedback error={action.error} />
    <Button primary title={mode === 'request' ? 'Kod iste' : title} disabled={!valid || action.busy} onPress={() => action.run(submit)} />
  </Section>;
}

export function BusinessPicker({ choose, account, diagnostics }) {
  const api = useContext(Api);
  const businesses = useLoad('/businesses');
  const create = useAction();
  const join = useAction();
  const [name, setName] = useState('');
  const [invitation, setInvitation] = useState('');
  const [setup, setSetup] = useState(null);

  return <Screen>
    <Row>{diagnostics}</Row>
    <Title>İşletme seç</Title>
    <Result load={businesses}>{data => data?.length ? data.map(business =>
      <BusinessCard key={business.business_id} business={business} onPress={() => choose(business)} />
    ) : <Box><Label muted>Henüz bir işletmeye bağlı değilsiniz.</Label></Box>}</Result>
    <Row>
      <Button title="İşletme oluştur" selected={setup === 'create'} onPress={() => setSetup(setup === 'create' ? null : 'create')} />
      <Button title="Davetle katıl" selected={setup === 'join'} onPress={() => setSetup(setup === 'join' ? null : 'join')} />
    </Row>
    {setup === 'create' && <Box>
      <Field label="İşletme adı" value={name} onChangeText={setName} />
      <Feedback error={create.error} />
      <Button primary title="Oluştur" disabled={!name.trim() || create.busy} onPress={() => create.run(async () => {
        const business = await api('/businesses', { method: 'POST', body: { name: name.trim() } });
        await choose(business);
      })} />
    </Box>}
    {setup === 'join' && <Box>
      <Field label="Davet kodu" autoCapitalize="none" autoCorrect={false} value={invitation} onChangeText={setInvitation} />
      <Feedback error={join.error} />
      <Button primary title="Daveti kabul et" disabled={!invitation.trim() || join.busy} onPress={() => join.run(async () => {
        await api('/invitations/accept', { method: 'POST', body: { token: invitation.trim() } });
        setInvitation('');
        setSetup(null);
        businesses.reload();
      })} />
    </Box>}
    {account}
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
  card: { flexDirection: 'row', alignItems: 'center', gap: 14, padding: 16, minHeight: 82, borderRadius: 18, borderWidth: 1 },
  initials: { width: 46, height: 46, borderRadius: 14, alignItems: 'center', justifyContent: 'center' },
  info: { flex: 1, minWidth: 0, gap: 5 },
});

export function Account({ themeButton, serverButton, diagnosticsButton, signOut }) {
  const api = useContext(Api);
  const action = useAction();
  const [deleting, setDeleting] = useState(false);
  const [password, setPassword] = useState('');
  return <Section title="Hesap">
    <Row>{themeButton}{serverButton}{diagnosticsButton}<Button title="Çıkış yap" onPress={signOut} /></Row>
    {deleting ? <Box>
      <Field label="Mevcut parola" secureTextEntry value={password} onChangeText={setPassword} />
      <Feedback error={action.error?.status === 409 ? 'Sahibi olduğunuz işletmelerde aktif çalışanlar varken hesap silinemez.' : action.error} />
      <Row>
        <Button title="Vazgeç" disabled={action.busy} onPress={() => { setDeleting(false); setPassword(''); }} />
        <Button title="Hesabı kalıcı sil" danger disabled={!password || action.busy} onPress={() => confirm('Hesabı sil', 'Hesabınız kalıcı olarak silinecek.', () => action.run(async () => {
          await api('/auth/me', { method: 'DELETE', body: { password } });
          await signOut();
        }))} />
      </Row>
    </Box> : <Row><Button title="Hesabı sil" danger onPress={() => setDeleting(true)} /></Row>}
  </Section>;
}
