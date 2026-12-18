# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Aşağıda açık işler, problem tanımı ve uygulama yolu yer alır; tamamlanan maddeler incelendikten sonra listeden kaldırılır.

## Açık işler

### 1. Kamera entegrasyonu — uygulama talimatı

**Hedef:** İşletme sahibi bir üyeye telefon kamerası atar. Berber müşteri kartından yüz kaydı alabilir. Koltukta tamamlanan her güvenilir hizmet için yalnızca atanan berbere bir bekleyen oturum düşer. Kimlik belirsizse öneri boş kalır. Berber müşteriyi ve hizmetleri doğrulayınca mevcut ziyaret ve gelir akışı çalışır. Reddetme ziyaret oluşturmaz.

**Kapsam:** Okul projesinin ilk kurulumu tek işletme, tek geliştirme bilgisayarı, aynı yerel ağdaki bir veya birkaç sabit telefon ve tek Python sürecidir. Go API çok işletmeli kalır. İlk doğrulanacak yayın IP Webcam HTTP/MJPEG. RTSP için aşağıdaki aynı kaynak arayüzünü kullan. Bulut, NAT geçişi, cihaz kaydı, mobilde cihaz token’ı, ayrı izin/iptal ekranı ve otomatik ödeme kapsam dışı. Gelecekte bulut kullanılırsa yerel okuyucu ve güvenli aktarım ayrıca tasarlanır.

### Uygulama durumu

- HTTP/MJPEG okuyucu, koltuk durum makinesi, doğrulanmış ONNX modelleri, Go iç socket, SQLite olay kuyruğu ve mobil ekranlar geliştirildi.
- Geçici PostgreSQL ile kamera atama, yüz kaydı, aday bulma, olay tekrarı, yetki ve oturum onayı doğrulandı. 016’dan 017’ye geçişte eski kamera anahtarı ve yüz vektörü korundu.
- Açık doğrulamalar fiziksel telefonla yayın ve ekran kilidi, ROI ve eşik kalibrasyonu, gerçek cihazda mobil akış ve üretim tahmin çalıştırmasıdır. RTSP/H.264 ve HTTP/MJPEG sentetik yerel yayınlarla doğrulandı.

#### 1.0 Başlamadan önce

- [x] `AGENTS.md`, `README.md`, `docs/decisions/0001*`, `0002*`, `0004*` ve ilgili alt dizin talimatlarını oku. Git durumunu ve en son migration numarasını kontrol et. Mevcut kullanıcı değişikliklerini koru. Aşağıdaki kutuları yalnızca ilgili doğrulama geçince işaretle. Donanım yoksa otomatik testlere devam et, saha doğrulamasını açık bırak.
- [x] Mevcut davranışı önce çalıştır ve sonuçları kaydet. Başlangıç noktaları: `backend/cmd/api/main.go`, `backend/internal/{business,customers,visits}`, `backend/migrations/{001*,004*,009*,012*}`, `backend/cmd/api/{service_chairs,lifecycle}_test.go`, `mobile/src/{api,dashboard,management,visits}.js`. Dosyanın sonundaki tasarım ve test kuralları tüm aşamalarda geçerli.
- [x] Go yönetim, üyelik, veri, eşleştirme ve onaydan sorumlu. Yeni kamera ve kayıt işlerini `backend/internal/vision` altında topla. Mevcut müşteri ve ziyaret sorgularını kendi paketlerinde paylaş. `cmd/api` yalnızca yapılandırma ve bağlantıları kursun. Python yalnızca görüntü işlesin ve Go ile konuşsun. Python’a veritabanı erişimi verme.
- [x] Mevcut kullanıcı yetkili `/ai/customer-match`, `/ai/service-sessions`, manuel ziyaret, tahmin ve raporlama sözleşmelerini koru. Yeni yerel entegrasyon yolunu ADR 0004’e ek kararla belgele. Özellikle eski sahip yetkili olay gönderme yolu ve yeni süreç yetkisini ayrı test et.

#### 1.1 Önce gerçek kamera prototipi

