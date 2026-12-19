# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Aşağıda yalnızca açık işler var; tamamlanan maddeler incelendikten sonra listeden kaldırılır.

## Açık işler

1. **Manuel müşteri ve ziyaret akışlarına “Misafir olarak kaydet” seçeneğini ekle.**
   - **Yeni müşteri ekranı:** “Misafir olarak kaydet” seçeneği eklensin; seçilince ad ve telefon zorunluluğu kalksın. `POST /customers` `{"create_guest":true}` kabul etsin, aynı işletmede kalıcı bir misafir profili (`Misafir #<id>`) oluşturup müşteri detayını açsın; ziyaret veya gelir oluşturmasın.
   - **Yeni ziyaret ekranı:** Mevcut müşteri aramasından kayıtlı misafir seçilebilsin. “Misafir olarak kaydet” seçeneği manuel yeni ziyarette de gösterilsin; `POST /visits` `{"create_guest":true,"service_ids":[12]}` kabul etsin. Misafir profili, ziyaret ve hizmet tutarları tek transaction’da kaydedilsin; hata halinde yarım profil kalmasın.
   - Kamera oturumu, yeni müşteri ve manuel ziyaret aynı misafir oluşturma kurallarını kullansın. Profil **Misafirler** filtresinde görünsün; ad/telefon sonradan eklenince aynı müşteri kimliği ve ziyaret geçmişi korunsun. Önceden kayıtlı misafir seçilirse ikinci profil oluşturmasın.
   - Yeni müşteri ekranından açılan misafirin ziyaret sayısı sıfır olmalı; yeni ziyaret ekranından açılan misafirin ilk ziyareti ve hizmet tutarı görünmeli. Geçersiz hizmet gönderilirse profil oluşmamalı. Testler, Swagger ve mobil API dokümanı güncellensin.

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
