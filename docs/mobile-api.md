# Mobil arayüz için API entegrasyon listesi

Aşağıdaki liste Expo mobil istemcisinin backend ile entegrasyonunu gösterir. `[x]` işareti ilgili uç için mobil istemcide bir çağrı olduğunu gösterir. İstek ve yanıt şemaları [OpenAPI sözleşmesinde](../backend/internal/swagger/openapi.yaml) yer alır.

## Oturum ve hesap

| Bağlandı | Uç | Ekran ve davranış |
|---|---|---|
| [x] | `POST /api/auth/register` | Kayıt. `email` ve `password` alır, `201` ile token döner. |
| [x] | `POST /api/auth/login` | Giriş. `email` ve `password` alır, `200` ile token döner. |
| [x] | `GET /api/auth/me` | Uygulama açılışında saklanan oturumu doğrula. Yanıtta `user_id` var. |
| [x] | `POST /api/auth/password/reset/request` | Şifremi unuttum. `email` gönder ve `202` sonrası kod girişini aç. |
| [x] | `POST /api/auth/password/reset` | `email`, `code`, `new_password` gönder. `204` sonrası yeniden giriş iste. |
| [x] | `DELETE /api/auth/me` | Hesap silme onayı. Gövdede `password` gönder. `204` sonrası oturumu temizle. |

## İşletme, ekip ve hizmetler

| Bağlandı | Uç | Ekran ve davranış |
|---|---|---|
| [x] | `GET /api/businesses` | İşletme seçici. Aktif üyelikleri ve `owner` / `employee` rolünü al. |
| [x] | `POST /api/businesses` | İşletme oluştur. `name` gönder. Oluşturan kişi `owner` olur. |
| [x] | `DELETE /api/businesses/{businessID}` | Sahip için işletme silme onayı. İşletmenin ilişkili verileri kalıcı silinir. |
| [x] | `GET /api/businesses/{businessID}/employees` | Sahip için ekip listesi. Erişim kapatırken `membership_id` kullan. |
| [x] | `DELETE /api/businesses/{businessID}/employees/{membershipID}` | Sahip çalışan erişimini kapatır. Geçmiş ziyaretler korunur. |
| [x] | `GET /api/businesses/{businessID}/invitations` | Sahip bekleyen ve süresi dolmuş davetleri oluşturulma zamanına göre en yeniden eskiye görür. Kullanılmış davetler bunların ardından kullanım zamanına göre en yeniden eskiye sıralanır. Kullanılmış davet `accepted_at` ve erişilebilir çalışan için `employee` alanı taşır. İptal edilen davet listede yer almaz. |
| [x] | `POST /api/businesses/{businessID}/invitations` | Sahip, 72 saat geçerli tek kullanımlık davet çıkarır. `token` oluşturma yanıtında gelir. |
| [x] | `DELETE /api/businesses/{businessID}/invitations/{invitationID}` | Sahip kullanılmamış daveti iptal eder. |
| [x] | `POST /api/invitations/accept` | Giriş yapmış kişi davet `token`ını gönderir. Başarıda işletme listesini yenile. |
| [x] | `GET /api/businesses/{businessID}/services` | Katalog ve ziyaret formu. Çalışan yalnızca aktif hizmetleri görür. |
| [x] | `POST /api/businesses/{businessID}/services` | Sahip `name` ve TL cinsinden sayısal `current_price` ile hizmet ekler. |
| [x] | `PUT /api/businesses/{businessID}/services/{serviceID}` | Sahip, Yönetim → Hizmetler listesinden ayrı düzenleme ekranını açar. `name`, `current_price` ve `active` alanları kaydedilince güncel kataloğa döner. |

İşletmeye katılım mevcut davet koduyla yapılır. `join_requests` kapsam dışıdır. Paylaşılabilir davet kodu yalnızca oluşturma yanıtında gelir ve açık olan Ekip ve davetler ekranının belleğinde tutulur.

## Müşteri, ziyaret ve onay