1. [ ] Kök dizinde `vision/` oluştur. Python 3.11 sanal ortamı, CPU üzerinde OpenCV, NumPy ve ONNX Runtime kullan. Çalışan sürümleri sabitle. Modelleri açıkça çalıştırılan kurulum komutuyla indir, kaynak URL, lisans, sürüm ve doğrulanmış SHA-256 değerlerini manifestte tut. Başlangıçta bütünlüğü kontrol et. Model, sanal ortam, yerel ayarlar ve kuyruk dosyalarını Git dışında tut.
2. [ ] `python -m vision.probe` komutu yerel ortamdan `VISION_CAMERA_URL` okuyup API olmadan çalışsın. Telefonda IP Webcam sunucusunu başlat, sabit açıyla koltuğu karşıdan gör, ekran kilidinde yayın sürekliliğini kontrol et. Bilgisayarda aynı ağdan `http://192.168.1.50:8080/video` biçimindeki gerçek adresi doğrula. Önizleme yalnızca yerel, isteğe bağlı ve bellekte olsun. Kamera adresini, kareyi veya yüz verisini çıktıya yazma.
3. [x] Okuyucuyu tespitten ayır. Kamera başına tek okuyucu, zaman damgalı tek son kare, artan kare numarası kullan. Bir kareyi iki kez sayma. Birikmiş kareleri at. Başlangıçta 640×480, saniyede 2 örnek, yeterli kapasitede 3 örnek kullan. Bağlantı ve okuma zaman aşımı 3 sn. MJPEG akışında eksik JPEG’i at, kare boyutunu 2 MiB ve çözünürlüğü 1920×1080 ile sınırla. RTSP’de TCP, sınırlı tampon ve aynı zaman aşımını uygula. Akış açılmazsa diğer kameraları durdurma.
4. [x] Koltuk bölgesini (ROI) görüntü genişlik/yüksekliğine oranlı `[x1,y1,x2,y2]` olarak tanımla. Başlangıç `[0.25,0.15,0.75,0.95]`. Yerel önizlemede oturan kişinin omuz ve gövdesini kapsayacak, arkada duran berberi dışarıda tutacak şekilde ayarla. Değerler 0–1 arasında ve sıralı olsun. Kamera bazlı ayarı yerel dosyada `camera_key` ile sakla. Değişiklikte ilgili gözlemi sıfırla.
5. [x] Kişi tespiti için YOLOX-Tiny COCO ONNX, modelin referans ön işleme ve kutu çözümlemesini kullan. Kutuları özgün koordinatlara geri taşı. Başlangıç güven eşiği 0,50, NMS IoU 0,45. Yalnız person sınıfı, gövde merkezi (kutunun yatay ortası, üstten %45) ROI içinde ve kutunun en az %40’ı ROI ile örtüşüyorsa aday say. Tek aday DOLU, hiç aday yoksa BOŞ, birden çok aday veya geçersiz ölçüm BELİRSİZ. Yüzün kapanması tek başına BOŞ sayılmaz.
6. [x] Yüz için OpenCV Zoo YuNet ve SFace kullan. Aynı hizalama ve özellik çıkarma kodunu kayıt ve tanımada çağır. Yüz merkezi seçilen kişinin üst yarısında ve ROI içinde olsun. Birden çok uygun yüz varsa o kareyi at. Başlangıç filtreleri: tespit ≥0,90, özgün karede yüz genişliği ≥80 px, hizalanmış 112×112 gri kırpımda Laplacian varyansı ≥60 ve ortalama parlaklık 40–215. Beş yüz işaretiyle hizala. Sonlu, sıfırdan farklı 128 boyutlu vektörü L2 normalize et. Sürüm `sface-2021dec-yunet-2023mar-v1`. Ağırlık veya ön işleme değişirse yeni sürüm kullan.
7. [ ] Prototipte kayıt vektörünü yalnız RAM’de tutup aynı kişi, farklı kişi ve yüzü kapalı kişi dene. Boş koltuk, arkada çalışan berber, oturan müşteri ve kısa kalkış için durum geçişlerini izle. Sayısal süre, işlenen kare/s, gecikme ve hata sayısı ölç. Hedef kamera başına en az 2 güncel ölçüm/sn. Yetişmiyorsa önce kişi tespit girişini küçült ve yüz çıkarma sıklığını azalt, birikmiş kareleri işleme. Gerçek cihaz sonuçlarını 1.8’e işle.

**Prototip doğrulaması:** Sentetik HTTP/MJPEG ve RTSP/H.264 yayınlarında kare alımı doğrulandı. ROI ve yerel önizleme seçenekleri eklendi. Sabit modeller CPU üzerinde açıldı. Gerçek telefonla bağlantı, ekran kilidi ve model eşikleri saha testinde ölçülecek.

#### 1.2 Oturum durum makinesi

