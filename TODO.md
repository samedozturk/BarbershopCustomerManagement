# BarbershopCustomerManagement — Geliştirme TODO

Bu dosya, projeyi devralacak bir yapay zeka ajanı için uygulama rehberidir. Bir maddeyi bitirmeden sonraki maddeye geçme; her değişiklikten sonra ilgili testleri çalıştır ve davranış değiştiyse dokümanı güncelle.

> **Güncel durum (16 Aralık 2026):** Güncel kod ve TODO geçmişi `main` dalına taşındı. Otomatik kontroller ve örnek verili ekran önizlemeleri tamamlandı. Gerçek Android ve iOS kontrolleri için [mobil doğrulama listesi](docs/mobile-verification.md) açık. Eski bölümler referans olarak kalır.

## Güncel kalan işler

### A. Tek doğru branch ve birleştirme

- [x] Kanonik dal `main`. CI bu dalda imzalı test çıktısı, `android-test-v*` etiketinde ayrıca ön sürüm üretir.
- [x] Kod ve güncel `TODO.md` commit’leri geçmiş korunarak birleştirildi.
- [x] Eski dalların son commit’leri `archive/*-before-consolidation` etiketleriyle korundu.
- [x] Uygulama kodu `main`’e fast-forward ile alındı. Derleme ayarı ve belgeler yeni dalı gösteriyor.

### B. Backend ve analytics doğrulaması

- [x] `012_service_session_assignment.sql` ve `013_customer_creator.sql` dahil tüm migration’lar ayrı PostgreSQL/pgvector test veritabanına sırayla uygulandı.
- [x] `BARBERSHOP_TEST_DATABASE_URL` ile tüm backend testleri çalıştı.
- [x] Yeni entegrasyon testleri geçti:
  - `cmd/api/customer_profiles_test.go`: müşteri `POST/GET`, segmentler, `segment-counts`, `return-candidates`, rol/tenant kapsamı.
  - `cmd/api/weekly_forecast_api_test.go`: alert listeleme, `unseen` filtresi, `seen` idempotentliği.
  - `cmd/api/statistics_test.go`: çalışan bazlı `employees` kırılımı.
- [x] Analytics’in 43 testi ve backend’de haftalık finalize receipt testi geçti.

### C. Mobil doğrulama ve kalan küçük işler

- [x] `npm test`, Expo Doctor ve Android/iOS Expo paketlemeleri geçti.
- [ ] `docs/mobile-verification.md` tablosundaki tüm **“Bekliyor”** satırlarını gerçek Android cihaz ve iOS simülatör/cihazda çalıştırıp doldur. Özellikle tarih/saat seçici, koyu/açık tema, küçük ekran, büyük yazı, Android geri tuşu, iOS geri jesti, kaydedilmemiş form uyarısı, uçak modu/bağlantı kopması, müşteri filtreleri, dönüş olasılıkları ve uyarı zili akışlarını kontrol et.
- [ ] Manuel testte bulunan hataları düzelt; mümkünse ilgili saf yardımcı için `mobile/src/api.test.mjs` dosyasına küçük test ekle.
- [x] Mobil API belgesi uygulama içi uyarılar ve sonraki aşamadaki cihaz push kaydı için güncellendi.
- [x] README müşteri, segment, dönüş adayı ve uyarı uçlarını kapsıyor.
- [x] `PUT /visits/{visitID}/return-rating` yalnızca API’de bırakıldı. Karar README ve mobil API belgesinde yer alıyor.
- [x] Mobil doğrulama belgesine örnek verili ekran görüntüleri eklendi.
- [ ] Gerçek cihaz testleri bitince `docs/mobile-verification.md` tablosunu cihaz sonuçlarıyla güncelle.

### D. Doğrulanan geliştirmeler

Aşağıdakiler ilgili branch’te uygulanmış görünüyor; yeniden yazma, sadece doğrula ve gerekirse küçük düzeltme yap:

- [x] Müşteri `POST /customers`, `GET /customers/{id}`, `segment-counts`, `return-candidates` uçları ve mobil bağlantıları.
- [x] Müşteri segmentasyonu (`insufficient`, `frequent`, `regular`, `at_risk`, `lost`), `last_visit_at`, `days_since_last_visit`, segment filtresi.
- [x] `visit-statistics` yanıtında çalışan bazlı `employees` kırılımı.
- [x] İşletme tahmininde son 28 günün gelir payına göre `employee_revenue` dağıtımı ve mobil gösterimi.
- [x] Müşteri dönüş olasılıkları (`30/60/120`) ve geri dönüş adayları listesi.
- [x] Haftalık uyarı listeleme, `unseen_count`, `seen` işaretleme ve finalize sırasında sahip receipt kaydı.
- [x] Mobilde 5 alt sekme + Yeni ziyaret FAB, React Navigation, native tarih/saat seçici, tema token’ları, ikon/splash, grafikler, uyarı ekranı, pull-to-refresh, form taslak koruması ve bağlantı kopması akışı.
- [x] Yeni Go/analytics/mobil testleri ve doküman güncellemeleri büyük ölçüde eklenmiş.

### E. Bilinçli kapsam dışı (sonraki faz)

- Kamera/gerçek zamanlı görüntü işleme, yüz embedding kaydı/izni ve koltuk-kamera yönetim arayüzü.
- Token yenileme.
- React web arayüzü ve `join_requests` akışı.

### F. Yeni mobil ve push geliştirmeleri (uygulanacaklar)

> **Tasarım koruma kuralı (tüm F maddeleri için geçerli):** Mevcut mobil tasarımı, tema token’larını, renk paletini, navigasyonu, kart/buton/başlık bileşenlerini, blur/animasyon ve yerleşim düzenini değiştirme. Yeni tasarım kararı veya yeni stil sistemi kurma. Yeni ekran ve geri bildirimler mevcut `Screen`, `Box`, `Banner`, `Button`, `Field`, `Title`, `ScreenHeader`, `Section`, `Stack`, `useAction`, `useDraftGuard`, `theme.js` bileşen ve kalıplarıyla aynı görünümde olacak. Sadece istenen davranışı değiştir; mevcut ekranların geri kalan görünümüne dokunma.

#### F.1 Haftalık uyarılar için push bildirimleri

Mevcut uygulama içi uyarılar (`weekly_forecast_alerts` + `GET /alerts` + `POST /alerts/{weekStart}/seen`) çalışıyor; bunlara gerçek cihaz push bildirimi ekle.

- **Migration** (mevcut en yüksek numaradan sonra, örn. `014_push_notifications.sql`):
  - `push_tokens`: `id`, `user_id` (users FK, ON DELETE CASCADE), `token` (unique, boş olamaz), `platform` (`ios`/`android`), `created_at`, `updated_at`.
  - `push_outbox`: `id`, `business_id`, `week_start`, `membership_id`, `token`, `status` (`pending`/`sent`/`failed`), `attempts`, `next_attempt_at`, `created_at`, `sent_at`, `last_error`. Aynı uyarı + üyelik + token için tekrar kaydı engelleyen unique kısıt.
  - İşletme/kullanıcı silme zincirine uygun FK’ler; işletme silinince ilgili kayıtlar temizlenir.
