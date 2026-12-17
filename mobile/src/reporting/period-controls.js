import React, { useState } from 'react';
import { addDays } from '../api';
import { DateField } from '../date-field';
import { Box, Button, Chip, Feedback, Label, Row, Section } from '../ui';
import { periodError, reportPeriod } from './data';

const presets = [['week', 'Bu hafta'], ['recent', 'Son 7 gün'], ['month', 'Bu ay']];

export function PeriodControls({ day, value, onChange }) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(value);
  const [compare, setCompare] = useState(false);
  const [error, setError] = useState(null);

  function edit() {
    setDraft({
      ...value,
      compare_from: value.compare_from ?? addDays(value.from, -7),
      compare_to: value.compare_to ?? value.from,
    });
    setCompare(Boolean(value.compare_from));
    setError(null);
    setEditing(true);
  }

  function apply() {
    const next = { from: draft.from, to: draft.to, ...(compare && {
      compare_from: draft.compare_from, compare_to: draft.compare_to,
    }) };
    const problem = periodError(next);
    setError(problem);
    if (problem) return;
    setEditing(false);
    onChange(next);
  }

  function field(key, label) {
    return <DateField label={label} value={draft[key]} onChange={date => setDraft(current => ({ ...current, [key]: date }))} />;
  }

  return <Box>
    <Section title="Dönem">
      <Label numeric>{value.from} – {value.to} (bitiş hariç)</Label>
      <Row>
        {presets.map(([key, label]) => <Chip key={key} title={label} onPress={() => {
          setEditing(false);
          onChange(reportPeriod(day, key));
        }} />)}
        <Chip title="Özel dönem" selected={editing} onPress={() => editing ? setEditing(false) : edit()} />
      </Row>
      {editing && <>
        <Row>{field('from', 'Başlangıç')}{field('to', 'Bitiş (hariç)')}</Row>
        <Row><Chip title="Özel karşılaştırma" selected={compare} onPress={() => setCompare(value => !value)} /></Row>
        {compare && <Row>{field('compare_from', 'Karşılaştırma başlangıcı')}{field('compare_to', 'Karşılaştırma bitişi (hariç)')}</Row>}
        <Feedback error={error} />
        <Button title="Dönemi göster" primary onPress={apply} />
      </>}
    </Section>
  </Box>;
}