- [ ] Kameradan bağımsız, sahte saatle test edilebilir bir sınıf yaz. Süreleri monoton saatle ölç, gözlem anlarını UTC olarak tut. API zamanı RFC3339. Kamera başına ayrı durum, aday, sayaç ve kimlik belleği kullan. İlk açılışta ve uzun kesintiden sonra 5 sn kesintisiz BOŞ görmeden sistemi kurma. Böylece devam eden bir hizmetin ortasından eksik kayıt başlamaz. Önizlemede “Boş koltuk bekleniyor” göster.

| Durum | Gözlem | İşlem |
|---|---|---|
| Hazır | DOLU | İlk anı sakla, başlangıç adayına geç. |
| Başlangıç adayı | 25 sn sürekli DOLU | Aktif ol, ilk dolu anı `started_at` yap, bir UUIDv4 `event_id` üret ve atama sürümünü sabitle. |
| Başlangıç adayı | BOŞ veya BELİRSİZ | Adayı ve yüz örneklerini temizle, hazır duruma dön. |
| Aktif | BOŞ | İlk boş anı sakla, bitiş adayına geç. |
| Bitiş adayı | 45 sn sürekli BOŞ | `ended_at` ilk boş anıdır. Olayı kuyruğa bir kez yaz, belleği temizle, hazır duruma dön. |
| Bitiş adayı | DOLU | Bitiş adayını sil, aynı aktif oturumu sürdür. |
| Aktif veya bitiş adayı | BELİRSİZ | Bitiş sayacını sil, aktif oturumu askıya al. |

- [x] Yeni geçerli ölçüm 3 sn gecikirse, akış bozulursa veya model hata verirse BELİRSİZ uygula. Bağlantı hatasında okuyucuyu kapatıp 1, 2, 4, 8, sonra en çok 15 sn aralıklarla yeniden bağlan. Önceki kareyi kullanma. Son güvenilir ölçümden itibaren en çok 10 sn içinde dönerse aktif oturumu koru, BOŞ süresini sıfırdan başlat. Daha uzun belirsizlikte açık gözlemi düşür, boş koltuk bekle. Kesinti, süreç kapanışı veya atama değişikliği olay üretmez. Kuyruğa daha önce tamamlanmış olayları koru.
- [x] Ölçüm aralığını eşik kontrolünden önce denetle. Geç gelen tek kare 25 veya 45 saniyeyi dolduramaz. Örnek: 10:00:00 dolu, 10:00:25 aktif, 10:20:00 boş, 10:20:45 gönderim. Kaydedilen hizmet 10:00–10:20. 44 sn boşlukta geri dönen kişi aynı oturumu sürdürür. Bu kural hızlı müşteri değişimini birleştirebilir. Saha testinde iki ardışık müşteriyle bitiş eşiğini ölç.

#### 1.3 Veri modeli ve silme kuralları

