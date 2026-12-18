# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Aşağıda açık işler, problem tanımı ve uygulama yolu yer alır; tamamlanan maddeler incelendikten sonra listeden kaldırılır.

## Açık işler

### 1. Kamera entegrasyonu: telefon IP Webcam → backend görüntü işleme → oturum onayı

#### Problem

Projede kamera akışının yalnızca veri modeli ve API iskeleti var: `service_chairs` ile koltuk-kamera anahtarı, `face_embeddings` ile yüz embedding’i, `service_sessions` ile onay bekleyen oturumlar ve bunlara bağlı `ai/customer-match` / `ai/service-sessions` uçları bulunuyor. Ancak:

- Gerçek bir kamerayı sisteme bağlayan görüntü işleme servisi yok.
- Kamera yayınını okuyup yüz tanıma yapacak model yok.
- Oturumun ne zaman başlayıp biteceğini algılayan bir katman yok.
- Müşteri yüz kaydı akışı mobil/API tarafında tamamlanmamış.
- Koltuk-kamera ataması mobil uygulamadan yönetilemiyor; mevcut uçlar kullanıcı oturumu bekliyor.

Sonuç olarak müşteri koltuğa oturduğunda sistem bunu kendiliğinden fark edip müşteriyi tanımıyor ve berberin onayına oturum düşüremiyor.

#### Günün sonunda istediğimiz yapı

1. İşletme sahibi mobil uygulamadan bir çalışan seçip kameranın IP adresini (gerekirse portlu yayın adresini) girerek kamerayı tek adımda atayabilmeli; atamayı güncelleyip kaldırabilmeli. Ayrı cihaz kaydı, token veya çok katmanlı yetki olmamalı. Kamera adresi işletme içinde benzersiz olmalı.
2. Müşteri kartında **kamera üzerinden yüz kaydı** başlatılabilmeli. Kamera en iyi kareyi yakalayıp yalnızca embedding’i `model_version` ile kaydetmeli; ham fotoğraf/video saklanmamalı. Bu okul projesi olduğu için ayrı izin/onay ekranı veya iptal akışı yapılmayacak; müşteri/işletme silinince ilgili embedding’ler mevcut silme kurallarıyla temizlenecek.
3. Koltuktaki telefon IP Webcam yayını backend’deki vision servisine ulaşmalı. Servis koltuk bölgesinde kişi varlığını izlemeli; yeterli süre kesintisiz kişi görülürse oturum başlamalı, yeterli süre görünmezse oturum bitmeli. Kısa kesintiler oturumu bölmemeli.
4. Vision servisi oturum sırasında yüz embedding’i çıkarıp kayıtlı müşterilerle eşleştirmeli. Oturum bittiğinde `started_at` / `ended_at`, `camera_key` ve mümkünse `suggested_customer_id` ile onay bekleyen oturum oluşturmalı; oturum koltuktaki aktif çalışana atanmalı.
5. Berber uygulamadaki **Bekleyen oturumlar** ekranında önerilen müşteriyi ve zamanları görüp onaylamalı veya reddetmeli. Onaylanınca mevcut akışla ziyaret ve gelir kaydı oluşmalı. Düşük güvenli eşleşmede müşteri önerisi boş kalmalı; berber müşteriyi kendisi seçmeli.
6. Müşteri yüzü tanınmıyorsa/öneri yoksa oturum yine de oluşmalı ve berber tarafından çözülmeli. Kamera bağlantısı koparsa hatalı/eksik oturum üretilmemeli.

#### Kararlaştırdığımız teknik yapı

- **Backend:** Go API yönetim, yetki, müşteri, oturum ve veri API’si olarak kalır. Görüntü işleme Go API sürecine gömülmez.
- **Vision servisi:** Ayrı bir Python servisi/worker olarak çalışır. İlk geliştirme ve testler geliştirme bilgisayarında yapılır; telefon IP Webcam ile aynı Wi-Fi/LAN’dedir. Servis kameradan kare okur, kişi/yüz tespiti ve embedding çıkarır, API ile konuşur. Ham görüntüyü saklamaz; loglara görüntü, embedding veya biyometrik veri yazmaz.
- **Kamera girişi:** Telefondaki IP Webcam uygulamasının yerel HTTP/MJPEG veya RTSP yayını kullanılır. Atama ekranında girilen kamera IP/adresi `service_chairs` kaydında saklanır; vision servisi backend tarafında çalıştığı için ayrı bir cihaz token’ı veya dış worker yetkilendirmesi gerekmez. Gelecekte backend internete taşınırsa telefon NAT arkasında kalacağı için ayrı bir yerel relay/yükleyici gerekir; bu ilk kapsamda değildir.
- **Model:** Yüz embedding’i için yerel açık kaynak model (ör. InsightFace/ArcFace); kimlik eşleştirme mevcut pgvector yaklaşımıyla veya API üzerinden yapılır. Oturum başlangıç/bitişi yüz modelinden bağımsız ayrı bir katmanla yönetilir: koltuk ROI’sinde kişi tespiti (hafif person detector veya eşdeğeri) + zaman durumu makinesi. İlk eşik önerisi: ~20–30 sn kesintisiz varlıkta başlat, ~30–60 sn yoklukta bitir; gerçek koltukta kalibre edilir. Mevcut `face_embeddings.consented_at` alanı teknik olarak doldurulacak veya yeni migration ile kaldırılacak; ürün akışında izin adımı olmayacak.
- **Mevcut akış korunur:** `service_sessions` onayı, `can_edit`/üye kapsamı, oturumun atandığı berberin onaylaması ve onayda ziyaret/gelir oluşturma kuralları değişmez.

