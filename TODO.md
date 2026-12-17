# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Mobil geliştirmelerin 1–5. maddeleri tamamlandı. Tahmin komutları ayrı test veritabanında doğrulandı. Gerçek işletme verisi ve cihaz doğrulaması bekliyor.

## Tasarım koruma kuralı

- Mevcut mobil tasarımı, tema token’larını, renk paletini, navigasyonu, kart/buton/başlık bileşenlerini, blur/animasyon ve yerleşim düzenini değiştirme. Yeni tasarım kararı veya yeni stil sistemi kurma.
- Yeni ekran ve geri bildirimler mevcut `Screen`, `Box`, `Banner`, `Button`, `Field`, `Title`, `ScreenHeader`, `Section`, `Stack`, `useAction`, `useDraftGuard`, `theme.js` bileşen ve kalıplarıyla aynı görünümde olacak.
- Sadece istenen davranışı değiştir; mevcut ekranların geri kalan görünümüne dokunma.

## Yeni geliştirmeler

### 1. [x] Bildirim kutusu ve haftalık tahmin raporu akışı

- Workspace üst çubuğunun sağ üstündeki kalıcı makas logosu (`WorkspaceBar` içindeki `BrandMark`) yerine, işletme sahibi hesaplarda bildirim kutusu (zil + görülmemiş rozeti) sabit görünsün. Sayaç Workspace seviyesinde yüklenmeli; tüm sekmelerde aynı durum görünmeli. Çalışan hesaplarda mevcut mark korunabilir veya bildirim kutusu gösterilmemeli.
- Özet ekranındaki ayrı zil ve büyük “Haftalık uyarı” kartı kaldırılsın; tek giriş noktası üst çubuktaki bildirim kutusu olsun.
- Bildirim kutusuna basınca haftalık uyarı/bildirim listesi açılsın:
  - Görülmemiş bildirimler renkli nokta ile görünsün.
  - Her satırda hafta için kısa başlık olsun (ör. `12–18 Aralık hafta raporu`).
  - Satıra basınca ilgili haftanın **haftalık tahmin raporu** ekranına gidilsin.
- Push bildirimine tıklanınca doğrudan ilgili işletmenin o haftaya ait haftalık tahmin raporu açılsın. Soğuk açılışta da işletme yüklendikten sonra aynı yönlendirme çalışsın. Navigasyon verisi `business_id` ve `week_start` taşısın.
- Haftalık tahmin raporu ekranı: hafta aralığı, AI tahmin aralıkları (ziyaret ve gelir), gerçekleşen değerler ve tahminin altında/içinde/üstünde karşılaştırması gösterilsin. Mevcut `GET /alerts` ve `GET /forecasts/weekly?week_start=` verileri kullanılabildiği kadar kullanılsın; eksik geçmiş hafta erişimi gerekiyorsa küçük bir backend ucu eklenip swagger/postman/testleri güncellensin.
- Rapor açıldığında o haftanın uyarısı `seen` işaretlensin (`POST /alerts/{weekStart}/seen`). Kartlardaki “Görüldü olarak işaretle” butonu ve sürekli “Görülmedi” etiketi kaldırılsın; görülmemiş durumu rozet ve renkli nokta anlatsın. Görülmemiş uyarı yoksa bildirim listesi boş durum göstersin.
- Raporlara normal navigasyondan da erişilebilsin: **Raporlar → Tahminler** altında haftalık tahmin/uyarı raporlarına hafta seçici ve/veya geçmiş liste ile ulaşılabilsin.

### 2. [x] Özet grafiğinde 7/30 gün ve dokunma değeri

- Özet’teki “Son 7 gün” bölümünün başlığına/seçicisine `Son 7 gün / Son 30 gün` seçimi eklensin; mevcut `GET /visit-statistics` uç noktası `from`/`to` aralığıyla kullanılsın, API değişikliği gerekmesin. Seçim mevcut `Chip`/`Button` görsel diliyle yapılsın; ayrı tasarım sistemi kurulmasın.
- `TrendChart` dokunmatik hale getirilsin: grafikte bir güne dokunulunca en yakın günün tarihi ve formatlı değeri küçük bir kutu/balon içinde gösterilsin; başka yere dokununca veya dokunma bitince kapansın. Yeni grafik kütüphanesi eklenmesin; `react-native-svg` ve `Pressable` ile yapılsın.
- Aynı dokunma davranışı Raporlardaki günlük trend grafiğinde de kullanılsın. 30 günlük görünümde nokta yoğunluğu sadeleştirilsin; mevcut erişilebilirlik özeti korunsun.