| Bağlandı | Uç | Ekran ve davranış |
|---|---|---|
| [x] | `GET /api/businesses/{businessID}/customers` | `q` ad veya telefon arar. `segment` ile filtrelenebilir. Sayfa toplamı filtreyle eşleşen kayıt sayısıdır. |
| [x] | `GET /api/businesses/{businessID}/customers/segment-counts` | Aktif üyenin görebildiği müşterilerin güncel segment sayılarını döndürür. Rapor tarih filtresi bu dağılıma uygulanmaz. |
| [x] | `POST /api/businesses/{businessID}/customers` | Ziyaret oluşturmadan profil ekler. Normal profilde `name` zorunlu, telefon isteğe bağlıdır. Misafir için yalnız `{"create_guest":true}` gönder. Dönen `customer_id` ile profili aç. Başarıda `201` ve müşteri profili döner. |
| [x] | `GET /api/businesses/{businessID}/customers/{customerID}` | Müşteri detayını, segmenti ve son ziyaret bilgisini güncel veriden yükler. Silinmiş veya erişilemeyen profiller için `404` döner. |
| [x] | `PUT /api/businesses/{businessID}/customers/{customerID}` | Üye müşterinin `name` ve `phone` bilgilerini günceller. Boş veya `null` telefon numarayı temizler. |
| [x] | `DELETE /api/businesses/{businessID}/customers/{customerID}` | Sahip müşteri profilini anonimleştirir. Ziyaret ve gelir geçmişi korunur. |
| [x] | `GET /api/businesses/{businessID}/customers/{customerID}/visits` | Müşteri detayında sayfalı ziyaret geçmişi. `period=YYYY` veya `period=YYYY-MM` İstanbul takviminde yıl veya ay seçer ve `total` değerini filtreler. |
| [x] | `GET /api/businesses/{businessID}/visits` | İşletme ziyaret geçmişi. `date=YYYY-MM-DD`, İstanbul’da gün başlangıcı dahil ertesi gün hariç tek günü seçer. Geçersiz tarih `400` döndürür. `total` ve sayfalama seçili güne ve üye kapsamına göre hesaplanır. |
| [x] | `POST /api/businesses/{businessID}/visits` | Manuel ziyaret ekle. `customer_id`, `create_guest: true` veya `new_customer: {name, phone}` seçeneklerinden birini ve benzersiz `service_ids` listesi gönder. |
| [x] | `PATCH /api/businesses/{businessID}/visits/{visitID}` | Ziyaretin `customer_id`, `visited_at` veya `service_ids` alanlarını düzelt. Sahip tüm kayıtları, çalışan kendi kaydını değiştirebilir. |
| [x] | `DELETE /api/businesses/{businessID}/visits/{visitID}` | Sahip veya kaydı giren çalışan ziyareti iptal eder. Başarılı iptalden sonra geçmişi ve özeti yenile. |
| [ ] | `PUT /api/businesses/{businessID}/visits/{visitID}/return-rating` | Yalnızca API. Değerlendirme alanı başka bir akış için ayrıldı. Ziyareti kaydeden üye isteğe bağlı `likelihood` olarak `low`, `medium`, `high` veya `unsure` gönderebilir. |
| [x] | `GET /api/businesses/{businessID}/service-sessions` | Giriş yapan üyeye atanmış ve onay bekleyen hizmet oturumları. İsteğe bağlı `service_score` 0–100 aralığındadır. `review_reason` alanı `standing` veya `break` ise kart Şüpheli listesine gider. |
| [x] | `GET /api/businesses/{businessID}/service-sessions?archived=true` | Üyeye atanmış, 5 dakikadan kısa ve en az 15 dakika önce bitmiş şüpheli kayıtlar. |
| [x] | `POST /api/businesses/{businessID}/service-sessions/dismiss-batch` | `{"sessions":[{"session_id":1,"session_revision":0}]}` ile 1–100 şüpheli kaydı hizmet verilmedi olarak reddeder. 204 başarı, 409 seçim değişti. |
| [x] | `POST /api/businesses/{businessID}/service-sessions/{sessionID}/restore?session_revision={revision}` | Atanmış aktif üye şüpheli kaydı normal listeye taşır. 204 sonrası listeyi yenile. Sürüm değişmişse veya işlem yapılamıyorsa 409 döner. |
| [x] | `POST /api/businesses/{businessID}/service-sessions/{sessionID}/confirm` | Atanmış üye müşteriyi ve hizmetleri seçer. Ziyaret ve gelir aynı üyeye yazılır. |
| [x] | `POST /api/businesses/{businessID}/service-sessions/{sessionID}/dismiss` | Atanmış üye yanlış oturumu reddeder. Başarıda oturumu listeden çıkar. |