- [x] Mevcut son migration 016. Sıra boşsa `backend/migrations/017_camera_integration.sql` oluştur, doluysa sıradaki numarayı kullan. Tek transaction, eski migration’lara dokunma. Hem boş veritabanında hem 016’dan veriyle yükseltmede doğrula.
- [x] `service_chairs` üzerinde mevcut PK `(business_id,membership_id)`, benzersiz `(business_id,camera_key)` ve üyelik FK’sini koru. Nullable `stream_url TEXT`, `assignment_id UUID NOT NULL DEFAULT gen_random_uuid()` ve `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()` ekle. `assignment_id` benzersiz olsun. Eski anahtarları aynen koru. Adresi boş eski kayıtları yönetimde “Adres gerekli” göster, okuyucuya gönderme. Yeni koltukta `camera_key` rastgele UUID metni olsun. URL değişince anahtarı koru, atama UUID’sini yenile. Aynı URL’ye tekrar kaydetme sürümü değiştirmesin. Normalize URL için işletme içinde benzersiz indeks ekle.
- [x] `service_sessions` tablosuna nullable `event_id UUID`, `source_assignment_id UUID` ve `event_hash TEXT` ekle. Üç alan birlikte dolu veya birlikte boş olsun. `UNIQUE(business_id,event_id)` ile tekrarı engelle. Geçmiş oturumu silinebilen koltuğa FK ile bağlama. Eski ve manuel kayıtlar çalışmaya devam etsin.
- [x] `face_enrollment_jobs` oluştur: `id UUID PK`, `business_id`, `customer_id`, `requested_by_membership_id`, `assignment_id`, `status`, `error_code`, `created_at`, `expires_at`, `finished_at`. Zamanlar TIMESTAMPTZ. İşletme ile müşteri ve isteyen üyeyi bileşik FK ile doğrula. Atama sürümünü geçmiş referansı olarak tut. İzinli durumlar `pending/succeeded/failed/expired`. Yalnız pending için işletme+atama ve işletme+müşteri üzerinde iki ayrı benzersiz kısmi indeks oluştur. Süre 30 sn. Yeni iş öncesi, durum sorgusunda ve worker sorgusunda süresi geçenleri atomik olarak expired yap. Sonuçları 24 saat sonra temizle. Bu tabloda görüntü veya vektör tutma.
- [x] `face_embeddings` için eski `consented_at` değerlerini koru, NOT NULL kısıtını kaldır. Ayrı izin ekranı bulunmadığından yeni kayıt için yapay onay zamanı yazma. Yeni nullable `enrolled_at TIMESTAMPTZ` ekle. En az bir tarih dolu olsun. Mevcut `customers/repository.go` eşleşme filtresini ve yeni sorguyu `revoked_at IS NULL AND (consented_at IS NOT NULL OR enrolled_at IS NOT NULL)` ile uyumlu yap. Silinmiş müşterileri dışla. Sürüm ve boyut uyumunu uzaklık hesabından önce denetle.
- [x] Başarılı kayıtta müşteri satırını kilitle, aynı müşterinin aynı sürüm eski aktif vektörlerini sil, yenisini ekle ve işi succeeded yap. Hepsi tek transaction. Hata halinde eski kayıt korunur. Başka sürümleri karıştırma. Müşteri silinirken işlerini ve tüm vektörlerini aynı transaction’da temizle. İşletme silme sırasına işleri bağımlı kayıtlardan önce ekle. Üye çıkarma/hesap kapatma sırasında ilgili bekleyen işleri başarısız yap ve koltuğu kaldır. Geçmiş oturum ve ziyaret sahipliğini değiştirme. Atama güncelleme/kaldırmada eski bekleyen işleri `assignment_changed` ile bitir.
- [ ] Yarışlarda ortak kilit sırası kullan: işletme, üyelikler ID sırasıyla, koltuk, müşteri, kayıt işi. Yalnız gerekli satırları kilitle. Silme ve güncelleme yollarını da bu sırayla kontrol et. Model çalıştırırken veya ağ beklerken DB transaction’ı açık tutma.

#### 1.4 Go API ve mobil sözleşme

Tüm yolların öneki `/api/businesses/{businessID}`. Mevcut `RequireAuth` ve aktif üyelik kontrollerini kullan. İşletmeyi URL’den al, gövdeden rol, kullanıcı veya işletme kabul etme. Kimliksiz 401, yetkisiz 403, görünmeyen kaynak 404, bozuk girdi 400, çakışma 409. Mevcut hata gövdesini koruyup makinece okunur `code` ekle. Sunucu hatasında ayrıntıları istemciye taşıma.

| Yöntem ve yol | Yetki ve istek | Başarılı yanıt |
|---|---|---|
| GET `/service-chairs` | Yalnız owner | 200, aktif üyeler (sahip dahil) için `[{membership_id,email,camera_key,stream_url,assignment_id}]`. Atanmamış alanlar null. |
| PUT `/service-chairs/{membershipID}` | Owner, aynı işletmede aktif üye. `{"stream_url":"192.168.1.50","assignment_id":null}`. Güncellemede ekrandaki sürümü gönder. | 200, güncel tek satır. |
| DELETE `/service-chairs/{membershipID}?assignment_id=…` | Owner, gösterilen sürüm zorunlu | 204. Zaten yoksa 204, farklı sürümde 409. |
| GET `/face-enrollment-sources` | Aktif üye kendi atanmış kamerasını, owner tüm yapılandırılmış kameraları görür. | 200, `[{assignment_id,label}]`. Etiket üyenin görünen adı veya e-postası. URL ve kamera anahtarı dönme. |
| POST `/customers/{customerID}/face-enrollments` | Müşteri kartına erişimi ve kaynak yetkisi olan üye. `{"assignment_id":"…","request_id":"…"}` | 202, `{id,status,expires_at,error_code}`. Mobilin tek deneme için ürettiği UUID iş ID’sidir. |
| GET `/customers/{customerID}/face-enrollments/{id}` | İsteyen aktif üye, müşteri erişimini tekrar doğrula | 200, aynı durum nesnesi. |