- **Yeni backend paketi** `backend/internal/notifications` (veya mevcut yapıya en yakın küçük paket):
  - `POST /api/push-tokens`: Bearer zorunlu; gövde `{ "token": "ExponentPushToken[...]", "platform": "ios" }`; token’ı doğrula, kullanıcıya upsert et (aynı token başka kullanıcıya geçtiyse yeni kullanıcıya bağla), `204` dön. Token’ı loglama.
  - `DELETE /api/push-tokens`: Bearer zorunlu; gövde `{ "token": "..." }`; yalnızca giriş yapan kullanıcının token’ını sil, `204`.
  - `main.go` route kaydı ve `swagger/openapi.yaml` güncellemesi.
  - `run()` içinde uygulama başlarken iptal edilebilir arka plan push worker’ı başlat (`context` ile kapanır):
    - `push_outbox` içinden `pending` / zamanı gelmiş `failed` kayıtları güvenli şekilde (`FOR UPDATE SKIP LOCKED` benzeri) alsın.
    - Expo Push API’sine (`https://exp.host/--/api/v2/push/send`) HTTP POST ile gönderim yapsın. Başlık/gövde Türkçe ve kısa; `data` içinde `business_id` ve `week_start` olsun. `EXPO_ACCESS_TOKEN` varsa `Authorization: Bearer ...` ekle; yoksa da çalışsın.
    - Başarısız gönderimi sınırlı deneme + gecikmeli tekrar ile `failed` yap; `DeviceNotRegistered` gibi kalıcı token hatalarında ilgili `push_tokens` kaydını temizle.
    - Token ve kişisel veriyi loglama; HTTP göndericisi test için enjekte edilebilir olsun.
- **`analytics/finalize_weekly_forecast.sql`:** Yeni uyarı oluşup aktif sahip receipt’leri yazıldığında, o sahiplerin kayıtlı `push_tokens` satırları için `push_outbox` kaydı ekle. Uyarı yoksa veya token yoksa kayıt yazma; hafta tekrar kapatılırsa duplicate oluşturma. SQL testlerini güncelle.
- **`.env.example` ve README:** `EXPO_ACCESS_TOKEN` (isteğe bağlı) ve Expo push kurulumu; runner’ın Expo Push API’sine erişebilmesi gerektiğini belirt.
- **Mobil:**
  - `expo-notifications` paketini Expo SDK 58 uyumlu şekilde ekle (`npx expo install`) ve `app.json` plugin’ine ekle. Android için `alerts` notification channel’ı oluştur (`importance: high`), izin akışını yönet.
  - `EXPO_PUBLIC_EAS_PROJECT_ID` (veya `app.config.js` içindeki EAS proje kimliği) tanımlıysa `getExpoPushTokenAsync` ile token al; tanımlı değilse uygulamayı bozmadan push kaydını devre dışı bırak ve kullanıcıya hata göstermeyen sessiz bir geri dönüş uygula. Gerçek push’ın development build/APK gerektirdiğini README’ye yaz.
  - Giriş yapılıp en az bir işletmede `owner` rolü varken izin isteyip token’ı `POST /push-tokens` ile kaydet. Token’ı SecureStore’da saklayıp uygulama tekrar açılışında gereksiz yeniden kaydı engelle. Çıkışta mümkünse `DELETE /push-tokens` çağır; başarısız olursa token’ın yeni girişte upsert ile doğru kullanıcıya bağlanmasına güven.
  - Uygulama ön plandayken bildirimi göster (`setNotificationHandler`); bildirime dokununca ilgili işletmenin **Haftalık uyarılar** ekranını aç. Soğuk açılışta gelen bildirimi de işleyip işletme yüklendikten sonra uyarılar ekranına yönlendir.
  - Mevcut görsel dili değiştirme; push akışı için yeni tasarım ekranı ekleme. İzin reddedilirse uygulama normal çalışmaya devam etsin.
- **Doküman ve test:** `docs/mobile-api.md`, `README.md`, `swagger/openapi.yaml`, yerel `postman/` ve gerekirse yeni `docs/decisions/` kaydı güncellenir. Go testleri: token kaydetme/silme yetkisi ve kullanıcı izolasyonu; worker’ın başarılı gönderim, retry ve geçersiz token temizliği (sahte HTTP sunucusuyla); finalize SQL’in outbox kaydı. Token değerlerinin loglanmadığını doğrula.

#### F.2 Aynı telefon numarasıyla birden fazla müşteri engellensin

- Telefonu işletme içinde **aktif müşteriler** için tekil yap. Silinmiş müşteri profilleri kısıtı etkilememeli; telefonu boş olan birden fazla müşteri eklenebilmeli.
- Yeni migration (örn. `015_unique_customer_phone.sql`):
  - Telefonu normalize eden kalıcı bir çözüm ekle (örn. rakam dışı karakterleri atıp son 10 haneyi alan generated kolon veya immutable ifade; tercihen `phone_normalized`).
  - `(business_id, phone_normalized)` için `WHERE phone_normalized IS NOT NULL AND deleted_at IS NULL` koşullu unique index oluştur.
  - Mevcut veride aynı işletmede normalize telefonu aynı olan aktif müşteriler varsa migration’ı sessizce veri silerek geçme; önce bu kayıtları raporla ve kullanıcı/operatör kararı olmadan birleştirme yapma. Test veritabanında çakışma varsa temiz test verisi kullan.
- Backend yazma yollarının tamamında aynı normalizasyonu uygula:
  - `POST /customers`
  - `PUT /customers/{customerID}`
  - `POST /visits` ve oturum onayındaki `new_customer`
- Unique ihlalini (`pgconn.PgError` kodu `23505`) `409` ve anlaşılır mesajla döndür: örn. `"Bu telefon numarası bu işletmede zaten kayıtlı"`. Başka işletmede aynı telefon serbest kalmalı.
- Boş/whitespace telefon `NULL` olarak saklanmaya devam etsin; `null` telefonlar için unique kısıt devreye girmemeli.
- Mobilde 409 durumunu mevcut `ActionFeedback`/hata gösterimiyle kullanıcıya göster; formu kapatma veya veri kaybetme. Mevcut telefon giriş maskesini bozma.
- Testler: aynı işletmede create duplicate `409`, update duplicate `409`, farklı işletmede aynı telefon `201/204`, telefonu boş iki müşteri başarılı, `new_customer` ile duplicate `409`, silinmiş müşterinin telefonu engel oluşturmuyor.

#### F.3 Müşteri kartlarında telefon formatı

- `mobile/src/api.js` içine saf `formatPhone(value)` yardımcısı ekle:
  - Rakam dışı karakterleri temizle; `90` veya baştaki `0` önekini kaldır; 10 haneyi `555 555 55 55` biçiminde göster.
  - Beklenmeyen/eksik/legacy değerleri kaybetmeden makul göster; `null`/boş için boş döndür.
  - Saf fonksiyon testlerini `mobile/src/api.test.mjs` içine ekle (`5555555555`, `05555555555`, `+905555555555`, boş/null).
- `formatPhone` kullanımı:
  - Müşteriler sekmesindeki müşteri listesi/kartlarında telefon.
  - Müşteri detay ekranındaki profil telefonu.
  - Yeni ziyaret formunda seçili müşteri kartındaki telefon (kartta adın yanında/altında telefon görünmeli).
  - Müşteri seçim aramasındaki telefon gösterimi.
