# BarbershopCustomerManagement — Güncel TODO

> Tamamlanan maddeleri silme. Her aşamada ilgili testleri çalıştır, yalnız doğrulanan işi `[x]` yap ve kanıtını aynı commit içinde yaz. Kısmen tamamlanan işi böl. Fiziksel cihaz ve üretim kontrollerini gerçekten yapılana kadar açık tut. Mola, birleştirme ve onayda §4 önceliklidir. §1 ve §3’te işaretlenmiş manuel inceleme adımları önceki sürümü belgeler.

> Çalışan yüz kaydı ve bildirim kutusunda §5 önceliklidir. §3 ve §4’te tamamlanmış davet ve “Bu sen misin?” davranışları eski sürümü belgeler.

## Uygulama ve doğrulama kaydı

## 1. Kamera oturumları, yüz eşleştirme ve kalıcı misafirler

**Hedef** — Bir hizmet için doğru berbere tek bekleyen oturum düşsün. Koltuğa kimin oturduğunu takip et, geçmiş müşteri kaydını ayrıca ara. Kayıtlı yüzü olmayan müşteri de hizmet alabilsin. Ziyaret ve gelir yalnız berber onayıyla oluşsun.

**Uygulama durumu** — Koltuk adayı seçimi, yerel dönüş kontrolü, sınır incelemesi, çoklu yüz kaydı, en fazla üç müşteri adayı ve misafir akışı kodlandı. Migration dosyaları 018–021 olarak ayrıldı. PostgreSQL entegrasyonu, sentetik dönüş senaryoları, misafirin beş ziyaretlik geçmişi ve Android paketleme doğrulandı. Gerçek telefonla eşik kalibrasyonu ve üretim tahmin doğrulaması açık. Bekleyen sınırın hızlı serbest bırakılması özel socket isteğine bağlıdır. İstek ulaşmazsa 24 saatlik süre uygulanır.

### 1.1 Başlangıç ve değişmeyecek davranışlar

Her değişiklikten önce AGENTS.md, README.md ve ilgili mimari kararları oku. Git durumunu, son migration numarasını ve ilgili testlerin başlangıç sonucunu kontrol et.
- [x] Tek örnekli kayıt, her dolulukta eski oturuma dönüş ve iki müşteri sınırı yerine çoklu kayıt, yerel kimlik karşılaştırması ve üç farklı aday desteği eklendi. İlk 25 saniyenin ölçümleri de kullanılıyor. Kesilen başlangıç adayının oyları temizleniyor (bb398ce).
- [x] Mobilde kamera IP atamasını, tek Python sürecinde birden fazla işletmeyi, özel Unix socket bağlantısını ve `./scripts/start.sh` ile otomatik açılan yerel paneli koru. Yeni zorunlu ayar, GPU gereksinimi veya demo modu ekleme. Canlı görüntü en fazla 20 kare/sn, koltuk analizi 2 kare/sn kalsın. Panel kapalıyken de tüm kararlar aynı çalışsın.
Sürekli kural — Yalnız Go veritabanına erişsin. Her kamera için işletme ve atama sürümüyle ayrılmış durum tut. Yüz verisini mobil yanıta, panele, loglara, analitik çıktıya, SQLite kuyruğuna veya Git'e yazma. Ham görüntü saklama. Gerçek kişiyle denemelerde biyometrik veri işlemenin koşullarını önceden doğrula. Eğitim projesi olduğunu otomatik izin sayma, yapay izin tarihi üretme.

### 1.2 Koltukta oturan kişiyi seç

- [x] `vision/detection.py` içinde kişi tespiti, koltuk adayı seçimi ve yüzün gövdeyle ilişkilendirilmesini ayrı test edilebilir fonksiyonlara ayır. Kamera sabit, aynanın yanında ve müşteriye yakın kabul edilsin. Mevcut kamera bazlı ROI ayarını içeride kullan. Mavi çerçeveyi geri getirme.
- [ ] Kişi kutularını görüntü sınırlarına kırp ve 0–1 aralığına dönüştür. Mevcut kişi güveni ≥0,50, gövde merkezi ROI içinde ve kutunun en az %40'ı ROI ile örtüşüyor şartlarını koru. İlk denemede genişliği görüntünün %20'sinden veya yüksekliği %30'undan küçük gövdeleri uzak say. Bu yeni oranları tek yerde sabit olarak tanımla ve fiziksel testle doğrula.
- [x] Adayları sıralarken ROI merkezine yakınlık, görünen gövde alanı ve önceki güvenilir kutuyla örtüşmeyi kullan. Başlangıç puanı = 0,35 × merkez yakınlığı + 0,30 × boyut + 0,35 × IoU. Merkez yakınlığı için ROI yarı köşegeniyle normalize edilen uzaklığı 1'den çıkar, boyut için kutu alanını ROI alanına böl. İkisini de 0–1'e sınırla. Önceki kutu yoksa ilk iki ağırlığı toplamlarına böl. İlk iki puanın farkı 0,15'ten azsa BELİRSİZ döndür. Eski kutuyu doğrulanmış boşlukta temizle.
- [ ] Oturmayı, sabit koltuk konumunda kalan yakın gövdeyle tahmin et. İlk 2 saniyede gövde merkezinin hareketi görüntü köşegeninin %10'unu aşarsa aday süresini yeniden başlat. Sabitlenirse bu 2 saniyeyi 25 saniyeye dahil et. Yüz büyüklüğünü yalnız destekleyici yakınlık işareti olarak kullan. Tek kameradan kesin mesafe veya gerçek oturma pozu çıktığını varsayma.
- [ ] Arka plandaki küçük kişi, yalnız kafa veya yansıma doluluk oluşturmasın. Berber geçerken müşteri hâlâ seçilebiliyorsa mevcut izi sürdür. Örtüşme nedeniyle seçim güvenilmezse BELİRSİZ kullan. Geçerli görüntüde uygun gövde yoksa BOŞ, tek güvenilir gövde varsa DOLU. Yüzün kapanması tek başına BOŞ değildir. Paneldeki mor kutular tüm görüntüde görünebilir. Kimlik için sadece seçilen gövdenin üst yarısında ve ROI içinde tek uygun yüz kullan.

### 1.3 Oturum boyunca aynı kişiyi takip et

- [x] `vision/session.py` zaman ve geçişlerden, `vision/worker.py` örnek toplama ve teslimden sorumlu olsun. Kişi karşılaştırmasını `vision/identity.py` içinde saf fonksiyonlarla uygula. Geçici profilin veritabanında müşteri kaydı gerektirmemesi şart. Öneri sabitlense bile yerel kimlik kontrolünü sürdür. Her karede Go'ya istek gönderme.
- [ ] Başlangıç adayından itibaren saniyede en fazla bir kaliteli yüz örneği al. Aynı kareyi iki kere sayma. Birbiriyle tutarlı en iyi 3–5 örneği RAM'de tut. İlk güvenilir kümeyi referans olarak sabitle. Yeni veya çelişkili yüzleri bu kümeye ekleme. Geri dönüş adayının örneklerini ve oylarını ayrı tut. Geçici izleri atama değişimi, iptal ve işlem sonunda temizle.
- [x] Yalnız aynı model sürümüne ait normalize 128 boyutlu vektörleri karşılaştır. Bir örnek için referans örneklerine kosinüs uzaklıklarının medyanını kullan. **Saha testi için başlangıç değerleri** olarak ≤0,45 aynı kişi, ≥0,65 farklı kişi, arası belirsiz kabul et. En az 3 referans ve son 5 geçerli ölçümde en az 3 tutarlı oy iste. Karşıt güçlü oy varsa belirsiz kal. Düşük kalite, görülmeyen yüz veya veri tabanında eşleşme olmaması farklı kişi kanıtı sayılmasın.
- [x] Zamanı monoton saatle ölç. Olay zamanlarını UTC olarak gönder. Başlangıçta 5 saniye kesintisiz boş koltuk bekle. 25 saniye güvenilir dolulukta ilk dolu anıyla oturum aç. İlk boş anını sakla. 45 saniye kesintisiz boşlukta bu ilk boş anıyla bitir. Bekleme sürelerini hizmet süresine ekleme.

| Gözlem | Uygulanacak karar |
|---|---|
| Ahmet kalktı, 45 saniye dolmadan biri oturdu | Hemen eski oturuma dönme. İlk boş anını, eski kimliği ve öneriyi koru. Yeni kişinin ilk dolu anını kaydet, ayrı doğrulama başlat. |
| Ahmet olduğu doğrulandı | Aynı olay kimliği, başlangıç ve öneriyle devam et. İkinci olay üretme. Karar 45. saniyeden sonra çıksa da kişinin geri geldiği anı esas al. |
| Ferhat olduğu doğrulandı ve koltukta en az 5 saniye sabit kaldı | Ahmet'i ilk boş anında bitir ve bir kez kuyruğa al. Ferhat'ın 25 saniyesini ilk oturduğu andan say. Yeni olay kimliği ve boş oy geçmişi kullan. Ferhat erken kalkarsa ikinci hizmet oluşturma. |
| Kişi kısa süre görünüp ayrıldı | Eski profili değiştirme. Geçiş olduğu doğrulanırsa ilk boş anını koru. Güvenilmez ölçümleri kesintisiz boşluk olarak sayma. |
| İki müşteri arasında BOŞ kare yakalanmadı | Yalnız yüz değişimiyle bölme. Önce eski gövde izinin kaybı ve yeni sabit gövde, ardından farklı kişi oyları gerekli. Sınır olarak yeni izin ilk anını kullan. Örtüşme veya berberin eğilmesiyle bölme. |
| Yeni gövde 25 saniye kaldı, kimlik hâlâ belirsiz | Eski müşterinin kimliğini yeni kişiye taşıma. İki zaman aralığını ilişkilendirip “Aynı müşteri devam mı etti?” incelemesine bırak. İki ziyaret otomatik oluşturma. |
| Yüz örtülü, aynı gövde kesintisiz izleniyor | Mevcut oturumu sürdür. Kimlik profilini güncelleme. |
| Kamera kesildi veya ölçüm gecikti | 3 saniyede BELİRSİZ uygula. Kesintiyi boşluk sayma. En fazla 10 saniyede dönerse aktif izi koru ve kesintisiz sayaçları yeniden başlat. Daha uzunsa geçersiz gözlemi düşür, tekrar 5 saniye boşluk bekle. Tamamlanmış olayları koru. |