Müşteri bağımsız olarak, ziyaret oluştururken veya oturum onaylanırken eklenebilir. Profil ekranı müşteriyi kimliğiyle alır ve ziyaret geçmişini ayrıca yükler. Başarılı oturum onayı Özet’e döner. Oturum artık beklemede değilse `409` gelir ve bekleyen liste yenilenir. Yeni müşterinin telefonu aynı işletmede kayıtlıysa `409` ile telefon çakışması gösterilir, form açık kalır ve girilen değerler korunur. Görüntü işleme oturumunda ziyaret zamanı oturumun bitiş saatinden gelir. Gün içi yoğunluk tahmini kayıtlı `visited_at` saatini kullanır.

## Özet ve tahmin ekranları

| Bağlandı | Uç | Ekran ve davranış |
|---|---|---|
| [x] | `GET /api/businesses/{businessID}/revenue-summary` | Üyeler için `from` ve `to` RFC3339 zamanlarıyla ziyaret sayısı ve kayıtlı gelir. |
| [x] | `GET /api/businesses/{businessID}/visit-statistics` | Günlük toplam, dönem karşılaştırması, hizmetler ve müşteri istatistikleri. İşletme sahibi ayrıca `employees` alanını görür. `from` ve `to` zorunludur. Özel karşılaştırmada `compare_from` ile `compare_to` birlikte gönderilir. |
| [x] | `GET /api/businesses/{businessID}/forecasts/weekly` | Sahip için haftalık kart. `week_start` İstanbul takvimine göre pazartesi. `pending_close` durumunda gerçekleşen sonuç beklenir, `finalized` durumunda tahmin ve gerçekleşen sonuç birlikte gösterilir. |
| [x] | `GET /api/businesses/{businessID}/alerts` | Sahibin tüm sekmelerde ortak zil rozeti ve bildirim kutusu. `unseen=true` ile görülmemiş kayıtlar alınır. Gelir alanları kuruş cinsindendir. |
| [x] | `POST /api/businesses/{businessID}/alerts/{weekStart}/seen` | Uyarısı görülmemiş haftalık rapor açıldığında çağrılır. `204` sonrası liste ve zil rozeti yenilenir. |
| [x] | `GET /api/businesses/{businessID}/forecasts/business` | Sahip için 1 veya 30 günlük ziyaret ve gelir kartı. `start_date` ve `days=1` ya da `days=30` gönder. `forecast.employee_revenue` son 28 tamamlanmış günün gelir paylarına göre dağıtımı döndürür. |
| [x] | `GET /api/businesses/{businessID}/forecasts/intraday` | Sahip için gün içi yoğunluk. `date` gönder. Yanıtta `morning`, `afternoon` ve `evening` bulunur. |
| [x] | `GET /api/businesses/{businessID}/customers/{customerID}/forecasts/return` | Üyenin erişebildiği müşteri için dönüş tarihi ve aralığı. `method` değeri `median` veya `timing_model`. Bu uç yalnız aynı işletmenin silinmemiş müşterisini döndürür. |
| [x] | `GET /api/businesses/{businessID}/forecasts/activity` | `history_days=7\|30` geçmiş görünüm aralığıdır. Gerçekleşenler bugüne kadar, önceden saklanan AI tahminleri yarına kadar gelir. Yarın için gün içi yoğunluğu da içerir. Çalışana yalnız kendi verisi döner. |
| [x] | `GET /api/businesses/{businessID}/customers/upcoming-returns` | Bugün başlayan ilk 7 gün ve 8–30. günler için iki ayrı müşteri listesi. Her satır erişilebilir müşterinin dönüş aralığını ve oturum kapsamındaki son ziyaretini içerir. |
| [x] | `GET /api/businesses/{businessID}/customers/return-candidates` | Erişilebilen müşterileri seçili dönüş olasılığına göre sıralar. `horizon=30\|60\|120`, varsayılan 30. `limit=1–50`, varsayılan 20. |

