# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Aşağıda yalnızca yapılacak açık işler var; tamamlanan maddeler incelendikten sonra listeden kaldırılır.

## Açık işler

1. **Kamera panelini fiziksel telefonla doğrula.** `VISION_PANEL=1 ./scripts/start.sh` ile başlat. http://127.0.0.1:8765 üzerinde seçilen kameranın kutularını, renkli durumunu, 5/25/45 saniye sayaçlarını ve ekran kilidinde yayın sürekliliğini kontrol et. Test müşterisiyle yüz kaydı, eşleşme ve olay teslimini izle. Oturum numarasını ve onayı mobilde atanmış hesabın **Bekleyen oturumlar** ekranıyla karşılaştır.

2. **Üretim sunucusu kurulduğunda tahmin operasyonunu doğrula.** Üretim veritabanına `016_daily_activity_forecasts.sql` migration'ını uygula; gerçek işletme verisiyle `analytics/publish_predictions.py --business-id <id> --history-from <tarih>` komutunu çalıştır. `daily_activity_forecasts`, `intraday_forecasts`, `weekly_forecasts` ve `customer_return_forecasts` tablolarında güncel satırları, `deploy/systemd` günlük/haftalık zamanlayıcılarının aktifliğini ve son çalışma günlüklerini doğrula.

## Tasarım koruma kuralı

- Mevcut mobil tasarımı, tema token’larını, renk paletini, navigasyonu, kart/buton/başlık bileşenlerini, blur/animasyon ve yerleşim düzenini değiştirme. Yeni tasarım kararı veya yeni stil sistemi kurma.
- Yeni ekran ve geri bildirimler mevcut `Screen`, `Box`, `Banner`, `Button`, `Field`, `Title`, `ScreenHeader`, `Section`, `Stack`, `useAction`, `useDraftGuard`, `theme.js` bileşen ve kalıplarıyla aynı görünümde olacak.
- Sadece istenen davranışı değiştir; mevcut ekranların geri kalan görünümüne dokunma.

## Test komutları

```bash
./scripts/test-backend.sh
analytics/output/.venv/bin/python -m unittest discover -s analytics -p 'test_*.py'
(cd mobile && npm test)
vision/.venv/bin/python -m unittest discover -s vision/tests -p 'test_*.py'
```

`KONTROL-EDILECEKLER.md` kullanıcı doğrulaması içindir; Git’e ekleme/commit etme.
