# Berber Müşteri ve Gelir Takibi

Berber işletmelerinin müşteri, ziyaret ve gelir takibi için geliştirilen çok işletmeli uygulama.

## Mimari

Backend tek bir Go uygulaması olarak kalır (**modüler monolit**). Kod, teknik katmanlar için dev genel klasörlere değil, özelliklerine göre düzenlenir. Bir özellik gerektiğinde kendi `handler.go`, `service.go` ve `repository.go` dosyalarını alır; kullanılmayan katmanlar önceden oluşturulmaz.

```text
BarbershopCustomerManagement/
├── backend/
│   ├── cmd/api/main.go                 # Uygulamayı başlatır; veritabanı ve HTTP yollarını bağlar
│   ├── internal/
│   │   ├── auth/                       # Kayıt, giriş ve token üretimi
│   │   ├── business/                   # İşletme, üyelik ve davet işlemleri
│   │   ├── services/                   # İşletme hizmet kataloğu ve fiyatları
│   │   ├── visits/                     # Bekleyen hizmet oturumları ve ziyaret kayıtları
│   │   ├── customers/                  # İnsan müşteri araması ve AI yüz adayı araması
│   │   ├── health/handler.go           # Sağlık kontrolü HTTP endpoint'i
│   │   ├── swagger/                    # OpenAPI tanımı ve Swagger UI sayfası
│   │   ├── platform/database/          # PostgreSQL bağlantı havuzu ve ortak altyapı
│   │   └── prediction/                 # Sonra: tahmin özelliğinin Go tarafı
│   ├── migrations/                     # Sıralı SQL veritabanı değişiklikleri
│   └── go.mod, go.sum                  # Go bağımlılıkları
├── scripts/
│   ├── start.sh                        # Veritabanı, API ve arayüzü başlatır
│   └── migrate.sh                      # Eksik SQL migration'larını uygular
├── frontend/
│   ├── src.jsx, style.css              # Şimdiki küçük arayüz
│   └── package.json                    # React/Vite bağımlılıkları ve komutları
├── analytics/                          # Günlük tahmin, referans ölçümü ve model eğitimi
├── reports/                            # Haftalık raporlar; Git tarafından izlenmez
│   └── 1. hafta/
├── postman/                            # Yerel API test koleksiyonu; Git tarafından izlenmez
├── .env.example                        # Ortam değişkenleri için örnek şablon
├── AGENTS.md                            # Kod katkıları için kalıcı proje kuralları
├── docs/decisions/                      # Kabul edilen mimari karar kayıtları
│   └── 0001-modular-monolith.md
├── compose.yaml                        # Yerel PostgreSQL/pgvector
└── README.md
```

Günlük müşteri tahmininin referans ölçümü şimdilik `analytics/` içindeki yerel Python komutuyla çalışır. Eğitilmiş bir model API’ye eklendiğinde Go tarafındaki `prediction` özelliği ayrıca kurulabilir.

### Kod düzeni kuralları

- Akış: **HTTP handler → özellik service'i → repository → PostgreSQL**. Service yalnızca iş kuralı gerektiğinde eklenir.
- Her özellik kendi kodunu ve veritabanı sorgularını sahiplenir; müşteri kodu ziyaret veya tahmin paketine dağılmaz.
- `cmd/api` bağımlılıkları kurar. İş kuralları başka özellikleri veya HTTP framework'ünü doğrudan başlatmaz.
- Ortak kod yalnızca gerçek tekrar oluştuğunda çıkarılır; genel amaçlı `utils`/`common` klasörü açılmaz.
- İşletmeye ait sorgular `business_id` ile kapsamlandırılır; başka işletmenin verisine erişim API'de engellenir.
- Veritabanı yapısı migration dosyalarıyla değiştirilir. Hassas/ortama özel değerler `.env` içindedir; repoya eklenmez.
- Kabul edilen mimari kararlar `docs/decisions/` içinde tutulur; yeni kararlarda ilgili kayıt eklenir.

