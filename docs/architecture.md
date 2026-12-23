# Mimari ve API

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
│   │   ├── notifications/              # Expo cihaz kaydı ve haftalık push gönderimi
│   │   ├── vision/                     # Yerel kamera servisiyle iletişim
│   │   ├── health/handler.go           # Sağlık kontrolü HTTP endpoint'i
│   │   ├── swagger/                    # OpenAPI tanımı ve Swagger UI sayfası
│   │   ├── platform/database/          # PostgreSQL bağlantı havuzu ve ortak altyapı
│   │   └── prediction/                 # Tahmin ve uyarı API’si
│   ├── migrations/                     # Sıralı SQL veritabanı değişiklikleri
│   └── go.mod, go.sum                  # Go bağımlılıkları
├── scripts/
│   ├── start.sh                        # Veritabanı, API ve arayüzü başlatır
│   └── migrate.sh                      # Eksik SQL migration'larını uygular
├── frontend/
│   ├── src.jsx, style.css              # React/Vite başlangıç sayfası
│   └── package.json                    # React/Vite bağımlılıkları ve komutları
├── mobile/                             # Expo ile iOS ve Android uygulaması
├── vision/                             # Kamera akışları ve koltuk takibi
├── deploy/systemd/                     # Tahmin zamanlayıcıları
├── analytics/                          # Günlük tahmin, referans ölçümü ve model eğitimi
├── reports/                            # Haftalık raporlar; Git tarafından izlenmez
│   └── 1. hafta/
├── postman/                            # Yerel API test koleksiyonu; Git tarafından izlenmez
├── .env.example                        # Ortam değişkenleri için örnek şablon
├── AGENTS.md                            # Kod katkıları için kalıcı proje kuralları
├── docs/                              # Kurulum, API ve geliştirme kılavuzları
│   └── decisions/                     # Mimari karar kayıtları
├── compose.yaml                        # Yerel PostgreSQL/pgvector
└── README.md
```

Mobil uygulama Go API’sine bağlanır. Kamera servisi aynı makinedeki Go süreciyle özel Unix soketi üzerinden haberleşir. Analiz komutları geçmiş verileri PostgreSQL’den okur ve tahminleri buraya yazar. Go API, üyenin yetkisine göre bu sonuçları döndürür.

## Kod düzeni kuralları

- Akış: **HTTP handler → özellik service'i → repository → PostgreSQL**. Service yalnızca iş kuralı gerektiğinde eklenir.
- Her özellik kendi kodunu ve veritabanı sorgularını sahiplenir; müşteri kodu ziyaret veya tahmin paketine dağılmaz.
- `cmd/api` bağımlılıkları kurar. İş kuralları başka özellikleri veya HTTP framework'ünü doğrudan başlatmaz.
- Ortak kod yalnızca gerçek tekrar oluştuğunda çıkarılır; genel amaçlı `utils`/`common` klasörü açılmaz.
- İşletmeye ait sorgular `business_id` ile kapsamlandırılır; başka işletmenin verisine erişim API'de engellenir.
- Veritabanı yapısı migration dosyalarıyla değiştirilir. Hassas/ortama özel değerler `.env` içindedir; repoya eklenmez.
- Kabul edilen mimari kararlar `docs/decisions/` içinde tutulur; yeni kararlarda ilgili kayıt eklenir.

## API erişimi

API uçlarını Swagger UI ile inceleyip denemek için backend çalışırken `http://localhost:8080/swagger/` adresini aç. OpenAPI tanımı `backend/internal/swagger/openapi.yaml` dosyasındadır. Swagger UI arayüzü CDN'den yüklendiği için sayfanın arayüzü internet bağlantısı gerektirir.

Mobil arayüz için [API entegrasyon listesi](mobile-api.md) ekranları, erişim rollerini ve ele alınacak yanıt durumlarını içerir.

Backend logları standart çıktıya JSON biçiminde yazılır. Arka planda başlatıldığında uygulama çıktısı terminale basılmaz veya dosyaya kaydedilmez.

Kayıt IP başına dakikada 5, giriş dakikada 10, davet kabulü dakikada 10 istekle sınırlıdır. Limit süreç belleğinde tutulur; `429` yanıtındaki `Retry-After` başlığı bekleme süresini saniye olarak verir. İstemci IP'si `RemoteAddr` üzerinden alınır; güvenilir proxy yapılandırması yapılmadan `X-Forwarded-For` kullanılmaz.

`004_service_sessions.sql`, AI tarafından algılanıp berber onayı bekleyen hizmet oturumlarını tutan `service_sessions` tablosunu ekler. Kamera olmadan manuel ziyaret kaydı da oluşturulabilir. Oturum API'si AI tarafından belirlenen oturumu beklemeye alır; berber listeleyebilir, reddedebilir veya müşteri ve hizmetleri seçerek onaylayabilir. Onay, ziyaret ve hizmet kayıtlarını tek transaction içinde oluşturur. Yerel kamera servisi olayları [özel Unix soketi](decisions/0004-fixed-service-chairs.md) üzerinden iletir.

