import React, { useContext, useEffect, useState } from 'react';
import { AppState, View } from 'react-native';
import { useIsFocused } from '@react-navigation/native';
import { Box, Divider, Label, Section, Theme, Api } from './ui';
import { cameraOutages, describeChair, reviewRate } from './chair-status';
import { space, type } from './theme';

const ChairFeed = React.createContext(null);
export const CameraAlerts = React.createContext({ offline: [], unmatched: 0 });

export function ChairProvider({ prefix, dataVersion, children }) {
  const [watching, setWatching] = useState(false);
  const history = React.useRef(new Map());
  const api = useContext(Api);
  const [result, setResult] = useState(null);
  useEffect(() => {
    let request, timer, deadline;
    function pause() {
      clearTimeout(timer);
      clearTimeout(deadline);
      request?.abort();
      request = null;
    }
    function refresh() {
      const controller = new AbortController();
      request = controller;
      function finish(data) {
        if (request !== controller) return;
        clearTimeout(deadline);
        request = null;
        const { since, offline } = cameraOutages(history.current, data?.chairs ?? [], Date.now());
        history.current = since;
        setResult(previous => {
          const alerts = previous?.alerts;
          const unmatched = data?.unmatched ?? 0;
          const same = unmatched === alerts?.unmatched && offline.length === alerts.offline.length &&
            offline.every((email, i) => email === alerts.offline[i]);
          return { api, prefix, data, alerts: same ? alerts : { offline, unmatched } };
        });
        timer = setTimeout(refresh, watching ? 4000 : 20000);
      }
      deadline = setTimeout(() => {
        controller.abort();
        finish(null);
      }, 6000);
      api(prefix + '/chair-status', { signal: controller.signal }).then(finish, () => finish(null));
    }
    function onState(state) {
      pause();
      if (state !== 'active') history.current.clear();
      setResult(null);
      if (state === 'active') refresh();
    }
    const subscription = AppState.addEventListener('change', onState);
    if ((AppState.currentState ?? 'active') === 'active') refresh();
    return () => { pause(); subscription.remove(); };
  }, [api, watching, prefix, dataVersion]);

  const current = result?.api === api && result?.prefix === prefix ? result : null;
  return <CameraAlerts.Provider value={current?.alerts ?? { offline: [], unmatched: 0 }}>
    <ChairFeed.Provider value={{ current, setWatching }}>{children}</ChairFeed.Provider>
  </CameraAlerts.Provider>;
}

export function LiveChairs({ owner }) {
  const palette = useContext(Theme);
  const focused = useIsFocused();
  const { current, setWatching } = useContext(ChairFeed);
  useEffect(() => {
    if (focused) setWatching(true);
    return () => setWatching(false);
  }, [focused, setWatching]);
  if (!focused || !current) return null;
  const data = current.data;
  if (!data) return <Label muted>Koltuk bilgileri alınamadı. Yeniden deneniyor…</Label>;
  if (!data.chairs.length && !data.reviewed) return null;
  return <Section title={owner ? 'Canlı koltuklar' : 'Koltuğum'}>
    <Box>
      {data.chairs.map((chair, index) => {
        const { label, color, duration } = describeChair(chair);
        return <React.Fragment key={chair.membership_id}>
          {index > 0 && <Divider />}
          <View style={{ flexDirection: 'row', alignItems: 'center', gap: space.md }}>
            <View style={{ flex: 1, gap: space.xs }}>
              {owner && <Label bold numberOfLines={1}>{chair.email}</Label>}
              <Label size={type.label} style={{ color: palette[color] }}>● {label}</Label>
              {chair.state !== 'offline' && <Label muted size={type.caption}>Kamera bağlı</Label>}
            </View>
            {duration && <Label bold numeric size={type.section}>{duration}</Label>}
          </View>
          {chair.state === 'active' && chair.suggested_customer_name && <View style={{
            gap: space.xs, padding: space.md, borderRadius: 12, backgroundColor: palette.accentSurface,
          }}>
            <Label size={type.caption} style={{ color: palette.accentText }}>Olası müşteri</Label>
            <Label bold>{chair.suggested_customer_name}</Label>
            {!!chair.last_services?.length && <Label size={type.label}>Son ziyaret · {chair.last_services.join(' · ')}</Label>}
          </View>}
        </React.Fragment>;
      })}
      {!!data.reviewed && <>
        {!!data.chairs.length && <Divider />}
        <Label bold size={type.label}>Kamera değerlendirmesi · Son 7 gün</Label>
        <Label muted size={type.caption}>Hizmet verilmedi · {reviewRate(data.false_detections, data.reviewed)}</Label>
        <Label muted size={type.caption}>Değiştirilen güçlü öneriler · {reviewRate(data.corrected, data.suggested)}</Label>
      </>}
    </Box>
  </Section>;
}