## Çalıştırma

- İlk kurulumda `.env.example` dosyasını `.env` olarak kopyala, değerleri düzenle ve `JWT_SECRET` değerini `openssl rand -hex 32` çıktısıyla doldur.
- Projeyi `./scripts/start.sh` ile başlat. Komut PostgreSQL'i hazırlar, eksik migration'ları sırayla uygular ve backend ile frontend hazır olunca erişim adreslerini yazar. İki uygulama arka planda çalışır.
- Aynı komutu yeniden çalıştırmak backend ve frontend'i yeniden başlatır. `./scripts/start.sh stop` uygulamaları durdurur. PostgreSQL ve verileri kalır.
- İlk çalıştırmada mevcut şemadaki eski migration'lar tanınıp kaydedilir. Sonraki çalıştırmalarda yalnızca kayıtlı olmayan dosyalar uygulanır. Uygulanmış SQL dosyaları değiştirilmemeli.

API isteklerini Postman'de denemek için yerel `postman/Barbershop.postman_collection.json` dosyasını içe aktar. Önce `Authentication / Register` isteğini çalıştır; yeni test hesabı ve token oluşturur. `Businesses / Create business (owner)` ile işletme oluşturup kullanıcıyı owner olarak ekle; ardından `List my businesses` isteğiyle üyeliklerini gör. Davet akışını `Create employee invitation`, `Register invited employee` ve `Accept invitation` istekleriyle dene. En sondaki `Cleanup (destructive)` grubu işletmeyi ve ilişkili verileri kalıcı olarak siler. Test parolasını Postman koleksiyon değişkenlerinden ayarla.

API uçlarını Swagger UI ile inceleyip denemek için backend çalışırken `http://localhost:8080/swagger/` adresini aç. OpenAPI tanımı `backend/internal/swagger/openapi.yaml` dosyasındadır. Swagger UI arayüzü CDN'den yüklendiği için sayfanın arayüzü internet bağlantısı gerektirir.

Backend logları standart çıktıya JSON biçiminde yazılır. Arka planda başlatıldığında uygulama çıktısı terminale basılmaz veya dosyaya kaydedilmez.

Kayıt IP başına dakikada 5, giriş dakikada 10, davet kabulü dakikada 10 istekle sınırlıdır. Limit süreç belleğinde tutulur; `429` yanıtındaki `Retry-After` başlığı bekleme süresini saniye olarak verir. İstemci IP'si `RemoteAddr` üzerinden alınır; güvenilir proxy yapılandırması yapılmadan `X-Forwarded-For` kullanılmaz.

`004_service_sessions.sql`, AI tarafından algılanıp berber onayı bekleyen hizmet oturumlarını tutan `service_sessions` tablosunu ekler. Kamera olmadan manuel ziyaret kaydı da oluşturulabilir. Oturum API'si AI tarafından belirlenen oturumu beklemeye alır; berber listeleyebilir, reddedebilir veya müşteri ve hizmetleri seçerek onaylayabilir. Onay, ziyaret ve hizmet kayıtlarını tek transaction içinde oluşturur. AI modelinin bu API'ye bağlanması sonraki adımdır.