- [x] Belirsiz değişimde eski aralığı ilk boş anında kapat, yeni aralığa `previous_event_id` ekle. Eski olayı ilk teslimde `boundary_review=waiting` ile gönder. İkinci olay geldiğinde iki satırı aynı transaction içinde review durumuna al. Yeni aralık bitene kadar önceki aralığı tek başına onaylatma. Yeni olay ulaşmazsa 24 saat sonunda eski aralığı tek başına incelemeye aç. Yeni iz uzun kesintiyle düşerse 24 saati beklemeden eski aralığı serbest bırakmak için aynı atama ve olay kimliğiyle özel socket üzerinden iptal bildirimi gönder. Sonradan gelen olay sonuçlanmış kaydı değiştirmesin. Aynı kişi seçilirse tek hizmet aralığında birleştir, farklı kişi seçilirse ayrı onaylat. İşlemi tek transaction'da, aynı işletme, atama ve atanmış üye için yap. Birleştirilen ikinci kaydı tekrar onaylatma. Zincir oluşursa en eski sınırdan başla. Bu akışın mobil desteği hazır olmadan yeni olay türünü etkinleştirme.

### 1.4 Veri modeli ve geriye uyumluluk

- [x] 018–021 ayrı migration dosyaları olarak uygulandı. Boş PostgreSQL veritabanında migration zinciri geçti.
- [ ] 017 sürümünden örnek müşteri, yüz ve ziyaretlerle yükseltmeyi ayrıca doğrula.
- [x] `customers.is_guest BOOLEAN NOT NULL DEFAULT false` ekle. Mevcut kayıtları ada bakarak sınıflandırma. Misafir için telefon NULL kalsın. Mevcut NOT NULL ad alanına aynı transaction içinde INSERT RETURNING id sonrası “Misafir #<id>” yaz. Arama ve filtreleme için işletme kapsamını koru. Aynı adı taşıyan normal müşteriyi misafir sayma.
- [ ] `face_embeddings` zaten aynı müşteriye birden fazla satır alabiliyor. Aynı sürümde en fazla 5 aktif örnek kuralını müşteri satırını kilitleyerek uygula. Silinmiş, iptal edilmiş, uyumsuz sürüm veya boyuttaki örnekleri tüm aramalardan çıkar. Eski tek örnekli kayıtlar çalışmaya devam etsin.
- [x] Adayları `service_session_candidates(business_id, session_id, customer_id, rank)` tablosunda tut. Oturum ve müşteriye işletme dahil bileşik FK, oturum başına benzersiz müşteri ve sıra, sıra için 1–3 kontrolü koy. Silme ve anonimleştirmede ilgili adayları temizle. Onay veya rette geçici adayları kaldır. Mevcut `suggested_customer_id` alanını yalnız güçlü tek öneride doldur.
- [x] `service_sessions` için nullable `previous_event_id UUID`, `boundary_review` (none/waiting/review/separate/merged) ve nullable `merged_into_session_id` ekle. Eski kayıtlar none olsun. Önceki olay henüz teslim edilmemişse ilişkiyi beklet, yeniden teslimi destekle. Birleştirme sırasında ikinci satırı mevcut durum kısıtlarına uygun olarak dismissed yap, gerekçeyi merged ile ayır. Geliri ve ziyareti yalnız ilk satırdan üret. Mevcut olay kimliğini ve tekrar kontrolü için kullanılan hash'i değiştirme.
- [ ] Yeni bağımlılıkları işletme silme, müşteri silme, üyelik kaldırma ve hesap kapatma yollarında kontrol et. Müşteri silindiğinde kalıcı yüz örnekleri ve bekleyen önerileri temizle. Geçmiş ziyaret tutarlarını koru. Başka işletmeden aynı kimliklerle erişim testleri ekle.

### 1.5 Yüz kaydı ve geçmiş müşteriyle eşleştirme

- [x] `mobile/src/cameras.js` içindeki müşteri kartından kayıt akışını koru. Tek sabit kameradan 10 saniyede doğal baş hareketlerini örnekle. Önden ve hafif sağ/sol bakışları tercih et, baş çevirmeyi zorunlu kılma. Aynı görüntünün kopyasını çoğaltma. Yüz genişliği ≥80 piksel, güven ≥0,90, netlik ≥60 ve parlaklık 40–215 kontrollerini kayıt ve tanımada ortak kullan.
- [ ] En az üç ayrı kaliteli ve tutarlı ölçüm iste. Önce en net örneği seç, sonra farklı zaman ve yüz açılarından en fazla dört örnek ekle. Benzer açıları ayıklayınca daha az örnek kaldıysa mevcut kaliteli örnekleri sakla. Birden fazla kişi karıştıysa kayıt başarısız olsun. Eski kayıt başarısız denemede korunmalı.
- [x] `POST /v1/enrollments/{id}/result` içinde eski `embedding` veya yeni `embeddings` dizisinden yalnız birini kabul et. Hata sonucunda ikisini de alma. `backend/internal/vision/enrollment.go` içinde iş, süre, atama, müşteri erişimi ve tüm vektörleri doğrula. Aynı sürümdeki örnekleri tek transaction'da değiştir. Aynı iş tekrar gelirse ikinci kayıt üretme. İstek boyutu sınırını beş vektörle test et.
- [x] `customers.ClosestFaces` sorgusunda mevcut görünürlük filtresini koru. Müşteri başına en küçük kosinüs uzaklığını al, uzaklık ve müşteri ID'sine göre sırala, ilk 3 farklı müşteriyi döndür. Eski genel AI aramasının aynı kişiyi birden çok kez listelemediğini doğrula.
- [x] İç `POST /v1/match` yanıtına `candidates: [{customer_id, distance}]` ekle. Uzaklığı 0,55 üzerinde olanları ele. En iyi sonuç ile ikinci arasındaki farkı elemeden önce hesapla. Tek aday veya fark ≥0,10 ise güçlü oy ver. Eşikleri yüzde güven gibi gösterme.
- [x] Python son 5 geçerli sorguda aynı müşteriye en az 3 güçlü oy ve çelişkili güçlü oy yoksa tek öneri sabitlesin. Aksi halde en az 2 sorguda görülen uygun adayları görülme sayısı azalan, medyan uzaklık ve ID artan sırada en fazla 3 kişi olarak sun. Tek zayıf aday da otomatik seçilmesin. Yeterli kanıt yoksa liste boş kalsın. Her yeni oturumda oyları sıfırla.
- [x] `vision/delivery.py` ve `backend/internal/vision/worker.go` üzerinden `/v1/sessions` yüküne sıralı `candidate_customer_ids` ve gerekirse sınır inceleme alanlarını ekle. Veritabanı erişimini teslim, listeleme ve onayda tekrar doğrula. Erişilemeyen adayı çıkar, hizmeti kaybetme. Eski yükleri kabul et. İlk teslimdeki waiting işaretini de olay yüküne dahil et. Yeni alanlar yokken eski hash aynı kalmalı. Aynı olay aynı içerikle aynı session_id, farklı içerikle 409 dönmeli.

### 1.6 İlk misafir ziyaretinde yüzün profile bağlanması

- [x] Müşteri kalktıktan sonra verilen onayda kameradan tekrar yüz alma. Hizmet sırasında uygun koşullarda toplanan tutarlı örneklerden yararlan. Kayıt için geçerli dayanak yoksa, yüz belirsizse veya örnekler yetersizse profil ve ziyaret yine oluşturulsun. Ayrı anonim ziyaret akışı veya yeni izin ekranı ekleme.
- [ ] Python, olay başarıyla teslim edilince yalnız özel socket üzerinden `POST /v1/sessions/{id}/samples` ile olay kimliği, atama sürümü, model sürümü ve en fazla 5 örneği aktarabilsin. Go oturumun aynı işletme ve atamaya ait, hâlâ pending olduğunu doğrulasın. Geçici örnekleri Go belleğinde işletme ve oturum bazında en çok 15 dakika tut. Python tarafında teslim bekleyen örnekler için de hizmet bitiminden itibaren aynı üst sınırı uygula. Sınır dolunca örneği sil, olay teslimini sürdür.
- [ ] Örnek teslimiyle onay yarışırsa tamamlanmış oturuma sonradan otomatik yüz ekleme. Yeni misafir onayında yalnız o oturuma ait geçerli örnekleri yeni profile bağla. Mevcut müşteri seçildiğinde yüz kaydını kendiliğinden değiştirme. Birleştirmede karışık örnekleri kullanma. Ret, onay, silme, süre dolması veya yeniden başlatmada geçici örnekleri temizle. Yüz kaydı yoksa mobilde bunu belirt ve müşteri kartından tekrar kayıt olanağı sun.
- [x] Yanlış atama sonradan düzeltilirse yanlış profile yazılan örnekleri bulabilmek için kalıcı örneklerde kaynak oturum kimliğini işletme kapsamında sakla. Düzeltme veya iptalde yalnız bu kaynaktan gelen örnekleri iptal et. Diğer profile otomatik kopyalama.

### 1.7 Go API ve mobil onay akışı

