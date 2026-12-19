# BarbershopCustomerManagement — Güncel TODO

> Tamamlanan maddeleri silme. Her aşamada ilgili testleri çalıştır, yalnız doğrulanan işi `[x]` yap ve kanıtını aynı commit içinde yaz. Kısmen tamamlanan işi böl. Fiziksel cihaz ve üretim kontrollerini gerçekten yapılana kadar açık tut. Yeni kamera davranışında §3 önceliklidir.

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
- [x] `mobile/src/visits.js`  içinde önce varsa sınır sorusunu göster. Güçlü eşleşmede öneriyi seçili getir, değiştirmeye izin ver. Belirsiz eşleşmede “Müşterin hangisiydi?” başlığı altında en fazla 3 adayı ön seçimsiz göster. “Hiçbiri” ile normal aramaya geç. Sonuç yoksa doğrudan arama, yeni müşteri ve “Misafir olarak kaydet” seçeneklerini sun. Müşteri seçimi değişirken seçili hizmetleri kaybetme. Onay yalnız berberin açık işlemiyle gerçekleşsin.
- [x] `GET /customers?is_guest=true` için görünürlük, silinme, arama ve segment koşullarıyla birlikte filtreyi hem sayım hem liste sorgusunda sayfalama öncesinde uygula. Parametre yoksa mevcut tüm listeyi döndür. Liste ve detay yanıtlarına `is_guest` ekle. Mobilde “Misafirler” filtresini segmentten bağımsız uygula. Filtre değişince ilk sayfaya dön. Misafir numarasıyla aramayı destekle.
- [x] `PUT /customers/{customerID}` ile misafire gerçek ad veya geçerli telefon eklendiğinde aynı satırı güncelle ve `is_guest=false` yap. Sadece telefon öğrenildiyse ad yerine “Müşteri #<id>” göster. Otomatik etiketi gerçek ad kabul etme. Telefon tekilliğini koru. Çakışmada 409 ver, girilen verileri kaybetme ve profilleri kendiliğinden birleştirme.
- [x] Yanlış müşteri seçildiyse mevcut `PATCH /visits/{visitID}` ile erişilebilir doğru müşteriye taşı. Hizmet fiyatı, çalışan, tarih ve toplam gelir değişmesin. İki müşterinin geçmişini ve segmentlerini yenile. Misafir ziyaretleri de normal ziyaretlerle aynı gelir ve analiz kurallarına girsin. Profil tamamlanınca hesaplar ikinci kez sayılmasın.

### 1.8 Doğrulama ve teslim sırası

- [ ] **Önce izleme testleri.** Sahte saat ve sentetik vektörlerle 5/25/45 saniye sınırlarının hemen öncesi, tam sınırı ve sonrasını dene. Ahmet 30. veya 44. saniyede dönerse tek oturum, Ferhat oturup kalırsa iki ayrı oturum bekle. 45 saniye tamamlandıktan sonra Ahmet'in dönüşü yeni oturumdur. Arka plandaki kafa, berberin eğilmesi, ayna yansıması, yüzün havluyla kapanması, hızlı geçiş ve kimliksiz dönüş senaryolarını ayrı ayrı test et.
- [ ] **Sonra migration ve backend.** Aynı kişiden beş örneğin tek aday oluşturmasını, üç yakın adayın ayrı görünmesini, uzak yüzlerin elenmesini ve kayıt yenileme hatasında eski örneklerin kalmasını test et. İşletmeler arası erişim, başka berberin oturumu, atama değişimi, müşteri silme, eski olay tekrarı, iki eşzamanlı onay, sınır birleştirme ve ters sırada teslim testlerini ekle.
- [ ] **Mobil ve misafir geçmişi.** İlk gelişte ad ve telefon olmadan misafir oluştur. İkinci gelişte aynı kayıt önerilsin. Dört ziyaret sonrasında beşinci gelişte profili tamamla. Tek müşteri ID'si, beş ziyaret, doğru toplam harcama ve Misafirler filtresinden çıkış doğrulansın. Ayrıca adayların hiçbirini seçmeme, yanlış öneriyi değiştirme, yüz kaydı olmadan onay, düzeltme, ret ve telefon çakışmasını test et.
- [ ] **Entegrasyon.** Önce geriye uyumlu Go alanlarını ve mobil ekranları hazırla, ardından worker'ın yeni olaylarını etkinleştir. API kesintisi, süreç yeniden başlatma, geçici örneklerin süresinin dolması ve aynı olayın tekrar tesliminde çift gelir oluşmadığını doğrula. Go ve Python paketleri, mobil testler ve tahmin testlerini aşağıdaki komutlarla çalıştır. Her aşamada başarısız testin sebebini kaydet ve düzelt.
- [ ] **Panel ve fiziksel telefon.** `./scripts/start.sh` çalıştır. Mobilde kamera IP'sini bir kez ata. Aynanın yanındaki telefondan yatay ve dikey yayını `http://127.0.0.1:8765` üzerinde izle. Panelde seçilen gövdeyi, mor yüz tespitini, geçiş nedenini, aynı/farklı/belirsiz oylarını, adayları ve olay teslimini göster. Geçici yüz izini kalıcı müşteri önerisinden ayrı etiketle. Paneli kapatıp senaryoyu tekrarla. Ekran kilidi ve ağ kesintisini ayrıca dene.
- [ ] **Gerçek eşleşme deneyi.** Test müşterisinin yüzünü karttan kaydet. İlk hizmeti bitir, onayla, servisi yeniden başlat. Yeni oturumda aynı müşteri ID'sinin önerildiğini gör. Farklı kişiyle tekrarla. Aynı kişi dönüşü, farklı kişi değişimi ve berber geçişini en az 5'er kez dene. Yanlış birleşme, yanlış bölünme, yanlış öneri, belirsiz karar sayısı ve analiz hızını kimliksiz özetle kaydet. Yanlış otomatik karar varsa eşikleri gözden geçirip farklı denemelerle tekrar doğrula. Fiziksel doğrulama olmadan doğruluk garantisi verme.
- [ ] Mevcut mobil görünümü koru. README, `docs/mobile-api.md`, OpenAPI, yerel Postman koleksiyonu ve ilgili mimari kararları güncelle. Yalnız doğrulanmış maddeleri tamamlandı olarak işaretle.

