import React, { useContext, useEffect, useState } from 'react';
import { AppState, View } from 'react-native';
import { useIsFocused } from '@react-navigation/native';
import { Box, Divider, Label, Section, Theme, Api } from './ui';
import { describeChair, reviewRate } from './chair-status';
import { space, type } from './theme';

export function LiveChairs({ prefix, owner, dataVersion }) {
  const palette = useContext(Theme);
  const focused = useIsFocused();
  const api = useContext(Api);
  const [result, setResult] = useState(null);
  useEffect(() => {
    if (!focused) return;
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
        setResult({ api, prefix, data });
        timer = setTimeout(refresh, 4000);
      }
      deadline = setTimeout(() => {
        controller.abort();
        finish(null);
      }, 6000);
      api(prefix + '/chair-status', { signal: controller.signal }).then(finish, () => finish(null));
    }
    function onState(state) {
      pause();
      setResult(null);
      if (state === 'active') refresh();
    }
    const subscription = AppState.addEventListener('change', onState);
    onState(AppState.currentState ?? 'active');
    return () => { pause(); subscription.remove(); };
  }, [api, focused, prefix, dataVersion]);

  if (!focused || result?.api !== api || result?.prefix !== prefix) return null;
  const data = result.data;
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