Aşağıdaki mobil yolların öneki `/api/businesses/{businessID}`. Mevcut oturum doğrulaması, aktif üyelik ve atanmış berber kontrollerini kullan. İşletme, rol veya çalışan kimliğini istek gövdesinden alma.

- [x] `GET /service-sessions` yanıtına her oturum için `candidates: [{customer_id, name, is_guest}]`, `boundary_review`, gerekirse `previous_session_id` ve `samples_available` ekle. Adaylar yalnız atanmış üyenin görebildiği aktif profiller olsun. Eski tek öneri alanlarını koru. Aday sorgusunu sayfadaki oturumlar için toplu yap. Özet bekleyen sayısını gösterir. Ayrıntıların tutarlılığını §3 kapsamında test et.
- [x] `POST /service-sessions/{id}/resolve-boundary` için ikinci oturum ID'sini ve `{"decision":"same"}` veya `{"decision":"different"}` kullan. İki satırı ID sırasıyla kilitle. Atanmış üyeyi, işletmeyi, atamayı, zaman sırasını ve bekleyen durumları doğrula. Aynı kişi ise ilk başlangıç ve son bitişi kullan. Çelişkili önerileri temizle. Ayrı kişilerse her aralığın kendi önerilerini koru. Çözülmemiş sınırda doğrudan onay veya ret 409 versin. Sonuçtan sonra listeyi yenile.
- [x] `backend/internal/visits/service.go` ve `repository.go` içinde oturum onayına `create_guest: true` ekle. `customer_id`, `new_customer`, `create_guest: true` seçeneklerinden tam biri ve en az bir geçerli hizmet zorunlu. Örnek istek `{"create_guest":true,"service_ids":[12]}`. Manuel ziyaretin mevcut doğrulamasını yanlışlıkla gevşetme.
- [x] `POST /service-sessions/{id}/confirm` mevcut transaction'ında pending satırını kilitle, müşteri yetkisini ve hizmetleri doğrula. Yeni misafire `created_by_membership_id` olarak onaylayan üyeyi yaz. Profil, uygun yüzler, ziyaret, hizmet fiyatları ve oturum onayı birlikte kaydedilsin. Hata halinde yarım profil kalmasın. Çift dokunmada tek ziyaret, tek gelir ve tek misafir oluşsun. Rette hiçbir profil veya ziyaret oluşturma.
- [x] `mobile/src/visits.js` içinde önce varsa sınır sorusunu göster. Güçlü eşleşmede öneriyi seçili getir, değiştirmeye izin ver. Belirsiz eşleşmede “Müşterin hangisiydi?” başlığı altında en fazla 3 adayı ön seçimsiz göster. “Hiçbiri” ile normal aramaya geç. Sonuç yoksa doğrudan arama, yeni müşteri ve “Misafir olarak kaydet” seçeneklerini sun. Müşteri seçimi değişirken seçili hizmetleri kaybetme. Onay yalnız berberin açık işlemiyle gerçekleşsin.
- [x] `GET /customers?is_guest=true` için görünürlük, silinme, arama ve segment koşullarıyla birlikte filtreyi hem sayım hem liste sorgusunda sayfalama öncesinde uygula. Parametre yoksa mevcut tüm listeyi döndür. Liste ve detay yanıtlarına `is_guest` ekle. Mobilde “Misafirler” filtresini segmentten bağımsız uygula. Filtre değişince ilk sayfaya dön. Misafir numarasıyla aramayı destekle.
- [x] `PUT /customers/{customerID}` ile misafire gerçek ad veya geçerli telefon eklendiğinde aynı satırı güncelle ve `is_guest=false` yap. Sadece telefon öğrenildiyse ad yerine “Müşteri #<id>” göster. Otomatik etiketi gerçek ad kabul etme. Telefon tekilliğini koru. Çakışmada 409 ver, girilen verileri kaybetme ve profilleri kendiliğinden birleştirme.
- [x] Yanlış müşteri seçildiyse mevcut `PATCH /visits/{visitID}` ile erişilebilir doğru müşteriye taşı. Hizmet fiyatı, çalışan, tarih ve toplam gelir değişmesin. İki müşterinin geçmişini ve segmentlerini yenile. Misafir ziyaretleri de normal ziyaretlerle aynı gelir ve analiz kurallarına girsin. Profil tamamlanınca hesaplar ikinci kez sayılmasın.

### 1.8 Doğrulama ve teslim sırası

- [ ] **Önce izleme testleri.** Sahte saat ve sentetik vektörlerle 5/25/45 saniye sınırlarının hemen öncesi, tam sınırı ve sonrasını dene. Ahmet 30. veya 44. saniyede dönerse tek oturum, Ferhat oturup kalırsa iki ayrı oturum bekle. 45 saniye sonrasındaki dönüşü §3.C uyarınca ayrı aralık olarak başlat ve uygun durumda incelemeye bağla. Arka plandaki kafa, berberin eğilmesi, ayna yansıması, yüzün havluyla kapanması, hızlı geçiş ve kimliksiz dönüş senaryolarını ayrı ayrı test et.
- [ ] **Sonra migration ve backend.** Aynı kişiden beş örneğin tek aday oluşturmasını, üç yakın adayın ayrı görünmesini, uzak yüzlerin elenmesini ve kayıt yenileme hatasında eski örneklerin kalmasını test et. İşletmeler arası erişim, başka berberin oturumu, atama değişimi, müşteri silme, eski olay tekrarı, iki eşzamanlı onay, sınır birleştirme ve ters sırada teslim testlerini ekle.
- [ ] **Mobil ve misafir geçmişi.** İlk gelişte ad ve telefon olmadan misafir oluştur. İkinci gelişte aynı kayıt önerilsin. Dört ziyaret sonrasında beşinci gelişte profili tamamla. Tek müşteri ID'si, beş ziyaret, doğru toplam harcama ve Misafirler filtresinden çıkış doğrulansın. Ayrıca adayların hiçbirini seçmeme, yanlış öneriyi değiştirme, yüz kaydı olmadan onay, düzeltme, ret ve telefon çakışmasını test et.
- [ ] **Entegrasyon.** Önce geriye uyumlu Go alanlarını ve mobil ekranları hazırla, ardından worker'ın yeni olaylarını etkinleştir. API kesintisi, süreç yeniden başlatma, geçici örneklerin süresinin dolması ve aynı olayın tekrar tesliminde çift gelir oluşmadığını doğrula. Go ve Python paketleri, mobil testler ve tahmin testlerini aşağıdaki komutlarla çalıştır. Her aşamada başarısız testin sebebini kaydet ve düzelt.
- [ ] **Panel ve fiziksel telefon.** `./scripts/start.sh` çalıştır. Mobilde kamera IP'sini bir kez ata. Aynanın yanındaki telefondan yatay ve dikey yayını `http://127.0.0.1:8765` üzerinde izle. Panelde seçilen gövdeyi, mor yüz tespitini, geçiş nedenini, aynı/farklı/belirsiz oylarını, adayları ve olay teslimini göster. Geçici yüz izini kalıcı müşteri önerisinden ayrı etiketle. Paneli kapatıp senaryoyu tekrarla. Ekran kilidi ve ağ kesintisini ayrıca dene.
- [ ] **Gerçek eşleşme deneyi.** Test müşterisinin yüzünü karttan kaydet. İlk hizmeti bitir, onayla, servisi yeniden başlat. Yeni oturumda aynı müşteri ID'sinin önerildiğini gör. Farklı kişiyle tekrarla. Aynı kişi dönüşü, farklı kişi değişimi ve berber geçişini en az 5'er kez dene. Yanlış birleşme, yanlış bölünme, yanlış öneri, belirsiz karar sayısı ve analiz hızını kimliksiz özetle kaydet. Yanlış otomatik karar varsa eşikleri gözden geçirip farklı denemelerle tekrar doğrula. Fiziksel doğrulama olmadan doğruluk garantisi verme.
- [ ] Mevcut mobil görünümü koru. README, `docs/mobile-api.md`, OpenAPI, yerel Postman koleksiyonu ve ilgili mimari kararları güncelle. Yalnız doğrulanmış maddeleri tamamlandı olarak işaretle.

### 1.9 Yeni müşteri ve Yeni ziyaret ekranlarına misafir seçeneği ekle

**Kanıt** — `3da2add` kapsamında PostgreSQL üzerinde `TestCameraWorkerFlow/manual_guest_creation_and_reuse` ile arama, profil, çakışan seçenekler, geri alma, tekrar kullanım ve tutarlar doğrulandı. İki formun misafir seçimi ve istekleri sahte mobil bileşenlerle sınandı. 21 mobil, 26 vision, 44 analitik testi ve Android Expo export geçti.

- [x] **Yeni müşteri** ekranına “Misafir olarak kaydet” seçeneğini ekle. Seçilince ad ve telefon zorunluluğunu kaldır. `POST /customers` isteğinde `{"create_guest":true}` kabul et, aynı işletmede kalıcı bir misafir profili oluştur ve detay ekranını aç. Bu işlem ziyaret veya gelir kaydı oluşturmasın.
- [x] **Yeni ziyaret** ekranında mevcut müşteri aramasından kayıtlı bir misafirin seçilebildiğini doğrula. “Misafir olarak kaydet” ile yeni profil açmayı da destekle. `POST /visits` isteğinde `{"create_guest":true,"service_ids":[12]}` kabul et. Geçerli hizmet seçilince misafir profilini, ziyareti ve hizmet tutarlarını tek transaction içinde kaydet. Hata halinde yarım profil bırakma.
- [x] Kamera oturumu, yeni müşteri ve manuel ziyaret için aynı misafir oluşturma kurallarını kullan. Profil “Misafir #<id>” etiketiyle **Misafirler** filtresinde görünsün. Ad veya telefon sonradan eklendiğinde aynı müşteri kimliği ve ziyaret geçmişi korunsun. Önceden kayıtlı misafir seçildiğinde ikinci profil oluşturma.
- [x] Her iki ekranı ve API isteklerini test et. Yeni müşteri ekranından açılan misafirin ziyaret sayısı sıfır olmalı. Yeni ziyaret ekranından açılan misafirin ilk ziyareti ve hizmet tutarı görünmeli. Geçersiz hizmet gönderilirse profil oluşmamalı.