- [x] Adresi Go’da ayrıştır. Çıplak özel IPv4 veya IPv4:port girilirse HTTP, varsayılan 8080 ve `/video` ekle. Açık HTTP URL’de portsuz ise 80, boş yolda `/video`. RTSP’de varsayılan 554 ve açık yayın yolu kullan. Şema, sayısal IP, port ve yolu tek biçime getir. Port 1–65535. `192.168.1.50` ve `http://192.168.1.50:8080/video` aynı kayıt sayılır.
- [ ] Go ve Python’da yalnız kurulumda belirlenmiş özel kamera alt ağını ve izinli portları aç. Örnek `VISION_CAMERA_CIDR=192.168.1.0/24`, `VISION_CAMERA_PORTS=8080,554`. API makinesini, ağ/yayın adresini, loopback, link-local, genel IP, DNS adı, kullanıcı bilgisi, sorgu, fragment, geçiş dizini, kontrol karakteri, yönlendirme ve diğer protokolleri reddet. Okuyucu seviyesinde de hedefi sınırla, RTSP alt akışları dahil. Adresi kaydederken API kameraya bağlantı açmasın.
- [x] Benzersizlik ihlalini `camera_in_use`, eski sürümü `assignment_changed`, meşgul kaynağı `enrollment_busy` olarak dön. Aynı iş ID’si aynı istekle tekrarlanırsa mevcut durumu döndür. Farklı içerikte 409, başka kullanıcıya ait işte 404. Atamanın başka üyeye taşınması önce kaldırma, sonra yeni üyeye kaydetme yoluyla yapılır.

#### 1.5 Python ↔ Go iç bağlantısı

- [x] Aynı Linux/macOS makinesinde aynı kullanıcıyla çalışan süreçler için özel Unix domain socket kullan. `VISION_ENABLED=false` varsayılanı mevcut başlatmayı korusun. Açıldığında `VISION_SOCKET_PATH`, `VISION_BUSINESS_ID`, kamera ağı ve portları zorunlu. Socket dizini 0700, dosya 0600. Başka sürecin etkin socket’ini silme. Ayrı HTTP mux kullan, aşağıdaki uçları genel portta yayınlama. Go işletmeyi yalnız yerel yapılandırmadan alır. Üye ve işletme kimliğini worker seçemez. Aynı socket için tek worker’ı dosya kilidiyle garanti et. Windows geliştirmede iki süreci aynı WSL ortamında çalıştır.
- [x] İç JSON sözleşmesi aşağıdaki gibidir. Python istemcisine 3 sn zaman aşımı koy. Go’da JSON boyutunu 32 KiB ile sınırla. Bilinmeyen alanları reddet. Ham istek/yanıt, URL, müşteri bilgisi, model çıktısı ve embedding loglama. Genel sunucu erişim loglarında müşteri ve iş ID’leri yerine rota şablonu kullan.

| İç yol | İşlem |
|---|---|
| GET `/v1/work` | Her 2 sn’de `{cameras:[{camera_key,assignment_id,stream_url}],jobs:[{id,assignment_id,expires_at}]}`. Sadece aktif ve yapılandırılmış atamalar ile süresi geçmemiş pending işler. |
| POST `/v1/enrollments/{id}/result` | `{assignment_id,model_version,embedding}` veya `{assignment_id,error_code}`. Gövde müşteri ID’si içermez. İşten çöz. 200 güncel durum. |
| POST `/v1/match` | `{camera_key,assignment_id,model_version,embedding}` → 200 `{suggested_customer_id:42}` veya null. |
| POST `/v1/sessions` | `{event_id,camera_key,assignment_id,started_at,ended_at,suggested_customer_id}` → 201 `{session_id}`, aynı olay tekrarında 200 aynı ID. |

