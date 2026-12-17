import React, { useState } from 'react';
import { Platform } from 'react-native';
import DateTimePicker, { DateTimePickerAndroid } from '@react-native-community/datetimepicker';
import { istanbulDateTime, today } from './api';
import { FilterDialog, FilterOptions } from './filter-dialog';
import { Button, Field, IconButton, Label, Row } from './ui';

const monthFormatter = new Intl.DateTimeFormat('tr-TR', { month: 'long', timeZone: 'UTC' });
const months = [['', 'Yılın tamamı'], ...Array.from({ length: 12 }, (_, month) => [
  String(month + 1).padStart(2, '0'), monthFormatter.format(new Date(Date.UTC(2024, month, 1))),
])];
const monthLabel = month => months.find(([key]) => key === month)?.[1];

export function VisitDayFilter({ value, onChange }) {
  const [draft, setDraft] = useState(null);
  const dates = {
    mode: 'date',
    timeZoneName: 'Europe/Istanbul',
    value: new Date(istanbulDateTime(draft || value || today(), '12:00')),
  };

  function open() {
    if (Platform.OS === 'android') {
      DateTimePickerAndroid.open({ ...dates, onValueChange: (_, day) => {
        if (day) onChange(today(day));
      } });
    } else {
      setDraft(value || today());
    }
  }

  return <>
    <Row>
      <Button title="Tarih seç" icon="calendar-outline" onPress={open} />
      {value ? <>
        <Label numeric>{value}</Label>
        <IconButton icon="close-outline" label="Tarih filtresini temizle" onPress={() => onChange('')} />
      </> : null}
    </Row>
    {draft && <FilterDialog title="Ziyaret günü" onClose={() => setDraft(null)}>
      <DateTimePicker {...dates} display="inline" locale="tr-TR" onValueChange={(_, day) => {
        if (day) setDraft(today(day));
      }} />
      <Button title="Uygula" primary onPress={() => {
        onChange(draft);
        setDraft(null);
      }} />
    </FilterDialog>}
  </>;
}

export function CustomerPeriodFilter({ value, onChange }) {
  const [step, setStep] = useState(null);
  const [year, setYear] = useState('');
  const [month, setMonth] = useState('');
  const [yearInput, setYearInput] = useState('');

  function open() {
    const [initialYear, initialMonth = ''] = (value || today().slice(0, 4)).split('-');
    setYear(initialYear);
    setMonth(initialMonth);
    setStep('period');
  }

  return <>
    <Row>
      <Button title="Tarih seç" icon="calendar-outline" onPress={open} />
      {value ? <>
        <Label>{value.length === 7 ? monthLabel(value.slice(5)) + ' ' + value.slice(0, 4) : value}</Label>
        <IconButton icon="close-outline" label="Dönem filtresini temizle" onPress={() => onChange('')} />
      </> : null}
    </Row>
    {step && <FilterDialog title={step === 'year' ? 'Yıl seç' : step === 'month' ? 'Ay seç' : 'Ziyaret dönemi'}
      onClose={() => setStep(step === 'period' ? null : 'period')}>
      {step === 'period' && <>
        <Row>
          <Button title={year} accessibilityLabel={'Yıl seç, ' + year} onPress={() => { setYearInput(year); setStep('year'); }} />
          <Button title={monthLabel(month)} accessibilityLabel={'Ay seç, ' + monthLabel(month)} onPress={() => setStep('month')} />
        </Row>
        <Button primary title="Uygula" onPress={() => { onChange(month ? year + '-' + month : year); setStep(null); }} />
      </>}
      {step === 'year' && <>
        <Field label="Yıl" value={yearInput} onChangeText={setYearInput} keyboardType="number-pad" maxLength={4} />
        <Button primary title="Yılı seç" disabled={!/^[0-9]{4}$/.test(yearInput) || Number(yearInput) === 0}
          onPress={() => { setYear(yearInput); setStep('period'); }} />
      </>}
      {step === 'month' && <FilterOptions options={months} value={month}
        onChange={value => { setMonth(value); setStep('period'); }} />}
    </FilterDialog>}
  </>;
}