- Tahminlerde `200 + unavailable` beklenen bir boş durumdur. `forecast: null` sıfır ziyaret veya sıfır gelir anlamına gelmez. Haftalık `actual` hafta kapanana kadar `null` olur. Kapanış karşılaştırmaları `below`, `within` veya `above` gelir.
- Dönüş ekranı `insufficient_history`, `missing_records`, `estimate_elapsed` ve `unavailable` durumlarını ele almalı. `available` durumunda bile `estimated_date` boş olabilir. `from` ve `through` dahil dönüş aralığını göster. Ziyaret eklenince veya tarih/müşteri/iptal durumu değişince önceki tahmin yeniden yayınlanana kadar görünmeyebilir.
- `forecast.probabilities` son ziyaretten itibaren 30, 60 ve 120 günlük kümülatif olasılıkları 0–1 aralığında döndürür. Yeterli veri yoksa `null` gelir. Aday listesi yalnız güncel, süresi geçmemiş ve seçili süre için olasılığı bulunan tahminleri içerir.
- Gün içi dilimler İstanbul saatine göre 12.00 öncesi, 12.00 dahil 17.00 hariç ve 17.00 dahil sonrasıdır. Kesirli değerler beklenen ziyaret sayısıdır. Haftalık ve işletme tahminlerinde dönem bitişi hariçtir. İstatistik tarih aralığı en fazla 366 gündür.
- Tahmin gelirleri kuruş cinsindendir. Geçmişteki `total_amount` ve kaydedilmiş hizmet `price` alanları TL cinsinden ondalık metindir. Güncel katalog fiyatı, eski ziyaretin ücretini değiştirmez.
- `employees` seçilen dönemde `membership_id`, `email`, `visit_count`, `total_amount` ve `average_amount` alanlarını döndürür. Sıralama gelire göre azalan, eşitlikte üyelik kimliğine göre artandır. Üyelik kimliği olmayan kayıtlar tek gruptur. Silinmiş müşteri profillerinin korunan ziyaretleri gelir toplamında kalır. Çalışan hesabında dizi boştur.
- Haftalık uyarılar en yeni haftadan eskiye sıralanır. Her uyarı eşik yönlerini, `forecast` ve `actual` değerlerini ve üyeliğin `seen`, `seen_at`, `notified_at` durumunu içerir. Alıcı kaydı olmayan eski uyarıda iki zaman da `null` ve `seen` değeri `false` olur.

Ziyaret listeleri geçerli üye için `can_edit` ve `can_rate_return` alanlarını döndürür. Mobil ekran düzenleme ve iptal işlemlerini `can_edit` alanına göre gösterir. Düzenleme ve iptal uçları işletme sahibi veya kaydı giren üye için, dönüş değerlendirmesi ise kaydı giren üye için yetkiyi yeniden kontrol eder.

## İşletme sahibi ve çalışan kapsamı

İşletme sahibi tüm müşteri, ziyaret ve gelir kayıtlarını görür. Çalışan, ayrı kaydettiği müşteri profillerini ve kendi iptal edilmemiş ziyaretlerinde yer alan müşterileri görür. Ayrı eklediği müşteriye ilk ziyaretini de kaydedebilir. Çalışan bu profillerde yalnız kendi ziyaret geçmişini görür. Ziyaret istatistikleri ve gelir özeti de çalışanın kendi kayıtlı hizmet tutarlarından hesaplanır. Bu tutar bir ücret veya prim hesabı değildir.

İşletme geneli tahminler işletme sahibine açıktır. Çalışan kendi ziyaret geçmişinden üretilen günlük ve gün içi tahminleri, ayrıca erişebildiği müşterilere ait dönüş tahminlerini görür. Kamera oturumlarında işletme sahibi de yalnızca kendi koltuğuna atanmış oturumları onaylayabilir. Mevcut müşteriyi ziyaret kaydına eklerken veya bilgilerini değiştirirken çalışanın müşteri erişimi sunucuda doğrulanır. Atanmış kamera oturumunun önerdiği müşteri, o oturumda ilk ziyaret için seçilebilir.

## Ortak entegrasyon kuralları