`POST /api/auth/register` ve `POST /api/auth/login` uçları `{ "email": "...", "password": "..." }` JSON gövdesi alır. `GET /api/auth/me`, `Authorization: Bearer <token>` başlığını doğrular. `POST /api/businesses`, `{ "name": "..." }` gövdesiyle işletme oluşturur ve token sahibini aynı veritabanı işlemi içinde `owner` olarak ekler. `GET /api/businesses`, yalnızca token sahibinin üye olduğu işletmeleri döndürür. İşletme sahibi 72 saat geçerli tek kullanımlık davet oluşturabilir; `GET /api/businesses/{businessID}/invitations` iptal edilmemiş davetleri listeler. Kullanılmış davetlerde kabul zamanı ve varsa çalışan bilgisi yer alır. Davet kodu yalnızca oluşturma yanıtında döner. Owner daveti bu listeden aldığı ID ile iptal edebilir; giriş yapan çalışan token’ı kabul ederek `employee` olarak eklenir. `GET /api/businesses/{businessID}/services` işletme üyelerine kataloğu gösterir; çalışanlar yalnızca aktif hizmetleri görür. Owner `POST` ile hizmet ekler, `PUT /api/businesses/{businessID}/services/{serviceID}` ile ad/fiyat/aktif durumunu günceller. İnsan kullanımındaki `GET /api/businesses/{businessID}/customers?q=...` müşterileri arayıp sayfalı döndürür; `POST /api/businesses/{businessID}/visits` manuel ziyaret oluşturur. `GET /api/businesses/{businessID}/visits` işletmenin ziyaretlerini, `GET /api/businesses/{businessID}/customers/{customerID}/visits` ise bir müşterinin ziyaret geçmişini hizmetler ve toplam tutarlarıyla sayfalı döndürür. Bu liste uçlarında `page` varsayılanı 1, `page_size` varsayılanı 20 ve en yüksek sayfa boyutu 50’dir; yanıt `items`, `page`, `page_size` ve `total` alanlarını içerir. AI uçları `POST /api/businesses/{businessID}/ai/customer-match` yüz embedding'iyle adayları sıralar, `POST /api/businesses/{businessID}/ai/service-sessions` tamamlanan oturumu onaya gönderir. Berber `GET /api/businesses/{businessID}/service-sessions` ile bekleyenleri listeler; `POST .../{sessionID}/confirm` onaylar, `POST .../{sessionID}/dismiss` reddeder. `DELETE /api/businesses/{businessID}` yalnızca owner tarafından çağrılabilir ve işletmenin ilişkili müşteri, bekleyen hizmet oturumu, ziyaret, hizmet, üyelik ve davet verilerini kalıcı olarak siler.

`POST /api/businesses/{businessID}/customers` ziyaret oluşturmadan müşteri ekler. `GET /api/businesses/{businessID}/customers/{customerID}` güncel profili getirir. İşletme sahibi tüm aktif profilleri görür. Çalışan, kendi eklediği profilleri ve iptal edilmemiş ziyaretlerindeki müşterileri görür.

Müşteri listesi ve detayında `segment`, `last_visit_at` ve `days_since_last_visit` döner. Listeyi `?segment=at_risk` gibi bir parametreyle filtreleyebilirsin. Hesaplama kuralları [müşteri kayıtları kararında](decisions/0002-record-lifecycle.md) yer alır.

`GET /api/businesses/{businessID}/customers/segment-counts` üyenin görebildiği müşterilerin güncel segment sayılarını, `GET /api/businesses/{businessID}/customers/return-candidates?horizon=30` ise erişebildiği güncel tahminleri seçilen 30, 60 veya 120 günlük dönüş olasılığına göre sıralı döndürür. İşletme sahibi `GET /api/businesses/{businessID}/alerts` ile haftalık uyarıları ve görülmemiş sayısını alabilir. `POST /api/businesses/{businessID}/alerts/{weekStart}/seen` uyarıyı görüldü olarak işaretler.

## Gelir özeti

`GET /api/businesses/{businessID}/revenue-summary` işletme üyelerine seçilen aralıktaki `visit_count` ve `total_amount` değerlerini döndürür. `from` ve `to` saat dilimi içeren RFC3339 değerleridir. Başlangıç dahil, bitiş hariçtir. İptal edilen ziyaretler sayılmaz ve tutar ziyaretlerde kayıtlı hizmet fiyatlarından hesaplanır.

## Ziyaret istatistikleri

Mobil rapor modülü `mobile/src/reporting/` dizinindedir. **Raporlar** ekranında Genel, Dağılım ve Müşteriler aynı İstanbul dönemi seçimini kullanır. Güncel müşteri segmentleri bu dönemden bağımsızdır. İşletme sahibi **Tahminler** sekmesinde tarihi seçip ilgili hafta raporunu açabilir. Gün içi yoğunluk yalnızca yarın için gösterilir. Gelir ve ziyaret grafiğinde Son 7 gün veya Son 30 gün seçilebilir. Gerçekleşen çizgi bugünde, tahmin çizgisi yarında biter. Çalışan kendi ziyaretlerinden üretilen tahminleri ve erişebildiği müşterilerin dönüş adaylarını görür.