### 1.9 Yeni müşteri ve Yeni ziyaret ekranlarına misafir seçeneği ekle

**Kanıt** — PostgreSQL üzerinde `TestCameraWorkerFlow/manual_guest_creation_and_reuse` ile arama, profil, çakışan seçenekler, geri alma, tekrar kullanım ve tutarlar doğrulandı. İki formun misafir seçimi ve istekleri sahte mobil bileşenlerle sınandı. 21 mobil, 26 vision, 44 analitik testi ve Android Expo export geçti.

- [x] **Yeni müşteri** ekranına “Misafir olarak kaydet” seçeneğini ekle. Seçilince ad ve telefon zorunluluğunu kaldır. `POST /customers` isteğinde `{"create_guest":true}` kabul et, aynı işletmede kalıcı bir misafir profili oluştur ve detay ekranını aç. Bu işlem ziyaret veya gelir kaydı oluşturmasın.
- [x] **Yeni ziyaret** ekranında mevcut müşteri aramasından kayıtlı bir misafirin seçilebildiğini doğrula. “Misafir olarak kaydet” ile yeni profil açmayı da destekle. `POST /visits` isteğinde `{"create_guest":true,"service_ids":[12]}` kabul et. Geçerli hizmet seçilince misafir profilini, ziyareti ve hizmet tutarlarını tek transaction içinde kaydet. Hata halinde yarım profil bırakma.
- [x] Kamera oturumu, yeni müşteri ve manuel ziyaret için aynı misafir oluşturma kurallarını kullan. Profil “Misafir #<id>” etiketiyle **Misafirler** filtresinde görünsün. Ad veya telefon sonradan eklendiğinde aynı müşteri kimliği ve ziyaret geçmişi korunsun. Önceden kayıtlı misafir seçildiğinde ikinci profil oluşturma.
- [x] Her iki ekranı ve API isteklerini test et. Yeni müşteri ekranından açılan misafirin ziyaret sayısı sıfır olmalı. Yeni ziyaret ekranından açılan misafirin ilk ziyareti ve hizmet tutarı görünmeli. Geçersiz hizmet gönderilirse profil oluşmamalı.

## 2. Üretim tahminlerinin doğrulanması

- [ ] **Üretim sunucusu kurulduğunda tahmin operasyonunu doğrula.** Üretim veritabanına `016_daily_activity_forecasts.sql` migration'ını uygula; gerçek işletme verisiyle `analytics/publish_predictions.py --business-id <id> --history-from <tarih>` komutunu çalıştır. `daily_activity_forecasts`, `intraday_forecasts`, `weekly_forecasts` ve `customer_return_forecasts` tablolarında güncel satırları, `deploy/systemd` günlük/haftalık zamanlayıcılarının aktifliğini ve son çalışma günlüklerini doğrula.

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