- Mobil uygulamada API adresini ortama göre yapılandır. Üretimde HTTPS kullan. Yerel `localhost:8080` yalnız API ile aynı cihazdan erişilir. Tarayıcıdan ayrı kaynağa erişimde yayın ortamının aynı kaynak yönlendirmesini veya CORS ayarını doğrula.
- Yetkili uçlara `Authorization: Bearer <token>` ekle. Mobilde tokenı güvenli depoda sakla. Tokenı, davet kodunu ve kişisel müşteri verisini günlüklerde veya hata raporlarında paylaşma. Çıkışta yerel oturumu temizle. Token yenileme ucu henüz yok.
- İşletme değişince önceki işletmenin ekran verisini temizle ve yeni işletme kimliğiyle yükle. `owner` işlemlerini rol bilgisine göre göster. Nihai yetki kontrolü her zaman backend'e aittir.
- Sayfalı uçlarda `page` varsayılanı 1, `page_size` varsayılanı 20, üst sınırı 50. Yanıt `items`, `page`, `page_size` ve `total` alanlarını içerir. Arama veya işletme değişince ilk sayfaya dön.
- `204` yanıtında JSON ayrıştırma. `400` form hatası, `401` yeniden giriş, `403` yetki eksikliği, `404` bulunamayan kaynak veya erişim eksikliği için ayrı durumlar göster. `409` yanıtını uç ve hata mesajına göre işle. Telefon çakışmasında formu açık tut, artık beklemede olmayan oturumda listeyi yenile. Davette `410` için yeni davet iste. `429` durumunda `Retry-After` başlığındaki saniyeye uy.
- Mobil rapor tarihleri ve ziyaret saatleri İstanbul saat dilimine göre yorumlanır. Raporlarda bitiş günü hariçtir. Zaman damgası isteyen uçlara İstanbul saat dilimi ofsetiyle RFC3339 değer gönderilir. Geçersiz takvim tarihleri formda reddedilir.
- Hesap silmede aktif çalışanlar nedeniyle `409` gelebilir. Parola sıfırlama isteğindeki `202` hesabın var olup olmadığını açıklamaz. Kod 15 dakika geçerlidir. Sıfırlama eski tokenları geçersiz kılar.
- Ziyaret veya hizmet kaydı gönderilirken kaydet düğmesini beklemeye al. Bağlantı kesilip sonuç belirsiz kalırsa otomatik tekrar göndermeden önce listeyi yenile. Mevcut kayıt uçlarında istemci tekrar anahtarı yok.

## Mobilde çağrılmayacak altyapı uçları

| Uç | Kullanan |
|---|---|
| `GET /api/health` | Dağıtım ve servis izleme. |
| `GET /swagger/` | Geliştirici ve test ekibi. |
| `POST /api/businesses/{businessID}/ai/customer-match` | Gelecekteki kamera entegrasyonu. Yüz verisi içeren istekleri mobil ekranın normal akışına bağlama. |
| `POST /api/businesses/{businessID}/ai/service-sessions` | Kamera veya görüntü işleme bileşeni. İşletme sahibi yetkisiyle `camera_key`, `started_at` ve `ended_at` gönderir. Aktif koltuk ataması yoksa `409` alır. |

Python tahmin komutları PostgreSQL'e sonuç yazar. Mobil uygulama yalnız Go API'sine bağlanır. Otomatik üretim için günlük yayın ve haftalık üretim/kapanış komutları sunucuda zamanlanır. İşletme kayıtlarının tamamlandığı saate göre kapanış ayarlanır. Yerel komutlar için [analiz kılavuzuna](analytics.md) bak.

Uygulama içi haftalık uyarılar `GET /api/businesses/{businessID}/alerts` ile listelenir ve `POST /api/businesses/{businessID}/alerts/{weekStart}/seen` ile görüldü olarak işaretlenir. Expo cihaz kaydı ve push gönderimi için aşağıdaki Haftalık uyarı bildirimleri bölümüne bak.

### Müşteri telefonu çakışması

Aktif müşterilerde telefon, işletme içinde rakam dışı karakterler çıkarıldıktan sonra son 10 haneye göre tekildir. Boş telefonlar ve silinen profiller kısıta girmez. Profil oluşturma, profil güncelleme, manuel ziyaret ve oturum onayında yeni müşteri oluşturma çakışırsa API `409` ve `Bu telefon numarası bu işletmede zaten kayıtlı` mesajını döndürür. Mobil form açık kalır ve girilen değerler korunur. Oturumun artık beklemede olmaması ayrı bir `409` durumudur.