- [x] Go her yazmada atama sürümü, işletme ve aktif üyeliği transaction içinde doğrulasın. Kayıt sonucunda isteyenin erişimini yeniden kontrol et. Sonuç bir kez kesinleşir. Bitmiş işe tekrar yanıt verilirse durumu döndür, vektörü tekrar yazma. Süre aşımı, atama değişimi ve silmede geç gelen sonucu uygulama. Vektör için sabit sürüm, tam 128 sonlu sayı ve norm 1±0,01 denetle.
- [x] Worker her başarılı sorguda atamaları karşılaştırıp kaldırılan/değişen okuyucuyu kapatsın. 10 sn boyunca yapılandırma yenilenemezse gözlemi durdur, bellekten yüzleri at, geri dönüşte boş koltuk bekle. API kesintisinde kayıt işi yerel süre sonunda temizlensin. Kısa hatada boş atama listesi varsayma.
- [x] Eşleştirme sorgusunu **atanan üye** için çalıştır. Owner tüm aktif müşterilere, çalışan kendi oluşturduğu veya iptal edilmemiş ziyareti bulunan müşterilere erişir. Mevcut müşteri kartı ve `resolveCustomer` ile kapsamı doğrula. İç yolda owner kimliğine bürünme. Aynı müşterinin en küçük kosinüs uzaklığını al, iki farklı müşteriyi sırala. Yalnız en iyi uzaklık ≤0,55 ve ikinci varsa fark ≥0,10 ise aday döndür. Bunlar ilk saha değerleridir. Farklı boyutlu eski vektörlerin uzaklık operatörüne ulaşmasını test et.
- [x] Olay eklerken UTC zaman sırasını ve bitişin sunucu saatinden en fazla 5 sn ileride olduğunu denetle. Gövdeyi kanonik biçimde SHA-256 ile özetle. Önce işletme+olay ID’siyle mevcut kaydı ara. Aynı özetse önceki başarıyı dön, farklıysa 409. Yeni olayda aktif atamayı kilitle. Sürüm değişmişse 409, yeni üyeye yönlendirme. Öneri silinmiş veya erişim kalkmışsa null yap. Mevcut ziyaret paketinin ekleme mantığıyla pending oluştur. Eşzamanlı eklemede benzersiz kısıt ve `ON CONFLICT DO NOTHING` sonrası yeniden okuma kullan.
- [x] Listeleme ve onay anında da kamera önerisinin görünürlüğünü yeniden denetle. `visits/repository.go` içinde önerilen ID için mevcut özel onay yolunu incele. Yeni worker oturumunda bu yol kapsam kontrolünü atlamasın. Geçersiz önerinin adı ve ID’si dönmesin, atanmış berber başka müşteri seçebilsin. Eski sahip yetkili oturumların mevcut sözleşmesini regresyon testleriyle koru.

#### 1.6 Worker iş akışı ve teslim garantisi

1. [x] Kayıt isteği geldiğinde aynı okuyucunun yalnız istekten sonraki karelerini kullan. Aktif hizmet zorunlu değil. 10 sn boyunca tek kişi ve tek uygun yüz ara. En az üç geçerli kare al. Vektörler arası kosinüs uzaklığı 0,55’i aşarsa karışık örnekleri reddet. Uygun kareler arasından en yüksek keskinliğe, eşitlikte en yüksek tespit güvenine sahip tek vektörü gönder. Eski görüntüleri tutma. Aynı işin sonraki sorgularda yeniden başlamasını engelle.
2. [x] Başarısızlık kodları: yayın yok `camera_offline`, yüz yok `no_face`, birden fazla kişi veya tutarsız örnek `ambiguous_face`, yetersiz kalite `low_quality`, model yok `model_unavailable`. Başarılı veya başarısız sonucu iş süresi içinde aynı ID ile yeniden deneyebilirsin. Sonuç kesinleşince veya süre dolunca örnekleri RAM’den bırak. Kayıt sırasında normal kişi sayacı çalışır, aynı kareyle tanıma yapma. Kayıt tek başına oturum başlatmaz.
3. [x] Aktif oturumda saniyede en fazla bir uygun yüzü eşleştir. Son 5 geçerli yanıtta aynı müşteriden en az 3 olumlu yanıt ve başka olumlu kimlik yoksa öneriyi sabitle, yüz çıkarımını durdur. Çelişkili kimlikte öneriyi boş bırak. Yanıt gelmezse, model hazır değilse veya güven düşükse hizmet yine oluşur. Kişi tespiti çalışmıyorsa 1.2’deki BELİRSİZ kuralını kullan. Yeni oturuma önceki adayı taşıma.
4. [x] Tamamlanmış olay gövdesini ilk gönderimden önce yerel SQLite kuyruğuna atomik ekle. İşletme ve event ID benzersiz olsun. Dosya 0600, dizin 0700. Yalnız 1.5’teki oturum alanlarını tut. İşletme ayarı değişirse eski işletmenin kuyruğunu gönderme. Başarılı yanıtta sil. Ağ hatası, 429 ve 5xx için aynı gövde ve ID ile 1, 2, 4, 8, 16, sonra 30 sn aralıkla dene. Yeniden açılışta kaldığın yerden devam et. Kalıcı 4xx’te yeniden gönderme, yalnız hata kodu ve sayacı bildir. 24 saati geçen kaydı temizle ve kayıp sayısını bildir. Disk yazma hatasında sağlık durumunu bozuk göster, kaydı sessizce kaybetme veya yeni ID üretme.
5. [ ] Kapanış sinyalinde okuyucuları kapat, zamanlayıcıları durdur, açık hizmetleri tamamlanmış sayma. Yüz verisini diske, geçici dosyaya, hata izine, analitiğe veya kuyruğa yazma. Kişisel veri içermeyen sayaçlarla son kare yaşı, bağlantı durumu, örnekleme hızı, düşen gözlem ve bekleyen teslim sayısını yerel olarak izlenebilir yap.

