# Kamera ve hizmet oturumları

Önce [yerel kurulumu](installation.md) tamamla. Kamera olmadan da ziyaret kaydedebilirsin. Kamera ile başlatılan oturumlarda müşteri ve hizmetleri atanan berber onaylar. [Koltuk ataması ve oturum kuralları](decisions/0004-fixed-service-chairs.md)

## Kamera kurulumu ve günlük kullanım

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

## Müşteri kartı ve gün sonu

- **Müşteriler → müşteri adı** altında son hizmetleri, ziyaret başına harcamayı ve farklı ziyaret günleri arasındaki ortalama süreyi incele. Özel notu yalnızca yazan üye görebilir. Patron tüm ziyaretleri, çalışan kendi ziyaretlerini görür.
- Mevcut müşteriye ziyaret eklerken veya oturum onaylarken son beş ziyaretin en sık kullanılan üç aktif hizmeti güncel fiyatlarla önerilir. Eşitlikte son kullanım sırası geçerlidir. Hizmeti seçmek için dokun.
- **Ana ekran → Gün sonu özeti** üzerinden bugün ve dünü karşılaştır. Gelir, tekil müşteri ve yoğun saatler İstanbul saatine göre ziyaret kayıt zamanını kullanır. Süre ortalaması yalnızca onaylanmış kamera oturumlarını kapsar. İptaller dışarıda kalır.
- **Patron → Müşteriler → kalacak profil → Mükerrer misafirleri kontrol et** yolunu izle. En az üç ayrı yüz örneği çifti uyuşan aynı işletmedeki misafirler listelenir. İki profilin tarihlerini, ziyaret sayılarını ve son hizmetleri kontrol et. Emin olmadığın kayıtları ayrı bırak. Onay geri alınamaz. Ziyaretler yeniden oluşturulmadan taşınır, özel notlar aynı yazarda kalır ve kalacak profilin yüz kaydı korunur. Kapatılan misafirin yüz örnekleri silinir.

## Şüpheli oturumları kontrol etme

**Bekleyen oturumlar → Şüpheli** bölümünde kamera kaydının neden ayrıldığını ve tarihini görebilirsin. Gerçek bir hizmetse **Bekleyenlere taşı** ile normal müşteri seçimine dön. Hizmet verilmediyse **Reddet → Hizmet verilmedi** seçeneğini kullan. Otomatik sınıflandırma ziyaret veya gelir oluşturmaz, kaydı silmez.

Kamera, yüz tanıma ve 25 saniyelik başlangıç kontrolü bittikten sonra hizmet işaretlerini değerlendirir. Tek başına oturan, yüzü kayıtlı olmayan bir müşteri normal akışta kalabilir. En az 1 dakika ve 5 dakikadan kısa süre boyunca çoğunlukla ayakta görünen, eşleşmesi ve belirgin bir yakın etkileşimi olmayan kişiler ayrılabilir. Müşteri moladan dönerse iki hizmet parçası birleştiğinde, aradaki kısa ve zayıf belirtili kayıt ayrıca kontrol edilir. Daha önce gönderilmiş bir bildirim geri alınamaz. Kamera açısı nedeniyle yanlış sınıflandırma mümkündür.

5 dakikadan kısa şüpheli oturumlar bitişten 15 dakika sonra **Arşiv** sekmesine geçer. Buradan gerçek kayıtları geri taşıyabilirsin. Normal onay bekleyen kısa hizmetler ve sunum denemeleri bu kuraldan etkilenmez.

**Şüpheli** veya **Arşiv** sekmesinde **Toplu reddet** düğmesine dokun. En fazla 100 kayıt seçip onayla. Seçilen kayıtlar hizmet verilmedi olarak işaretlenir. Bu işlem geri alınamaz.

## Mobil oturum bildirimleri

Test APK’sında bildirim iznini ver. Uygulama açıkken seçili işletmede sana atanan bekleyen oturumlar 10 saniyede bir kontrol edilir. İlk yüklemedeki eski kayıtlar için bildirim gönderilmez. Uygulama arka plandayken oluşan oturumlar geri dönünce kontrol edilir. Bildirime dokununca ilgili oturum açılır.

Arka planda anlık push için Expo projesine Android FCM v1 kimlik bilgilerini ekle. GitHub Actions için `EXPO_PUBLIC_EAS_PROJECT_ID` değişkenini ve `ANDROID_TEST_GOOGLE_SERVICES_JSON` secret’ını tanımla. Secret olarak `com.barbershop.management.test` için Firebase’den indirilen istemci `google-services.json` içeriğini kullan. Servis hesabı özel anahtarını APK’ya ekleme. İki değerle derlenen APK yerel kontrol yerine Expo push kullanır.

## Mobil koltuk takibi

Ana ekranda patron tüm atanmış koltukları, çalışan yalnız kendi koltuğunu görür. Kamera bağlıysa koltuk durumu ve varsa hizmet süresi görünür. Telefon görüntü veya kamera adresi almaz. Vision yaklaşık 2 saniyede bir durum gönderir. API 10 saniye boyunca haber alamazsa koltuğu çevrimdışı gösterir. Mobil ekran açıkken yaklaşık 4 saniyede bir yenilenir.