- Veritabanındaki telefon değerini sadece gösterme amacıyla değiştirme; düzenleme formundaki mevcut `PhoneField` davranışını koru. Tasarımı değiştirme; sadece telefon metnini formatla.

#### F.4 “Müşteri eklendi” bildirimi kalıcı olmasın

- Şu an `CustomerForm` başarılı eklemeden sonra `done('Müşteri eklendi.')` diyor; `Workspace.complete` bunu route parametresine `notice` olarak koyuyor ve `Customers` ekranında `<Banner message={message} />` kalıcı duruyor.
- Bunu geçici bir bildirim yap: mevcut `Banner` görsel diliyle uyumlu, ekranın küçük bir bildirim alanında görünüp birkaç saniye sonra otomatik kaybolan (veya kullanıcı işlem yapınca temizlenen) bir `TransientNotice`/mevcut `ConfirmationNotice` benzeri bileşen kullan. Yeni renk/kart/tasarım kararı ekleme.
- Eski `notice` sayfa yeniden açıldığında tekrar görünmemeli; navigasyon parametresindeki notice tüketildikten sonra temizlenmeli veya revision/key ile bir kez gösterilmeli.
- Aynı mekanizmayı müşteri ekleme hatalarında da kullanılabilir hale getir; en azından başarı mesajı kalıcı olmamalı. Hata mesajları kullanıcı düzeltene kadar formda kalabilir; hata da gösterilecekse aynı geçici bildirim alanı kullanılabilir.
- Mevcut ziyaret/oturum başarı bildirimlerini bozma; sadece müşteri ekleme akışındaki yapışkan etiketi düzelt.

#### F.5 Müşteri detayında “Listeyi yenile” butonunu kaldır

- `mobile/src/visits.js` içindeki `PaginatedVisitList`, `header` yokken `<Button title="Listeyi yenile">` gösteriyor; müşteri detayındaki ziyaret geçmişinde bu buton çıkıyor.
- Müşteri detayındaki ziyaret geçmişinden bu butonu kaldır. Liste yalnızca API’den gelen kayıtları göstersin; kayıt yoksa mevcut `Henüz ziyaret kaydı yok.` boş durumu kalsın.
- Ziyaret ekleme/düzenleme/iptal sonrası listenin güncellenmesi mevcut `refreshWorkspace` / navigasyon dönüşü / `removed()` akışıyla devam etsin; ekstra manuel yenile butonu ekleme. Tasarımı değiştirme.

#### F.6 Müşteri düzenlemeyi ayrı ekrana taşı

- Şu an `CustomerDetail` içinde `editing` state’i açılıp ad/telefon alanları aynı ekranın içinde açılıyor; ziyaret geçmişi ve diğer içerikler kayıyor.
- Müşteri detayında “Profil bilgilerini düzenle” butonu yeni bir stack ekranı açsın (`customer-edit` veya mevcut adlandırmaya uygun rota). Ayrı ekran:
  - Müşteriyi `GET /customers/{customerID}` ile güncel veriden yüklesin veya güncel `customer` bilgisini parametre olarak alıp kayıt sonrası yenilesin.
  - Ad ve telefon alanlarını mevcut `Field`/`PhoneField`, doğrulama ve taslak koruma (`useDraftGuard`) ile göstersin.
  - Kaydet’te `PUT /customers/{customerID}` çağırsın; başarıda müşteri detayına geri dönsün ve geçici başarı bildirimi göstersin; 409/400/ağ hatasında mevcut hata akışını korusun.
  - Kaydedilmemiş değişiklikte geri çıkış onayı mevcut `useDraftGuard` davranışıyla çalışsın.
- `CustomerDetail` üzerindeki inline düzenleme state’ini, inputları ve kaydet butonunu kaldır; detayda yalnızca bilgiler, aksiyonlar, tahmin, ziyaret geçmişi ve silme kalsın.
- `mobile/src/workspace.js` `detailRoutes` ve route switch’ine yeni ekranı ekle; mevcut stack/animasyon/tasarım düzenine bağlı kal. Düzenleme sonrası detay ve müşteri listesi güncel veriyi göstersin.

#### F.7 Test ve dokümantasyon

- Backend testlerini yeni unique telefon kuralı ve push token/worker için genişlet.
- `mobile/src/api.test.mjs`: `formatPhone` ve varsa ilgili saf yardımcı testleri.
- `swagger/openapi.yaml`, `docs/mobile-api.md`, `README.md` ve yerel `postman/` koleksiyonunu yeni uçlar/409 davranışı/push kurulumu ile güncelle.
- `docs/mobile-verification.md` veya yeni kontrol dosyasına push bildirimi ve düzenlenen akışları ekle.
- Proje kökünde kullanıcının uygulama sonrası kontrol edeceği `KONTROL-EDILECEKLER.md` dosyası vardır; uygulama sonrası bu listeyi güncelle. Bu dosyayı Git’e ekleme/commit etme.

## Dal geçmişi ve arşiv

Güncel çalışma `main` dalında. Önceki dal uçları GitHub’da şu etiketlerle korunur:

- `archive/main-before-consolidation`
- `archive/android-test-build-before-consolidation`
- `archive/android-test-release-before-consolidation`
- `archive/android-test-build-20261215-before-consolidation`

Arşive bakmak için `git fetch --tags` ve `git show <arşiv-etiketi>` kullan. Bir arşivden yeniden dal oluşturmak gerekirse `git branch <yeni-dal> <arşiv-etiketi>` komutu o dalın son commit’ini geri getirir.

## 0. Sabit kararlar ve sınırlar

- **Ürün hedefi:** Küçük berber işletmeleri için çok işletmeli müşteri, ziyaret, gelir takibi ve tahmin sistemi. Ana istemci **mobil uygulamadır**.
- **Kapsam dışı:** React web arayüzü yapılmayacak. `join_requests` akışı eklenmeyecek; mevcut davet akışı kullanılmaya devam edecek. Kamera/donanım entegrasyonu bu turda yapılmayacak.
- **Mobil görsel yön:** Mevcut mobil tasarım korunacak; tema token’ları, renk paleti, navigasyon, kart/buton/başlık bileşenleri, blur/animasyon ve yerleşim düzeni değiştirilmeyecek. Yeni işlerde bu tasarıma bağlı kalınacak; yeni tasarım kararı eklenmeyecek.
- **Mobil teknoloji:** Mevcut Expo/React Native yapısı korunacak; kendi küçük bileşenlerimiz kullanılacak. Yalnızca gerekli küçük paketler eklenecek; UI kit/NativeWind gibi ağır çözümlerden kaçınılacak.
- **Navigasyon:** 5 alt sekme: **Özet, Ziyaretler, Müşteriler, Raporlar, Yönetim** + belirgin **Yeni ziyaret FAB**. Detay ve form ekranları stack üzerinde açılacak.
- **Hedef platform:** Android ve iOS eşit öncelikli. Uygulama adı **“Berber Yönetimi”** olarak kalacak.
- **Grafik hedefi:** “Modellerimizi sunabildiğimiz kadar” yeterli. Amaç gösterişli dashboard değil; gelir, çalışan, müşteri ve tahmin modellerini anlaşılır grafiklerle göstermek.
- **Mimari kurallar:** `AGENTS.md` geçerli. Backend modüler monolit kalacak; iş mantığı özellik paketlerinde olacak; tüm işletme verisi `business_id` ile kapsamlanacak; yeni şemalar sıralı migration ile eklenecek; `log/slog` kullanılacak; hassas veri loglanmayacak. Yeni uçlar `backend/internal/swagger/openapi.yaml` dosyasına ve yerel `postman/` koleksiyonuna eklenecek. `reports/` ve `postman/` Git’e eklenmeyecek.
- **Test komutları:**
  - Backend: `cd backend && go test ./...` (veritabanı gerektiren testler `BARBERSHOP_TEST_DATABASE_URL` yoksa skip olur; migration uygulanmış ayrı test veritabanıyla da çalıştır).
  - Analytics: `analytics/output/.venv/bin/python -m unittest discover -s analytics -p 'test_*.py'`.
  - Mobil: `cd mobile && npx expo-doctor` ve mümkünse `npx expo export`; manuel Android/iOS kontrol listesi aşağıda.

