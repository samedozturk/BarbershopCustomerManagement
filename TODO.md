# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Aşağıda yalnızca yapılacak açık işler var; tamamlanan maddeler incelendikten sonra listeden kaldırılır.

## Açık işler

1. **Kamera test web arayüzü (yalnız geliştirme/test amaçlı).** Kamera hattını görsel olarak doğrulamak için worker’a bağlı, localhost’ta çalışan küçük bir web arayüzü ekle. Normal uygulama akışını, mobil ekranları ve üretim davranışını değiştirmemeli; varsayılan olarak kapalı olmalı, bir ortam değişkeniyle açılmalı ve yalnız `127.0.0.1` üzerinde dinlemeli.
   - **Canlı görüntü:** Seçili kameranın son karesi gösterilmeli; koltuk ROI’si, tespit edilen kişi kutusu ve yüz kutusu çizilmeli. Görüntü/veri diske kaydedilmemeli.
   - **Koltuk durumu ve sayaç:** Anlık durum (`BOŞ` / `DOLU` / `BELİRSİZ`), ilk açılış boş bekleme sayacı, oturum başlangıcına kalan süre (25 sn), aktif oturum süresi ve bitişe kalan süre (45 sn) canlı gösterilmeli.
   - **Kimlik ve hesap bilgisi:** Kameranın bağlı olduğu işletme ve atanmış çalışan hesabı (isim/e-posta/rol), kamera anahtarı ve varsa güncel yüz kaydı işi görünmeli. Tanınan müşteri adı/ID’si, eşleşme mesafesi/güveni ve son oy geçmişi gösterilmeli.
   - **Aksiyon ve olay akışı:** Hangi aksiyonun alınacağı ve alındığı zaman sırasıyla görünmeli: aday eşleşme, öneri sabitleme, oturum olayı oluşturma, SQLite kuyruğuna ekleme, Go API’ye gönderim sonucu (`session_id`), berberin **Bekleyen oturumlar** ekranına düşme/onay bekleme durumu ve son hatalar. Son olaylar zaman damgalı ve anlaşılır Türkçe etiketlerle listelenmeli.
   - **Tanılama:** Kamera bağlantı durumu, son kare yaşı, örneklenen kare/s, kişi/yüz modeli durumu, yüz kaydı örnek sayısı ve hata kodları görünmeli; ham görüntü/embedding loglanmamalı.
   - **Teknik:** Mevcut Python worker süreciyle paylaşılan bellek/iç durum üzerinden çalışmalı; ek ağır bağımlılık eklenmemeli. İşletme/çalışan/müşteri bilgisi için gerekliyse iç socket yanıtlarına test amaçlı alanlar eklenip yetki/tenant kapsamı korunmalı. Localhost dışına açılmamalı. Arayüzün durum/sayaç hesapları ve temel uç noktaları için test eklenmeli; mevcut backend, mobil ve vision testleri geçmeli.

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