### Haftalık uyarı bildirimleri

- `POST /push-tokens` Bearer oturumuyla `{"token":"ExponentPushToken[...]","platform":"ios"}` alır ve `204` döndürür. Platform `ios` veya `android` olmalıdır. Aynı token yeni hesapla kaydedilirse cihaz yeni hesaba bağlanır.
- `DELETE /push-tokens` Bearer oturumuyla `{"token":"ExponentPushToken[...]"}` alır. Yalnızca oturum hesabının kaydını kaldırır ve kayıt olmasa da `204` döndürür.
- En az bir işletmede sahip rolü olan kullanıcıya izin sorulur. Bildirim tıklamasında işletme için sahip erişimi doğrulanır, ardından `week_start` ile ilgili haftanın tahmin raporu açılır. İzin reddedildiğinde uygulama içi uyarılar kullanılabilir.

## Kamera atamaları ve yüz kaydı

Her işletmede mevcut Bearer oturumuyla aşağıdaki yollar kullanılır. Önek `/api/businesses/{businessID}`.

| Yöntem ve yol | İstek ve yanıt |
|---|---|
| GET `/chair-status` | Sahip tüm atanmış koltukları, çalışan kendi koltuğunu görür. `chairs` satırları üyelik, e-posta, durum ve saniye cinsinden süre içerir. Son 7 günlük `false_detections / reviewed` ve `corrected / suggested` oranlarında payda sıfırsa veri yoktur. |
| GET `/service-chairs` | Sahip için aktif üyeler. Satırda `membership_id`, `email`, `camera_key`, `stream_url` ve `assignment_id` vardır. Atanmamış kayıtta son üç alan null olabilir. |
| PUT `/service-chairs/{membershipID}` | Sahip `stream_url` ve önceki `assignment_id` ile ekler veya günceller. İlk atamada sürüm null. 200 güncel satır. |
| DELETE `/service-chairs/{membershipID}?assignment_id=…` | Sahip sürümle kaldırır. 204. |
| GET `/face-enrollment-sources` | Üye yetkili kameralarının `assignment_id` ve `label` alanlarını alır. |
| POST `/customers/{customerID}/face-enrollments` | `assignment_id` ve istemci üretimli UUID `request_id`. İlk istekte 202, tekrarda 200. |
| GET `/customers/{customerID}/face-enrollments/{id}` | İşi başlatan üye için 200 ve güncel kayıt durumu. |

Yüz kaydı yanıtı `id`, `status`, `expires_at`, `error_code` içerir. Durumlar `pending`, `succeeded`, `failed` ve `expired`. Ağ nedeniyle başlatma sonucu belirsiz kalırsa aynı ID ile durum sorgulanabilir. Çakışma kodları `camera_in_use`, `assignment_changed`, `enrollment_busy` ve `request_conflict`. Bekleyen oturumları inceleme, onay ve ret mevcut yolları kullanır.

### Oturum sınırı ve misafir müşteri

- Canlı koltukta yalnız aktif ve tutarlı eşleşmede `suggested_customer_name` ve varsa `last_services` gösterilir. Bu bir öneridir. Koltuk verisi 10 saniyede eskir. Uygulama ön plandayken en az 20 saniye çevrimdışı görülen kamera için bildirim kutusunda bağlantı düzelene kadar tek uyarı gösterilir. API hatası kamera kesintisi sayılmaz.
- `/chair-status` içindeki `unmatched` yalnızca üyeye atanmış, incelemeye açık, yüzü eşleştirilemeyen kamera oturumlarını sayar. Mevcut oturum push bildirimi bu durumda müşteri seçimini hatırlatır.
- `quick_services` güçlü eşleşmenin son görünür, iptal edilmemiş ziyaretindeki tüm hizmetler aktif olduğunda güncel fiyatlarla sunulur. İnceleme gerektiren aralıklar hariçtir. Hızlı onayda listeyi aynen, aynı sırada `service_ids`, önerilen `customer_id` ve `session_revision` ile gönder. Değişiklikte 409 sonrası listeyi yenile. Normal onay bu alanı göndermez.
- `GET /service-sessions` en çok üç erişilebilir müşteri adayını `candidates` alanında döndürür. `boundary_review` alanı `review` olduğunda `previous_session_id` ile önceki aralığı bul. `waiting` durumunda ilişkili incelemeyi bekle.
- `resolve-boundary` eski istemcilerin geçişi için tutulur. Yeni oturumlar doğrudan onaya açılır.
- `POST /service-sessions/{sessionID}/confirm` için `customer_id`, `new_customer` veya `create_guest: true` seçeneklerinden birini ve `service_ids` gönder. `samples_available` alanı geçici yüz örneği olduğuna işaret eder.
- `GET /customers?is_guest=true` yalnız misafirleri listeler. Müşteri yanıtındaki `is_guest` alanıyla profil türünü göster. Profil bilgileri tamamlanınca aynı müşteri ID'sini kullan.

