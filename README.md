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
│   │   ├── notifications/              # Expo cihaz kaydı ve haftalık push gönderimi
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
├── mobile/                             # Expo ile iOS ve Android uygulaması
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
- Projeyi `./scripts/start.sh` ile başlat. Komut PostgreSQL'i hazırlar, eksik migration'ları uygular, backend, frontend, kamera servisi ve mobil HTTPS tünelini başlatır. Hazır olan servislerin adreslerini yazar.
- `./scripts/start.sh stop` proje servislerini ve PostgreSQL konteynerini durdurur. PostgreSQL verileri saklanır.
- İlk çalıştırmada mevcut şemadaki eski migration'lar tanınıp kaydedilir. Sonraki çalıştırmalarda yalnızca kayıtlı olmayan dosyalar uygulanır. Uygulanmış SQL dosyaları değiştirilmemeli.

Push token kaydı ve müşteri telefonu çakışması örneklerini denemek için yerel `postman/Barbershop.postman_collection.json` dosyasını içe aktar. Test hesabından aldığın Bearer token’ı ve ilgili test işletmesi, müşteri, hizmet ve oturum kimliklerini koleksiyon değişkenlerine gir.

### Mobil geliştirme için HTTPS

Proje kökünde `./scripts/start.sh` çalıştır. Docker ilk çalıştırmada Cloudflare tüneli imajını indirir. Tünel Cloudflare’a bağlanınca betik mobil sunucu adresini yazar.

Çıkan `https://…trycloudflare.com` adresini mobil uygulamadaki **Sunucu adresi** alanına gir. Her başlatmada adres değişebilir. Tünel açıkken API internetten erişilebilir. Sunumda test verileri kullan. Tünel sorunlarında `docker compose logs mobile-tunnel` çıktısını kontrol et.

### Kamera kurulumu ve günlük kullanım

Python 3.11 veya 3.12 kurulu olmalı. Proje kökünde `./scripts/start.sh` çalıştır. İlk açılışta betik kamera bağımlılıklarını ve doğrulanmış modelleri internetten kurar. Her açılışta Go API ile birlikte kamera servisini ve yerel test panelini başlatır. Terminalde “Kamera servisi hazır” mesajını bekle. Tümünü durdurmak için `./scripts/start.sh stop` kullan.

1. Telefonda IP Webcam yayınını başlat. Bilgisayarın telefonun yerel adresine ulaşabildiğini kontrol et.
2. Mobilde işletme sahibi olarak **Yönetim → Kamera atamaları** ekranını aç. Üyeyi seç, telefonun adresini gir ve **Kaydet** düğmesine bas.
3. IP Webcam için `192.168.1.50` girişi `http://192.168.1.50:8080/video` olarak kaydedilir. Özel port için `192.168.1.50:9000`, farklı bir yol için tam HTTP/MJPEG veya H.264 RTSP adresi kullan. Örnek RTSP adresi `rtsp://192.168.1.50:554/live`.
4. Müşteri kartından **Kameradan yüz kaydet** seçeneğini kullan. Koltuk başlangıçta 5 saniye boş kalmalı. Oturum 25 saniye doluluk ve hizmet sonunda 45 saniye boşlukla doğrulanır. Berber öneriyi **Bekleyen oturumlar** ekranında kontrol eder.


Koltuk boşaldıktan sonra aynı kişi doğrulanırsa mevcut oturum devam eder. Farklı kişi doğrulanırsa yeni oturum başlar. Belirsiz geçişler ayrı kalır. 45 saniye ile 15 dakika arasında dönen müşterinin ilk oturumu hâlâ bekliyorsa ve yüzü güvenle doğrulanırsa iki aralık otomatik birleştirilir. Dönüş anı esas alınır. Yüz ilk 25 saniyede görünmezse kontrol oturum boyunca sürer. Arada aynanın önünde duran başka birinin kaydı ayrı kalır. Hizmet almadıysa bu kayıtta **Reddet → Hizmet verilmedi** seçilir. Arada onaylanmış hizmet veya belirsiz kimlik varsa otomatik birleştirme yapılmaz. Günlük ortalama hizmet süresi birleştirilmiş kayıtlardaki uzun molaları içermez. Birden fazla yüz eşleşmesi varsa en fazla üç müşteri önerisi görürsün.

Ad veya telefon bilinmiyorsa **Misafir olarak kaydet** seçeneğini kullan. Oturum onayında **Yeni müşteri** ve **Misafir olarak kaydet** seçenekleri geçerli yüz örneklerini yeni profile bağlar. Güçlü öneriyi onaylarsan ilk yüz kaydıyla uyumlu, farklı bir açıdan en fazla bir örnek eklenebilir. Farklı bir müşteri seçtiğinde mevcut profil değişmez. Örnekler onay beklerken 15 dakikaya kadar bellekte tutulur. Gerekirse müşteri kartından yeniden yüz kaydet. **Müşteriler → Misafirler** filtresiyle profili bulabilir, bilgilerini daha sonra tamamlayabilirsin. Ziyaret geçmişi aynı profilde kalır.

Tek servis tüm işletmelerin atamalarını yaklaşık iki saniyede bir yeniler. İşletmeyi mobil oturum ve seçilen atama belirler. Telefonların özel IPv4 adreslerine bilgisayardan erişim gerekir. Ayrı ağlarda aynı IP ve portu kullanan telefonlar için bilgisayardan ayırt edilebilir yayın adresleri gerekir.

Patron ve çalışan kendi yüzünü **Yönetim → Çalışan yüzü** ekranında telefonun ön kamerasıyla kaydeder. Yüz kaydı eksik veya yetersizse bildirim kutusundaki hatırlatma bu ekranı açar. Yüz kaydını kaldırınca hatırlatma geri gelir. Bu tarama için API adresini HTTPS ile gir ve vision servisini çalışır durumda tut. Telefon taraması için koltuk ataması gerekmez. Güncel uygulamada telefonu dik tut ve ekranın istediği yöne dön. Canlı tarama Android’de ML Kit, iOS’ta Vision kullanır. Hareketler doğrulandıkça seçilen görüntüler bellekte tutulur ve tarama sonunda birlikte gönderilir. Yerel kamera modülü için yeni bir uygulama derlemesi gerekir.

Bağlantı sorununda `.run/vision.log` dosyasını kontrol et. İsteğe bağlı yerel kamera testi için aşağıdaki komutta telefon adresini değiştir. `--preview` yerel Tk penceresinde koltuk alanını gösterir.

```bash
VISION_CAMERA_URL=192.168.1.50 vision/.venv/bin/python -m vision.probe --seconds 15 --detect
vision/.venv/bin/python -m unittest discover -s vision/tests -p 'test_*.py'
```

### Müşteri kartı ve gün sonu

- **Müşteriler → müşteri adı** altında son hizmetleri, ziyaret başına harcamayı ve farklı ziyaret günleri arasındaki ortalama süreyi incele. Özel notu yalnızca yazan üye görebilir. Patron tüm ziyaretleri, çalışan kendi ziyaretlerini görür.
- Mevcut müşteriye ziyaret eklerken veya oturum onaylarken son beş ziyaretin en sık kullanılan üç aktif hizmeti güncel fiyatlarla önerilir. Eşitlikte son kullanım sırası geçerlidir. Hizmeti seçmek için dokun.
- **Ana ekran → Gün sonu özeti** üzerinden bugün ve dünü karşılaştır. Gelir, tekil müşteri ve yoğun saatler İstanbul saatine göre ziyaret kayıt zamanını kullanır. Süre ortalaması yalnızca onaylanmış kamera oturumlarını kapsar. İptaller dışarıda kalır.
- **Patron → Müşteriler → kalacak profil → Mükerrer misafirleri kontrol et** yolunu izle. En az üç ayrı yüz örneği çifti uyuşan aynı işletmedeki misafirler listelenir. İki profilin tarihlerini, ziyaret sayılarını ve son hizmetleri kontrol et. Emin olmadığın kayıtları ayrı bırak. Onay geri alınamaz. Ziyaretler yeniden oluşturulmadan taşınır, özel notlar aynı yazarda kalır ve kalacak profilin yüz kaydı korunur. Kapatılan misafirin yüz örnekleri silinir.