## 2. Üretim tahminlerinin doğrulanması

- [ ] **Üretim sunucusu kurulduğunda tahmin operasyonunu doğrula.** Üretim veritabanına `016_daily_activity_forecasts.sql` migration'ını uygula; gerçek işletme verisiyle `analytics/publish_predictions.py --business-id <id> --history-from <tarih>` komutunu çalıştır. `daily_activity_forecasts`, `intraday_forecasts`, `weekly_forecasts` ve `customer_return_forecasts` tablolarında güncel satırları, `deploy/systemd` günlük/haftalık zamanlayıcılarının aktifliğini ve son çalışma günlüklerini doğrula.

## 3. Kamera, mola, çalışan ayrımı ve berber onayı

Bu bölüm §1’deki mevcut akışın üzerine uygulanacak. §2 bağımsızdır. Sıra A → B → C → D → E → F → G. Önce alıcı API ve eski istemci uyumluluğunu hazırla, sonra yeni mobil sürümü, en son yeni worker davranışını aç. Her aşamanın sonunda kodu, testleri ve güncellenen kutuları birlikte commit et. Push ayrı bir işlemdir.

**Örnek akış** — Ahmet 25 saniye koltukta kalır. Sistem bir oturum başlatır. Berber öne eğildiğinde Ahmet'in izi değişmez. Ahmet telefona çıktığında ilk boş anı kaydedilir. Kısa moladan doğrulanarak dönerse aynı olay sürer. Uzun molada §4 koşulları sağlanırsa sistem aralıkları kendisi birleştirir. Ferhat gelirse Ahmet'in yüzü, adayları ve başlangıç zamanı Ferhat'a taşınmaz. Ziyaret ve gelir yalnız berber onayında oluşur. Müşteri fotoğrafı saklama veya gösterme.

**Uygulama kaydı**
- [x] Kısa örtülmede boş koltuk sayacı duraklatılıyor. İz değişince başlangıç sayacı ve kimlik oyları yenileniyor. 44. saniyede dönüp sonradan doğrulanma senaryosu test edildi (`212b069`).
- [x] Oturum sonucu API ve mobil ekrana taşındı. Öneri, yetersiz örnek ve bağlantı hatası ayrı gösteriliyor. Misafir onayı örneğin gerçekten kaydedildiğini bildiriyor. Sentetik kamera ve PostgreSQL testleri geçti.
- [x] 45 saniyeden uzun molada doğrulanan dönüş için 120 saniyelik yenilenebilir kilit, ikinci aralık teslimi ve berber incelemesi eklendi. Sentetik dönüş, onay çakışması ve PostgreSQL'de birleştirme testleri geçti.
- [x] İşletme üyeleri kendi çalışan yüzünü kaydedebiliyor. “Bu sen misin?” yanlış olayı reddedip kayıt ekranını açıyor. Kayıt silme, işletme sahibinin uygulama içi kayıt daveti, yetkisiz kayıt ve çalışanın 60 saniye koltukta kalması test edildi.
- [x] Yeni bekleyen oturum için atanmış çalışanın Expo cihazlarına bildirim kuyruğu ve mobil yönlendirme eklendi. Go testinde doğru alıcı ve aynı olayın yeniden teslimi doğrulandı.
- [x] Doğrulanmış çalışanı ayırıp ikinci gövdeyi seçme eklendi. Birden fazla kutu çalışan iziyle örtüşüyorsa kutular korunuyor. 32 vision, 21 mobil ve 44 analitik testi, temiz PostgreSQL migration ve entegrasyon testleri ile Android Expo export geçti.
- [x] Koltuk seçiminde gövde konumu, ölçek, hareket ve destekleyici yüz boyutu birlikte değerlendiriliyor. 2 kare/sn sentetik testlerde arkada bekleyen kişi, müşteri değişimi, çalışan, kısa kesinti, yüzün kapanması ve geri dönüş denendi. Panelde seçim gerekçesi gösteriliyor.
- [ ] Fiziksel telefonla ayna, kısmi gövde ve iki kişinin örtüşmesini doğrula. Gerçek Expo teslimi ve üretim tahmin kontrolü için ilgili cihaz ve dağıtım ortamı gerekir.

### A. Önce ölçülebilir bir başlangıç oluştur

- [ ] `vision/tests` içinde sahte monoton saat ve UTC saatle, 2 kare/sn hızında tekrar oynatılabilir gözlem dizileri kur. Girdi olarak zaman, atama sürümü, normalize gövde kutuları, yüzün ait olduğu kutu, kalite, sentetik vektör ve bağlantı durumunu kullan. Her adımda seçilen iz, durum, sayaç, olay kimliği, öneri ve teslim sayısını denetle. Gerçek yüzleri test dosyasına koyma.
- [ ] Birbirinden bağımsız üç kararı ayrı alanlarda tut. Koltuk doluluğu BOŞ/DOLU/BELİRSİZ, aktif kişiye benzerlik AYNI/FARKLI/YETERSİZ, geçmiş müşteri sonucu ÖNERİ/ADAYLAR/YOK. İlk defa gelen bir misafir için AYNI ve YOK birlikte geçerli olabilir. Tanınmayan kişiyi çalışan kabul etme.
- [ ] `vision/panel.py` ve `panel.html` içinde seçimin gerekçesini, sayaçları, referans sayısını, geçerli oy sayısını, son sorgu ve teslim sonucunu göster. Mor kutu yalnız yüz bulunduğunu ifade etsin. Örnek alınmadı, kalite yetersiz, çalışan, sorgu başarısız, eşik dışı ve yetersiz oy ayrı sebepler olsun. Vektör, fotoğraf, müşteri adı veya telefon loglama. Mevcut renkleri ve gizli koltuk alanını koru.
- [ ] Mevcut 5/25/45 saniye sınırlarında ve hemen öncesinde davranışı kaydet. B–F için yeni başarısız senaryoları kendi düzeltmeleriyle aynı commit'e al. **Commit** `test(vision): replay chair observations and expose decision reasons`.

### B. Tek kamera ile doğru kişiyi takip et

- [ ] `vision/detection.py` içinde §1.2 filtrelerini, puanlarını ve eşiklerini tek yerde isimlendir. Her uygun gövde için önceki kutuyla IoU, merkez uzaklığı ve ölçek değişimini hesapla. Tek karedeki iki gövdeye aynı iz kimliğini verme. Önceki iz ile IoU ≥0,30 veya merkez kayması görüntü köşegeninin ≤%10'u ve alan oranı 0,5–2 arasındaysa devam adayı say. Birden çok eşit derecede makul aday varsa BELİRSİZ. Bunlar ölçümle ayarlanacak ilk değerlerdir.
- [ ] Kamera yandan veya çok yakından çekebilir. Bacak, diz, tam beden veya sürekli önden görünür yüz şartı koyma. Kırpılmış üst gövdeyi aynı filtrelerle değerlendir. Yüz boyutunu yakınlık için yardımcı kanıt olarak kullan. Tek başına büyük yüz, arka plandaki kafa veya ayna görüntüsü süre başlatmasın. İki gövdeye birden ait olabilecek yüzü örnekleme. Aynadaki tek bir yansıma gerçek müşteriyle görsel olarak ayırt edilemiyorsa otomatik kimlik kararı verme, panelde kamera açısı uyarısı sun.
- [ ] Açılışta veya 10 saniyeyi aşan kesintiden sonra 5 saniye güvenilir boşluk ara. Bölge dışından geçenler ve elenen uzak gövdeler sayacı etkilemesin. Bölgeyi kısa süre kapatan belirsiz geçişte sayacı en çok 2 saniye duraklat, o süreyi ekleme. Bu süre aşılırsa veya güvenilir müşteri görülürse sıfırla. Başlangıçta biri zaten koltuktaysa panelde “Boş koltuk bekleniyor” göster. Her müşteri arasında tekrar 5 saniye isteme.
- [ ] `vision/session.py` ile `worker.py` arasında seçilen iz kimliğini taşı. §1.2’deki 2 saniyelik kararlılık kontrolünden sonra aynı izin 25 saniyesini tamamla. İlk güvenilir zamanı başlangıç yap. 15 saniye Ahmet ve 10 saniye Ferhat tek oturum açamaz. İz değişiminde yüz referansı, geçici örnek, eşleşme oyları ve önceki istek sonucunu sıfırla. Gecikmiş yanıtı atama, iz ve olay sürümüyle kontrol et.
- [ ] Aktif müşterinin önüne berber eğilirse güvenilir eski izi koru. Örtülmede yeni örnek toplama, boşluk sayma veya kimlik değiştirme. Aynı gövde izlenirken yüzün kapanması oturumu bölmesin. Boş kare olmadan değişimde §1.3 koşullarını uygula. Kayıp bağlantıyı boş koltuk olarak işleme. Yeni zorunlu kalibrasyon ekleme.
- [ ] Yatay/dikey, kısmi gövde, arkadan geçiş, iki aday, ayna, berber, 24,5/25 saniye ve iz değişimi testleri geçince **commit** `feat(vision): bind chair timers to a stable occupant track`.

### C. Telefon molası ve kişi değişimi

