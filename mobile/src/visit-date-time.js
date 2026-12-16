import React from 'react';
import { Platform } from 'react-native';
import DateTimePicker, { DateTimePickerAndroid } from '@react-native-community/datetimepicker';
import { istanbulDateTime, visitTime } from './api';
import { Button, Feedback, Row, Section } from './ui';

export function VisitDateTime({ value, onChange, disabled, error }) {
  const [day, clock] = value.split(' ');
  const pickerValue = new Date(istanbulDateTime(day, clock) ?? istanbulDateTime(day) ?? Date.now());
  const [fallbackDay, fallbackClock] = visitTime(pickerValue).split(' ');

  function options(mode) {
    return {
      value: pickerValue,
      mode,
      timeZoneName: 'Europe/Istanbul',
      onValueChange: (_, date) => {
        const [pickedDay, pickedClock] = visitTime(date).split(' ');
        if (!pickedDay || !pickedClock) return;
        onChange(mode === 'date'
          ? pickedDay + ' ' + (clock || fallbackClock)
          : (day || fallbackDay) + ' ' + pickedClock);
      },
    };
  }

  return <Section title="Ziyaret zamanı (İstanbul)">
    <Row>
      {Platform.OS === 'android' ? <>
        <Button title={day || 'Tarih seç'} accessibilityLabel="Ziyaret tarihini seç" disabled={disabled}
          onPress={() => DateTimePickerAndroid.open(options('date'))} />
        <Button title={clock || 'Saat seç'} accessibilityLabel="Ziyaret saatini seç" disabled={disabled}
          onPress={() => DateTimePickerAndroid.open({ ...options('time'), is24Hour: true })} />
      </> : <>
        <DateTimePicker {...options('date')} display="compact" locale="tr-TR" disabled={disabled} accessibilityLabel="Ziyaret tarihi" />
        <DateTimePicker {...options('time')} display="compact" locale="tr-TR" disabled={disabled} accessibilityLabel="Ziyaret saati" />
      </>}
    </Row>
    <Feedback error={error} />
  </Section>;
}