### Şüpheli oturumları kontrol etme

**Bekleyen oturumlar → Şüpheli** bölümünde kamera kaydının neden ayrıldığını ve tarihini görebilirsin. Gerçek bir hizmetse **Bekleyenlere taşı** ile normal müşteri seçimine dön. Hizmet verilmediyse **Reddet → Hizmet verilmedi** seçeneğini kullan. Otomatik sınıflandırma ziyaret veya gelir oluşturmaz, kaydı silmez.

Kamera, yüz tanıma ve 25 saniyelik başlangıç kontrolü bittikten sonra hizmet işaretlerini değerlendirir. Tek başına oturan, yüzü kayıtlı olmayan bir müşteri normal akışta kalabilir. En az 1 dakika ve 5 dakikadan kısa süre boyunca çoğunlukla ayakta görünen, eşleşmesi ve belirgin bir yakın etkileşimi olmayan kişiler ayrılabilir. Müşteri moladan dönerse iki hizmet parçası birleştiğinde, aradaki kısa ve zayıf belirtili kayıt ayrıca kontrol edilir. Daha önce gönderilmiş bir bildirim geri alınamaz. Kamera açısı nedeniyle yanlış sınıflandırma mümkündür.

5 dakikadan kısa şüpheli oturumlar bitişten 15 dakika sonra **Arşiv** sekmesine geçer. Buradan gerçek kayıtları geri taşıyabilirsin. Normal onay bekleyen kısa hizmetler ve sunum denemeleri bu kuraldan etkilenmez.

**Şüpheli** veya **Arşiv** sekmesinde **Toplu reddet** düğmesine dokun. En fazla 100 kayıt seçip onayla. Seçilen kayıtlar hizmet verilmedi olarak işaretlenir. Bu işlem geri alınamaz.

### Mobil oturum bildirimleri

Test APK’sında bildirim iznini ver. Uygulama açıkken seçili işletmede sana atanan bekleyen oturumlar 10 saniyede bir kontrol edilir. İlk yüklemedeki eski kayıtlar için bildirim gönderilmez. Uygulama arka plandayken oluşan oturumlar geri dönünce kontrol edilir. Bildirime dokununca ilgili oturum açılır.

Arka planda anlık push için Expo projesine Android FCM v1 kimlik bilgilerini ekle. GitHub Actions için `EXPO_PUBLIC_EAS_PROJECT_ID` değişkenini ve `ANDROID_TEST_GOOGLE_SERVICES_JSON` secret’ını tanımla. Secret olarak `com.barbershop.management.test` için Firebase’den indirilen istemci `google-services.json` içeriğini kullan. Servis hesabı özel anahtarını APK’ya ekleme. İki değerle derlenen APK yerel kontrol yerine Expo push kullanır.

### Mobil koltuk takibi

Ana ekranda patron tüm atanmış koltukları, çalışan yalnız kendi koltuğunu görür. Kamera bağlıysa koltuk durumu ve varsa hizmet süresi görünür. Telefon görüntü veya kamera adresi almaz. Vision yaklaşık 2 saniyede bir durum gönderir. API 10 saniye boyunca haber alamazsa koltuğu çevrimdışı gösterir. Mobil ekran açıkken yaklaşık 4 saniyede bir yenilenir.

**Bekleyen oturumlar → Reddet → Hizmet verilmedi** ile yanlış kamera algılamasını bildir. Başka bir nedenle reddediyorsan **Diğer neden** seç. Ana ekranda son 7 günde incelenen kamera oturumlarının kaçında hizmet verilmediği ve onaylanan güçlü önerilerin kaçında müşterinin değiştirildiği gösterilir. Bunlar berberin kararlarına dayanır. Kamera tarafından hiç algılanmayan hizmetleri ölçmez. Ölçüm 028 migration sonrasındaki değerlendirmelerle başlar.

### Yerel kamera test paneli

