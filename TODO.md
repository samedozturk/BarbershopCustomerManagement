# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. 1–6 uygulandı. Kalan doğrulama ve dokümantasyon işleri aşağıda; ertelenenler en altta.

## Tasarım koruma kuralı

- Mevcut mobil tasarımı, tema token’larını, renk paletini, navigasyonu, kart/buton/başlık bileşenlerini, blur/animasyon ve yerleşim düzenini değiştirme. Yeni tasarım kararı veya yeni stil sistemi kurma.
- Yeni ekran ve geri bildirimler mevcut `Screen`, `Box`, `Banner`, `Button`, `Field`, `Title`, `ScreenHeader`, `Section`, `Stack`, `useAction`, `useDraftGuard`, `theme.js` bileşen ve kalıplarıyla aynı görünümde olacak.
- Sadece istenen davranışı değiştir; mevcut ekranların geri kalan görünümüne dokunma.

## Kalan işler

1. **DB entegrasyon testlerini çalıştır.** Ayrı bir test veritabanına migration’ları uygula, `BARBERSHOP_TEST_DATABASE_URL` ile `go test ./...` çalıştır ve sonucu buraya işle. Push token/worker, `finalize_weekly_forecast.sql` outbox kaydı ve telefon tekilliği testleri bu değişken olmadan atlanıyor.
2. **Postman koleksiyonunu güncelle.** `postman/Barbershop.postman_collection.json` içine `/api/push-tokens` (`POST`/`DELETE`) istekleri ve telefon çakışması `409` örnekleri ekle.
3. **Eski/çelişkili dokümanları düzelt.**
   - `docs/mobile-api.md`: push’un “sonraki aşamada” olduğunu söyleyen eski ifadeyi kaldır; oturum onayındaki genel `409` anlatımını telefon çakışması ayrımıyla güncelle.
   - `README.md`: gerçek push için Expo Go yerine development build/APK gerektiğini açıkça yaz; mimari ağaca `backend/internal/notifications/` ekle; `/api/push-tokens` uçlarını ve telefon çakışması `409` davranışını anlat; var olmayan `postman/MobileVisits.postman_collection.json` referansını düzelt.
4. **Token loglanmama testi ekle.** Push token handler ve worker loglarında token değerinin yazılmadığını doğrulayan test ekle.

## Sonraki faz / ertelenenler

- Kamera/gerçek zamanlı görüntü işleme, yüz embedding kaydı/izni ve koltuk-kamera yönetim arayüzü.
- Token yenileme, paylaşılan rate limit, kalıcı parola sıfırlama kuyruğu, idempotency anahtarı.
- React web arayüzü ve `join_requests` akışı.

## Test komutları

```bash
(cd backend && go test ./...)
# DB entegrasyon testleri için:
# (cd backend && BARBERSHOP_TEST_DATABASE_URL=postgres://... go test ./...)
analytics/output/.venv/bin/python -m unittest discover -s analytics -p 'test_*.py'
(cd mobile && npm test)
```

`KONTROL-EDILECEKLER.md` kullanıcı doğrulaması içindir; Git’e ekleme/commit etme.