`POST /api/auth/register` ve `POST /api/auth/login` uçları `{ "email": "...", "password": "..." }` JSON gövdesi alır. `GET /api/auth/me`, `Authorization: Bearer <token>` başlığını doğrular. `POST /api/businesses`, `{ "name": "..." }` gövdesiyle işletme oluşturur ve token sahibini aynı veritabanı işlemi içinde `owner` olarak ekler. `GET /api/businesses`, yalnızca token sahibinin üye olduğu işletmeleri döndürür. İşletme sahibi 72 saat geçerli tek kullanımlık davet oluşturabilir; `GET /api/businesses/{businessID}/invitations` kabul edilmemiş davetleri durumlarıyla listeler, token'ı döndürmez. Owner daveti bu listeden aldığı ID ile iptal edebilir; giriş yapan çalışan token’ı kabul ederek `employee` olarak eklenir. `GET /api/businesses/{businessID}/services` işletme üyelerine kataloğu gösterir; çalışanlar yalnızca aktif hizmetleri görür. Owner `POST` ile hizmet ekler, `PUT /api/businesses/{businessID}/services/{serviceID}` ile ad/fiyat/aktif durumunu günceller. İnsan kullanımındaki `GET /api/businesses/{businessID}/customers?q=...` müşterileri arayıp sayfalı döndürür; `POST /api/businesses/{businessID}/visits` manuel ziyaret oluşturur. `GET /api/businesses/{businessID}/visits` işletmenin ziyaretlerini, `GET /api/businesses/{businessID}/customers/{customerID}/visits` ise bir müşterinin ziyaret geçmişini hizmetler ve toplam tutarlarıyla sayfalı döndürür. Bu liste uçlarında `page` varsayılanı 1, `page_size` varsayılanı 20 ve en yüksek sayfa boyutu 50’dir; yanıt `items`, `page`, `page_size` ve `total` alanlarını içerir. AI uçları `POST /api/businesses/{businessID}/ai/customer-match` yüz embedding'iyle adayları sıralar, `POST /api/businesses/{businessID}/ai/service-sessions` tamamlanan oturumu onaya gönderir. Berber `GET /api/businesses/{businessID}/service-sessions` ile bekleyenleri listeler; `POST .../{sessionID}/confirm` onaylar, `POST .../{sessionID}/dismiss` reddeder. `DELETE /api/businesses/{businessID}` yalnızca owner tarafından çağrılabilir ve işletmenin ilişkili müşteri, bekleyen hizmet oturumu, ziyaret, hizmet, üyelik ve davet verilerini kalıcı olarak siler.

### Gelir özeti

`GET /api/businesses/{businessID}/revenue-summary` işletme üyelerine seçilen aralıktaki `visit_count` ve `total_amount` değerlerini döndürür. `from` ve `to` saat dilimi içeren RFC3339 değerleridir. Başlangıç dahil, bitiş hariçtir. İptal edilen ziyaretler sayılmaz ve tutar ziyaretlerde kayıtlı hizmet fiyatlarından hesaplanır.

### Ziyaret istatistikleri

`GET /api/businesses/{businessID}/visit-statistics?from=2026-03-01&to=2026-04-01` işletme üyelerine günlük gelir ve ziyaret sayısını, dönem karşılaştırmasını, hizmet kullanımını ve müşteri davranışını döndürür. Tarihler İstanbul saatine göre hesaplanır. Başlangıç dahil, bitiş hariçtir. Bir dönem en fazla 366 gündür ve boş günler sıfır gösterilir.

Karşılaştırma varsayılan olarak hemen önceki eşit uzunluktaki dönemdir. Takvim ayları için örneğin `compare_from=2026-02-01&compare_to=2026-03-01` gönderilebilir. İptal edilen ziyaretler ve katalogdaki sonraki fiyat değişiklikleri hesapları etkilemez.

İlk ziyareti dönem içinde olan müşteriler yeni, dönemden önce de gelmiş olanlar tekrar gelen olarak sayılır. Tipik ziyaret aralığı medyanla hesaplanır. Dönem sonuna göre 60 gün veya daha uzun süredir gelmeyen müşteri listesi `page` ve `page_size` ile sayfalanır. Silinmiş müşteri profilleri müşteri istatistiklerine girmez. Korunan ziyaret ve ücretleri gelir hesaplarında kalır.

### Günlük müşteri tahmini için referans ölçüm

Yerel PostgreSQL çalışırken proje kökünde aşağıdaki komutu kullan. İşletme kimliğini ve kayıtları tam tuttuğun geçmiş tarih aralığını seç. `--to` günü aralığa dahil değildir.

