# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Temel backend, analytics ve mobil özellikler tamamlandı; aşağıdaki maddeler kalan işlerdir. Her maddeyi bitirince ilgili testleri çalıştır ve davranış değiştiyse dokümanı güncelle.

## Tasarım koruma kuralı

- Mevcut mobil tasarımı, tema token’larını, renk paletini, navigasyonu, kart/buton/başlık bileşenlerini, blur/animasyon ve yerleşim düzenini değiştirme. Yeni tasarım kararı veya yeni stil sistemi kurma.
- Yeni ekran ve geri bildirimler mevcut `Screen`, `Box`, `Banner`, `Button`, `Field`, `Title`, `ScreenHeader`, `Section`, `Stack`, `useAction`, `useDraftGuard`, `theme.js` bileşen ve kalıplarıyla aynı görünümde olacak.
- Sadece istenen davranışı değiştir; mevcut ekranların geri kalan görünümüne dokunma.

## 1. Haftalık uyarılar için push bildirimleri

Mevcut uygulama içi uyarılar (`weekly_forecast_alerts` + `GET /alerts` + `POST /alerts/{weekStart}/seen`) çalışıyor; bunlara gerçek cihaz push bildirimi ekle.

- **Migration** (mevcut en yüksek numaradan sonra, örn. `014_push_notifications.sql`):
  - `push_tokens`: `id`, `user_id` (users FK, ON DELETE CASCADE), `token` (unique, boş olamaz), `platform` (`ios`/`android`), `created_at`, `updated_at`.
  - `push_outbox`: `id`, `business_id`, `week_start`, `membership_id`, `token`, `status` (`pending`/`sent`/`failed`), `attempts`, `next_attempt_at`, `created_at`, `sent_at`, `last_error`. Aynı uyarı + üyelik + token için tekrarı engelleyen unique kısıt.
  - İşletme/kullanıcı silme zincirine uygun FK’ler; işletme silinince ilgili kayıtlar temizlenir.
- **Backend** (`backend/internal/notifications` veya mevcut yapıya en yakın küçük paket):
  - `POST /api/push-tokens`: Bearer zorunlu; gövde `{ "token": "ExponentPushToken[...]", "platform": "ios" }`; token’ı doğrula, kullanıcıya upsert et (aynı token başka kullanıcıya geçtiyse yeni kullanıcıya bağla), `204` dön. Token’ı loglama.
  - `DELETE /api/push-tokens`: Bearer zorunlu; gövde `{ "token": "..." }`; yalnızca giriş yapan kullanıcının token’ını sil, `204`.
  - `main.go` route kaydı ve `swagger/openapi.yaml` güncellemesi.
  - `run()` içinde uygulama başlarken iptal edilebilir arka plan push worker’ı başlat (`context` ile kapanır):
    - `push_outbox` içinden `pending` / zamanı gelmiş `failed` kayıtları güvenli şekilde (`FOR UPDATE SKIP LOCKED` benzeri) al.
    - Expo Push API’sine (`https://exp.host/--/api/v2/push/send`) HTTP POST ile gönder. Başlık/gövde Türkçe ve kısa; `data` içinde `business_id` ve `week_start` olsun. `EXPO_ACCESS_TOKEN` varsa `Authorization: Bearer ...` ekle; yoksa da çalışsın.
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
- **Doküman ve test:** `docs/mobile-api.md`, `README.md`, `swagger/openapi.yaml`, yerel `postman/` ve gerekirse yeni `docs/decisions/` kaydı. Go testleri: token kaydetme/silme yetkisi ve kullanıcı izolasyonu; worker’ın başarılı gönderim, retry ve geçersiz token temizliği (sahte HTTP sunucusuyla); finalize SQL’in outbox kaydı. Token değerlerinin loglanmadığını doğrula.

## 2. Aynı telefon numarasıyla birden fazla müşteri engellensin

- Telefonu işletme içinde **aktif müşteriler** için tekil yap. Silinmiş müşteri profilleri kısıtı etkilememeli; telefonu boş olan birden fazla müşteri eklenebilmeli.
- Yeni migration (örn. `015_unique_customer_phone.sql`):
  - Telefonu normalize eden kalıcı bir çözüm ekle (örn. rakam dışı karakterleri atıp son 10 haneyi alan generated kolon; tercihen `phone_normalized`).
  - `(business_id, phone_normalized)` için `WHERE phone_normalized IS NOT NULL AND deleted_at IS NULL` koşullu unique index oluştur.
  - Mevcut veride aynı işletmede normalize telefonu aynı olan aktif müşteriler varsa migration’ı sessizce veri silerek geçme; önce raporla, kullanıcı/operatör kararı olmadan birleştirme yapma.
- Backend yazma yollarının tamamında aynı normalizasyonu uygula: `POST /customers`, `PUT /customers/{customerID}`, `POST /visits` ve oturum onayındaki `new_customer`.
- Unique ihlalini (`pgconn.PgError` kodu `23505`) `409` ve anlaşılır mesajla döndür: örn. `"Bu telefon numarası bu işletmede zaten kayıtlı"`. Başka işletmede aynı telefon serbest kalmalı.
- Boş/whitespace telefon `NULL` olarak saklanmaya devam etsin; `null` telefonlar için unique kısıt devreye girmemeli.
- Mobilde 409 durumunu mevcut `ActionFeedback`/hata gösterimiyle kullanıcıya göster; formu kapatma veya veri kaybetme. Mevcut telefon giriş maskesini bozma.
- Testler: aynı işletmede create duplicate `409`, update duplicate `409`, farklı işletmede aynı telefon `201/204`, telefonu boş iki müşteri başarılı, `new_customer` duplicate `409`, silinmiş müşterinin telefonu engel oluşturmuyor.