**Bekleyen oturumlar → Reddet → Hizmet verilmedi** ile yanlış kamera algılamasını bildir. Başka bir nedenle reddediyorsan **Diğer neden** seç. Ana ekranda son 7 günde incelenen kamera oturumlarının kaçında hizmet verilmediği ve onaylanan güçlü önerilerin kaçında müşterinin değiştirildiği gösterilir. Bunlar berberin kararlarına dayanır. Kamera tarafından hiç algılanmayan hizmetleri ölçmez. Ölçüm 028 migration sonrasındaki değerlendirmelerle başlar.

## Yerel kamera test paneli

Terminalde “Kamera testi” adresi göründüğünde aynı bilgisayarda [kamera test panelini](http://127.0.0.1:8765) aç. Kamera listesi boşsa mobilde **Yönetim → Kamera atamaları** üzerinden telefonun yayın adresini kaydet. Tarayıcıyı kapatsan da mobil uygulama ve kamera takibi çalışır. Paneli kapalı başlatmak istersen `VISION_PANEL=0 ./scripts/start.sh` kullan. Tüm servisleri `./scripts/start.sh stop` ile durdur.

- Güçlü eşleşmede **Yüz ve eşleşme** ve **Yüz takibi** alanlarında müşterinin adı ve kayıt numarası görünür. **Sunum modu** düğmesi müşteri adını ve kamera listesindeki hesap ve işletme adlarını gizler, teknik bölümü kapatır. Görüntü ve müşteri numaraları görünür kalır. Sunumdan çıkınca **Teknik ayrıntılar** altında model durumlarını, atamayı ve ölçümleri inceleyebilirsin. Bu seçim oturum sürelerini değiştirmez.
- Tek kamerayı seç. Yeşil kutu seçilen kişiyi gösterir. Renkli yüz çerçevelerinin numaraları **Yüz takibi** kartındaki noktalarla eşleşir. Numaralar yalnızca önizlemede hareket ve konuma göre verilir. Yüzler kesiştiğinde veya görüntüden çıktığında değişebilir. Rolü doğrulanamayan yüzlerde “Rol belirsiz” görünür. Boş koltuk yeşil, dolu kırmızı, belirsiz sarıdır. Sayaçlar doğrudan servisin 5, 25 ve 45 saniyelik ölçümlerini izler. Panel en güncel görüntüyü saniyede en fazla 20 kez alır. Oturum analizi saniyede 2 kez çalışır. Görüntü 3 saniye boyunca yenilenmezse gizlenir. Okuyucu 5 saniyelik kesintide yeniden bağlanır.
- Takılma olursa paneldeki kare hızını, son kare yaşını ve kesinti sayısını kontrol et. Telefonda önce 640×480 veya 1280×720 MJPEG ve 15–20 kare/sn dene. Dikey çözünürlükler de desteklenir. Uzun kenar en fazla 1920, kısa kenar en fazla 1080 piksel olmalı.
- **Koltuk seçimi** alanı gövdenin seçildiğini, uzak kaldığını veya birden fazla olası müşteri görüldüğünü gösterir. Kamerayı sabitle, koltuğu ortala ve oturan kişinin omuzlarıyla üst gövdesini kadraja al. Bekleme alanını ve ayna yansımalarını mümkün olduğunca dışarıda bırak. Sistem oturma durumunu gövdenin konumu, boyutu, hareketi ve varsa yüz boyutundan tahmin eder. Tek görüntüden kesin mesafe ölçemez.
- Denemede bir kişi arkada beklerken önce 5 saniyelik boşluk kontrolünü izle. Müşteri oturunca 25 saniye sonunda tek oturum açılmalı. Arkadaki kişi yerinde kalırken müşteri kalkarsa 45 saniyelik bitiş sayacı çalışmalı. İki gövdeye de ait olabilecek bir yüz kimlik örneği olarak kullanılmaz.
- **Çalışan kontrolü** alanında kayıtlı çalışan tek başınayken “Çalışan tanındı” durumunu kontrol et. Böylece başlangıçtaki 5 saniye tamamlanabilir. Aktif hizmette çalışan görüşü kapatırsa sistem müşterinin dönüşünü bekler. **Oturum yüz örnekleri** alanında en az üç tutarlı örnek gerekir.
- Hesap e-postası ve rolü, yüz kaydı, son beş oy (∅ eşleşme yok), kosinüs mesafesi ve teslim sonucunu kontrol et. Son oturumun onay durumu yaklaşık iki saniyede bir sunucudan alınır. Bu durum mobil ekranın açıldığını göstermez. Deneme sırasında gerçek oturumlar oluşabilir.
- Panel yalnızca 127.0.0.1 üzerinde çalışır. Bilgisayardaki diğer kullanıcılar da işletme ve müşteri bilgilerini görebileceği için yalnız güvenilir geliştirme bilgisayarında test verisiyle kullan. Panel görüntüyü ve son 32 olayı bellekte tutar. Normal kayıt ve teslim kuyruğu çalışmaya devam eder.