---

## 1. Backend API ve veri sözleşmeleri

Mobilin eksiksiz çalışması için önce API sözleşmelerini tamamla. Mevcut uçları kırma; mümkünse yeni alanları geriye uyumlu ekle.

### 1.1 Bağımsız müşteri oluşturma ve profil okuma

Mevcut `GET /customers` arama, `PUT/DELETE /customers/{customerID}` var; tekil profil okuma ve doğrudan müşteri oluşturma yok.

- `POST /api/businesses/{businessID}/customers`
  - Gövde: `{ "name": "Ali", "phone": "05..." }`; `phone` isteğe bağlı, boş/null olabilir.
  - Aktif işletme üyesi olmalı. `name` trim edilip boş olamaz; `phone` trim edilip boşsa `NULL` yapılmalı. Telefonda zorunlu benzersizlik kuralı yok (mevcut şema da bunu zorlamıyor).
  - Başarı: `201`, gövde mevcut `customer` şekliyle aynı: `{ "customer_id", "name", "phone", "created_at" }`.
- `GET /api/businesses/{businessID}/customers/{customerID}`
  - Aktif üye olmalı; müşteri aynı işletmede ve `deleted_at IS NULL` olmalı.
  - Başarı: `200`, `{ "customer_id", "name", "phone", "created_at" }`.
  - Bulunamayan, silinmiş veya başka işletmeye ait müşteri: `404`.
- Uygulama yeri: `backend/internal/customers/` içinde mevcut `requestIDs`, `decodeJSON`, `writeError`, `writeJSON` yardımcılarını kullanarak yeni handler metotları; `backend/cmd/api/main.go` içine route ekle.
- Yanıtlar için `internal/customers` içindeki `customer` struct’ını kullan; yeni bir DTO ailesi kurma.
- Testler: yetkisiz/üye olmayan kullanıcı, başka işletmenin müşterisine erişim (`404`), silinmiş müşteri (`404`), boş isim (`400`), telefonun boş→null dönüşümü.
- Mobil tarafta müşteri oluşturma ve detay ekranı bu uçları kullanacak. Müşteri detayı artık arama sonucundan taşınan veriye bağımlı olmayacak.

### 1.2 Çalışan bazlı gelir analizi

Mevcut `GET /api/businesses/{businessID}/visit-statistics` yanıtına `employees` dizisi ekle. Bu, mobil Raporlar ekranındaki çalışan grafiğini besleyecek.

- `backend/internal/visits/statistics.sql` içinde ziyaretleri `v.employee_membership_id` ile gruplayan bir CTE ekle.
- Dönem: mevcut `from`/`to` (İstanbul günü, başlangıç dahil bitiş hariç). İptal edilmiş ziyaretler ve silinmiş müşteri profilleri harcama dışında kalır; mevcut istatistik kurallarıyla aynı davran.
- `employees` öğesi şekli:
  ```json
  {
    "membership_id": 12,
    "email": "calisan@example.com",
    "visit_count": 8,
    "total_amount": "1200.00",
    "average_amount": "150.00"
  }
  ```
  - `membership_id` ve `email` nullable olabilir: `employee_membership_id` boş olan eski/manüel kayıtlar tek bir “Atanmamış” grubunda toplanır (`membership_id: null`, `email: null`). Bu grubu kaybetme; tüm gelir toplamı korunmalı.
  - Kapatılmış çalışanın geçmiş ziyaretleri kaybolmamalı; `removed_at` filtresi çalışan kırılımını düşürmemeli. `users.deleted_at` doluysa e-posta `null` dönebilir.
  - Sıralama: `total_amount` azalan, eşitlikte `membership_id` artan/null sona.
  - Yeni alanlar mevcut sayısal biçimle uyumlu olsun: para alanları mevcut istatistikte olduğu gibi ondalıklı metin, sayılar JSON number.
- Mobilde aynı yanıt üzerinden çalışan payı yüzdesi hesaplanabilir; backend’den ayrıca yüzde alanı ekleme.
- Swagger şemasını ve `docs/mobile-api.md` açıklamasını güncelle.
- Test: iki çalışan + bir atanmamış kayıt, iptal edilen ziyaret, başka işletme verisi sızmaması.

### 1.3 Çalışan bazlı gelir tahmini

Ürün hedefi çalışan bazlı tahmini gelir de göstermek. Karmaşık ikinci bir zaman serisi modeli kurma; mevcut işletme tahminini açık ve dürüst bir pay dağıtımıyla çalışanlara böl.

- `analytics/prediction_snapshot.sql` çıktısına ziyaretin `employee_membership_id` bilgisini ekle (gerekliyse `left join business_memberships` + `users` ile e-posta da alınabilir).
- `analytics/publish_predictions.py` içindeki `publication()` fonksiyonunda:
  - Her çalışan için son 28 günün iptal edilmemiş gelir toplamını hesapla.
  - İşletme gelir tahmini üretilen her `(start_date, days)` sonucuna `employee_revenue` dizisi ekle:
    ```json
    {
      "membership_id": 12,
      "email": "calisan@example.com",
      "share": 0.42,
      "revenue_cents": { "point": 42000, "low": 35000, "high": 50000 }
    }
    ```
  - `share`, son 28 gün gelirinde çalışanın payıdır (toplam gelir 0 ise boş dizi). İşletme `revenue_cents` nokta/alt/üst değerleri payla çarpılıp tam sayı kuruşa yuvarlanır. Paylar toplamı 1’e yakın olmalı; yuvarlama farkını son çalışana ekleyerek işletme toplamıyla tutarlılığı koru.
  - Bu bir bağımsız çalışan modeli değil, pay bazlı dağıtımdır. README ve `docs/decisions/0005-prediction-api.md` içinde bunu açıkça yaz; mobilde “son 28 gün payına göre” etiketi göster.
  - Geçmiş 28 günde geliri olmayan çalışanı listeye ekleme.
- Go `prediction.Business` ham JSON döndürdüğü için ek alan otomatik akar; swagger `forecasts/business` yanıt şemasına `employee_revenue` alanını ekle.
- Test: `analytics/test_publish_predictions.py` içinde pay toplamı, yuvarlama, sıfır gelir ve tarih filtresi (son 28 gün) testleri ekle.