- [ ] `vision/identity.py` içinde ilk tutarlı 3 örneği sabitle. Saniyede en çok bir farklı kaliteli kareden, aynı modelle, §1.3’teki medyan uzaklık ve son 5 ölçümde 3 tutarlı oy kuralıyla karşılaştır. Dönüş oyları ayrı olsun. Kimlik bilinmiyorsa varsayılan değer AYNI olmasın. Müşteri veritabanında profil bulunması şart değildir.
- [ ] İlk güvenilir boş anında eski zamanları, öneriyi ve referansı dondur. İlk 45 saniye dolmadan başlayan dönüşü ilk görünme anına göre değerlendir. 44. saniyede dönüp 47. saniyede doğrulanırsa aynı olay devam eder. FARKLI ve 5 saniye sabitse eski olayı ilk boş anında bitir. Yeni kişinin 25 saniyesini kendi ilk anından say. Belirsiz kişi 25 saniye kalırsa §4 uyarınca bağımsız oturum oluştur. Kısa geçişte eski saati ileri taşıma.
- [x] **Uzun mola için önerilen başlangıç sınırı 5 dakika.** 45 saniye boşlukta mevcut oturumu bekleyene teslim et ve bildirimi geciktirme. İlk boş andan itibaren 300. saniye dahil yalnız son uygun olayın referansını RAM'de tut. Pencereyi dönüşün ilk güvenilir karesine göre ölç. Süre dolmadan başlayan tek adaya doğrulamayı tamamlaması için en fazla 30 saniye ek süre ver. İşletme, kamera, atama sürümü ve model aynı olmalı. Arada farklı müşteri, atama değişikliği, onay, ret, süreç kaybı veya süre aşımı varsa bağlantı kurma. Kontrolü Go'da da tekrarla. Kalıcı yüz kaydı bulunmayan misafir de aynı kurala tabi.
- [x] 45–300 saniye arasında dönen kişiyi yeni izde doğrula. En az 25 saniye kararlıysa ve AYNI sonucu varsa özel socket üzerinden `POST /v1/sessions/{event}/hold-return` ile önceki olay ve yeni olay UUID’lerini, ilk dönüş zamanını ve atama sürümünü ilet. Go, önceki satırı kilitleyip pending, atama, üye, zaman, araya başka olay girmemesi ve açık sınır bulunmamasını kontrol etsin. Aynı istek tekrarı başarı, başka bağ veya sonuçlanmış kayıt 409. 409'da yeni aralığı bağımsız tut. Kimlik belirsizse otomatik bağlama yapma.
- [ ] Doğrulanmış uzun dönüşte 024 migration ile eklenen geçici kilidi §4 uyarınca kullan. Kilitliyken kaydı onay listesinden ve sayacından çıkar. 30 saniyede bir yenilenen 120 saniyelik kilit kullan. İptalde hemen, worker kaybında süre dolunca serbest bırak. Bu kısa kilit yalnız uzun mola içindir. İlk teslimin hash'ini değiştirme.
- [x] İkinci aralık bitince `previous_event_id` ile teslim et. Go bağ hâlâ geçerliyse iki satırı review yapıp “Aynı müşteri devam mı etti?” sorusunu açsın. Aynıysa tek onay, farklıysa iki bağımsız onay. Süresi geçmiş veya yarışta sonuçlanmış ilk kaydı değiştirme, ikinci hizmeti kaybetme. Çevrimdışıyken bağ kurulamıyorsa bağımsız teslim et. Hiçbir otomatik işlem onaylı ziyareti yeniden açmasın.
- [ ] 30/44/45/90/300/301 saniyede dönüş, misafir, araya giren Ferhat, eski olay onaylanmışken dönüş, ters teslim sırası, API kesintisi, kilit süresi ve eşzamanlı onay testleri geçince **commit** `feat(sessions): review verified returns after a longer break`.

### D. Çalışanı müşteri adaylarından çıkar

- [ ] Çalışanın kendi telefonundan kayıt, yenileme, silme ve otomatik hatırlatma için §5’i uygula. Yanlış oturumun normal reddini koru. Reddedilen olaydan çalışan, müşteri, ziyaret veya gelir oluşturma.
- [ ] Çalışan örneklerini müşteri kayıtlarından ayrı, işletme ve aktif üyelik kapsamında tut. Üyelik kaldırma, hesap ve işletme silme yollarını doğrula. Silme ve yenileme sonrasında eski eşleşme kararlarını geçersiz kıl.
- [ ] Özel socket'teki eşleşmeyi işletmenin aktif çalışanları için ayrı sonuçla genişlet. Go yalnız karar döndürsün. Müşteri adaylarıyla çalışanları karıştırma. Her iz için en çok saniyede bir sorgu, son 5 geçerli ölçümde en az 3 güçlü ve çelişkisiz çalışan oyu iste. Başlangıçta §1.3 aynı kişi eşiğini kullan. Müşteriyle çelişki, yetersiz kalite veya servis hatasında kesin dışlama yapma.
- [ ] Çalışan kuvvetle doğrulanırsa o izi aday havuzundan çıkar ve diğer gövdeleri yeniden sırala. Çalışan tek başınaysa ve koltuk görünüyorsa boş say. Koltuğu kapatıyorsa BELİRSİZ. Aktif müşteri referansını çalışan örneğiyle güncelleme. Yüzü görülmeyen çalışanı kusursuz ayırt etme garantisi yoktur. Berberin yanlış olayı reddedebilmesini koru.
- [ ] Tek çalışan 60 saniye, çalışan ve müşteri yan yana, öne eğilme, yanlış kayıt iptali, başka işletme, yetkisiz kayıt ve üyelik kaldırma testleri geçince **commit** `feat(vision): exclude verified employees from chair candidates`.

### E. Doğru berbere tek bildirim

- [ ] `backend/internal/vision/worker.go` içinde yeni bekleyen oturumla aynı transaction'da bildirim kuyruğuna iş ekle. `backend/internal/notifications` içindeki mevcut Expo göndericisini kullan. Önce mevcut tablo kısıtlarını incele. Mevcut kuyruğa işletme kapsamlı oturum dış anahtarı ekle. Her iş yalnız haftalık tahmin ya da oturum türünde olsun. İşletme, oturum, atanmış üyelik ve bildirim türü birlikte benzersiz olsun. Aynı olayın tekrarı yeni iş üretmesin. Birleşen aralıklarda §4 bildirim kurallarını uygula.
- [ ] Hedefi oturumun `assigned_membership_id` alanından bul. Gönderimden hemen önce aktif üyeliği, token sahibini, işletmeyi ve bekleyen durumu yeniden doğrula. Sonradan kameraya atanan kişiye eski olayı gönderme. Gönderimi API isteğinden ayır. İşleri kısa kilitlerle al, başarısız geçici teslimleri 30 sn, 2 dk ve 10 dk sonra tekrar dene. Geçersiz tokenı devre dışı bırak. Expo'nun kabul ettiği gönderimi körlemesine tekrarlama. Dış sağlayıcıda kesin tek teslim garantisi varsayma.
- [ ] `mobile/src/push.js` içinde yalnız patronla sınırlı cihaz kaydını aktif çalışanlara genişlet. Haftalık tahminlerin patron yetkisini değiştirme. Çıkışta veya hesap değişiminde eski bağlantıyı kaldır. Bildirim metni “Yeni oturum onay bekliyor” olsun. Veri alanları yalnız tür, işletme ve oturum kimliği içersin. Öneri, isim, telefon veya yüz ekleme.
- [ ] `mobile/src/workspace.js` içinde bildirime dokunulduğunda oturum açılışını bekle, işletme erişimini tekrar kontrol et, ilgili işletmenin Bekleyen oturumlar ekranını yenile ve ilgili kartı aç. Eski bildirimde “Oturum zaten sonuçlandı” göster. İzin kapalı, uygulama ön planda veya push başarısız olduğunda `dashboard.js` sayacı ve `visits.js` liste yenilemesi çalışmaya devam etsin.
- [ ] Sahte Expo sunucusuyla tekrar teslim, iki çalışan, farklı işletme, token devri, geri alınan üyelik, onay sonrası bekleyen iş ve haftalık tahmin yetkisi testleri geçince **commit** `feat(notifications): route pending sessions to assigned barbers`.

### F. Eşleşmeyi açıkla ve seçimi berbere bırak

- [ ] `vision/worker.py` içinde ilk 25 saniye dahil yalnız seçilen müşteri izinden kaliteli ölçüm al. §1.5’teki müşteri başına en iyi mesafe, 0,55 üst sınır, 0,10 fark ve çoklu oy kurallarını koru. İlk 3 güvenilir örneği toplayan misafirle yeni oturumu, aynı model ve yetkili üyeyle uçtan uca test et. Geçici oturum referansı otomatik olarak kalıcı müşteri profili sayılmasın.
- [x] `/v1/sessions` → Go → `GET /service-sessions` zincirine geriye uyumlu bir sonuç nedeni ekle. `strong`, `ambiguous`, `no_match`, `insufficient_samples`, `match_unavailable` değerlerini kullan. Eski olaylarda alan yoksa mevcut öneri ve aday alanlarından türet. Yetki nedeniyle elenen adayı isim veya gerekçeyle ifşa etme. Model hatasını “geçmiş müşteri yok” şeklinde sunma. Aynı içerik tekrarı ve eski hash için test ekle.
- [ ] §4 uyarınca doğrudan müşteri seçimine geç. `mobile/src/visits.js` içinde liste kartı ve onay formunda aynı sonucu kullan. Aşağıdaki üç yolu tek formda uygula. Her yolda müşteri değişince hizmetleri ve toplamı koru. Geri dönerken eski öneriyi yeniden seçme.