#### 1.7 Mobil uygulama

- [x] `mobile/src/management.js` içinde yalnız owner için “Kamera atamaları” girişini mevcut navigasyona bağla. Üye listesini 1.4’ten yükle. Aktif üyeyi seç, kayıtlıysa adresi doldur, tek alanda IP veya yayın adresi al. Kaydet ve onaylı kaldırma eylemlerini sun. Boş adresi engelle. Çakışmada hangi işlemin gerektiğini Türkçe belirt. Eski sürümde listeyi yenile, kullanıcının taslağını sessizce ezme. Başarıda listeyi sunucudan yenile. Adresin kaydedilmesi bağlantının doğrulandığı anlamına gelmez.
- [x] Müşteri detayında “Kameradan yüz kaydet” eylemi ekle. Kaynak yoksa “Önce kamera atanmalı” göster. Tek kaynak otomatik seçilsin, birden fazlaysa üye etiketiyle seçim yaptır. “Koltukta tek kişi olsun ve kameraya bakın” yönlendirmesini göster. Her yeni başlatmada güvenli UUID üret. Aynı isteğin sonucu belirsizse aynı ID ile durumu sorgula. Çift dokunmayı kilitle.
- [ ] İş durumunu ön planda 2 sn arayla, eşzamanlı tek istekle sorgula. Başarı, hata veya süre aşımında dur. Ekrandan ayrılınca zamanlayıcı ve istekleri temizle. Geri dönünce aynı müşteri ve iş için sunucudan durumu yenile. İşletme değişimi veya çıkışta belleği temizle. Sunucu süresi dolunca son kez durumu sorgula. Ağ hatasını kayıt başarısı olarak gösterme. Hata kodlarını Türkçeye eşleştir ve terminal hatada yeni deneme sun.
- [x] `mobile/src/dashboard.js` ve `mobile/src/visits.js` zaten bekleyen sayısını, müşteri önerisini, saatleri, inceleme ve reddetmeyi destekliyor. Bunları kullan. Ekrana odaklanıldığında ve uygulama ön plana geldiğinde yenile. Bekleyen liste açıkken 10 sn aralıklı yenileme yap, işlem sırasında durdur. Öneri değiştirilebilir, önerisiz oturumda mevcut müşteri seçimi veya yeni müşteri girişi gereklidir. UTC saatlerini mevcut yerel biçimle göster. Başarıda liste, sayaç, ziyaret ve gelir verilerini mevcut yenileme yoluyla güncelle.
- [x] Onay ve ret yalnız atanmış aktif üyeye açık kalsın. Mevcut `/service-sessions/{sessionID}/confirm` ve `/dismiss` kullanılsın. Hizmet fiyatı, ziyaret zamanı, tek transaction, `can_edit` ve erişim kurallarını koru. Tekrarlı veya sonucu belirsiz onayda önce listeyi yenile. Başka bir ziyaret oluşturma.

#### 1.8 Test, kalibrasyon ve teslim

Her aşamada ilgili testleri çalıştır. Gerçek kamera gerektiren testleri otomatik testlerden ayır. Otomatik testlerde sentetik vektörler, sahte saat, sahte okuyucu ve geçici DB kullan. Gerçek müşteri verisi veya kamera kaydı depoya girmez.