Grafiklerde günlük en düşük ve en yüksek değerler, dağılım payları ve tahmin aralıkları sayı olarak da gösterilir. Müşteri dönüş olasılıkları 30, 60 ve 120 gün için aynı yüzde ölçeğini kullanır.

`GET /api/businesses/{businessID}/visit-statistics?from=2026-03-01&to=2026-04-01` işletme üyelerine günlük gelir ve ziyaret sayısını, dönem karşılaştırmasını, hizmet kullanımını ve müşteri davranışını döndürür. Tarihler İstanbul saatine göre hesaplanır. Başlangıç dahil, bitiş hariçtir. Bir dönem en fazla 366 gündür ve boş günler sıfır gösterilir.

Karşılaştırma varsayılan olarak hemen önceki eşit uzunluktaki dönemdir. Takvim ayları için örneğin `compare_from=2026-02-01&compare_to=2026-03-01` gönderilebilir. İptal edilen ziyaretler ve katalogdaki sonraki fiyat değişiklikleri hesapları etkilemez.

İşletme sahibi seçilen dönemdeki ziyaretleri `employees` alanında üyelik bazında görür. Her satır ziyaret sayısını, kayıtlı toplam geliri ve ziyaret başına ortalamayı içerir. Kapatılan üyeliklerin geçmişi ve atanmamış ziyaretler toplamda kalır. Çalışan kendi istatistiklerine erişir ve `employees` alanı boş döner.

İlk ziyareti dönem içinde olan müşteriler yeni, dönemden önce de gelmiş olanlar tekrar gelen olarak sayılır. Tipik ziyaret aralığı medyanla hesaplanır. Dönem sonuna göre 60 gün veya daha uzun süredir gelmeyen müşteri listesi `page` ve `page_size` ile sayfalanır. Silinmiş müşteri profilleri müşteri istatistiklerine girmez. Korunan ziyaret ve ücretleri gelir hesaplarında kalır.

## Kayıtları yönetme

`009_service_chairs.sql` işletme içinde sabit koltuk atamasını tanımlar. Bir üyeliğin tek koltuğu, her koltuğun tek kamerası vardır. `012_service_session_assignment.sql` gelen kamera olayını alındığı anda üyeye bağlar. Üye kendi oturumunu onaylayınca ziyaret ve gelir kaydı bu üyeye yazılır. Geliştirme testinde önce `service_chairs` tablosuna aynı işletmenin aktif üyesi için bir kamera anahtarı ekleyin ve olayda `camera_key` olarak gönderin. Mobilde **Yönetim → Kamera atamaları** ekranını kullan.

`PUT /api/businesses/{businessID}/visits/{visitID}/return-rating` yalnızca API üzerinden kullanılabilir. Mobil ziyaret kartındaki değerlendirme kaldırıldı ve alan ileride başka bir akışta değerlendirilecek. Uç, ziyareti kaydeden aktif üyenin sonraki 30 güne ilişkin isteğe bağlı görüşünü saklar. Örnek gövde `{"likelihood":"high"}`. Seçenekler `low`, `medium`, `high` ve `unsure`. Ziyaret başına son yanıt ve zamanı saklanır. Tahmin eğitiminde bu görüş ancak değerlendirme zamanından sonra girdi olabilir.

- `PATCH /api/businesses/{businessID}/visits/{visitID}` müşteri, tarih veya hizmet listesini düzeltir. `DELETE` ziyareti iptal eder. Sahip tüm işletme ziyaretlerini, çalışan kendi kayıtlarını değiştirebilir. İptaller aktif geçmişte görünmez.
- `GET /api/businesses/{businessID}/employees` aktif çalışanları listeler. Sahip `DELETE /api/businesses/{businessID}/employees/{membershipID}` ile çalışanın erişimini kapatır. Önceki ziyaret ve onaylar korunur.
- `PUT /api/businesses/{businessID}/customers/{customerID}` ad ve telefonu günceller. Sahip aynı adreste `DELETE` ile müşterinin adını anonimleştirir, telefon ve yüz vektörlerini temizler. Ziyaret ve tutarlar kalır.
- `DELETE /api/auth/me` mevcut parolayı alır. Kullanıcının sahip olduğu işletmelerden birinde aktif çalışan varsa `409` döner. Silme başarılıysa hesap ve üyelik erişimleri kapanır. İşletme kayıtları arşivde saklanır.

İlgili kararlar `docs/decisions/0002-record-lifecycle.md` dosyasında.

Kayıt yönetimi entegrasyon testi için proje kökünde `./scripts/test-backend.sh` çalıştır. Yerel `postman/RecordLifecycle.postman_collection.json` koleksiyonunu da test veritabanına bağlı API ile çalıştırabilirsin.