Terminalde “Kamera testi” adresi göründüğünde aynı bilgisayarda [kamera test panelini](http://127.0.0.1:8765) aç. Kamera listesi boşsa mobilde **Yönetim → Kamera atamaları** üzerinden telefonun yayın adresini kaydet. Tarayıcıyı kapatsan da mobil uygulama ve kamera takibi çalışır. Paneli kapalı başlatmak istersen `VISION_PANEL=0 ./scripts/start.sh` kullan. Tüm servisleri `./scripts/start.sh stop` ile durdur.

- Güçlü eşleşmede **Yüz ve eşleşme** ve **Yüz takibi** alanlarında müşterinin adı ve kayıt numarası görünür. **Sunum modu** düğmesi müşteri adını ve kamera listesindeki hesap ve işletme adlarını gizler, teknik bölümü kapatır. Görüntü ve müşteri numaraları görünür kalır. Sunumdan çıkınca **Teknik ayrıntılar** altında model durumlarını, atamayı ve ölçümleri inceleyebilirsin. Bu seçim oturum sürelerini değiştirmez.
- Tek kamerayı seç. Yeşil kutu seçilen kişiyi gösterir. Renkli yüz çerçevelerinin numaraları **Yüz takibi** kartındaki noktalarla eşleşir. Numaralar yalnızca önizlemede hareket ve konuma göre verilir. Yüzler kesiştiğinde veya görüntüden çıktığında değişebilir. Rolü doğrulanamayan yüzlerde “Rol belirsiz” görünür. Boş koltuk yeşil, dolu kırmızı, belirsiz sarıdır. Sayaçlar doğrudan servisin 5, 25 ve 45 saniyelik ölçümlerini izler. Panel en güncel görüntüyü saniyede en fazla 20 kez alır. Oturum analizi saniyede 2 kez çalışır. Görüntü 3 saniye boyunca yenilenmezse gizlenir. Okuyucu 5 saniyelik kesintide yeniden bağlanır.
- Takılma olursa paneldeki kare hızını, son kare yaşını ve kesinti sayısını kontrol et. Telefonda önce 640×480 veya 1280×720 MJPEG ve 15–20 kare/sn dene. Dikey çözünürlükler de desteklenir. Uzun kenar en fazla 1920, kısa kenar en fazla 1080 piksel olmalı.
- **Koltuk seçimi** alanı gövdenin seçildiğini, uzak kaldığını veya birden fazla olası müşteri görüldüğünü gösterir. Kamerayı sabitle, koltuğu ortala ve oturan kişinin omuzlarıyla üst gövdesini kadraja al. Bekleme alanını ve ayna yansımalarını mümkün olduğunca dışarıda bırak. Sistem oturma durumunu gövdenin konumu, boyutu, hareketi ve varsa yüz boyutundan tahmin eder. Tek görüntüden kesin mesafe ölçemez.
- Denemede bir kişi arkada beklerken önce 5 saniyelik boşluk kontrolünü izle. Müşteri oturunca 25 saniye sonunda tek oturum açılmalı. Arkadaki kişi yerinde kalırken müşteri kalkarsa 45 saniyelik bitiş sayacı çalışmalı. İki gövdeye de ait olabilecek bir yüz kimlik örneği olarak kullanılmaz.
- **Çalışan kontrolü** alanında kayıtlı çalışan tek başınayken “Çalışan tanındı” durumunu kontrol et. Böylece başlangıçtaki 5 saniye tamamlanabilir. Aktif hizmette çalışan görüşü kapatırsa sistem müşterinin dönüşünü bekler. **Oturum yüz örnekleri** alanında en az üç tutarlı örnek gerekir.
- Hesap e-postası ve rolü, yüz kaydı, son beş oy (∅ eşleşme yok), kosinüs mesafesi ve teslim sonucunu kontrol et. Son oturumun onay durumu yaklaşık iki saniyede bir sunucudan alınır. Bu durum mobil ekranın açıldığını göstermez. Deneme sırasında gerçek oturumlar oluşabilir.
- Panel yalnızca 127.0.0.1 üzerinde çalışır. Bilgisayardaki diğer kullanıcılar da işletme ve müşteri bilgilerini görebileceği için yalnız güvenilir geliştirme bilgisayarında test verisiyle kullan. Panel görüntüyü ve son 32 olayı bellekte tutar. Normal kayıt ve teslim kuyruğu çalışmaya devam eder.

### Haftalık push bildirimleri

- Expo Go ile push içermeyen akışları deneyebilirsin. Gerçek push için development build veya imzalı Android APK kullan. Derleme, bir EAS projesine ve platform gönderim kimlik bilgilerine (Android FCM v1 ve `expo.android.googleServicesFile`, iOS APNs) bağlı olmalı. Proje kimliğini `mobile/.env` içinde `EXPO_PUBLIC_EAS_PROJECT_ID` ile veya Expo yapılandırmasında `extra.eas.projectId` ile tanımla. Kimlik tanımsızsa cihaz kaydı devre dışı kalır.
- Uygulamayı gerçek cihazda işletme sahibi hesabıyla aç ve bildirim izni ver. Bir haftalık tahmin kapanışında uyarı oluşursa, kayıtlı cihazlara bildirim gönderilir. Bildirime dokununca ilgili işletmenin o haftaya ait tahmin raporu açılır.
- API runner'ının Expo Push API'sine (`https://exp.host/--/api/v2/push`) HTTPS erişimi gerekir. Expo projesinde ek push güvenliği etkinse backend `.env` dosyasına `EXPO_ACCESS_TOKEN` ekle; diğer kurulumlarda bu değer isteğe bağlıdır.
- Bearer oturumuyla `POST /api/push-tokens` çağrısına `token` ve `platform` (`ios` veya `android`) gönder. `DELETE /api/push-tokens` yalnızca oturum sahibinin cihaz kaydını kaldırır ve gövdede `token` alır. Her iki uç başarılı olduğunda `204` döner.
- Başarısız gönderimler gecikmeli olarak tekrar denenir. Expo yanıtlama makbuzları, platform sağlayıcısının teslimat durumunu izlemek ve artık kayıtlı olmayan cihazları temizlemek için sorgulanır.

### Telefon tekilliği migration'ı

`015_unique_customer_phone.sql`, aynı işletmede aktif profillerin haneye indirgenmiş telefonlarının son 10 rakamını karşılaştırır. Çakışma varsa migration etkilenen işletme kimliklerini bildirir ve işlem geri alınır. Operatör çakışan profilleri gözden geçirip düzeltince migration yeniden çalıştırılabilir. Telefonu boş ve silinmiş profiller tekillik kısıtı dışındadır. Müşteri oluşturma, profil güncelleme, ziyaret oluşturma ve oturum onaylama sırasında aktif bir telefon çakışırsa API `409` ve `Bu telefon numarası bu işletmede zaten kayıtlı` mesajını döndürür. Mobil form girilen değerleri korur.

API uçlarını Swagger UI ile inceleyip denemek için backend çalışırken `http://localhost:8080/swagger/` adresini aç. OpenAPI tanımı `backend/internal/swagger/openapi.yaml` dosyasındadır. Swagger UI arayüzü CDN'den yüklendiği için sayfanın arayüzü internet bağlantısı gerektirir.

Mobil arayüz için [API entegrasyon listesi](docs/mobile-api.md) ekranları, erişim rollerini ve ele alınacak yanıt durumlarını içerir.

Backend logları standart çıktıya JSON biçiminde yazılır. Arka planda başlatıldığında uygulama çıktısı terminale basılmaz veya dosyaya kaydedilmez.

Kayıt IP başına dakikada 5, giriş dakikada 10, davet kabulü dakikada 10 istekle sınırlıdır. Limit süreç belleğinde tutulur; `429` yanıtındaki `Retry-After` başlığı bekleme süresini saniye olarak verir. İstemci IP'si `RemoteAddr` üzerinden alınır; güvenilir proxy yapılandırması yapılmadan `X-Forwarded-For` kullanılmaz.

`004_service_sessions.sql`, AI tarafından algılanıp berber onayı bekleyen hizmet oturumlarını tutan `service_sessions` tablosunu ekler. Kamera olmadan manuel ziyaret kaydı da oluşturulabilir. Oturum API'si AI tarafından belirlenen oturumu beklemeye alır; berber listeleyebilir, reddedebilir veya müşteri ve hizmetleri seçerek onaylayabilir. Onay, ziyaret ve hizmet kayıtlarını tek transaction içinde oluşturur. AI modelinin bu API'ye bağlanması sonraki adımdır.

`POST /api/auth/register` ve `POST /api/auth/login` uçları `{ "email": "...", "password": "..." }` JSON gövdesi alır. `GET /api/auth/me`, `Authorization: Bearer <token>` başlığını doğrular. `POST /api/businesses`, `{ "name": "..." }` gövdesiyle işletme oluşturur ve token sahibini aynı veritabanı işlemi içinde `owner` olarak ekler. `GET /api/businesses`, yalnızca token sahibinin üye olduğu işletmeleri döndürür. İşletme sahibi 72 saat geçerli tek kullanımlık davet oluşturabilir; `GET /api/businesses/{businessID}/invitations` iptal edilmemiş davetleri listeler. Kullanılmış davetlerde kabul zamanı ve varsa çalışan bilgisi yer alır. Davet kodu yalnızca oluşturma yanıtında döner. Owner daveti bu listeden aldığı ID ile iptal edebilir; giriş yapan çalışan token’ı kabul ederek `employee` olarak eklenir. `GET /api/businesses/{businessID}/services` işletme üyelerine kataloğu gösterir; çalışanlar yalnızca aktif hizmetleri görür. Owner `POST` ile hizmet ekler, `PUT /api/businesses/{businessID}/services/{serviceID}` ile ad/fiyat/aktif durumunu günceller. İnsan kullanımındaki `GET /api/businesses/{businessID}/customers?q=...` müşterileri arayıp sayfalı döndürür; `POST /api/businesses/{businessID}/visits` manuel ziyaret oluşturur. `GET /api/businesses/{businessID}/visits` işletmenin ziyaretlerini, `GET /api/businesses/{businessID}/customers/{customerID}/visits` ise bir müşterinin ziyaret geçmişini hizmetler ve toplam tutarlarıyla sayfalı döndürür. Bu liste uçlarında `page` varsayılanı 1, `page_size` varsayılanı 20 ve en yüksek sayfa boyutu 50’dir; yanıt `items`, `page`, `page_size` ve `total` alanlarını içerir. AI uçları `POST /api/businesses/{businessID}/ai/customer-match` yüz embedding'iyle adayları sıralar, `POST /api/businesses/{businessID}/ai/service-sessions` tamamlanan oturumu onaya gönderir. Berber `GET /api/businesses/{businessID}/service-sessions` ile bekleyenleri listeler; `POST .../{sessionID}/confirm` onaylar, `POST .../{sessionID}/dismiss` reddeder. `DELETE /api/businesses/{businessID}` yalnızca owner tarafından çağrılabilir ve işletmenin ilişkili müşteri, bekleyen hizmet oturumu, ziyaret, hizmet, üyelik ve davet verilerini kalıcı olarak siler.

`POST /api/businesses/{businessID}/customers` ziyaret oluşturmadan müşteri ekler. `GET /api/businesses/{businessID}/customers/{customerID}` güncel profili getirir. İşletme sahibi tüm aktif profilleri görür. Çalışan, kendi eklediği profilleri ve iptal edilmemiş ziyaretlerindeki müşterileri görür.

Müşteri listesi ve detayında `segment`, `last_visit_at` ve `days_since_last_visit` döner. Listeyi `?segment=at_risk` gibi bir parametreyle filtreleyebilirsin. Hesaplama kuralları [müşteri kayıtları kararında](docs/decisions/0002-record-lifecycle.md) yer alır.

`GET /api/businesses/{businessID}/customers/segment-counts` üyenin görebildiği müşterilerin güncel segment sayılarını, `GET /api/businesses/{businessID}/customers/return-candidates?horizon=30` ise erişebildiği güncel tahminleri seçilen 30, 60 veya 120 günlük dönüş olasılığına göre sıralı döndürür. İşletme sahibi `GET /api/businesses/{businessID}/alerts` ile haftalık uyarıları ve görülmemiş sayısını alabilir. `POST /api/businesses/{businessID}/alerts/{weekStart}/seen` uyarıyı görüldü olarak işaretler.

### Mobil uygulamayı çalıştırma

Go API'yi başlat, ardından mobil projenin yapılandırmasını oluştur:

```bash
cd mobile
cp .env.example .env
npm ci
npm start
```

Push içermeyen akışları Expo SDK 58 ile uyumlu Expo Go’da deneyebilirsin. Gerçek push kurulumu için yukarıdaki Haftalık push bildirimleri bölümünü izle. Android emülatöründe API aynı bilgisayarda çalışıyorsa `EXPO_PUBLIC_API_URL=http://10.0.2.2:8080` kullan. iOS simülatöründe `http://localhost:8080`, fiziksel cihazda aynı ağdaki API bilgisayarının IP adresini ve portunu kullan. Üretimde HTTPS adresi kullan. `.env` dosyasını değiştirdiğinde Expo'yu yeniden başlat. Uygulama içinde sunucu adresini **Yönetim → Ayarlar** üzerinden de değiştirebilirsin.

İlk akış giriş, işletme seçimi, özet ve manuel ziyaret kaydıdır. Hizmet kataloğu, müşteri ve ziyaret geçmişi, ekip, davetler, hesap, istatistikler ve tahminler uygulama içinde bulunur. Açık ve koyu tema arasında giriş veya hesap ekranından geçiş yapabilirsin. Kamera entegrasyonu sonraki aşamada geliştirilecek.

Mobilde **Özet**, **Ziyaretler**, **Müşteriler**, **Raporlar** ve **Yönetim** alt sekmeleri bulunur. Üstteki menü bu bölümlere, Ayarlar’a ve işletme seçimine kısayol sağlar. Özet ve Ziyaretler ekranlarındaki **Yeni ziyaret** düğmesi formu açar. Detay ve form ekranları ilgili sekmede açılır. Düzenleme sırasında geri çıkışta kaydedilmemiş değişiklikler için onay istenir.

Yan menü ve ayar panelleri açıldığında arka plan iOS ve Android 12 veya üstünde bulanıklaşır. Daha eski Android sürümlerinde arka plan karartılır. Cihazın hareketi azaltma ayarı geçişlerde uygulanır.

Özet ekranında bugünün geliri, son 7 veya 30 günün grafiği, bekleyen oturumlar ve son ziyaretler yer alır. Grafik üzerinde bir güne dokununca tarih ve değer görünür. İşletme sahibi üst çubuktaki bildirim kutusundan görülmemiş haftalık raporları açabilir.

Bekleyen oturumlarda yalnızca giriş yapan üyeye atanmış kayıtlar vardır. Onaylanan oturum ziyaret olarak kaydedilir ve uygulama Özet'e döner. Başka bir işlemde sonuçlanmış oturum için bekleyen liste yenilenir. Haftalık rapor açılınca o haftanın uyarısı görüldü olarak işaretlenir ve üst çubuktaki rozet yenilenir.

Ziyaretler İstanbul takvimine göre gruplanır ve yirmişer kayıt yüklenir. Ziyaretler ekranından tek gün seçilebilir. Ziyaret formunda birden fazla hizmet seçilebilir. Toplam tutar ve kaydetme düğmesi altta sabit kalır. Ziyaret düzenlerken tarih ve saat cihazın seçicileriyle İstanbul saatine göre girilir.

Tek işletmeye bağlı hesaplar girişte doğrudan o işletmeye açılır. Birden fazla üyelik varsa işletme seçici gösterilir. İşletmesi olmayan kullanıcı aynı ekrandan işletme oluşturabilir veya davetle katılabilir. Uygulama ikonu ve tema uyumlu sistem açılış ekranı yerel Android ve iOS derlemelerinde yer alır.

Özet, ziyaretler, müşteri listesi, raporlar, işletme seçimi ve yönetim listeleri aşağı çekilerek yenilenebilir. Kayıt sırasında bağlantı kesilirse uygulama işlem sonucunu kontrol etmek için ilgili listeye veya profile yönlendirir.

**Tanılama** ekranı **Yönetim → Ayarlar** bölümünden açılır. Ekran hatası yakalanırsa doğrudan açma seçeneği de gösterilir. Son olaylar cihazda tutulur. **Paylaş** ile tanılama metni gönderilebilir. Android işlemi doğrudan kapanırsa son kaydedilen olaylar bir sonraki açılışta görülebilir ve yerel Android hata günlüğü `adb logcat` üzerinden alınabilir.

### Testler

Proje kökünde çalıştır:

```bash
./scripts/test-backend.sh
analytics/output/.venv/bin/python -m unittest discover -s analytics -p 'test_*.py'
(cd mobile && npm test && npx expo-doctor && npx expo export --platform android --platform ios)
```

`scripts/test-backend.sh` Docker, OpenSSL ve `backend/go.mod` ile uyumlu Go gerektirir. Boş bir PostgreSQL/pgvector konteyneri başlatır, migration’ları uygular, `BARBERSHOP_TEST_DATABASE_URL` ile Go testlerini çalıştırır ve çıkışta konteyneri kaldırır. Mobil API örnekleri yerel `postman/Barbershop.postman_collection.json` dosyasındadır.

### Gelir özeti

`GET /api/businesses/{businessID}/revenue-summary` işletme üyelerine seçilen aralıktaki `visit_count` ve `total_amount` değerlerini döndürür. `from` ve `to` saat dilimi içeren RFC3339 değerleridir. Başlangıç dahil, bitiş hariçtir. İptal edilen ziyaretler sayılmaz ve tutar ziyaretlerde kayıtlı hizmet fiyatlarından hesaplanır.

### Ziyaret istatistikleri

Mobil rapor modülü `mobile/src/reporting/` dizinindedir. **Raporlar** ekranında Genel, Dağılım ve Müşteriler aynı İstanbul dönemi seçimini kullanır. Güncel müşteri segmentleri bu dönemden bağımsızdır. İşletme sahibi **Tahminler** sekmesinde tarihi seçip ilgili hafta raporunu açabilir. Gün içi yoğunluk yalnızca yarın için gösterilir. Gelir ve ziyaret grafiğinde Son 7 gün veya Son 30 gün seçilebilir. Gerçekleşen çizgi bugünde, tahmin çizgisi yarında biter. Çalışan kendi ziyaretlerinden üretilen tahminleri ve erişebildiği müşterilerin dönüş adaylarını görür.

Grafiklerde günlük en düşük ve en yüksek değerler, dağılım payları ve tahmin aralıkları sayı olarak da gösterilir. Müşteri dönüş olasılıkları 30, 60 ve 120 gün için aynı yüzde ölçeğini kullanır.

`GET /api/businesses/{businessID}/visit-statistics?from=2026-03-01&to=2026-04-01` işletme üyelerine günlük gelir ve ziyaret sayısını, dönem karşılaştırmasını, hizmet kullanımını ve müşteri davranışını döndürür. Tarihler İstanbul saatine göre hesaplanır. Başlangıç dahil, bitiş hariçtir. Bir dönem en fazla 366 gündür ve boş günler sıfır gösterilir.

Karşılaştırma varsayılan olarak hemen önceki eşit uzunluktaki dönemdir. Takvim ayları için örneğin `compare_from=2026-02-01&compare_to=2026-03-01` gönderilebilir. İptal edilen ziyaretler ve katalogdaki sonraki fiyat değişiklikleri hesapları etkilemez.

İşletme sahibi seçilen dönemdeki ziyaretleri `employees` alanında üyelik bazında görür. Her satır ziyaret sayısını, kayıtlı toplam geliri ve ziyaret başına ortalamayı içerir. Kapatılan üyeliklerin geçmişi ve atanmamış ziyaretler toplamda kalır. Çalışan kendi istatistiklerine erişir ve `employees` alanı boş döner.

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

#### Kısa işletme geçmişine uyarlama

`--fit-shop` ile 14, 28 veya 42 takvim günlük işletme kaydından 120 günlük ayrı yapay geçmiş üret. Kaynak dizinde `daily.csv` gerekli, `visits.csv` isteğe bağlıdır. Ziyaretlerde saat dilimi içeren `started_at` ve kuruş cinsinden `prices_cents` varsa saat ve hizmet sepeti dağılımları da uyarlanır. Üreteç, kısa geçmişte haftanın günlerine göre talebi, gözlenebilen ziyaret aralıklarını ve tekrar eden kapanışları çıkarır. Az gözlemli örüntüler varsayılan dağılımlarla dengelenir.

```bash
python3 analytics/generate_shop_data.py --output analytics/output/shop-adaptation-example --seed 42
python3 analytics/generate_shop_data.py \
  --fit-shop analytics/output/shop-adaptation-example/mahalle \
  --fit-before 2025-11-30 --fit-days 28 \
  --output analytics/output/adapted-mahalle-timed --seed 42
```

Yapay `daily.csv` ve saatli `visits.csv` aynı ziyaretlerden oluşur. Günlük toplamlar ziyaret ve gelir tahmini, yapay müşteri kimlikleri dönüş zamanı ve `started_at` gün içi yoğunluk için kullanılabilir. `profile.json` uyarlama ve üretim tarihlerini, kullanılan gözlem sayılarını içerir. Çıktı yalnızca eğitim içindir ve kaynak müşteri kimliklerini içermez. Test sonuçlarını `--fit-before` tarihinden sonraki dönemden ölç. Yapay kayıtları üretim veritabanına ekleme.

### Müşterinin bir sonraki ziyaret zamanı

Yapay müşteri geçmişi, bir veya birkaç kez gelip ayrılanları, geçici ara verenleri ve ziyaret sıklığı zamanla değişenleri de içerir. Bu davranışların oranları simülasyon varsayımıdır. Referans tahmin müşterinin son dört gözlenmiş ziyaret aralığının medyanını kullanır. En az iki aralık gerekir. Aynı günün ziyaretleri, bir sonraki **ziyaret günü** tahmini için tek güne indirilir.

```bash
python3 analytics/generate_shop_data.py --output analytics/output/synthetic-customer-return --seed 42
python3 analytics/customer_return_baseline.py \
  --shop analytics/output/synthetic-customer-return/mahalle --test-from 2025-07-01
```

Sonuçlar gün cinsinden ortalama mutlak hatayı ve geçmiş aralıkların çeyrekliklerinden üretilen tahmin aralığının kapsamasını gösterir. Eksik kayıt gününden önce veya veri sonuna kadar dönüşü gözlenmeyenler ayrı sayılır. Hata ve kapsama yalnızca dönüşü gözlenen tahminler için hesaplanır. Tahminde yapay davranış etiketleri kullanılmaz.

Öğrenen model, 120 güne kadar günlük dönüş olasılığını tahmin eder. Bir müşterinin dönüşü gözlenmediyse yalnızca takip edilebildiği günler eğitimde kullanılır. Eksik kayıt günü ve test sınırı takibi keser. Tarih ve aralık, müşterinin 120 gün içinde dönmesi koşuluyla hesaplanır. Dönme olasılığı ayrıca ölçülür.

```bash
OMP_NUM_THREADS=2 analytics/output/.venv/bin/python analytics/customer_return_model.py \
  --shop analytics/output/synthetic-customer-return/mahalle --test-from 2025-07-01
```

Rapor tarih hatasını, model ve medyan referansı için aynı gözlenmiş dönüşlerde karşılaştırır. 30, 60 ve 120 günlük olasılık hatası (Brier skoru) sadece ilgili gün için sonucu bilinen kayıtlarda ve iki sonuç da gözlenmişse hesaplanır. Daha düşük değer daha iyidir.

120 günlük takip için mevcut yapay geçmişi aynı tohumla yeni dizine üret:

```bash
python3 analytics/generate_shop_data.py \
  --output analytics/output/synthetic-customer-return-follow-up --seed 42 --extend-follow-up
OMP_NUM_THREADS=2 analytics/output/.venv/bin/python analytics/customer_return_model.py \
  --shop analytics/output/synthetic-customer-return-follow-up/mahalle \
  --test-from 2025-07-01 --test-to 2026-01-01
```

Takip 30 Nisan 2026 dahil sürer ve [Diyanet'in 2026 bayram takvimini](https://vakithesaplama.diyanet.gov.tr/dinigunler.php?yil=2026) kullanır. `--test-to` yalnızca tahminin yapıldığı ziyaretleri sınırlar. Sonraki günler sonucu gözlemek için kullanılır. 120 günlük karşılaştırmada modelin eşiği %50, medyanınki 120 gündür. Aynı ziyaretlerde doğru sınıflanan sonuçlar ve doğru saptanan dönüş yokluğu ayrı gösterilir.

Eksiksiz takip senaryosu için veri üretirken `--complete-records-from 2025-07-01` ekle ve ayrı bir çıktı dizini kullan. Bu seçenek yalnızca yapay kayıpları kaldırır. Kapalı günler yine kapalı kalır.

Rapor sık gelen müşterileri ayrıca gösterir. Eldeki son üç veya dört gözlenmiş aralığın medyanı en çok 21 günse müşteri sık gelen gruba girer. Bu aralıkların en uzunu ile en kısası arasındaki fark en çok 7 günse düzenli, daha fazlaysa değişken sayılır. Düzenli grup için ayrı tarih modeli, test başlamadan dönüşü tamamlanmış örneklerle ortalama mutlak hatayı azaltacak şekilde eğitilir. Bu model, günlük olasılık modeli ve medyan aynı gözlenen dönüşler üzerinde gün hatası ve ±4 gün içinde kalan tahmin oranıyla karşılaştırılır.

Yerel komuta `--customer-id` ve `--as-of` ekleyerek tek müşteri için tahmin alabilirsin. Medyan için müşterinin en az iki gözlenmiş ziyaret aralığı gerekir. Düzenli müşterilerde, işletmenin en az 40 eğitim dönüşü ve tarih aralığını hesaplamak için 40 ayrı değerlendirme dönüşü varsa AI tahmini tercih edilir. AI ile medyanın tarih tahminleri 7 günden fazla ayrışırsa medyan kullanılır. Veri azsa medyan devrede kalır. Yayınlanan sonuçlar [tahmin API’sinden](docs/decisions/0005-prediction-api.md) okunur. Mobil müşteri detayında son ziyaretten itibaren 30, 60 ve 120 günlük dönüş olasılıkları gösterilir. Raporlar ekranında üyenin erişebildiği geri dönüş adayları seçilen süreye göre sıralanır.

Yapay geçmişin etkisini ölçmek için aynı test komutunu `--synthetic-training` ile ve bu seçenek olmadan çalıştır. Yapay geçmişi test başlangıcından önceki kayıtlara uyarlamak için üreteçte `--fit-before` ile `--test-from` için aynı tarihi kullan. Yapay müşteriler ayrı okunur ve test kümesine girmez. Raporda tarih hatası ve ±4 gün isabeti aynı dönüşlerde karşılaştırılır.

### Gün içi ziyaret yoğunluğu

Saatli `visits.csv` ile ilk model İstanbul saatine göre sabah (12.00'den önce), öğleden sonra (12.00–17.00) ve akşam (17.00 ve sonrası) için beklenen ziyaret başlangıçlarını verir. Son sekiz haftaya bakar ve en az dört aynı hafta günü gözlemi kullanır. Eksik günleri eğitimden çıkarır, saatli kayıt toplamı günlük toplamla uyuşmazsa hata verir. Kusursuz geçmiş varsayımıyla yaklaşık dört haftadan sonra tahmin alınabilir.

```bash
python3 analytics/intraday_forecast.py \
  --shop analytics/output/shop-adaptation-example/mahalle --test-from 2025-07-01
python3 analytics/intraday_forecast.py \
  --shop analytics/output/shop-adaptation-example/mahalle --start 2025-12-24
```

`--start` verilmezse komut veri setinin son gününden sonraki günü tahmin eder. Geçmiş testi her dilimin ziyaret hatasını dört önceki aynı hafta gününün medyanıyla karşılaştırır.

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

`GET /api/businesses/{businessID}/forecasts/weekly?week_start=2026-12-14` aktif işletme sahibine kayıtlı tahmin aralığını ve varsa kapanış sonucunu döndürür. `week_start` İstanbul takvimine göre pazartesi olmalıdır ve `week_end` hariçtir. Gelir kuruş cinsindendir. `status` alanı `unavailable`, `pending_close` veya `finalized` olur. Tahmin yoksa `forecast`, hafta kapanmadıysa `actual` değeri `null` gelir. Diğer tahmin uçları `docs/decisions/0005-prediction-api.md` dosyasındadır.

Aktif işletme sahibi kapanış uyarılarını `GET /api/businesses/{businessID}/alerts` ile listeler. `?unseen=true` ile yalnızca görülmemiş uyarıları alır. `POST /api/businesses/{businessID}/alerts/{weekStart}/seen` ilk görülme zamanını üyelik bazında kaydeder.

Ortak modeller ilk ihtiyaçta 30 sanal işletmenin 1 Temmuz 2025 öncesi kayıtlarından otomatik eğitilir. İlk çalıştırmayı hızlandırmak için önceden `OMP_NUM_THREADS=2 analytics/output/.venv/bin/python analytics/hybrid_models.py` çalıştırabilirsin. Önbellek kullanıcıya özel `$XDG_CACHE_HOME/barbershop-forecasts` dizinindedir (varsayılan `~/.cache/barbershop-forecasts`). Eğitim veya önbellek kullanılamazsa yeterli geçmişi olan işletmeler kendi modelleriyle devam eder. Deneyi tekrarlamak için yeni bir çıktı diziniyle `OMP_NUM_THREADS=2 analytics/output/.venv/bin/python analytics/compare_synthetic_shops.py analytics/output/comparison` çalıştır.

Mobil API için tahminleri yayınlamak üzere migration'ları uyguladıktan sonra proje kökünde işletmenin kayıt başlangıcını ver:

```bash
OMP_NUM_THREADS=2 analytics/output/.venv/bin/python analytics/publish_predictions.py \
  --business-id 1 --history-from 2026-06-01
```

Komut bugünden başlayan 1 ve 30 günlük işletme tahminlerini, yarının gün içi yoğunluğunu ve güncel müşteri dönüş tahminlerini yayınlar. Gün içi hesap, ziyaretin kayıtlı `visited_at` saatini kullanır. Komut ayrıca yarının ziyaret, gelir ve yoğunluk tahminlerini `daily_activity_forecasts` tablosuna işletme ve aktif çalışan kapsamlarıyla yazar. Çalışan serisi yalnız o üyeliğin tamamlanmış ziyaretlerinden hesaplanır. Grafik geçmişi günlük yayın sırasında birikir ve geçmiş günlere sonradan tahmin yazılmaz. Yeterli geçmişi olmayan sonuçlar oluşturulmaz. Bilinen eksik günler için `--day-status` kullanılabilir. Kalıcı kurulum için aşağıdaki zamanlayıcıları kullan. Haftalık üretim ve kapanış ayrı komutlardır.

Mobildeki 1 ve 30 günlük işletme tahmininde gelir, son 28 tamamlanmış günün gelir paylarına göre çalışanlara dağıtılır. Bu dağıtım mevcut işletme tahminini kullanır. Çalışanlara atanmamış ziyaretlerin payı ayrı gösterilir.

Müşteri dönüş tahmini, yeterli veri varsa son ziyaretten itibaren 30, 60 ve 120 günlük olasılıkları da yayınlar. İşletme sahibi mobilde bu oranları müşteri profilinde ve Tahminler ekranındaki aday listesinde görebilir.

Yerel PostgreSQL çalışırken, yukarıdaki Python ortamıyla işletmenin kendi ziyaretlerinden 1, 7 ve 30 günlük tahmin alabilirsin. Komut bugünden başlayan dönemlerin ziyaret sayısı ve toplam geliri için nokta tahmini ve aralık döndürür. Gelir kuruş cinsindendir. İsteğe bağlı `--start` ile ileri bir tarih seçebilirsin.

```bash
analytics/output/.venv/bin/python analytics/live_shop_forecast.py \
  --business-id 1 --history-from 2026-06-01
```

`--history-from` için düzenli kayıtların başladığı günü seç. İstanbul saatine göre tamamlanmış günler kullanılır. İptaller hariç her ziyaret ayrı sayılır. Gelir ziyaret sırasında kaydedilen hizmet fiyatlarından hesaplanır. Hibrit tahmin ilk ziyaretten itibaren son 28 tamamlanmış gün içinde her hafta gününden en az iki geçerli gözlem ve en az bir ziyaret ister. En erken 14 günde tahmin alınabilir. Eksiksiz geçmişte işletmeye özel model 1 ve 7 günlük hedeflerde 96, 30 günlük hedefte 166 günde devreye girer. Sonraki 90 uygun eğitim örneğinde yerel ağırlık kademeli olarak %100’e çıkar. Yeterli geçmişi olan dönemleri seçmek için `--horizon 1 7` kullanabilirsin.

Kısa geçmiş deneyi, üç yapay işletme ve iki tohumda aynı hedef günleri kullandı. Günlük eşik 108'den 96'ya inerken ziyaret hatası %2,5, gelir hatası %7,8 arttı. Haftalık eşik 120'den 96'ya inerken ziyaret hatası %7,0, gelir hatası %10,8 azaldı. Kapsama ve aralık genişliği de aynı pencerelerde ölçüldü. Sonuçlar eksiksiz yapay geçmiş içindir.

Bilinen kapalı ve eksik günleri PostgreSQL tahminine, haftalık `generate` komutuna ve geçmiş testine `--day-status analytics/output/day-status.csv` ile verebilirsin. Dosyanın biçimi:

```csv
day,status
2026-06-07,closed
2026-06-08,missing
```

`closed` doğrulanmış sıfırdır. PostgreSQL geçmişinde bu tarihte kayıt varsa tahmin komutu durur. `missing` eksik veya güvenilmez kayıttır ve kısmi toplam olsa bile eğitim hedefinden çıkarılır. Dosyada işaretlenmeyen günlerde kaydedilmiş toplam kullanılır. Gelecekteki kapanışlar bu dosyadan tahmin edilmez. Aynı dosyayı `finalize --day-status ...` ile verdiğinde hedef haftada eksik gün varsa kapanış yapılmaz.

Gerçek işletme geçmişi olmadan aynı üretim yolunu yapay veride deneyebilirsin. CSV'deki `open`, `closed` ve `missing` durumları doğrudan kullanılır. Komut `--start` öncesindeki kayıtlarla yeniden eğitir. Tarih verilmezse tahmin CSV'nin son gününden sonraki gün başlar.

```bash
analytics/output/.venv/bin/python analytics/live_shop_forecast.py \
  --csv analytics/output/synthetic-demand/mahalle/daily.csv --start 2025-12-22
```

#### Canlı yöntemi geçmişte ölçme

```bash
analytics/output/.venv/bin/python analytics/backtest_shop_forecast.py \
  --csv analytics/output/synthetic-demand/sahil/daily.csv \
  --from 2025-09-01 --to 2025-12-29 --horizon 7
```

PostgreSQL için `--csv` yerine `--business-id 1 --history-from 2026-01-01` kullan ve test tarihlerini işletmenin geçmişine göre seç. `--to` hariçtir. `--horizon` verilmezse üç süre de ölçülür. İlk hedef tarihten önce modelin eğitimi için yeterli geçmiş bırak. Haftalık test pazartesi başlar ve pazar günü üretimini taklit eder. Diğer sürelerde hedefin ilk gününden önceki tamamlanmış kayıtlar kullanılır. Aynı süreye ait ölçüm pencereleri çakışmaz.

Çıktı model ve aynı hafta günü medyanı için ortalama mutlak hatayı, model aralığının kapsamasını ve ortalama genişliğini gösterir. Gelir için ayrıca modelin ziyaret tahmini ile önceki 28 günün ziyaret başına ortalama gelirinin çarpımı ölçülür. Gelir değerleri kuruş cinsindendir. Gerçekleşen sonucu eksik olan pencereler puanlanmaz. Geçmişte eksik gözlemler çıkarılır ve aynı hafta günü medyanı için daha eski kayıtlar kullanılır. PostgreSQL testi bugün kayıtlı toplamları kullanır. Geçmiş kayıtların sonradan düzeltilmeden önceki hâlini yeniden kurmaz.

`008_weekly_forecasts.sql`, İstanbul saatine göre pazartesi başlayan haftaların tahminini, kapanış sonucunu ve uyarısını PostgreSQL'de saklar. `generate` 7 günlük aralığı üretip kaydeder. `save` bilinen sınırları elle girmek için kullanılabilir.

```bash
analytics/output/.venv/bin/python analytics/weekly_forecasts.py --business-id 1 \
  --week-start 2026-12-14 generate --history-from 2026-06-01
python3 analytics/weekly_forecasts.py --business-id 1 --week-start 2026-12-14 \
  save --visits 23 38 --revenue-cents 950000 1450000
python3 analytics/weekly_forecasts.py --business-id 1 --week-start 2026-12-14 finalize
```

Tahmini hafta başlamadan kaydet. İlk aralık korunur. `finalize` komutunu hafta kapandıktan ve kayıtların tam olduğu doğrulandıktan sonra çalıştır. Komut iptal edilmemiş gelişleri ve ziyaret anındaki hizmet fiyatlarını toplar. Kapanış özeti her ölçümün tahmin aralığının altında, içinde veya üstünde olduğunu gösterir. Aralığın dışında kalan ölçümler aynı işlemde tek uyarıya yazılır. Gelir, önceki dört takvim haftasının ziyaret kayıtlarından hesaplanan en düşük ve en yüksek haftalık gelirle de karşılaştırılır. Kayıt bulunmayan haftaların kayıtlı geliri sıfır kabul edilir. Aynı haftayı tekrar kapatmak ikinci uyarı oluşturmaz.

`--week-start auto`, İstanbul saatine göre `generate` için bir sonraki pazartesiyi, `finalize` için son tamamlanmış haftanın pazartesisini seçer. Kaçırılmış eski haftaları kapatmak için tarihlerini açıkça gir.

#### Sunucuda kalıcı zamanlama

`deploy/systemd/` dosyaları her işletme için iki görev tanımlar. İstanbul saatine göre günlük yayın **00.15'te**, gelecek haftanın üretimi **pazar 22.00'de** çalışır. Sunucu kapalı kalırsa günlük görev açılışta yalnızca güncel sonucu üretir. Pazar görevi başka bir güne taşınmaz. Hafta kapanışını ziyaret kayıtlarının tamamlandığını doğruladıktan sonra `finalize` ile yap.

Sunucuda proje dizininden, Docker Compose veritabanına erişebilen kullanıcıyla çalıştır. PostgreSQL çalışıyor ve migration'lar uygulanmış olmalı. Python ortamı `analytics/output/.venv` içinde hazır olmalı. Örnekteki `1` değerini işletme kimliğinle, geçmiş başlangıcını da işletmenin düzenli kayıt tutmaya başladığı tarihle değiştir.

```bash
mkdir -p ~/.config/systemd/user ~/.config/barbershop
install -m 644 deploy/systemd/barbershop-forecast-* ~/.config/systemd/user/
cat > ~/.config/barbershop/forecast-1.env <<EOF
BARBERSHOP_PROJECT_DIR="$PWD"
BARBERSHOP_HISTORY_FROM=2026-06-01
EOF
systemctl --user daemon-reload
systemctl --user enable --now barbershop-forecast-daily@1.timer barbershop-forecast-weekly@1.timer
systemctl --user list-timers 'barbershop-forecast-*'
```

Kullanıcı oturum açmadan görevlerin çalışması için sunucu yöneticisi ilgili hesapta `loginctl enable-linger` ayarını etkinleştirmeli. Veritabanı ayarları proje kökündeki `.env` dosyasında kalır. Eksik gün dosyası kullanılıyorsa işletmenin ayarına `BARBERSHOP_DAY_STATUS_ARGS='--day-status "/mutlak/yol/day-status.csv"'` satırını ekle. Günlük görevi hemen denemek için `systemctl --user start barbershop-forecast-daily@1.service`, çıktısını görmek için `journalctl --user -u barbershop-forecast-daily@1.service` kullan.

Üretimde belirli bir işletmeyi doğrulamak için zamanlayıcıların son çalışma zamanlarını ve günlüklerini kontrol et. Uygulama veritabanında aynı işletme kimliğine ait `business_forecasts.generated_at`, `intraday_forecasts.generated_at`, `customer_return_forecasts.generated_at` ve `weekly_forecasts.created_at` değerlerini beklenen yayın zamanlarıyla karşılaştır. Aynı işletmenin tamamlanmış İstanbul günlerinde iptal edilmemiş ziyaretleri ve kaydedilmiş hizmet tutarları olmalı. Model için yeterli geçmiş yoksa ilgili tahmin eksik olabilir. Haftalık kayıt oluştuğunda `week_start` hedef pazartesiyi göstermeli.

17 Aralık 2026’da günlük yayın ve haftalık üretim komutları ayrı PostgreSQL veritabanında 170 günlük sentetik ziyaret geçmişiyle çalıştırıldı. Sırasıyla 2 işletme, 1 gün içi, 1 haftalık ve 48 müşteri tahmin kaydı doğrulandı. Gerçek işletmelerin sunucu günlükleri ve tahmin satırları üretim ortamında ayrıca doğrulanmayı bekliyor.

### Kayıtları yönetme

`009_service_chairs.sql` işletme içinde sabit koltuk atamasını tanımlar. Bir üyeliğin tek koltuğu, her koltuğun tek kamerası vardır. `012_service_session_assignment.sql` gelen kamera olayını alındığı anda üyeye bağlar. Üye kendi oturumunu onaylayınca ziyaret ve gelir kaydı bu üyeye yazılır. Geliştirme testinde önce `service_chairs` tablosuna aynı işletmenin aktif üyesi için bir kamera anahtarı ekleyin ve olayda `camera_key` olarak gönderin. Fiziksel kamera entegrasyonu ve atamaları mobilde yönetme ayrı adımlardır.

`PUT /api/businesses/{businessID}/visits/{visitID}/return-rating` yalnızca API üzerinden kullanılabilir. Mobil ziyaret kartındaki değerlendirme kaldırıldı ve alan ileride başka bir akışta değerlendirilecek. Uç, ziyareti kaydeden aktif üyenin sonraki 30 güne ilişkin isteğe bağlı görüşünü saklar. Örnek gövde `{"likelihood":"high"}`. Seçenekler `low`, `medium`, `high` ve `unsure`. Ziyaret başına son yanıt ve zamanı saklanır. Tahmin eğitiminde bu görüş ancak değerlendirme zamanından sonra girdi olabilir.

- `PATCH /api/businesses/{businessID}/visits/{visitID}` müşteri, tarih veya hizmet listesini düzeltir. `DELETE` ziyareti iptal eder. Sahip tüm işletme ziyaretlerini, çalışan kendi kayıtlarını değiştirebilir. İptaller aktif geçmişte görünmez.
- `GET /api/businesses/{businessID}/employees` aktif çalışanları listeler. Sahip `DELETE /api/businesses/{businessID}/employees/{membershipID}` ile çalışanın erişimini kapatır. Önceki ziyaret ve onaylar korunur.
- `PUT /api/businesses/{businessID}/customers/{customerID}` ad ve telefonu günceller. Sahip aynı adreste `DELETE` ile müşterinin adını anonimleştirir, telefon ve yüz vektörlerini temizler. Ziyaret ve tutarlar kalır.
- `DELETE /api/auth/me` mevcut parolayı alır. Kullanıcının sahip olduğu işletmelerden birinde aktif çalışan varsa `409` döner. Silme başarılıysa hesap ve üyelik erişimleri kapanır. İşletme kayıtları arşivde saklanır.

İlgili kararlar `docs/decisions/0002-record-lifecycle.md` dosyasında.

Kayıt yönetimi entegrasyon testi için proje kökünde `./scripts/test-backend.sh` çalıştır. Yerel `postman/RecordLifecycle.postman_collection.json` koleksiyonunu da test veritabanına bağlı API ile çalıştırabilirsin.


### E-posta ile parola sıfırlama

`.env` dosyasında `RESEND_API_KEY` ve Resend'de doğrulanmış alan adına ait `RESEND_FROM` değerini ayarla. Örnek gönderici `RESEND_FROM='Berber Takibi <hesap@ornek.com>'`. İki ayar da boşsa parola sıfırlama e-postası kapalıdır.

1. `POST /api/auth/password/reset/request` adresine `{"email":"..."}` gönder. Kuyruğa alınan istekler için `202` döner. Aktif kayıt varsa ve sınırlar uygunsa kod kayıtlı adrese gönderilir.
2. `POST /api/auth/password/reset` adresine `{"email":"...","code":"...","new_password":"..."}` gönder. Kod 15 dakika geçerlidir. Sıfırlama kodu tüketir ve eski tokenları geçersiz kılar.

Kod isteme IP başına dakikada 3, sıfırlamayı doğrulama IP başına dakikada 5 istekle sınırlıdır. Hesap başına en az 2 dakika beklenir ve bir saatlik pencerede en çok 3 gönderim denenir. Tüm uygulama UTC gününde en çok 30 gönderim dener. Hesap ve uygulama sınırları PostgreSQL'de tutulur. Yerel `postman/PasswordReset.postman_collection.json` için mevcut bir test hesabının e-postasını ve gelen kodu kullan.

### Demo test verisi

Yerel PostgreSQL ve Go API çalışırken uçtan uca test için örnek işletme, iki çalışan, müşteriler, geçmiş ziyaretler, AI oturumları ve tahminleri oluştur:

```bash
python3 scripts/seed_demo.py
```

İlk kurulumda gerekirse analiz ortamı kurulur ve ortak model eğitilir. Sunum günü komutu önceden çalıştır. Komut yeni işletmeyi doğruladıktan sonra aynı demo hesabındaki eski **Demo Berber (Test)** verilerini ve kamera atamalarını siler. Önceden açık olan mobil oturumda işletme listesini yenileyip yeni demoyu seç. Giriş bilgileri terminale yazdırılır.

Patron hesabında günlük gelir, 6 misafir dahil 78 müşteri, Ahmet Yılmaz’ın tercih notu ve üç farklı bekleyen oturum bulunur. Güçlü eşleşme, iki aday ve eşleşme yok senaryoları simülasyondur. Betik yüz kaydı oluşturmaz. Canlı kamera denemesi için kendi yayın adresini kamera atamalarından ekle.

30 günlük grafiğin geçmiş tahminleri ve son dört tamamlanmış hafta her hedefin öncesindeki 56 günlük verilerle yeniden hesaplanır. Uyarılar haftalık aralık dışına çıkıldığında oluşur. Yarının ve gelecek haftanın tahminleri standart yayın akışından gelir.

Demo işletmeyi ve demo hesaplarını temizlemek için aşağıdaki komutu kullan.

```bash
python3 scripts/seed_demo.py --clean
```

### Android test APK'sı

Geliştirme dalı `main`. Bu dalda `mobile/**` veya Android iş akışı değiştiğinde GitHub Actions imzalı `android-test-apk` test çıktısı üretir. Gerektiğinde **Actions → Android APK test release → Run workflow** ile elle de başlatabilirsin. **Actions → Artifacts** bölümündeki ZIP'i indirip içindeki APK'yı kur. `android-test-v*` etiketiyle başlatılan derleme ayrıca GitHub Releases'te ön sürüm yayınlar.

Bilgisayarında Go API'yi aynı daldan çalıştır ve telefonu aynı Wi-Fi ağına bağla. Uygulamadaki **Sunucu adresi** alanına bilgisayarının yerel IP adresini ve API portunu yaz. Örnek adres `http://192.168.1.42:8080`. Adresi girişte veya **Yönetim → Ayarlar** üzerinden güncelleyebilirsin.

APK yerel ağda HTTP bağlantısına izin veren, ayrı paket kimliğine sahip bir test sürümüdür. HTTPS adresleri de kabul edilir. Geliştirme imzalı eski APK’dan sabit imzaya geçerken uygulamayı bir kez kaldırıp yeniden kur. Sonraki APK'ları aynı anahtarla ve artan Android sürüm koduyla mevcut kurulumun üzerine yükleyebilirsin. Android her kurulum için onay ister.

#### İmzalama anahtarını bir kez kurma

Fedora'da Java ve GitHub CLI eksikse `sudo dnf install java-21-openjdk-devel gh` çalıştır. Ardından repo kökünde:

```bash
./scripts/setup-android-signing.sh
```

Betiğin ilk çalıştırması GitHub oturumunu açabilir. Depo sahibi hesabıyla devam et. Şifreli anahtar `~/.berber-signing/berber-test.p12` konumunda tutulur.

Windows'ta Java 21 ve GitHub CLI kurulu olmalı. Repo kökünde PowerShell'i açıp betiği çalıştır. GitHub oturumu yoksa betik tarayıcıda giriş başlatır. Depo sahibi hesabıyla devam et.

```powershell
powershell -NoProfile -ExecutionPolicy RemoteSigned -File .\scripts\setup-android-signing.ps1
```

Betik `%USERPROFILE%\.berber-signing\berber-test.p12` dosyasını oluşturur veya aynı dosyayı tekrar kullanır. İlk çalıştırmada Java anahtar parolasını belirlemeni ister. Betik daha sonra parolayı gizli alır, anahtarı doğrular ve GitHub Actions ayarlarını günceller. GitHub'da başka bir sertifika parmak izi varsa durur. Eski anahtarın yerine yeni bir anahtar oluşturmaz.

Parolayı parola yöneticisine, şifreli PKCS12 dosyasının yedeğini ayrı bir güvenli konuma kaydet. Gelecekteki güncellemeler aynı anahtara bağlıdır. Anahtar dosyasını ve parolayı sohbet, depo dosyası veya yayın eki olarak paylaşma.

APK derleme işi imza sırlarını almaz. Ayrı imzalama işi APK'yı imzalar, imzasını doğrular ve sertifika özetini `ANDROID_SIGNER_SHA256` ile karşılaştırır. Özet farklıysa yayın durur.