| Sonuç | Gösterilecek bilgi | Berberin işlemi |
|---|---|---|
| Güçlü | “Bu oturum için önerilen müşteri — Ahmet” veya “Misafir #42”. Öneri seçili. | Seçimi koru veya “Müşteriyi değiştir” ile arama, yeni müşteri ya da misafir seç. |
| Kararsız | “Müşterin hangisiydi?” En çok üç ayrı erişilebilir kayıt. Ön seçim yok. Tek zayıf aday da bu grupta. | Bir adayı seç veya “Hiçbiri” ile tüm erişilebilir müşterileri ara. Yeni müşteri ve misafir hep erişilebilir olsun. |
| Öneri yok | “Eşleşme bulunamadı”, “Yeterli yüz örneği alınamadı” veya “Eşleştirme servisine ulaşılamadı”. | Kayıtlı müşteriyi elle bağla, yeni müşteri oluştur ya da ad ve telefon olmadan misafir kaydet. |

- [x] Onayda tek müşteri seçeneği ve en az bir aktif hizmet zorunlu. Yalnız atanmış üye onaylayabilsin. `samples_available` geçici kullanılabilirliği anlatır. Go, yeni misafir onay yanıtında gerçekten profile yazılan örnekler için `face_saved` döndürsün. Kaydedilmediyse “Ziyaret kaydedildi. Sonraki eşleşme için müşteri kartından yüz kaydı alabilirsin.” göster. Süresi dolmuş örnek hizmeti engellemesin. Başka bir müşteri seçilirse onun yüz kaydını otomatik değiştirme.
- [ ] Önceki gerçek “müşteri önerisi yok” vakasını yeniden üret. İlk misafir onayında örnek kaydı, ikinci gelişte aynı işletme/üyelik görünürlüğü, model, geçerli sorgu sayısı, oylar, olay yükü, API ve mobil kart sırasıyla kontrol edilsin. Ham veriyi göstermeden ilk başarısız aşamayı panelde belirt. Eşiği tek örneğe bakarak gevşetme.
- [ ] Güçlü öneriyi değiştirme, iki benzer kayıt, tek zayıf aday, “Hiçbiri”, arama, yeni müşteri, misafir, erişimi kaybolan öneri, çift onay ve düzeltme testleri geçince **commit** `feat(mobile): explain face suggestions and support manual overrides`.

### G. Teslim ve saha kabulü

- [ ] Değişen her endpoint için aynı aşamada OpenAPI, `docs/mobile-api.md`, yerel Postman ve ilgili karar kayıtlarını güncelle. Yeni tablo varsa temiz kurulum, 021'den yükseltme, karma istemci sürümleri ve işletme silme testlerini çalıştır. Eski uygulama açıkken yeni bekleme durumlarını anlaşılmaz şekilde etkinleştirme. Geri dönüşte yeni worker özelliklerini kapat, mevcut bekleyenleri ve ziyaretleri koru.
- [ ] Aşağıdaki dört test grubunu çalıştır. Yeni müşteri ve Yeni ziyaret formlarını Android cihazda dene. Misafir oluştur → detaya git → ziyaret yok. Mevcut misafiri seç → tek profil. Yeni ziyarette misafir aç → doğru hizmetler ve toplam. `./scripts/start.sh` ile panel açık ve kapalıyken aynı kararları doğrula. Fiziksel Android'de bildirim izni açık/kapalı, uygulama açık/arka planda/kapalı ve farklı hesap durumlarını dene.
- [ ] §1.8'e ek olarak aynı kamerada iki farklı açı ve iki ışık koşulu kullan. Her koşulda en az 5 kez kısa mola, uzun mola, farklı kişi, çalışan tek başına, çalışan müşterinin önünde, arkadan geçiş ve aynada bekleme dene. Eşik ayarlarken kullandığın denemeleri kabul ölçümüne katma. Kimliksiz toplamları, yanlış birleşme/bölünme, kaçan hizmet, yanlış güçlü öneri, gereksiz inceleme, bildirim gecikmesi ve analiz hızını raporla.
- [ ] Kabul örnekleminde işletme dışına veri, yanlış kişiye bildirim, yanlış otomatik birleşme, çalışan kaynaklı hizmet, yanlış güçlü öneri, kayıp onay veya çift gelir varsa teslimi durdur. Gerçek hizmetlerin en az %95'i bekleyen kayda ulaşsın. Yerel ağ sağlıklıyken 45 saniye dolduktan sonraki 5 saniye içinde API'de görünsün. Push gecikmesini ayrıca ölç. Hata varsa gözlem dizisini sentetik teste dönüştür, düzelt ve yeni saha örnekleriyle tekrar ölç. Tek kameranın ayırt edemediği olayları insan incelemesinde tut.
- [ ] Saha sonuçlarını kişisel veri olmadan özetle. Yapılmayan adımı işaretleme. **Commit** `test(sessions): verify chair tracking, notifications and approvals end to end`.

## 4. Mola dönüşünü otomatik çöz ve yalnız hizmet sonunda onay iste

**Hedef** — Berber müşteri ve hizmetleri seçer, kaydı onaylar veya reddeder. “Aynı müşteri devam mı etti?” sorusu, ayrı birleştirme bildirimi ve ara karar adımı kaldırılacak. Oturumların birleşmesi ziyaret, müşteri veya gelir oluşturmayacak. Otomatik akış uygulandı. PostgreSQL entegrasyonu, 32 kamera testi, 21 mobil test ve Android Expo paketlemesi geçti. Gerçek kamera, cihaz bildirimi ve üretim doğrulamaları açık.

### 4.1 Karar kuralları ve test verisi

- [ ] Önce `vision/tests/test_session.py`, `test_panel.py` ve `backend/cmd/api/vision_test.go` içinde mevcut davranışı kaydet. Sahte saat, sentetik yüz vektörleri ve iki farklı atama kullan. Beklenen sonuçları aşağıdaki tabloya göre test et. Süreyi ilk güvenilir boş kareden dönüş izinin ilk güvenilir karesine kadar ölç.
- [ ] `vision/identity.py` içinde §1.3 ölçütlerini kullan. Aynı modelden en az üç tutarlı referans, son beş geçerli ölçümde en az üç AYNI oyu ve sıfır FARKLI oyu iste. Her yeni izde dönüş oylarını temizle. Çalışanı, örtüşen yüzleri ve kalitesiz kareleri dışla. Kalıcı kaydı olmayan misafiri de geçici referansla doğrula. Aynı müşteri ID’si veya tek benzer kare birleşme için yetersizdir.

| Durum | Otomatik karar |
|---|---|
| 45 saniyeden önce döner, AYNI doğrulanır | İlk olay kimliği ve başlangıçla devam et. 44. saniyede gelip 47’de doğrulanma dahildir. |
| FARKLI doğrulanır | §1.3’teki 5 saniye kararlılık koşuluyla eski aralığı ilk boş anında kapat. Yeni kişinin 25 saniyesini kendi ilk karesinden say. |
| Kimlik belirsiz kalır | 25 saniyeyi tamamlayan yeni iz için bağımsız kayıt aç. Kısa geçişten ikinci hizmet üretme. Eski öneri ve örnekleri taşıma. |
| 45–300 saniye dahil, güçlü AYNI | İlk kayıt hâlâ bekliyorsa ve §4.2 kontrolleri geçerse otomatik birleştir. 300. saniyede başlayan dönüşe doğrulama için en fazla 30 saniye tanı. |
| 300 saniye aşılır, araya müşteri girer, atama değişir veya ilk kayıt sonuçlanır | Yeni hizmeti bağımsız işle. İlk kaydı yeniden açma. |

### 4.2 Önce Go API ve veritabanını hazırla

- [x] `backend/internal/vision/returns.go` içindeki özel socket çağrısını koru. `hold-return` yalnız güçlü dönüş için kullanılacak. İlk olay, dönüş UUID’si, ilk dönüş zamanı, işletme, kamera, aktif atama ve üye bilgilerini kontrol et. Başlangıç zamanını ve protokol sürümünü saklamak gerekirse son migration numarasını kontrol edip yeni migration ekle. Önceki migration dosyalarını değiştirme.
- [x] `worker.go` içinde ikinci olay tesliminde ilk satırı `FOR UPDATE` ile kilitle. Aynı işletme, atama, üye, pending durum, geçerli 120 saniyelik kilit, beklenen UUID ve başlangıç zamanı tekrar doğrulansın. Araya başka hizmet girmediğini ve iki güçlü profil önerisinin çelişmediğini kontrol et. Tek başına `previous_event_id` otomatik birleşme yetkisi vermesin.
- [x] `backend/internal/vision/merge_return.go` mevcut teslim transaction’ında birleştirmeyi yürütür. Eski manuel endpoint geçiş için korunur. İlk oturum ID’sini ve başlangıcını koru, bitişi ikinci aralığın sonuna taşı. İkinci olayı tekrar teslim denetimi için sakla, `merged_into_session_id` ile ilkine bağla ve onay listesinden çıkar. Otomatik işlemi berber reddi gibi kaydetme. Kilit ve bekleme alanlarını temizle. Olay hash’lerini koru. Aynı teslim aynı yanıtı dönsün, değişmiş içerik 409 versin.
- [x] Tek geçerli güçlü öneriyi veya iki tarafın ortak güçlü önerisini koru. Erişimi tekrar denetle. Güçlü öneri yoksa erişilebilir adayları tekilleştir, en fazla üç adayı ön seçimsiz sun. Misafir kaydında yalnız tek bir tutarlı örnek kümesini kullan. İkinci olayın sonradan gelen `/samples` çağrısını doğrulanmış bağ üzerinden doğru bekleyen kayda yönlendir. Örneklerin 15 dakikalık süresini uzatma. Onaylanmış profile sonradan örnek yazma.
- [x] Kilit süresi dolmuşsa, onay veya ret önce tamamlandıysa veya kimlik çelişirse ikinci geçerli olayı bağımsız kaydet. Yalnız ilgili dönüşün kilidini bırak. Geçici veritabanı hatasında transaction’ı geri al ve aynı olayla tekrar dene. Eski açık onay formundan gelen isteğin birleşmiş kaydı fark edilmeden onaylamasını sürüm kontrolüyle engelle. Çakışmada listeyi yenile. **Commit** `feat(sessions): merge verified returns atomically`.