### 3. [x] Ziyaret listesinde tek gün filtresi

- `GET /api/businesses/{businessID}/visits` için opsiyonel `date=YYYY-MM-DD` filtresi eklensin. Gün, `Europe/Istanbul` saatine göre `[00:00, ertesi gün 00:00)` aralığı olarak uygulanmalı; geçersiz tarih `400` dönmeli. Sayfalama ve `total` filtrelenmiş sonuca göre hesaplanmalı; çalışan kapsamı korunmalı.
- Mobilde Ziyaretler ekranının üstüne mevcut tarih seçici kalıbıyla tek gün seçimi ve seçimi temizleme seçeneği eklensin. Gün değişince ilk sayfaya dönülsün; seçili günde kayıt yoksa anlaşılır boş durum gösterilsin. “Tümünü gör” bağlantısı aynı ekrana gelsin.
- Swagger, mobil API dokümanı, yerel Postman koleksiyonu ve backend testleri yeni `date` filtresiyle güncellensin.

### 4. [x] Tema uyumlu onay dialogları

- `useDraftGuard` içindeki kaydedilmemiş değişiklik uyarısı ve `ui.js` içindeki `confirm()` dahil tüm silme/iptal onayları native `Alert.alert` yerine uygulama temasını kullanan ortak bir onay modalıyla gösterilsin. Modal mevcut `Box`, `Button`, `Label`, overlay/theme yapılarıyla tasarlansın; Android geri tuşu, dışarı dokunma/iptal ve erişilebilirlik davranışları korunsun.

### 5. [x] Raporlar ekranını kategori sekmeleriyle yeniden düzenle

- İstatistikler ekranındaki tek uzun sayfa kategori sekmelerine ayrılsın: `Genel` (gelir özeti, ortalama, karşılaştırma, günlük trend), `Dağılım` (çalışanlara göre gelir, hizmetler), `Müşteriler` (yeni/tekrar, tipik aralık, segmentler, gelmeyenler), `Tahminler` (sahip: gün içi yoğunluk, işletme tahmini, haftalık tahmin/raporlar, dönüş adayları). Mevcut `Chip`/`Section`/tema kalıpları kullanılsın.
- Dönem seçici (`Bu hafta`, `Son 7 gün`, `Bu ay`, özel tarih ve isteğe bağlı karşılaştırma) istatistik sekmelerinde ortak kalsın; `Tahminler` kendi tarih seçicisini koşulsuz koru.
- “Güncel müşteri segmentleri” verisinin seçili dönemden bağımsız olduğu açıkça yazılsın veya dönem filtresine bağlanması ayrıca değerlendirilsin. Her sekmede yükleme/hata/boş durumları korunsun.

### 6. Tahmin verisi operasyonunu doğrula

- [x] Ayrı PostgreSQL veritabanında sentetik ziyaretlerle iki yayın komutu çalıştı. Dört tahmin tablosunda sırasıyla 2 işletme, 1 gün içi, 1 haftalık ve 48 müşteri kaydı doğrulandı.
- [ ] Üretim sunucusundaki zamanlayıcılar, gerçek işletme ziyaretleri ve tahmin satırları yerinde doğrulanacak.

- Gerçek işletmelerde rapor tahminlerinin görünmesi için `deploy/systemd` günlük/haftalık zamanlayıcılarının veya `analytics/publish_predictions.py` ve `analytics/weekly_forecasts.py` komutlarının çalıştığı doğrulansın; `business_forecasts`, `intraday_forecasts`, `weekly_forecasts` ve `customer_return_forecasts` satırlarının gerçek verilerden üretildiği kontrol edilsin.
- Demo verisindeki son haftalık `weekly_forecasts` satırının `scripts/seed_demo.py` tarafından uyarı çıksın diye elle eklendiği; diğer demo tahminlerinin sentetik ziyaretler üzerinden analytics scriptleriyle üretildiği doküman/operasyon notlarında açık kalsın.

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