### 1.4 Müşteri segmentasyonu

Müşteri listesi ve detayında segment görünmeli. Yeni bir ML servisi ekleme; kuralları tek yerde belirle ve SQL’de uygula. Kurallar açık ve dokümante edilmiş olmalı.

- Segment anahtarları: `insufficient`, `frequent`, `regular`, `at_risk`, `lost`.
- Önerilen kurallar (İstanbul gününe göre, iptal edilmemiş ziyaretler; aynı günün çoklu ziyareti tek gün sayılır):
  - `insufficient`: 2’den az ziyaret günü.
  - `lost`: son ziyaret üzerinden 60 gün veya daha fazla geçmiş.
  - `at_risk`: `lost` değil ve son ziyaret üzerinden geçen gün, son en fazla 4 ziyaret aralığının medyanının 1,5 katından fazla (veya son ziyaret >= 30 gün önce ve beklenen aralık geçmiş).
  - `frequent`: son en fazla 4 aralığın medyanı <= 21 gün ve en az 3 ziyaret günü.
  - `regular`: kalan diğerleri.
- Bu kuralları tek bir yerde (tercihen SQL yardımcı CTE’si) tanımla; müşteri arama, detay ve segment filtresi aynı sonucu versin.
- `GET /api/businesses/{businessID}/customers` yanıtındaki her müşteriye ekle:
  - `segment`: yukarıdaki anahtarlardan biri
  - `last_visit_at`: ISO zaman damgası veya `null`
  - `days_since_last_visit`: tam sayı veya `null`
- Arama uçlarına `segment` query parametresi ekle; geçersiz segment `400`, boş/verilmemiş tüm segmentler. Pagination toplamı filtreye göre hesaplanmalı.
- `GET /api/businesses/{businessID}/customers/{customerID}` yanıtına da aynı üç alanı ekle (1.1’deki yeni uç).
- Testler: segment sınırları (60 gün, medyan 21), silinmiş müşteri listelenmemeli, segment filtresi + pagination, tenant izolasyonu.

### 1.5 Müşteri geri dönüş olasılığı ve aday listesi

Model zaten günlük dönüş olasılığı hesaplıyor; fakat yayınlanan API sonucunda olasılık yok. Bunu tamamla.

- `analytics/customer_return_model.py`:
  - `estimate_customer` çıktısına `probabilities` alanı ekle: `null` ya da `{ "30": 0.42, "60": 0.63, "120": 0.80 }` (0–1 arası, artan olmalı). Model/distribution yoksa veya `insufficient_history`/`missing_records` ise `null`.
  - Olasılık modelini eğitmek için yeni bir yardımcı yaz: `as_of` gününden önceki gözlemlerden `training_labels` + `daily_features` ile `HistGradientBoostingClassifier` eğit; `as_of` itibarıyla her müşterinin en son ziyaret satırı için `predict_distribution` ile 30/60/120 gün olasılıkları hesapla. Gelecekteki günleri eğitim etiketine sokma.
  - Veri azsa veya tek sınıf varsa modeli atla, olasılıkları `null` bırak; akışı bozma.
- `analytics/publish_predictions.py`: yayın sırasında bu modeli bir kez eğitip müşteri tahmin sonuçlarına `probabilities` alanını ekle. Eski çalıştırma yeni sonucu ezmesin kuralı korunmalı.
- Go `prediction.CustomerReturn` ham JSON döndürüyor; yanıt swagger şemasına `forecast.probabilities` ekle ve `docs/mobile-api.md` güncelle.
- Yeni uç: `GET /api/businesses/{businessID}/customers/return-candidates?horizon=30&limit=20`
  - Aktif işletme üyesi erişebilir. `horizon` yalnız `30|60|120`, varsayılan `30`; `limit` 1–50, varsayılan 20.
  - Silinmiş müşterileri ve güncel revision’ı tutmayan eski tahminleri dışla. `customer_return_forecasts` ile `customer_forecast_revisions` birleştir; `status='available'` ve probabilities mevcut olanları olasılığa göre azalan sırala.
  - Öğe: `customer_id`, `name`, `phone`, `segment`, `status`, `probabilities`, `estimated_date`, `from`, `through`, `generated_at`.
  - `segment` hesabı 1.4 ile aynı mantığı kullanmalı (mümkünse ortak SQL/CTE veya tekrarı önleyecek küçük yardımcı).
  - Swagger ve test: horizon doğrulama, sıralama, eski revision/silinmiş müşteri filtresi, tenant izolasyonu.
- Mobil Müşteri detayında 30/60/120 olasılık çubukları; Raporlar veya Müşteriler ekranında “Geri gelmesi beklenenler” listesi gösterilecek.

### 1.6 Haftalık uyarı listeleme ve görüldü işaretleme

Şema hazır: `weekly_forecast_alerts` + `weekly_forecast_alert_receipts`. Eksik olan API ve yaşam döngüsüdür.

- `GET /api/businesses/{businessID}/alerts`
  - Aktif işletme **sahibi** erişir (karar 0003: alıcı işletme sahibidir).
  - İşletmenin uyarılarını `week_start` azalan sırada döndür; her öğede `week_start`, `visits_below_expected`, `visits_above_expected`, `revenue_below_expected`, `revenue_above_expected`, ilgili `weekly_forecasts` tahmin/gerçekleşen değerleri, `notified_at`, `seen_at`, `seen` boolean.
  - Yalnızca ilgili üyeliğe ait receipt varsa `notified_at/seen_at` dolu gelsin; receipt yoksa `seen: false`. İsteğe bağlı `unseen=true` filtresi ekle.
- `POST /api/businesses/{businessID}/alerts/{weekStart}/seen`
  - Aktif sahip; uyarı yoksa `404`, geçersiz tarih `400`.
  - `weekly_forecast_alert_receipts` tablosuna `(business_id, week_start, membership_id)` upsert et: `notified_at = COALESCE(notified_at, now())`, `seen_at = now()`. Zaten görülmüşse idempotent kal; ikinci çağrı hata vermesin. `204` dön.
- `analytics/finalize_weekly_forecast.sql`: uyarı oluştuğunda aktif sahip üyelikleri için receipt kaydı aç (`notified_at = now()`, `seen_at = null`). Uyarı yoksa receipt yazma. Hafta tekrar kapatılırsa ikinci uyarı/receipt oluşturma davranışını koru.
- Yeni migration gerekiyorsa (örneğin sorgu indeksi) mevcut sıradaki en yüksek numaradan sonra yeni dosya aç; mevcut migration’ı değiştirme. Şema yeterliyse migration ekleme.
- Swagger + testler: sahip olmayan `404`, `seen` idempotent, unseen sayısı, işletme silinince receipt/alert temizliği.

---

## 2. Mobil uygulama — temel altyapı ve tasarım sistemi

Mevcut mobil kod `mobile/` altında: `App.js`, `src/api.js`, `src/ui.js`, `src/account.js`, `src/visits.js`, `src/reports.js`, `src/management.js`. Önce altyapıyı kur, ekranları sonra taşı.

### 2.1 Paketler ve navigasyon