```bash
python3 analytics/daily_baseline.py --business-id 1 --from 2026-01-01 --to 2026-04-01 \
  --csv analytics/output/daily-customers.csv
```

Komut, İstanbul saatine göre her gün için iptal edilmemiş ziyaretlerdeki benzersiz müşteri sayısını çıkarır. Seçilen aralıkta ziyaret kaydı olmayan günler sıfırdır. Kayıtları eksik olduğunu bildiğin günleri `--exclude-date YYYY-MM-DD` ile hariç tutabilirsin. Bugün henüz tamamlanmadığı için değerlendirmeye girmez.

Her gün için önceki dört aynı hafta gününün medyanından tahmin üretilir. Çıktı değerlendirilebilen gün sayısını ve müşteri/gün cinsinden ortalama mutlak hatayı gösterir. İsteğe bağlı CSV yalnızca tarih ve günlük sayıları içerir. Örnekteki çıktı dizini Git dışında kalır. Bu komut, yerel veritabanına erişimi olan geliştirici içindir.

### Günlük tahmin modelini eğitme

Python 3.11 veya üstüyle, proje kökünde:

```bash
python3 -m venv analytics/output/.venv
analytics/output/.venv/bin/python -m pip install -r analytics/requirements.txt
analytics/output/.venv/bin/python analytics/train_daily.py --demo \
  --predictions analytics/output/demo-calibrated-predictions.csv \
  --model-out analytics/output/demo-calibrated-model.pkl
```