### 4.3 Eski kayıtlar, mobil ve bildirimler

- [ ] Önce kopya veritabanında eski `waiting`, `review`, `return_waiting` ve zincir kayıtlarını test et. Geçerli dönüş kilitlerini süre sonuna kadar koru. Güçlü kanıtı bulunmayan eski bekleyen bağlantıları aynı işletme ve üye kapsamında transaction ile ayır. Her aralık kendi zamanını ve adaylarını korusun. Sonuçlanmış ve önceden birleştirilmiş kayıtları atla. İşlem ikinci kez çalıştığında sonuç aynı kalsın.
- [x] `GET /service-sessions`, `dashboard.js` ve `visits.js` aynı onaylanabilir kayıtları saysın. Yeni mobil sürümde sınır sorusunu, iki karar düğmesini ve `resolve-boundary` çağrısını kaldır. Eski istemciler için endpoint’i geçiş boyunca koru. Bekleyen her hizmette §3.F müşteri seçimi, hizmetler, toplam, misafir, ret ve çalışan düzeltmesi erişilebilir kalsın.
- [x] 45 saniyede mevcut bekleyen kayıt ve bildirim akışını koru. Sonradan güçlü dönüş kilidi alınırsa ilk kartı geçici olarak gizle, gönderilmemiş bildirimi beklet. Birleşme sonunda tek kartı göster. `notifications/worker.go` içinde aynı hizmet ve cihaz için daha önce kabul edilmiş bildirimi tekrar gönderme. Eski bildirime dokunulduğunda güncel kaydı getir. Kilitliyse yalnız devam durumunu göster. Ayrı kalan hizmetlerin bildirimlerini bağımsız işle. **Commit** `feat(mobile): remove session boundary prompts`.

### 4.4 Worker geçişi ve kabul

- [x] `vision/session.py`, `worker.py` ve `delivery.py` içinde belirsiz dönüşte yeni `awaits_next` veya `previous_event_id` üretimini durdur. Güçlü uzun dönüşte 25 saniyelik kararlılıktan sonra kilit al, 30 saniyede bir yenile. İptalde bırak. Bağlantı kesilirse ikinci olayı kalıcı kuyrukta koru. Yeniden başlatmada kaybolan kimlik kanıtını tahmin etme. Yüz verisini kuyruğa yazma.
- [ ] İşletme, atama veya çalışan değişimi, araya Ferhat’ın girmesi, yüz örtülmesi, çelişkili öneri, misafir, 44/45/90/300/301 saniye, art arda iki mola, ters teslim, çift teslim, kilit kaybı ve eşzamanlı onay/ret senaryolarını çalıştır. Birleşmede tek bekleyen kart, ikinci onayın engellenmesi ve son onayla tek ziyaret/gelir doğrulansın. Belirsiz dönüşte iki geçerli aralık bağımsız onaylanabilsin. Hiçbir senaryoda berbere ara soru çıkmasın.
- [ ] API sözleşmesini, OpenAPI’yi, yerel Postman koleksiyonunu ve 0004 kararını güncelle. Aşağıdaki test gruplarını, Android paketlemesini ve §3.G saha denemelerini çalıştır. Sırayla migration ve uyumlu API, eski bekleyen kayıtların dönüşümü, mobil, ardından worker sürümünü devreye al. Geri dönüşte otomatik birleşmeyi durdur, yeni kabul edilmiş olayları ve ziyaretleri koru. Kanıtları kaydet ve doğrulanan kutuları işaretle. **Commit** `test(vision): verify automatic break recovery end to end`.

## 5. Çalışan yüzünü kendi telefonundan kaydet ve eksik kaydı otomatik hatırlat

**Hedef akış** — Patron ve çalışan aynı adımları izler. Bildirim kutusundaki hatırlatma veya Yönetim → Çalışan yüzü kişisel kayıt ekranını açar. Üye kendi telefonunun ön kamerasıyla tarama yapar. Geçerli kayıt hatırlatmayı kaldırır. Silme veya yetersiz kayıt hatırlatmayı geri getirir. Koltuk, kamera ataması ve IP yayını gerekmez. Yüz kaydı eksikliği diğer işlemleri engellemez.

**Dağıtım sırası** — Commit sırası yayın sırası değildir. Önce geriye uyumlu migration, worker ve API’yi birlikte hazırla. Yeni taramayı açmadan önce §5.5’teki eski yazma yollarını kapat ve açık çalışan işlerini geçersiz kıl. Yeni APK’yı aynı geçişte sun. Eski APK’dan gelen çalışan kaydı isteğine güncelleme gerektiğini bildir. Geri alma sırasında silinmiş verileri veya iptal edilmiş işleri geri yükleme.

### 5.1 Önce mevcut davranışı koru ve kayıt durumunu tanımla

- [ ] Önce §5.6’daki otomatik testlerin mevcut sonuçlarını kaydet. `backend/internal/vision/employees.go`, `enrollment.go`, `http.go`, `vision/worker.py` ve mobil kayıt çağrılarını incele. Müşteri kartının atanmış kameradan kayıt yolunu, oturum takibini, mola birleştirmeyi ve çalışan tanıma eşiklerini ayrı regresyon testleriyle sabitle.
- [x] İşletme öneki altında `GET /employees/me/face-status` ekle. Kimliği oturumdan ve doğrulanmış aktif üyelikten al. Yanıtta yalnız `status`, `has_record`, `revision` dön. Başka üyeyi sorgulatma. Aynı hesap farklı işletmelerde bağımsız kayıt ve hatırlatma görsün.
- [ ] `missing` hiç örnek yok demektir. `ready` için mevcut model sürümünde aynı kişiye ait 3–5 geçerli, normalize edilmiş örnek ve her çiftte kosinüs uzaklığı ≤0,55 iste. Diğer mevcut kayıtlar `needs_refresh` olsun. `has_record` son iki durumda true olsun. Aynı tutarlılık kuralını yazma ve okuma sırasında uygula. Geçerli eski kayıtları koru. Eski vektörlerden fotoğraf netliği ölçülemez. Tek tanıma hatası, ışık değişimi, servis kesintisi veya başarısız yenileme sağlam kaydı bozmasın. Durum okunamazsa hata ve tekrar deneme göster.
- [x] Sadece geçerli profilleri çalışan eşleştirmesine kat. Her karede tüm profillerin kalitesini tekrar hesaplama. Geçişte mevcut veriyi bir kez değerlendir, yazma/silmede ve model değişiminde güncelle. Gerekli durum ve sürüm alanlarını yeni sıralı migration ile üyelikte tut. Örnekler için mevcut `employee_face_embeddings` tablosunu kullan. Üyelik kapanınca veriyi temizle.
- [ ] Eski ve yeni kayıtlar, farklı model, tutarsız vektörler, işletme değişimi ve yetkisiz erişim testlerinden sonra **commit** `feat(vision): derive employee face status per membership`.

### 5.2 Telefon taramasını mevcut yüz modeliyle işle

- [x] İşletme öneki altında `POST /employees/me/face-scan` ekle. `multipart/form-data` ile 5 ayrı JPEG kare ve okunan `revision` gönder. Üye, işletme, model veya vektör seçimini istemciye bırakma. İstek başına 5 MiB, kare başına 900 KiB ve çözülmüş görüntü başına 2 megapiksel sınırı uygula. Dosya türünü içerikten ve boyutları tam çözmeden önce doğrula. Genel JSON limitini artırma. Üye başına aynı anda tek tarama çalıştır.
- [x] Mevcut özel Unix socket bağlantısında Python worker için ayrı bir telefon tarama kuyruğu oluştur. Go kareleri yalnız bellekte kısa süreli iş kimliğiyle tutsun. Worker özel uçtan işi alsın, sonucu aynı kimlikle Go’ya dönsün. İş kimliğini sunucuda işletme, üyelik ve sürüme bağla. Sahte koltuk veya kamera işi üretme. Atama gerektiren müşteri kayıt kontrollerini gevşetme. Kamerasız işletmede de worker işleri alabilsin. Tek tüketici, sınırlı kuyruk ve 20 saniye zaman aşımı kullan. Analiz döngüsünü ve canlı kamera teslimlerini bekletme.
- [x] Python’da mevcut yüz bulma, hizalama, kalite ve örnek seçimini paylaş. Koltuk veya gövde arama. §1.5 ölçütlerini uygula. Aynı karenin tekrarını sayma. Çoklu yüz veya kişiler arası tutarsızlıkta tüm denemeyi reddet. En az 3 ayrı kaliteli ve tutarlı kareden en fazla 5 vektör üret. Go model sürümünü, boyutları, sonlu değerleri, norm ve tutarlılığı tekrar doğrulasın.
- [x] Analiz sırasında veritabanı kilidi tutma. Sonuç gelince aktif üyeliği transaction içinde kilitle, sürümü ve işin hâlâ geçerli olduğunu denetle. `replaceEmployeeFaces` ile örnekleri atomik değiştir, sürümü artır ve güncel durumu dön. Eski sürümde 409 ile durumu yeniden okut. Silme de sürümü artırıp bekleyen işleri iptal etsin. Geç veya yinelenmiş sonuç silinmiş kaydı geri getirmesin. Hata ve zaman aşımında önceki kayıt korunsun.
- [ ] HTTPS kullan. Kareleri galeriye, sunucu diskine, teslim kuyruğunun kalıcı deposuna, loglara veya hata raporlarına yazma. Bellek referanslarını başarı, iptal, hata ve süre aşımında bırak. Mobil geçici dosyaları temizle. Yalnız şablonları sakla. Geçersiz yük, worker kesintisi ve eşzamanlı silme testlerinden sonra **commit** `feat(vision): process employee phone scans without chair assignments`.