- Expo SDK 58 uyumluluğunu `npx expo install` ile doğrulayarak ekle:
  - `@react-navigation/native`, `@react-navigation/bottom-tabs`, `@react-navigation/native-stack`, `react-native-screens`
  - `@expo/vector-icons`
  - `@react-native-community/datetimepicker`
  - `react-native-svg` (sade grafikler için; ağır chart kütüphanesi ekleme)
- Mevcut `Workspace` içindeki `route` state tabanlı yönlendirmeyi React Navigation ile değiştir. İşletme değişince navigator’ı `key={business.business_id}` ile sıfırla; önceki işletmenin ekran state’i kalmasın.
- Alt sekmeler: Özet, Ziyaretler, Müşteriler, Raporlar, Yönetim. Her sekmenin kendi stack’i olsun: liste → detay → düzenleme/onay formu.
- Android donanım geri tuşu ve iOS geri jesti çalışmalı. Form ekranlarında kaydedilmemiş değişiklik varsa geri çıkışta uyarı göster (basit onay yeterli).
- “Yeni ziyaret” FAB’ı Özet ve Ziyaretler sekmelerinde sağ altta görünsün; form/detay ekranlarında gizlensin. FAB, mevcut `VisitForm` ekranını yeni ziyaret modunda açsın.
- Alt sekme çubuğu: ikon + etiket, aktif sekmede sıcak vurgu rengi; “Bekleyen oturumlar” için Özet’te rozetli kısayol kullan (ayrı sekme açma).

### 2.2 Tema ve ortak bileşenler

`mobile/src/theme.js` (veya `ui.js` içinde ayrılmış token bloğu) oluştur:

- **Renk token’ları:**
  - Koyu: zemin `#111312`, yüzey `#1B1F1D`, yükseltilmiş yüzey `#242A27`, metin `#F2EFE9`, yardımcı metin `#A7ADA8`, kenarlık `#343B37`, vurgu `#D08A4A` (bakır/amber), vurgu üzeri metin `#141210`, başarı `#5FAE86`, uyarı `#D8A657`, hata `#E07A7A`.
  - Açık: zemin `#FAF8F3`, yüzey `#FFFFFF`, yükseltilmiş `#F1EEE6`, metin `#1D1F1E`, yardımcı `#626864`, kenarlık `#DED9CE`, aynı vurgu tonu, hata `#B74444`.
  - Renkleri ekranlarda elle yazma; yalnızca token kullan. Açık/koyu tema ve sistem teması desteği korunsun.
- **Ölçüler:** spacing 4/8/12/16/24/32; radius kart 16, input/buton 12; dokunma hedefi en az 44×44; yatay ekran padding 16–20; içerik maksimum genişlik 640 korunabilir.
- **Tipografi:** sistem fontu; başlık 28–30, bölüm 18–20, kart başlığı 16, gövde 15–16, yardımcı 13–14. Para/sayılarda `fontVariant: ['tabular-nums']`.
- **Ortak bileşenler (`ui.js` genişlet veya `components/` aç):**
  - `Screen`: SafeArea + KeyboardAvoidingView + ScrollView/FlatList uyumu; pull-to-refresh desteği.
  - `AppBar`: başlık, geri butonu, sağ aksiyon; native header yerine sade özel başlık tercih edilebilir.
  - `Card`, `StatCard`, `Badge/Chip`, `ListItem`, `Section`, `Button` (primary/secondary/ghost/danger varyantları), `Field`, `Feedback`, `Skeleton`, `EmptyState`, `ErrorState`, `Toast/Banner`, `Confirm`.
  - Mevcut `Button`/`Label`/`Box` çağrılarını kırmadan varyant ekle; ekranları kademeli taşı.
- **Durum yönetimi:** `useLoad` yükleme/hatayı koru; listelerde `RefreshControl` ve yenileme; yazma işlemlerinde `useAction` busy/error davranışını koru. `useAction` hatasında bağlantı kopması (`uncertain`) akışını tüm formlarda tutarlı göster.

### 2.3 API katmanı

- `mobile/src/api.js` mevcut `request`, `query`, `today`, `addDays`, `weekStart`, `money`, `time` yardımcılarını koru; yeni uçlar için ekstra soyutlama gerekmez.
- Tarih/saat yardımcıları ekle: İstanbul günü başlangıcı (`YYYY-MM-DDT00:00:00+03:00`), tarih seçici değerini bu biçime çevirme, `YYYY-MM-DD` doğrulama. Mevcut elle `+3 saat` ekleme mantığını tek yardımcıda topla.
- Yeni API hatalarını (`400/401/403/404/409/429/5xx`) mevcut Türkçe mesaj eşlemesiyle karşıla; 409’da güncel veriyi yenileme, 429’da `Retry-After` bekleme davranışını koru.
- Token güvenli depoda kalmaya devam etsin; çıkışta temizlensin. Sunucu adresi doğrulaması ve sağlık kontrolü korunsun.

### 2.4 Uygulama kabuğu, tema ve ilk açılış

- `app.json`: uygulama adı “Berber Yönetimi” kalsın; `icon`, `splash`/`expo-splash-screen` ve Android `adaptiveIcon` için sade marka görseli ekle (`mobile/assets/` altında). Görsel yoksa basit monokrom “B”/berber ikonu üret; dış servis kullanma.
- Giriş ekranı: başlık, kısa açıklama, sade form; hata mesajları alan altında; yükleniyor durumu butonda.
- İşletme seçici: kart liste, rol rozeti; oluşturma ve davetle katılma bölümleri aynı ekranda sadeleşsin.
- Tema/sunucu ayarları giriş ve hesap ekranından erişilebilir kalsın; hesap ekranı Yönetim içinde düzenli görünsün.

---

## 3. Mobil ekranlar ve akışlar

Her ekran için: yükleme iskeleti/spinner, boş durum, hata + tekrar dene ve pull-to-refresh (liste ekranlarında) zorunlu.

### 3.1 Özet sekmesi

- Üstte işletme adı + sahip/çalışan rozeti; sağda bildirim/uyarı zili (görülmemiş sayısı rozeti).
- Bugünün geliri ve ziyaret sayısı `StatCard` olarak büyük ve net; `GET /revenue-summary` (gün başlangıcı–ertesi gün) kullan.
- Son 7 günün gelir/ziyaret mini grafiği: `GET /visit-statistics?from=...&to=...` günlük verisinden çizgi/alan grafiği (bkz. bölüm 4).
- Hızlı işlemler: “Yeni ziyaret” (FAB zaten var), “Bekleyen oturumlar” (rozet/sayı ile), “Raporlar”.
- Görülmemiş uyarı varsa en yenisi için özet kart: hafta, hangi ölçüm aralık dışında, “Uyarıları gör” aksiyonu.
- Son ziyaretler: son 3–5 kayıt, müşteri adı, saat, tutar; “Tümünü gör” Ziyaretler sekmesine gider.
- Bekleyen hizmet oturumu sayısı `GET /service-sessions` ile alınır; yoksa `0` gösterme, rozetsiz bırak.

### 3.2 Ziyaretler sekmesi

