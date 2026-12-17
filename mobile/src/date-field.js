import React from 'react';
import { Platform } from 'react-native';
import DateTimePicker, { DateTimePickerAndroid } from '@react-native-community/datetimepicker';
import { istanbulDateTime, today } from './api';
import { Button, IconButton, Label, Row, Stack } from './ui';

export function DateField({ label, value, onChange, onClear }) {
  const options = {
    mode: 'date',
    value: new Date(istanbulDateTime(value || today())),
    timeZoneName: 'Europe/Istanbul',
    onValueChange: (_, date) => { if (date) onChange(today(date)); },
  };
  return <Stack>
    <Label bold size={14}>{label}</Label>
    <Row>{Platform.OS === 'android'
      ? <Button title={value || 'Tarih seç'} accessibilityLabel={label} onPress={() => DateTimePickerAndroid.open(options)} />
      : <DateTimePicker {...options} display="compact" locale="tr-TR" accessibilityLabel={label} />}
      {value && onClear && <IconButton icon="close-outline" label="Tarih filtresini temizle" onPress={onClear} />}
    </Row>
  </Stack>;
}
