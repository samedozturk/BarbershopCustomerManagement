# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Aşağıda yalnızca açık işler var; tamamlanan maddeler incelendikten sonra listeden kaldırılır.

## Açık işler

1. **DB entegrasyon testlerini çalıştır ve kalıcı hale getir.** Ayrı, tek kullanımlık bir PostgreSQL/pgvector test veritabanı oluştur; migration’ları buna uygula; `BARBERSHOP_TEST_DATABASE_URL` ile `(cd backend && go test -count=1 -v ./...)` çalıştır. Bu kurulumu tekrarlanabilir yapmak için `scripts/test-backend.sh` ekle ve README’deki test komutunu buna bağla. Geliştirme veritabanını kullanma.
2. **Postman koleksiyonunu güncelle.** `postman/Barbershop.postman_collection.json` hâlâ eski; `GET /visits?date=YYYY-MM-DD`, `/api/push-tokens` (`POST`/`DELETE`) ve telefon çakışması `409` örnekleri eklenip doğrulanacak.
3. **Raporlarda tekrar eden başlığı kaldır.** `mobile/src/reports.js` içindeki Tahminler bölümünde “Çalışanlara göre tahmini gelir” etiketi iki kez basılıyor; tekrar eden `<Label>` silinecek.

## Tasarım koruma kuralı

- Mevcut mobil tasarımı, tema token’larını, renk paletini, navigasyonu, kart/buton/başlık bileşenlerini, blur/animasyon ve yerleşim düzenini değiştirme. Yeni tasarım kararı veya yeni stil sistemi kurma.
- Yeni ekran ve geri bildirimler mevcut `Screen`, `Box`, `Banner`, `Button`, `Field`, `Title`, `ScreenHeader`, `Section`, `Stack`, `useAction`, `useDraftGuard`, `theme.js` bileşen ve kalıplarıyla aynı görünümde olacak.
- Sadece istenen davranışı değiştir; mevcut ekranların geri kalan görünümüne dokunma.

## Test komutları

```bash
(cd backend && go test ./...)
# DB entegrasyon testleri için:
# (cd backend && BARBERSHOP_TEST_DATABASE_URL=postgres://... go test -count=1 ./...)
analytics/output/.venv/bin/python -m unittest discover -s analytics -p 'test_*.py'
(cd mobile && npm test)
```

`KONTROL-EDILECEKLER.md` kullanıcı doğrulaması içindir; Git’e ekleme/commit etme.