- Üstte arama/filtre alanı: müşteri adı/telefon araması mevcut `GET /visits` uçunda yok; istemci tarafında sayfa içi filtre yanıltıcı olur. İlk sürümde tarih aralığı filtresi için mevcut uçta parametre yoksa yalnızca listeleme + pull-to-refresh + sayfalama yeterli; backend’e küçük bir `q`/tarih filtresi eklemek istersen ayrı ve geriye uyumlu yap. Kapsamı şişirme.
- Ziyaretler tarihe göre gruplu liste (Bugün / Dün / tarih başlıkları) veya kart listesi; müşteri, saat, hizmetler, tutar. Kart aksiyonu “İşlemler” menüsü: Düzenle, İptal et, Dönüş değerlendirmesi.
- `VisitCard` içindeki düzenle/iptal/dönüş değerlendirmesi mevcut işlevi koru; sahip/çalışan yetki açıklaması yerinde kalsın. İptal ve silme onayı net olsun.
- Sayfalama: mevcut `Pagination` yerine sonsuz kaydırma veya sade “Daha fazla yükle” butonu kullan; sayfa boyutu 20 kalsın.
- FAB → yeni ziyaret formu. Form sonrası listeye dönüşte toast/banner ile başarı mesajı.

### 3.3 Müşteriler sekmesi

- Arama kutusu (300ms debounce korunur) + segment filtre çipleri: Tümü, Sık, Düzenli, Riskli, Kayıp, Yetersiz. Segment bilgisi API’den gelir (1.4).
- Müşteri kartı: ad, telefon, segment rozeti, son ziyaret / gün sayısı. Pull-to-refresh, sayfalama.
- Sağ altta “Yeni müşteri” aksiyonu (FAB yerine buton/ikinci küçük FAB olabilir; Yeni ziyaret FAB’ı ile çakışmasın). Yeni müşteri formu `POST /customers` kullanır; kayıt sonrası detay veya listeye döner.
- Müşteri detayı (`GET /customers/{id}` ile taze veri):
  - Profil kartı: ad, telefon, segment, düzenleme.
  - “Yeni ziyaret” ve “Profil bilgilerini düzenle” aksiyonları.
  - “Dönüş tahmini” kartı: durum, `estimated_date`, `from–through`, yöntem (`median` / `timing_model`) ve 30/60/120 olasılık çubukları. Olasılıklar `null` ise açıklayıcı boş durum göster.
  - Ziyaret geçmişi sayfalı liste.
  - Sahip için “Müşteri profilini sil” onay akışı; silme sonrası listeye dön.
- Müşteri detayında düzenleme formunda ad/telefon validasyonu; kaydetme sonrası detayı yenile.

### 3.4 Raporlar sekmesi

- Üstte tarih aralığı seçimi: başlangıç/bitiş için native tarih seçici; “Bu hafta / Son 7 gün / Bu ay” kısayolları. Mevcut 366 gün sınırı istemcide de kontrol edilsin. Özel karşılaştırma dönemi isteğe bağlı olarak korunabilir.
- İçerik bölümleri (dikey kaydırma, sekme veya segment kontrolü):
  1. **Gelir özeti:** toplam gelir, ziyaret sayısı, ortalama tutar, önceki döneme değişim; günlük gelir/ziyaret trend grafiği (`visit-statistics.daily`).
  2. **Çalışanlar:** `employees` dizisinden yatay çubuk grafik / sıralı kartlar: çalışan, ziyaret, gelir, pay yüzdesi. “Atanmamış” grubu ayrı ve açık etiketle.
  3. **Hizmetler:** hizmet kullanımı/gelir dağılımı (yatay çubuk veya donut).
  4. **Müşteri davranışı:** yeni/tekrar gelen, tipik aralık, segment dağılımı (segment sayıları müşteri listesinden veya yeni uçtan; büyük veri için ayrı sayım ucu gerekirse ekle) ve “60+ gündür gelmeyenler” listesi.
  5. **Tahminler:** işletme 1/30 günlük ziyaret+gelir aralığı (P10–P90 görsel aralık çubuğu), haftalık tahmin + gerçekleşen karşılaştırması, gün içi sabah/öğleden sonra/akşam çubukları, çalışan bazlı gelir tahmini payları. Sahip olmayan kullanıcıya yalnızca izinli tahminleri göster (mevcut owner kontrolleri korunur).
  6. **Geri gelmesi beklenenler:** `return-candidates` listesi, olasılık yüzdesi ve segment.
- “Bu tarih için tahmin yok” ve “yeterli geçmiş yok” durumlarını aksiyon önerisiyle göster (ör. “Veri biriktikçe tahminler hazırlanır”).
- Tüm sayısal gösterimler `tr-TR` biçiminde; gelir TL, tahmin gelirleri kuruş→TL dönüşümüyle.

### 3.5 Yönetim sekmesi

- İşletme adı ve rol; “İşletme değiştir”.
- Bölümler: Hizmetler, Ekip ve davetler, Hesap/Ayarlar.
- Hizmetler: kart listesi, aktif/pasif rozeti, fiyat; sahip için ekle/düzenle formu (mevcut doğrulama ve `decimal-pad` korunur).
- Ekip ve davetler: sahip için çalışan listesi + erişim kapatma, davet oluşturma/paylaşma/iptal; çalışanlar için ekip bölümü görünmesin (mevcut owner kontrolü).
- Hesap/Ayarlar: tema, sunucu adresi, çıkış yap, hesabı sil; işletmeyi kalıcı silme sahip için ayrı ve tehlikeli aksiyon olarak kalsın. Hesap silme 409 mesajı korunur.
- Ayarlar ekranı gereksiz yeni özellik eklemeden sadeleşsin; eski `Account` bileşenini bu bölüme entegre et.

### 3.6 Bekleyen oturumlar ve uyarılar (stack ekranları)

- **Bekleyen oturumlar:** Özet’teki kısayoldan açılır; mevcut onay/red akışı korunur. Kartlarda önerilen müşteri, saat aralığı; “İncele” → `VisitForm` oturum modu; 409’da liste yenilenir. Onay sonrası toast ve Özet’e dönüş.
- **Uyarılar:** Özet’teki zil veya uyarı kartından açılır. Kartta hafta, hangi ölçümlerin aralık altında/üstünde olduğu, tahmin aralığı ve gerçekleşen değerler. Görülmemişler belirgin (nokta/renk); dokununca veya “Görüldü” ile `POST .../seen` çağrılır, zil rozeti güncellenir. Boş durum: “Yeni uyarı yok.”

### 3.7 Formlar ve tarih/saat seçimi

- `VisitForm` yeniden tasarım:
  - Müşteri seçimi: mevcut arama + seçili müşteri kartı; “Yeni müşteri” modu.
  - Hizmet seçimi: tıklanabilir çipli/kartlı çoklu seçim; seçili hizmetler vurgulu, fiyatlar görünür; pasif hizmetler uygun şekilde işaretli.
  - Toplam tutar alt kısımda sabit özet; kaydet butonu yapışkan alt alanda veya ekran sonunda belirgin.
  - Düzenleme modunda ziyaret tarihi/saati native tarih + saat seçiciyle değiştirilsin (`@react-native-community/datetimepicker`). Seçilen tarih/saat `YYYY-MM-DDTHH:mm:00+03:00` biçimine çevrilir; geçersiz durumda kaydet kapalı.
  - Oturum onayında oturum bitişi bilgisi ve 409 çakışma akışı korunur.
  - Bağlantı koparsa (`uncertain`) kaydet kilitlenir, “Ziyaret listesini kontrol et” aksiyonu net görünür.
