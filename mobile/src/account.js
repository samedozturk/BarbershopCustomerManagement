import React, { useContext, useEffect, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Ionicons from '@expo/vector-icons/Ionicons';
import { BrandMark, SoftEntrance } from './chrome';
import { useBackAction, useRefreshOnForeground } from './navigation';
import { ActionFeedback, Api, Banner, Box, Button, DangerAction, DangerList, Divider, Feedback, Field, Label, Result, Row, Screen, ScreenHeader, Section, Stack, Theme, Title, useConfirm, useAction, useLoad } from './ui';
import { radius, space } from './theme';

export function SignIn({ signIn, themeButton, serverButton, notice, reduced }) {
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

  if (mode === 'welcome') return <Screen contentStyle={pickerStyles.welcome}>
    <SoftEntrance key={mode} reduced={reduced} style={pickerStyles.welcomeContent}>
      <View style={pickerStyles.brandBar}><BrandMark size={52} />{themeButton}</View>
      <View style={pickerStyles.intro}>
        <Label size={44} accessibilityRole="header" style={pickerStyles.wordmark}>Berber Yönetimi</Label>
        <Label muted>Müşterilerinizi, ziyaretlerinizi ve işletme gelirinizi takip edin.</Label>
      </View>
      {notice && <Banner tone="warning" message={notice} />}
      <Stack>
        <Button primary icon="log-in-outline" title="Giriş yap" onPress={() => change('login')} />
        <Button title="Kayıt ol" onPress={() => change('register')} />
      </Stack>
      {serverButton && <Row>{serverButton}</Row>}
    </SoftEntrance>
  </Screen>;

  return <Screen>
    <SoftEntrance key={mode} reduced={reduced} style={pickerStyles.credentials}>
      <ScreenHeader title={titles[mode]} onBack={back} action={themeButton} />
      {notice && <Banner tone="warning" message={notice} />}
      <Banner message={info} />
      <Box><Credentials {...{ mode, email, setEmail, password, setPassword, code, setCode }}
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
        }} /></Box>
      {mode === 'login' && <Row><Button variant="ghost" title="Şifremi unuttum" onPress={() => change('request')} /></Row>}
    </SoftEntrance>
  </Screen>;
}

function Credentials({ mode, title, email, setEmail, password, setPassword, code, setCode, submit, onCheck }) {
  const action = useAction();
  const valid = email.trim() && (mode === 'request' || (password.length >= (mode === 'login' ? 1 : 12) && (mode !== 'reset' || code.trim())));
  const pendingTitle = { login: 'Giriş yapılıyor…', register: 'Hesap oluşturuluyor…',
    request: 'Kod isteniyor…', reset: 'Parola güncelleniyor…' }[mode];
  return <View style={pickerStyles.form}>
    <Field label="E-posta" keyboardType="email-address" autoCapitalize="none" autoComplete="email" value={email} onChangeText={setEmail} />
    {mode === 'reset' && <Field label="Doğrulama kodu" autoCapitalize="none" autoCorrect={false} autoComplete="one-time-code" value={code} onChangeText={setCode} />}
    {mode !== 'request' && <Field label={mode === 'reset' ? 'Yeni parola' : 'Parola'} secureTextEntry autoCapitalize="none"
      autoComplete={mode === 'login' ? 'current-password' : 'new-password'} value={password} onChangeText={setPassword}
      help={mode !== 'login' ? 'En az 12 karakter kullanın.' : undefined} />}
    <ActionFeedback action={action} checkTitle={mode === 'request' ? 'Doğrulama kodu gir' : 'Giriş ekranına dön'} onCheck={onCheck} />
    <Button primary title={action.pending ? pendingTitle : mode === 'request' ? 'Kod iste' : title}
      disabled={!valid || action.busy || (action.uncertain && Boolean(onCheck))} onPress={() => action.run(submit)} />
  </View>;
}