`--demo` ilk çalıştırmada Fanaee-T (2013) [UCI Bike Sharing](https://archive.ics.uci.edu/dataset/275/bike-sharing-dataset) arşivini indirir (DOI 10.24432/C5W894, CC BY 4.0). `day.csv` içindeki tarih ve toplam kiralama sayısı `day,customer_count` biçimine dönüştürülür. Eğitim akışı PostgreSQL olmadan denenebilir. Bu deneyde hedef günlük bisiklet kiralamasıdır. Berber müşteri talebini değerlendirmek için gerçek işletme kayıtlarına ihtiyaç vardır.

Model, haftanın günü, ay ve geçmiş sayılardan üç Gradient Boosting tahmini (P10/P50/P90) üretir. Kayıtlar sırayla eğitim, aralık ayarı ve son test dönemlerine ayrılır. Orta dönemde aralığın dışında kalan gerçek değerlerin aralığa uzaklığı ölçülür. Buradan çıkan pay iki sınıra eklenir. Son testte referans ve model hatası, ham ve ayarlanmış aralığın kapsaması ve genişliği birlikte raporlanır. %80 bir hedeftir. Müşteri davranışı değiştiğinde gerçekleşen oran farklı olabilir. Yöntem [Conformalized Quantile Regression](https://arxiv.org/abs/1905.03222) fikrinden uyarlanmıştır. İsteğe bağlı `--model-out`, modelleri ve aralık payını yerel dosyaya kaydeder.

#### Gerçek işletme verisini hazırlama

Pilot işletmeden, randevu veya kasa raporundaki **tamamlanmış hizmetlerin günlük benzersiz müşteri sayısını** al. Randevusuz gelenleri dahil et. İptal edilen ve gelmeyen randevuları çıkar. Günlük toplamı işletmede hesapla. İsim, telefon, fotoğraf veya müşteri kimliği paylaşmaya gerek yok.

[Örnek CSV](analytics/shop-days-template.csv) biçimini kullan. `open` için gerçek sayıyı yaz. İşletme açıkken hiç müşteri gelmediyse sayı 0'dır. Kapalı gün `closed`, sayının bilinmediği gün `missing` olarak işaretlenir. Komut bu son iki grubu açık gün tahminlerinin eğitim ve testinden çıkarır. Kapalı günün müşteri sayısı planlama aşamasında doğrudan 0 olarak ele alınabilir. `status` sütunu verilmezse dosyadaki her gün gözlemlenmiş kabul edilir.

Dosyayı `analytics/output/shop-days.csv` olarak kaydet ve demo yerine şunu çalıştır:

```bash
analytics/output/.venv/bin/python analytics/train_daily.py --csv analytics/output/shop-days.csv \
  --predictions analytics/output/shop-predictions.csv
```

Projenin kendi PostgreSQL verisinden çıkan günlük CSV de doğrudan kullanılabilir. Bu durumda kayıtların tam olduğu bir dönem seç ve bildiğin kapalı veya eksik günleri `daily_baseline.py --exclude-date` ile çıkar. Dört önceki aynı hafta gününden sonra, eğitim, aralık ayarı ve test dönemlerine ayırmaya yetecek yaklaşık 100 veya daha fazla gözlemlenmiş gün gerekir.

### Yapay berber verisiyle deney

Üreteç 2024 ve 2025 için mahalle, sahil ve iş merkezi olmak üzere üç ayrı işletme oluşturur. Sık ve seyrek gelenler, yazın bölgeden ayrılanlar, sadece yazın gelenler ve bayrama farklı tepki veren müşteriler aynı veride yer alır. Dinî bayram tarihleri Diyanet'in [2024](https://vakithesaplama.diyanet.gov.tr/dinigunler.php?yil=2024) ve [2025](https://vakithesaplama.diyanet.gov.tr/dinigunler.php?yil=2025) takvimlerinden alınır. Millî bayramlar için [TÜİK takvimindeki](https://www.tuik.gov.tr/indir/GSYH/TakvimEtkileriYontem.pdf#page=6) 23 Nisan, 19 Mayıs, 30 Ağustos ve 29 Ekim kullanılır. Müşterilerin millî ve dinî bayram tepkileri birbirinden bağımsızdır. Açılış günleri, kapasite ve müşteri davranışları simülasyon varsayımlarıdır.

```bash
python3 analytics/generate_shop_data.py --output analytics/output/synthetic-shops --seed 42
analytics/output/.venv/bin/python analytics/train_daily.py --synthetic \
  --csv analytics/output/synthetic-shops/sahil/daily.csv \
  --holiday-calendar analytics/output/synthetic-shops/holiday-calendar.csv \
  --test-from 2025-03-01
```

Her işletmenin `daily.csv` dosyası açık, kapalı ve eksik kayıt günlerini ayrı gösterir. `visits.csv` dosyasında yapay müşteri anahtarları ve davranış grupları bulunur. Günlük tahmin yalnızca `daily.csv` ve isteğe bağlı olarak önceden bilinen bayram takvimini kullanır. Kişisel ziyaret desenleri bu modele girdi değildir. `--holiday-calendar` kaldırılırsa aynı dönem ve aynı veriyle takvimsiz sonuç ölçülebilir. Yeni bir üretim için farklı bir çıktı dizini seç.

### İşletme talebi ve gelir deneyi

Yeni yapay veride her ziyaret ayrı bir satırdır. Aynı kişi aynı gün iki ayrı ziyaret yaptığında talep hesabında iki geliş olarak sayılır. Bir ziyaretteki hizmet sepeti ve o gün geçerli hizmet fiyatları kuruş olarak saklanır. Günlük gelir, bu sepetlerin toplamıdır.

```bash
python3 analytics/generate_shop_data.py --output analytics/output/synthetic-demand --seed 42
analytics/output/.venv/bin/python analytics/shop_forecast.py \
  --csv analytics/output/synthetic-demand/sahil/daily.csv \
  --test-from 2025-03-01 --report analytics/output/synthetic-demand/sahil/demand-report.json
```

Komut 1, 7 ve 30 takvim günü için ziyaret sayısını ve toplam geliri ayrı ayrı değerlendirir. Takip eden dönemle çakışan eğitim ve aralık ayarı hedefleri çıkarılır. Gelecek dönemden özellik olarak yalnızca bilinen kapanış ve bayram tarihleri kullanılır. Bilinmeyen bir gün içeren hedef aralık skora girmez. Ziyaret hatası geliş, gelir hatası TL cinsindendir. Çıktı bir model değerlendirme raporudur. API'de henüz işletmelere sunulmaz.

JSON raporunda `metrics` değerlendirme ölçümlerini, `latest_week` dosyadaki son yedi günün karşılaştırmasını içerir. Ziyaret sayısı ve toplam gelir, tahmin aralığının altında, içinde veya üstünde olarak işaretlenir. Aralığın dışındaki her ölçüm için uyarı eklenir. Önceki dört hafta eksiksizse toplam gelir onların en düşük ve en yüksek haftalık gelirleriyle de karşılaştırılır. Önceki sekiz haftadan en az dördünde eksiksiz kayıt ve ziyaret varsa, ziyaret başına gelir de karşılaştırılır. Son yedi günde eksik kayıt varsa veya o dönem için test tahmini yoksa `latest_week` boş kalır.

Gelir için `recent_ticket_comparison`, beklenen ziyaret sayısı ile önceki 28 takvim günündeki kayıtlı ziyaret başına ortalama gelirin çarpımını değerlendirir. Ziyaret tahmini yöntemi, her süre için test döneminden önceki aralık ayarı verisinde düşük hatayı veren yöntemdir. Gelir yöntemlerinin ortalama mutlak hataları aynı test pencerelerinde TL olarak karşılaştırılır. Bu deney nokta tahminini ölçer. Haftalık uyarı, mevcut aralıklı tahmini kullanır.

### Haftalık tahmin ve uyarı kayıtları

`008_weekly_forecasts.sql`, İstanbul saatine göre pazartesi başlayan haftaların tahminini, kapanış sonucunu ve uyarısını PostgreSQL'de saklar. Aşağıdaki yerel komutlar işletme kimliği ve hafta başlangıcıyla çalışır. Tarihi, işletmeyi ve tahmin aralıklarını gerçek değerlerle değiştir. Gelir sınırlarını kuruş cinsinden gir.

```bash
python3 analytics/weekly_forecasts.py --business-id 1 --week-start 2026-12-14 \
  save --visits 23 38 --revenue-cents 950000 1450000
python3 analytics/weekly_forecasts.py --business-id 1 --week-start 2026-12-14 finalize
```

Tahmini hafta başlamadan kaydet. İlk aralık korunur. `finalize` komutunu hafta kapandıktan ve kayıtların tam olduğu doğrulandıktan sonra çalıştır. Komut iptal edilmemiş gelişleri ve ziyaret anındaki hizmet fiyatlarını toplar. Kapanış özeti her ölçümün tahmin aralığının altında, içinde veya üstünde olduğunu gösterir. Aralığın dışında kalan ölçümler aynı işlemde tek uyarıya yazılır. Gelir, önceki dört takvim haftasının ziyaret kayıtlarından hesaplanan en düşük ve en yüksek haftalık gelirle de karşılaştırılır. Kayıt bulunmayan haftaların kayıtlı geliri sıfır kabul edilir. Aynı haftayı tekrar kapatmak ikinci uyarı oluşturmaz.

Tahmin üretimi ve kapanış komutunu çalıştırma şimdilik elle yapılır. İşletme üyesi bazında `notified_at` ve `seen_at` ayrı saklanabilir. Arayüz bu sayede bildirimi gönderilmiş olsa bile henüz görülmemiş uyarılara öncelik verebilir.

### Kayıtları yönetme

`009_service_chairs.sql` kamera entegrasyonu için işletme içinde sabit koltuk atamasını tanımlar. Bir üyeliğin tek koltuğu, her koltuğun tek kamerası vardır. Kamera olaylarını bu atamayla eşleştirme ve atamayı uygulamadan yönetme adımları kamera entegrasyonunda yapılacak.

`PUT /api/businesses/{businessID}/visits/{visitID}/return-rating` ziyareti kaydeden aktif üyenin müşterinin sonraki 30 gün içinde geri dönme olasılığına ilişkin isteğe bağlı görüşünü saklar. İstek gövdesi örneği `{"likelihood":"high"}`. Seçenekler `low`, `medium`, `high` ve `unsure`. Ziyaret başına son yanıt ve zamanı saklanır. Tahmin eğitiminde bu görüş ancak değerlendirme zamanından sonra girdi olabilir. Gerçek hedef, müşterinin sonraki 30 günde tamamlanmış bir ziyareti olup olmadığıdır.

- `PATCH /api/businesses/{businessID}/visits/{visitID}` müşteri, tarih veya hizmet listesini düzeltir. `DELETE` ziyareti iptal eder. Sahip tüm işletme ziyaretlerini, çalışan kendi kayıtlarını değiştirebilir. İptaller aktif geçmişte görünmez.
- `GET /api/businesses/{businessID}/employees` aktif çalışanları listeler. Sahip `DELETE /api/businesses/{businessID}/employees/{membershipID}` ile çalışanın erişimini kapatır. Önceki ziyaret ve onaylar korunur.
- `PUT /api/businesses/{businessID}/customers/{customerID}` ad ve telefonu günceller. Sahip aynı adreste `DELETE` ile müşterinin adını anonimleştirir, telefon ve yüz vektörlerini temizler. Ziyaret ve tutarlar kalır.
- `DELETE /api/auth/me` mevcut parolayı alır. Kullanıcının sahip olduğu işletmelerden birinde aktif çalışan varsa `409` döner. Silme başarılıysa hesap ve üyelik erişimleri kapanır. İşletme kayıtları arşivde saklanır.

İlgili kararlar `docs/decisions/0002-record-lifecycle.md` dosyasında.

Kayıt yönetimi entegrasyon testini çalıştırmak için migration'ları ayrı bir test veritabanına uygula ve `backend` dizininde `BARBERSHOP_TEST_DATABASE_URL` değişkenini bu veritabanına ayarlayıp `go test ./...` çalıştır. Test, hesap silme sonrası iş yeri arşivini test veritabanında bırakır. Yerel `postman/RecordLifecycle.postman_collection.json` koleksiyonunu da test veritabanına bağlı API ile çalıştırabilirsin.


### E-posta ile parola sıfırlama

`.env` dosyasında `RESEND_API_KEY` ve Resend'de doğrulanmış alan adına ait `RESEND_FROM` değerini ayarla. Örnek gönderici `RESEND_FROM='Berber Takibi <hesap@ornek.com>'`. İki ayar da boşsa parola sıfırlama e-postası kapalıdır.

1. `POST /api/auth/password/reset/request` adresine `{"email":"..."}` gönder. Kuyruğa alınan istekler için `202` döner. Aktif kayıt varsa ve sınırlar uygunsa kod kayıtlı adrese gönderilir.
2. `POST /api/auth/password/reset` adresine `{"email":"...","code":"...","new_password":"..."}` gönder. Kod 15 dakika geçerlidir. Sıfırlama kodu tüketir ve eski tokenları geçersiz kılar.

Kod isteme IP başına dakikada 3, sıfırlamayı doğrulama IP başına dakikada 5 istekle sınırlıdır. Hesap başına en az 2 dakika beklenir ve bir saatlik pencerede en çok 3 gönderim denenir. Tüm uygulama UTC gününde en çok 30 gönderim dener. Hesap ve uygulama sınırları PostgreSQL'de tutulur. Yerel `postman/PasswordReset.postman_collection.json` için mevcut bir test hesabının e-postasını ve gelen kodu kullan.