- `ServiceForm` ve müşteri formlarında alan etiketleri, hata mesajları ve kaydet yükleniyor durumu tutarlı olsun; `Feedback` yalnızca ekranın üstünde değil ilgili formun içinde de görünsün.

---

## 4. Grafikler (sade, model odaklı)

Ağır bir grafik kütüphanesi kullanma; `react-native-svg` ile küçük, yeniden kullanılabilir bileşenler yaz (`mobile/src/charts.js`):

1. **Trend grafiği:** günlük gelir (veya ziyaret) için çizgi/alan grafiği; boş günler sıfır, eksen etiketleri seyrek ve okunaklı. `visit-statistics.daily` verisini kullanır.
2. **Çubuk grafik:** çalışan geliri, hizmet dağılımı, gün içi yoğunluk, segment dağılımı için yatay/dikey çubuklar; değer ve yüzde etiketleri.
3. **Aralık göstergesi (forecast band):** işletme/haftalık/çalışan gelir tahminleri için nokta + alt–üst aralık; sayısal değerler de metin olarak gösterilir.
4. **Olasılık çubukları:** müşteri 30/60/120 gün dönüş olasılıkları; yüzde etiketli.
5. **Erişilebilirlik:** grafiklerin yanında/altında metinsel özet bulunsun; renk tek başına anlam taşımasın; küçük ekranda taşma olmasın.

Veri yoksa grafik yerine anlamlı boş durum göster; sahte veri üretme.

---

## 5. Test, doğrulama ve dokümantasyon

### 5.1 Otomatik testler

- Backend:
  - Yeni müşteri uçları için entegrasyon testi (`cmd/api` altındaki `BARBERSHOP_TEST_DATABASE_URL` desenini kullan; env yoksa skip).
  - `visit-statistics` çalışan kırılımı ve segment/return-candidates/alert uçları için testler.
  - Mevcut `go test ./...` paketini bozma; auth/tenant kontrolleri test edilsin.
- Analytics:
  - `customer_return_model` olasılık eğitimi/çıkarımı ve geleceğe sızıntı testi.
  - `publish_predictions` çalışan payı ve olasılık yayını testi.
  - `weekly_forecasts`/`finalize` receipt davranışı testi.
  - Tüm mevcut 38 test + yeni testler `.venv` ile geçmeli.
- Mobil:
  - Saf yardımcılar (tarih dönüşümü, para, segment etiketi) için mümkünse hafif test; yoksa manuel kontrol listesi uygula.
  - `npx expo-doctor` ve `npx expo export` (veya `npx expo start` ile Android/iOS) hatasız çalışmalı.

### 5.2 Manuel mobil kontrol listesi

- [ ] Giriş, kayıt, parola sıfırlama, çıkış; oturum süresi dolunca yeniden giriş.
- [ ] İşletme oluşturma, davetle katılma, işletme değiştirme; eski işletme verisi görünmüyor.
- [ ] Özet: gelir/ziyaret, son 7 gün grafiği, uyarı zili, bekleyen oturum sayısı.
- [ ] Yeni ziyaret: mevcut/yeni müşteri, çoklu hizmet, tarih/saat seçici, toplam, kaydet; düzenleme ve iptal.
- [ ] Müşteri: arama, segment filtresi, yeni müşteri oluşturma, detayda olasılıklar, düzenleme, silme.
- [ ] Raporlar: tarih aralığı, grafikler, çalışan kırılımı, tahmin aralıkları, geri gelmesi beklenenler.
- [ ] Uyarılar: liste, görüldü işaretleme, zil rozetinin güncellenmesi.
- [ ] Yönetim: hizmet ekle/düzenle, çalışan erişimi kapat, davet oluştur/iptal, tema, sunucu adresi, hesap/işletme silme.
- [ ] Koyu/açık tema, küçük ekran, büyük font, Android geri tuşu ve iOS geri jesti.
- [ ] Uçak modu/bağlantı kopması: yazma işleminde belirsiz uyarı ve listeyi kontrol etme akışı.

### 5.3 Dokümantasyon ve yerel koleksiyonlar

- `README.md`: mobil navigasyon/özellikler, yeni uçlar, olasılık/segment/pay bazlı tahmin açıklaması, mobile paket kurulumu ve test komutları; eski çelişkili “müşteri dönüş tahmini API’ye bağlı değil” cümlesini düzelt.
- `docs/mobile-api.md`: yeni uçlar, alanlar, durumlar ve `join_requests` kapsam dışı notu (mevcut davet akışı geçerli).
- `docs/decisions/`: gerekiyorsa yeni karar dosyası (ör. `0006-mobile-navigation-and-alerts.md`) ve `0005-prediction-api.md` güncellemesi.
- `backend/internal/swagger/openapi.yaml`: tüm yeni uçlar ve yeni yanıt alanları.
- `postman/` yerel koleksiyonlarını yeni uçlarla güncelle (Git’e ekleme).
- Mobil ekran görüntülerini teslim/doküman için hazırla; müşteri/kişisel veri içermesin.

---

## 6. Uygulama sırası (öneri)

> **Risk ve çalışma şekli:** Bu TODO kapsamı geniş; tek seferde tümünü uygulamaya çalışma. Aşağıdaki sıraya göre küçük parçalar halinde ilerle, her parçadan sonra ilgili testleri çalıştır ve çalışan davranışı bozulmadığını doğrula. Bir aşama tamamlanmadan sonraki aşamaya geçme; yarım kalan işi `TODO.md` içinde işaretleyerek bırak.

1. **Backend küçük uçlar:** 1.1 müşteri GET/POST → 1.2 çalışan istatistiği → 1.6 uyarı listeleme/seen.
2. **Analytics + API:** 1.3 çalışan paylı gelir tahmini, 1.4 segmentasyon, 1.5 dönüş olasılığı ve return-candidates; testler.
3. **Mobil temel:** 2.1 paket/navigasyon, 2.2 tema/bileşenler, 2.3 API yardımcıları.
4. **Mobil ekranlar:** 3.1 Özet → 3.3 Müşteriler → 3.2 Ziyaretler/formlar → 3.4 Raporlar + 4 grafikler → 3.5 Yönetim → 3.6 uyarılar/oturumlar.
5. **Son kontrol:** 5.1–5.3 testler, dokümanlar, koyu/açık tema ve Android/iOS manuel kontrol.

### Kabul kriterleri

- Yeni uçlar yetkili üyelik/tenant kapsamı dışına veri sızdırmıyor; silinmiş müşteri/ziyaret ve iptal kuralları korunuyor.
- Mobil uygulamada 5 sekme + FAB çalışıyor; Android geri ve iOS geri jesti doğru; tüm ekranlarda yükleme/boş/hata durumu var.
- Grafikler gerçek API verisini gösteriyor; tahmin yoksa boş durum var; sahte veri yok.
- Yeni müşteri oluşturma ve tekil profil okuma mobilde çalışıyor.
- Çalışan geliri, segmentler, dönüş olasılıkları, çalışan paylı gelir tahmini ve uyarılar mobilde görünüyor.
- Backend ve analytics testleri geçiyor; README, swagger, mobile-api ve Postman güncel.
