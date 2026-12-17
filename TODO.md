# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Bu listedeki doğrulama ve dokümantasyon işleri tamamlandı. Gerçek cihazda push teslimatı ayrı doğrulama olarak bekliyor.

## Tasarım koruma kuralı

- Mevcut mobil tasarımı, tema token’larını, renk paletini, navigasyonu, kart/buton/başlık bileşenlerini, blur/animasyon ve yerleşim düzenini değiştirme. Yeni tasarım kararı veya yeni stil sistemi kurma.
- Yeni ekran ve geri bildirimler mevcut `Screen`, `Box`, `Banner`, `Button`, `Field`, `Title`, `ScreenHeader`, `Section`, `Stack`, `useAction`, `useDraftGuard`, `theme.js` bileşen ve kalıplarıyla aynı görünümde olacak.
- Sadece istenen davranışı değiştir; mevcut ekranların geri kalan görünümüne dokunma.

## Tamamlanan işler

- [x] 17 Aralık 2026’da ayrı PostgreSQL 17/pgvector veritabanına migration’lar uygulandı. `BARBERSHOP_TEST_DATABASE_URL` ile `go test -count=1 -v ./...` geçti. Push token yetkilendirme, worker, haftalık kapanışın outbox kaydı ve müşteri telefonu tekilliği testleri çalıştı.
- [x] Yerel `postman/Barbershop.postman_collection.json` dosyasındaki iki push token isteği ve dört telefon çakışması örneği doğrulandı.
- [x] README ve mobil API dokümanı gerçek push kurulumu, cihaz token uçları ve oturum onayındaki iki `409` durumuyla güncellendi.
- [x] Push token handler ve worker için PostgreSQL hata yolunda token değerlerinin loga yazılmadığını doğrulayan testler geçti.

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