## 3. Müşteri kartlarında telefon formatı

- `mobile/src/api.js` içine saf `formatPhone(value)` yardımcısı ekle: rakam dışı karakterleri temizle, `90` veya baştaki `0` önekini kaldır, 10 haneyi `555 555 55 55` biçiminde göster; beklenmeyen/eksik değerleri kaybetmeden göster, boş/null için boş döndür.
- Saf fonksiyon testlerini `mobile/src/api.test.mjs` içine ekle (`5555555555`, `05555555555`, `+905555555555`, boş/null).
- `formatPhone` kullanımı: Müşteriler listesi/kartları, müşteri detayındaki telefon, yeni ziyaret formunda seçili müşteri kartı (adın yanında/altında telefon), müşteri seçim aramasındaki telefon.
- Veritabanındaki telefon değerini sadece gösterme amacıyla değiştirme; düzenleme formundaki mevcut `PhoneField` davranışını koru.

## 4. “Müşteri eklendi” bildirimi kalıcı olmasın

- Şu an `CustomerForm` başarılı eklemeden sonra `done('Müşteri eklendi.')` diyor; `Workspace.complete` bunu route parametresine `notice` koyuyor ve `Customers` ekranında `<Banner message={message} />` kalıcı duruyor.
- Bunu geçici bir bildirim yap: mevcut `Banner` görsel diliyle uyumlu, küçük bir bildirim alanında görünüp birkaç saniye sonra otomatik kaybolan (veya kullanıcı işlem yapınca temizlenen) `TransientNotice`/mevcut `ConfirmationNotice` benzeri bileşen kullan. Yeni renk/kart/tasarım kararı ekleme.
- Eski `notice` sayfa yeniden açıldığında tekrar görünmemeli; navigasyon parametresindeki notice tüketildikten sonra temizlenmeli veya revision/key ile bir kez gösterilmeli.
- Aynı mekanizmayı müşteri ekleme hatalarında da kullanılabilir hale getir; en azından başarı mesajı kalıcı olmamalı.
- Mevcut ziyaret/oturum başarı bildirimlerini bozma; sadece müşteri ekleme akışındaki yapışkan etiketi düzelt.

## 5. Müşteri detayında “Listeyi yenile” butonunu kaldır

- `mobile/src/visits.js` içindeki `PaginatedVisitList`, `header` yokken `<Button title="Listeyi yenile">` gösteriyor; müşteri detayındaki ziyaret geçmişinde bu buton çıkıyor.
- Müşteri detayındaki ziyaret geçmişinden bu butonu kaldır. Liste yalnızca API’den gelen kayıtları göstersin; kayıt yoksa mevcut `Henüz ziyaret kaydı yok.` boş durumu kalsın.
- Ziyaret ekleme/düzenleme/iptal sonrası güncelleme mevcut `refreshWorkspace` / navigasyon dönüşü / `removed()` akışıyla devam etsin; ekstra manuel yenile butonu ekleme.

## 6. Müşteri düzenlemeyi ayrı ekrana taşı

- Şu an `CustomerDetail` içinde `editing` state’i açılıp ad/telefon alanları aynı ekranın içinde açılıyor; ziyaret geçmişi ve diğer içerikler kayıyor.
- Müşteri detayında “Profil bilgilerini düzenle” butonu yeni bir stack ekranı açsın (`customer-edit` veya mevcut adlandırmaya uygun rota). Ayrı ekran:
  - Müşteriyi `GET /customers/{customerID}` ile güncel veriden yüklesin veya güncel `customer` bilgisini parametre olarak alıp kayıt sonrası yenilesin.
  - Ad ve telefon alanlarını mevcut `Field`/`PhoneField`, doğrulama ve taslak koruma (`useDraftGuard`) ile göstersin.
  - Kaydet’te `PUT /customers/{customerID}` çağırsın; başarıda müşteri detayına geri dönsün ve geçici başarı bildirimi göstersin; 409/400/ağ hatasında mevcut hata akışını korusun.
  - Kaydedilmemiş değişiklikte geri çıkış onayı mevcut `useDraftGuard` davranışıyla çalışsın.
- `CustomerDetail` üzerindeki inline düzenleme state’ini, inputları ve kaydet butonunu kaldır; detayda yalnızca bilgiler, aksiyonlar, tahmin, ziyaret geçmişi ve silme kalsın.
- `mobile/src/workspace.js` `detailRoutes` ve route switch’ine yeni ekranı ekle; mevcut stack/animasyon/tasarım düzenine bağlı kal. Düzenleme sonrası detay ve müşteri listesi güncel veriyi göstersin.

## 7. Test, dokümantasyon ve cihaz doğrulaması

- Backend testlerini yeni unique telefon kuralı ve push token/worker için genişlet.
- `mobile/src/api.test.mjs`: `formatPhone` ve varsa ilgili saf yardımcı testleri.
- `swagger/openapi.yaml`, `docs/mobile-api.md`, `README.md` ve yerel `postman/` koleksiyonunu yeni uçlar/409 davranışı/push kurulumu ile güncelle.
- `docs/mobile-verification.md` tablosundaki **“Bekliyor”** satırlarını gerçek Android cihaz ve iOS simülatör/cihazda çalıştırıp doldur. Özellikle tarih/saat seçici, koyu/açık tema, küçük ekran, büyük yazı, Android geri tuşu, iOS geri jesti, kaydedilmemiş form uyarısı, uçak modu/bağlantı kopması, müşteri filtreleri, dönüş olasılıkları ve uyarı zili akışlarını kontrol et.
- Proje kökündeki `KONTROL-EDILECEKLER.md` dosyası kullanıcı doğrulaması içindir; Git’e ekleme/commit etme.

## 8. Sonraki faz / ertelenenler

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