#### Uygulama sırası

1. **Sözleşme ve yönetim (önce bu):** Koltuk-kamera atama/listeleme/kaldırma API’si ve mobil yönetim ekranı (aktif çalışan + kamera IP adresi); müşteri yüz kaydı başlatma API’si; vision worker ile API arasındaki oturum ve kayıt sözleşmesi; sahte worker ile entegrasyon testleri. Swagger, mobil API dokümanı ve ilgili testler güncellenir.
2. **Python vision servisi:** Geliştirme bilgisayarında IP Webcam akışını okuma, koltuk ROI’si, kişi varlığı durum makinesi, yüz embedding’i ve müşteri eşleştirmesi, yüz kaydı isteğini tamamlama, tamamlanan oturumu API’ye gönderme. Telefonla yerel test.
3. **Mobil tamamlama:** Yüz kaydı başlatma/durum gösterimi, kamera atama ekranı, bekleyen oturumlarda önerilen müşteri ve zaman gösterimi; mevcut onay/red akışıyla entegrasyon.
4. **Kalibrasyon ve sertleştirme:** Kamera açısı, ışık, eşikler, düşük güven/tanınmayan müşteri davranışı, kamera kopma/yeniden bağlanma, gizlilik metinleri ve testler. Bulut/relay ihtiyacı ayrı değerlendirilir.

#### Kabul ölçütleri

- Koltuk-kamera ataması sahip tarafından aktif çalışan seçilip IP adresi girilerek tek adımda yapılıp kaldırılabiliyor; çalışan/başka işletme erişemiyor.
- Yüz kaydı müşteri kartından kamerayla oluşturuluyor; ham görüntü kalıcı saklanmıyor; müşteri/işletme silinince embedding temizleniyor.
- Sahte worker ile kamera oturumu oluşturulup doğru aktif çalışana atanabiliyor; berber onaylayınca ziyaret/gelir oluşuyor, reddedince oturum kapanıyor.
- Gerçek IP Webcam ile koltukta oturum başlangıç/bitişi, müşteri eşleştirmesi ve düşük güvenli öneri boş bırakma davranışı çalışıyor.
- Çalışan yalnız kendi oturumunu ve kendi erişebildiği müşteriyi görüyor; loglarda görüntü/embedding/kişisel veri yok.

### 2. Üretim sunucusu kurulduğunda tahmin operasyonunu doğrula

Üretim veritabanına `016_daily_activity_forecasts.sql` migration'ını uygula; tablo ve migration kaydının oluştuğunu kontrol et. Gerçek işletme verisiyle `analytics/publish_predictions.py --business-id <id> --history-from <tarih>` komutunu çalıştır; `daily_activity_forecasts` (işletme ve çalışan satırları), `intraday_forecasts`, `weekly_forecasts` ve `customer_return_forecasts` tablolarında güncel tahmin satırlarının yazıldığını doğrula. `deploy/systemd` günlük (00:15) ve haftalık (Pazar 22:00) zamanlayıcılarının kurulu ve aktif olduğunu, son çalışma zamanlarını ve günlüklerini kontrol et. Yetersiz geçmiş gibi nedenlerle tahmin üretilmiyorsa nedenini ve sonuçları aşağıya kaydet.

## Yerel doğrulama · 18 Aralık 2026

- Geçici PostgreSQL veritabanı 015'ten 016'ya yükseltildi. Tahmin tablosu, migration kaydı ve dosya sağlama toplamı doğrulandı. Komut tekrar çalıştırıldığında kayıt değişmedi.
- 170 günlük sentetik işletme geçmişinde yarın için bir işletme ve iki çalışan gelir, ziyaret ve yoğunluk tahmini, ayrı bir gün içi kaydı ve 21 Aralık haftası için bir haftalık kayıt doğrulandı. 48 müşteriye olasılık kaydı yazıldı, 47'sine kullanılabilir bir dönüş tahmini sunuldu. Ziyaret geçmişi olmayan ikinci işletmeye tahmin yazılmadı.
- Günlük ve haftalık systemd servis ve zamanlayıcı dosyaları doğrulamadan geçti. Geçici dizinde etkinleştirme bağlantıları ve İstanbul saatine göre çalışma saatleri kontrol edildi. Otomatik tetikleme ve servis günlükleri, üretim sunucusu kurulduğunda doğrulanacak.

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