- Bekleyen oturumlarda `match_reason` önerinin durumunu bildirir. Değerler `strong`, `ambiguous`, `no_match`, `insufficient_samples` ve `match_unavailable`.
- Oturum onayı `visit_id` ve `face_saved` döndürür. `face_saved` yeni profile örnek kaydedilirse veya onaylanan güçlü eşleşmede mevcut profil güvenle güncellenirse true olur.
- Reddederken yalnız hizmet verilmemişse `dismiss?session_revision=…&reason=no_service` gönder. Diğer retler için `reason` alanını boş bırak.
- Doğrulanan dönüşte ikinci aralık bitene kadar ilk oturum gizlenir. Bu sürede ilk kaydı onaylama ve reddetme istekleri 409 döndürür.
- `GET /face-enrollment-sources?self=1` üyeye ait kamerayı döndürür. Kendi çalışan yüz kaydı için `POST /employees/me/face-enrollments` ve `GET /employees/me/face-enrollments/{id}` müşteri yüz kaydıyla aynı istek ve yanıt biçimini kullanır.
- `DELETE /employees/me/face-enrollments` çalışanın örneklerini kaldırır ve bekleyen kaydını iptal eder. İşletme sahibi aynı işlemi `/employees/{membershipID}/face-enrollments` üzerinden ilgili aktif üye için yapabilir.
- İşletme sahibi `POST /employees/{membershipID}/face-enrollment-request` ile kamerası atanmış aktif üyeye uygulama içi kayıt isteği bırakır. Üye `GET /employees/me/face-enrollment-request` ile `requested` durumunu alır. Başarılı kayıt isteği kapatır.

- Oturum listesi `session_revision` döndürür. Onay isteğinin gövdesine ve ret isteğinin sorgu parametresine listede görülen sürümü gönder. Otomatik birleşme bu sürümü artırır. 409 yanıtında listeyi yenile. Önceki bekleyen kayıt dönüş doğrulanırken listeden geçici olarak çıkar.

### Müşteri kartı, öneri ve gün sonu

- `GET /customers/{customerID}/card` yanıtında `visit_count`, `average_spend`, `interval_days`, `last_visit`, `last_services`, `suggestions`, `note` ve `revision` bulunur. Kişisel notu başka hesaplara veya kalıcı mobil önbelleğe aktarma. Hizmet önerileri için `service_id` ile aktif kataloğa bağlan, güncel fiyatı kullan.
- `PUT /customers/{customerID}/note` gövdesinde `note` ve son okunan `revision` zorunlu. Boş metin notu temizler. En fazla 4000 karakter kabul edilir. Sürüm çakıştığında 409 döner.
- Patron `GET /customers/{customerID}/duplicates` ile kalacak profil için adayları alır. `items` içinden seçilen misafirin `customer_id` değerini `guest_id` olarak, `version` değerini aynen ve açık onaydan sonra `confirm: true` alanını `POST /customers/{customerID}/merge-guest` ile gönderir. 409 durumunda listeyi yenile ve bekleyen oturumları veya yüz kayıtlarını kontrol et.
- `GET /daily-summary?date=YYYY-MM-DD` için İstanbul takvimini kullan. `customers` benzersiz müşteri sayısı, `visits` ziyaret sayısı, `total_amount` gelir, `average_seconds` ölçülen oturumların ortalama süresi, `timed_visits` ölçüm sayısıdır. `peak_hours` en yoğun saatlerin başlangıçlarını, `peak_count` saat başına ziyaret sayısını verir.