### 5.3 Kişisel kayıt ekranı ve yönlendirme

- [x] `mobile/src/cameras.js` içinde `EmployeeFaces` ekranını müşteri `FaceEnrollment` akışından ayır. Çalışan ekranında kaynak listesi veya IP kamera çağrısı yapma. `missing` için “Yüzümü kaydet”, `needs_refresh` için gerekçeyle “Yüz kaydımı yenile”, `ready` için kayıtlı bilgisi ve isteğe bağlı yenileme göster. “Yüz kaydımı kaldır” yalnız `has_record=true` ise görünsün. Yükleme veya hata sırasında yanlış düğme gösterme.
- [x] Expo SDK ile uyumlu `expo-camera` ve gerekli dosya işlemlerini kur. Kamera iznini tarama başlatılınca iste. Mikrofon veya galeri izni isteme. Ret halinde tekrar deneme, kalıcı rette ayarlara gitme, kamera meşgulse açıklama ve geri dönüş sun. IP kamerasına sessizce geçme.
- [ ] Ön kamera önizlemesinde yüz hizalama ovali, kısa metin, geri sayım ve 5 adımlı ilerleme göster. “Yüzünü ortala, ışık önden gelsin, kadrajda yalnız sen ol” ile başla. Hazır olunca önden 2, hafif sağa ve sola bakarken birer, yeniden önden 1 kare al. Pozlar arasında bekle. Baş hareketini zorunlu kılma. İlerleme çekilen kareleri göstersin, doğrulama sonucunu sunucudan bekle. Dönüş ve aynalamayı düzelt, uzun kenarı en fazla 1280 piksele indir, konum dahil EXIF bilgisini çıkar.
- [ ] Çekim bitince kamerayı serbest bırak. Gönderimde ikinci dokunmayı engelle. Yüz yok, birden fazla kişi, bulanıklık, ışık, tutarsız örnek ve servis hatasını ayrı, uygulanabilir mesajlarla göster. Ekrandan çıkış, uygulamanın arka plana alınması veya hesap değişiminde çekimi durdur ve dosyaları temizle. Yanıt kaybolursa tekrar yüklemeden önce durumu sorgula.
- [x] Silme öncesi onay iste. `DELETE /employees/me/face-enrollments` ile yalnız kendi kaydını sil. Başarıda ekran ve kutuyu birlikte yenile. Hata halinde yanlış başarı gösterme. **Commit** `feat(mobile): guide self enrollment with the front camera`.

### 5.4 Bildirim kutusunu iki role aç

- [x] `mobile/src/workspace.js` içinde zil ve `alerts` rotasındaki patron kısıtını kaldır. Yüz durumunu iki rol için de işletme kapsamında yükle. Haftalık `/alerts` isteği, rapor rotası, okundu işlemi ve haftalık push yalnız patronda kalsın. Çalışan hesabıyla bu istekleri yapma.
- [x] `mobile/src/alerts.js` içinde kişisel hatırlatmayı haftalık satırlardan bağımsız göster. `missing` için “Çalışan yüz kaydını oluştur”, `needs_refresh` için “Çalışan yüz kaydını yenile” yaz. Dokununca doğrudan `employee-face` ekranını aç. Haftalık raporun okundu API’sini çağırma. Kutuyu açmak veya taramadan dönmek görevi kapatmasın.
- [x] Hatırlatmayı durumdan türet. Veritabanına tekrar eden bildirimler veya yeni push işi yazma. Zil sayısı, yetkili görülmemiş rapor sayısı ile açık yüz görevinin toplamı olsun. İki kaynak bağımsız yüklensin. Biri hata verince diğerini gizleme. Boş kutu mesajını sadece ilgili kaynaklar başarıyla yüklenip boşsa göster.
- [ ] Girişte, işletme değişiminde, ön plana dönüşte, kutu açıldığında, elle yenilemede ve kayıt/silme sonrasında ortak durumu yenile. Eski üyeliğin gecikmiş yanıtını yok say. Başarıda hatırlatma kalksın, silmede hemen tek satır olarak dönsün. Her iki rol ve sayaç testlerinden sonra **commit** `feat(mobile): show one personal face reminder in the inbox`.

### 5.5 Eski daveti ve oturum kısayolunu kaldır

- [x] `cameras.js` kamera atamalarından “Çalışandan yüz kaydı iste” ve çalışan yüzünü kaldırma düğmelerini, isteklerini ve kullanılmayan state’i kaldır. Kamera adresi, atama, test ve bağlantı kontrollerini koru. `management.js` içindeki davet sorgusu ve banner’ı kaldır. Yönetim → Çalışan yüzü iki rolde de kalsın.
- [x] `visits.js` içinde “Bu sen misin?” düğmesi, onay diyaloğu ve otomatik ret/kayıt yönlendirmesini kaldır. Yanlış oturum normal ret ile kapatılabilsin. Müşteri önerileri, farklı müşteri seçme, misafir oluşturma, onay ve gelir hesapları değişmesin. Oturum görüntüsünden çalışan kaydı çıkarma.
- [ ] API’de patron dahil başkasının yüzünü silme ve manuel davet yetkisini kapat. Eski istemciler için davet sorgusu geçişte `requested=false` dönsün. Eski çalışan kamera kaydı başlatma yolunu güncelleme mesajıyla kapat. Açık eski çalışan işlerini geçersiz kıl, geç sonuçları reddet. Müşteri işlerine dokunma. Yeni mobil sürüm dağıtıldıktan sonra eski davet rotalarını ve `employee_face_requested_at` bağımlılıklarını kaldır. Kolonu yalnız eski sunucular devreden çıkınca yeni migration ile temizle. Uygulama ve API geçişi hazır. Eski sürüm kaldırılana kadar uyumluluk yanıtı korunuyor.
- [x] API değişikliklerinde yerel Postman koleksiyonunu güncelle ve Git dışında tut. Özel socket akışını `docs/decisions` altında, yeni kullanımı README’de belgele. **Commit** `refactor: retire employee face invitations and session self identification`.

### 5.6 Kabul ve teslim

- [x] PostgreSQL 17 ve pgvector üzerinde temiz migration ile tüm Go testleri geçti. Kamera entegrasyon testi atanmamış patron taramasını, çalışan taramasını, başarısız yenilemede eski kaydın korunmasını, silme sırasında gelen geç sonucu ve eski kayıt başlatma yolunun kapanmasını doğruladı.
- [x] 35 vision ve 22 mobil testi geçti. Android Expo export ve Android prebuild tamamlandı. Üretilen Android manifestinde kamera izni görüldü.

- [ ] Aşağıdaki backend, vision ve mobil test komutlarını çalıştır. Temiz kurulum ve eski veriden migration dene. Eski geçerli profil, bekleyen davet, eski iş sonucu, atamasız üye, kapatılan üyelik, farklı işletme, iki cihazda yenileme/silme yarışı ve servis yeniden başlatmayı doğrula.
- [ ] Patron ve çalışan hesaplarında boş kayıt → tek hatırlatma → açıp vazgeçme → başarısız deneme → başarılı tarama → hatırlatmanın kalkması → başarısız yenilemede eski kaydın korunması → silme → tek hatırlatmanın dönmesi zincirini test et. Yetersiz kayıtla yenileme ve silme de erişilebilir olsun. Patronda iki okunmamış rapor ve bir görev varken sayaç 3, çalışanda yalnız görev varken 1 olsun.
- [ ] Kamera bağımlılığı için yeni Android test APK’sı oluştur. Cloud ortamında Android SDK olmadığı için APK ve cihaz doğrulaması açık. Gerçek telefonda izin reddi, karanlık, çoklu yüz, ekran dönüşü, çevrimdışı kullanım ve yeniden açılışı dene. Atanmış kamera olmadan kayıt yap. Ardından koltuk kamerasında aynı çalışanı tek başına ve müşteriyle birlikte dene. Çalışan tek başına hizmet başlatmamalı, müşteri izlenebilmeli. Tarama sırasında canlı yayının kesilmediğini ve analiz hızını ölç.
- [ ] Müşteri kartından IP kamera kaydı, bekleyen oturum bildirimi, normal ret, misafir ve kayıtlı müşteri onayı, mola dönüşü, tek ziyaret/gelir ve haftalık rapor erişimini tekrar doğrula. Saha kanıtı olmayan adımları açık bırak. **Commit** `test: verify employee self enrollment and inbox lifecycle`.

## Tasarım koruma kuralı

- Mevcut mobil tasarımı, tema token’larını, renk paletini, navigasyonu, kart/buton/başlık bileşenlerini, blur/animasyon ve yerleşim düzenini değiştirme. Yeni tasarım kararı veya yeni stil sistemi kurma.
- Yeni ekran ve geri bildirimler mevcut `Screen`, `Box`, `Banner`, `Button`, `Field`, `Title`, `ScreenHeader`, `Section`, `Stack`, `useAction`, `useDraftGuard`, `theme.js` bileşen ve kalıplarıyla aynı görünümde olacak.
- Sadece istenen davranışı değiştir; mevcut ekranların geri kalan görünümüne dokunma.

## Test komutları

```bash
./scripts/test-backend.sh
analytics/output/.venv/bin/python -m unittest discover -s analytics -p 'test_*.py'
(cd mobile && npm test)
vision/.venv/bin/python -m unittest discover -s vision/tests -p 'test_*.py'
```

`KONTROL-EDILECEKLER.md` kullanıcı doğrulaması içindir; Git’e ekleme/commit etme.