| Doğrulama | Geçme koşulu |
|---|---|
| Python birim | 24,9/25 sn doluluk, 44,9/45 sn boşluk, ilk boş bekleme, kısa kalkış, donmuş kare, yarım JPEG, 10 sn ve daha uzun kopma, yeniden başlama, iki bağımsız kamera. Zamanlar ilk gözleme ait, kesintide sahte bitiş yok. |
| Yüz | Sıfır vektör, NaN, yanlış boyut/sürüm, çoklu yüz, bulanıklık, eşik sınırları, ikinci adayla yakın fark, çelişen oylar ve model kaybı. Yanlış öneri yok, geçerli hizmet kaybolmuyor. |
| Go + PostgreSQL | İki işletme, owner ve iki çalışanla yetki matrisi. Aynı adres farklı yazımla, aynı anda iki atama, çıkarılmış üye, eski atama sürümü, özel ağ dışı hedef, yönlendirme ve genel porttan iç uç erişimi reddedilir. |
| Kayıt yaşam döngüsü | Eşzamanlı iki istek, aynı isteğin tekrarı, zaman aşımı, geç sonuç, müşteri/işletme silme ve çalışan çıkarma. Başarısız yenilemede eski vektör kalır. Silmeden sonra iş veya vektör geri oluşmaz. |
| Sahte worker ile uçtan uca | Gerçek Go iç mux ve DB üzerinden atama → kayıt → eşleşme → olay → liste → onay. Yanıt kaybı ve paralel tekrar dahil tek oturum, tek ziyaret, hizmet fiyatları toplamı kadar gelir. Ret ve bekleme sıfır gelir. Önerisiz oturum elle tamamlanır. |
| Mobil | Owner/çalışan görünürlüğü, boş durum, hatalı ağ, çift tıklama, işletme değişimi, arka plan, durum yenileme, isteğin belirsiz kalması ve onay/ret yarışları. Mevcut tasarım ve manuel ziyaret akışı korunur. |
| Gizlilik | Test logları, SQLite, geçici klasörler, hata çıktıları ve Git değişikliklerinde kare, vektör veya kimlik bilgisi bulunmaz. SQLite’ta yalnız bekleyen olayın gerekli ID ve zamanları tutulur. |

**Saha sırası**

1. [ ] Önce gerçek telefonla 1.1’i doğrula. Sonra geçici test işletmesinde migration → Go iç socket → Python worker → mobil akışını başlat. Kamera IP’sini atadıktan sonra boş koltukla kur, müşteri kartından kayıt al ve hizmeti bitir. Berberde öneriyi, zamanları ve onay sonrası tutarı kontrol et.
2. [ ] En az 10 kayıtlı ve 10 kayıtsız denemeyi farklı ışık/açılarda yap. Ayrıca 5 dk boş koltukta berberin geçtiği senaryoyu, 5 sn ve 20 sn yayın kesintisini, kısa kalkışı, peş peşe iki müşteriyi ve gönderim sırasında API yeniden başlatmayı dene. Hedef: kesintisiz denemelerde hizmet başına bir oturum, boş koltukta sıfır olay, sıfır yanlış müşteri önerisi, kayıtlı denemelerin en az 8’inde doğru öneri. Uzun kopmada yarım oturum düşmemeli.
3. [ ] Önce açı ve ROI, sonra kişi eşiği ve süreler, son olarak yüz kalitesi ve uzaklık eşiğini tek tek ayarla. Yanlış öneride mesafe üst sınırını düşür veya ikinci aday farkını artır. Ayrı denemelerde tekrar ölç. Yanlış eşleşme sürerse öneriyi devre dışı bırakıp manuel akışı koru, yüz kabul maddesini açık bırak. Sonuçları cihaz, model sürümü, eşikler, sayılar ve gecikmeyle anonim kaydet. Bu örneklem okul demosu içindir.
4. [ ] README’ye kurulum, modeller, örnek yerel ayarlar, başlatma/durdurma, kamera testi ve hata giderme komutlarını ekle. `.env.example`, Swagger, mobil API dokümanı, karar kaydı ve varsa yerel Postman koleksiyonunu güncelle. Postman’ı Git’e ekleme. `python -m vision` worker’ı, `python -m vision.probe` prototipi çalıştırsın. Özellik kapalıyken mevcut başlatma ve manuel kullanım çalışmalı.
5. [ ] Aşağıdaki test komutlarına ek olarak vision sanal ortamında proje kökünden `python -m unittest discover -s vision/tests -p 'test_*.py'` çalıştır. Testlerin gerçekten keşfedildiğini doğrula. `git diff --check` ve değişen dosya listesini incele. Tamamlanan adımlar, test sayıları, saha sonuçları ve doğrulanamayan maddeleri kısa raporla. Tüm kabul ölçütleri geçmeden kamera işini listeden kaldırma.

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
