# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Aşağıda yalnızca açık işler var; tamamlanan maddeler incelendikten sonra listeden kaldırılır.

## Açık işler

Bu listede açık iş yok.

## Tasarım koruma kuralı

- Mevcut mobil tasarımı, tema token’larını, renk paletini, navigasyonu, kart/buton/başlık bileşenlerini, blur/animasyon ve yerleşim düzenini değiştirme. Yeni tasarım kararı veya yeni stil sistemi kurma.
- Yeni ekran ve geri bildirimler mevcut `Screen`, `Box`, `Banner`, `Button`, `Field`, `Title`, `ScreenHeader`, `Section`, `Stack`, `useAction`, `useDraftGuard`, `theme.js` bileşen ve kalıplarıyla aynı görünümde olacak.
- Sadece istenen davranışı değiştir; mevcut ekranların geri kalan görünümüne dokunma.

## Test komutları

```bash
./scripts/test-backend.sh
analytics/output/.venv/bin/python -m unittest discover -s analytics -p 'test_*.py'
(cd mobile && npm test)
```

`KONTROL-EDILECEKLER.md` kullanıcı doğrulaması içindir; Git’e ekleme/commit etme.