export function BusinessPicker({ choose, autoSelect }) {
  const api = useContext(Api);
  const businesses = useLoad('/businesses');
  useRefreshOnForeground(businesses);
  const create = useAction();
  const join = useAction();
  const [name, setName] = useState('');
  const [invitation, setInvitation] = useState('');
  const [setup, setSetup] = useState(null);
  const hasBusinesses = Boolean(businesses.data?.length);
  const busy = create.busy || join.busy;
  const showSetup = !hasBusinesses || setup !== null;
  useBackAction(() => {
    if (!busy) setSetup(hasBusinesses && setup !== 'options' ? 'options' : null);
  }, setup !== null, 20);
  useEffect(() => {
    if (autoSelect && !setup && !businesses.loading && !busy && businesses.data?.length === 1) choose(businesses.data[0]);
  }, [autoSelect, setup, businesses.data, businesses.loading, choose, busy]);

  function checkBusinesses(action) {
    setSetup(null);
    action.clearError();
    businesses.reload();
  }

  return <Screen refresh={busy ? [] : [businesses]}>
    <Title>{businesses.data?.length === 0 ? 'İşletme kurulumu' : 'İşletme seç'}</Title>
    <Result load={businesses} empty="Henüz bir işletmeye bağlı değilsiniz.">{data => data.map(business =>
      <BusinessCard key={business.business_id} business={business} disabled={busy || businesses.loading}
        onPress={() => choose(business)} />
    )}</Result>
    {hasBusinesses && <Row><Button title="İşletme ekle" selected={showSetup} disabled={busy || businesses.loading}
      onPress={() => setSetup(showSetup ? null : 'options')} /></Row>}
    {businesses.data && showSetup && <Stack>
      <Row>
        <Button title="İşletme oluştur" selected={setup === 'create'} disabled={busy || businesses.loading}
          onPress={() => setSetup('create')} />
        <Button title="Davetle katıl" selected={setup === 'join'} disabled={busy || businesses.loading}
          onPress={() => setSetup('join')} />
      </Row>
      {setup === 'create' && <Stack>
        <Field label="İşletme adı" value={name} onChangeText={setName} />
        <ActionFeedback action={create} checkTitle="İşletme listesini kontrol et" onCheck={() => checkBusinesses(create)} />
        <Button primary title="Oluştur" disabled={!name.trim() || create.busy || create.uncertain || businesses.loading} onPress={() => create.run(async () => {
          const business = await api('/businesses', { method: 'POST', body: { name: name.trim() } });
          await choose(business);
        })} />
      </Stack>}
      {setup === 'join' && <Stack>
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
    </Stack>}
  </Screen>;
}

function BusinessCard({ business, onPress, disabled }) {
  const palette = useContext(Theme);
  const name = business.name;
  const role = business.role === 'owner' ? 'İşletme sahibi' : 'Çalışan';
  const initials = name.trim().split(/\s+/).slice(0, 2)
    .map(word => Array.from(word)[0] ?? '').join('').toLocaleUpperCase('tr-TR');
  return <Pressable accessibilityRole="button" accessibilityLabel={name + ', ' + role} accessibilityState={{ disabled }} disabled={disabled}
    onPress={onPress} style={({ pressed }) => [pickerStyles.card, {
      borderColor: pressed ? palette.accent : palette.border, backgroundColor: palette.surface, opacity: disabled ? 0.55 : 1,
    }]}>
    <View accessible={false} style={[pickerStyles.initials, { backgroundColor: palette.accentSurface }]}>
      <Label bold style={{ color: palette.accentText }}>{initials || '•'}</Label>
    </View>
    <View style={pickerStyles.info}>
      <Label bold size={18}>{name}</Label>
      <View style={[pickerStyles.role, { backgroundColor: palette.elevated }]}>
        <Label muted size={13}>{role}</Label>
      </View>
    </View>
    <Ionicons name="chevron-forward" size={18} color={palette.muted} accessible={false} />
  </Pressable>;
}

const pickerStyles = StyleSheet.create({
  form: { gap: space.md },
  welcome: { flexGrow: 1 },
  welcomeContent: { flexGrow: 1, gap: space.xl },
  brandBar: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  intro: { paddingTop: space.xxl, paddingBottom: space.sm, gap: space.md },
  wordmark: { fontWeight: '700', letterSpacing: -1.6 },
  credentials: { gap: space.lg },
  card: { flexDirection: 'row', alignItems: 'center', gap: space.md, padding: space.lg, minHeight: 82, borderRadius: radius.card, borderWidth: 1 },
  initials: { width: 46, height: 46, borderRadius: radius.control, alignItems: 'center', justifyContent: 'center' },
  info: { flex: 1, minWidth: 0, gap: space.xs },
  role: { alignSelf: 'flex-start', borderRadius: radius.control, paddingHorizontal: space.sm, paddingVertical: space.xs },
});

export function Account({ business, signOut, openSettings, children }) {
  const confirm = useConfirm();
  const api = useContext(Api);
  const action = useAction();
  const [deleting, setDeleting] = useState(false);
  const [password, setPassword] = useState('');
  return <>
    <Stack>
      {business && <Label muted>{business.role === 'owner' ? 'İşletme sahibi' : 'Çalışan berber'}</Label>}
      <Row>
        {openSettings && <Button title="Ayarlar" onPress={openSettings} />}
        <Button title="Çıkış yap" onPress={signOut} />
      </Row>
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
