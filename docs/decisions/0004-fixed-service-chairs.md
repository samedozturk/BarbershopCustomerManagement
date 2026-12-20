# 0004 Sabit berber koltukları

**Durum** Kabul edildi

- Her işletme üyesine en fazla bir koltuk, her koltuğa bir kamera atanır. Kamera kimliği işletme içinde benzersizdir. Kamera kimliği cihazı tanımlar ve kimlik doğrulama bilgisi olarak kullanılmaz.
- Koltuk ataması yalnızca aynı işletmenin üyeliğine bağlanabilir. Üyeliği kapatılmış çalışanlar kamera olaylarında seçilemez.
- Tamamlanan kamera olayı işletme sahibi yetkisiyle gönderilir. API, olay geldiğinde `camera_key` ile koltuğun aktif üyesini bulup oturuma kaydeder. Aktif eşleşme yoksa `409` döner.
- Yalnızca atanmış aktif üye oturumu görebilir, onaylayabilir veya reddedebilir. İşletme sahibi de kendi koltuğuna ait oturumlarda aynı akışı kullanır.
- Hizmeti veren üye ve onaylayan üye ayrı alanlarda saklanır. Kamera ataması değişse bile kaydedilmiş oturum ve ziyaretlerin çalışanı korunur. Önceki atamasız oturumlar onay listesine alınmaz.

## Yerel görüntü işleme bağlantısı

- Go API üyelik, kamera ataması, kayıt, aday arama ve oturum verisini yönetir. Tek Python worker tüm işletmelerin aktif kameralarını aynı makinede özel Unix socket üzerinden alır. Socket dizini 0700, dosya 0600 izinleriyle çalışır. Worker işletme kimliğini eşleşme koşulu olarak gönderir. Go her istekte kamera atamasını ilgili işletme ve aktif üyelikle doğrular. Kamera görevleri işletme ve atama kimliğiyle, teslim kuyruğu işletme ve olay kimliğiyle ayrılır.
- Yeni olaylarda kamera sürümü ve UUIDv4 olay kimliği kullanılır. Aynı olayın tekrarı aynı oturumu döndürür. Atama değişince önceki sürümden yeni olay kabul edilmez.
- Worker müşteri önerisini atanmış üyenin erişimiyle sınırlar. API oturum ekleme, listeleme ve onay anında erişimi yeniden denetler.

## Müşteri geçişi ve misafir profili

- Görüntü işleme koltuk izini aynı oturumdaki geçici yüz örnekleriyle destekler. Kesin olmayan geçişlerde hizmet aralıkları ayrı kalır. 45–900 saniye içinde başlayan ve yeni oturum sırasında güçlü biçimde doğrulanan dönüş, bekleyen ilk oturumla aynı transaction içinde birleşir. Berber hizmet sonunda müşteri ve hizmetleri onaylar.
- API, kamera dönüşü bağlayamadıysa yeni güçlü eşleşme geldiğinde ve açılışta bekleyen oturumları denetler. Aynı aktif kamera atamasında aynı üyeye ve aynı müşteriye ait iki güçlü eşleşmede, önceki bitiş ile sonraki başlangıç arasındaki mola 45–900 saniyeyse aralıkları birleştirir. Araya giren ya da çakışan kayıt, şüpheli durum veya etkin dönüş kilidi bu ek kontrolü engeller. Her yeni aralık ilk kayda bağlanır. Daha önce birleşmiş bir grup başka bir grubun altına taşınmaz.
- Üye ad veya telefon olmadan bir oturumu yeni misafir profiline bağlayabilir. Uygun yüz örnekleri 15 dakikaya kadar bellekte bekler ve onay işlemi sırasında bu profile kaydedilir. Profil bilgileri sonradan aynı müşteri kaydına eklenir.

## Çalışanın telefonla yüz kaydı

- Aktif üyelik kendi işletmesindeki çalışan şablonuna erişir. İşletme sahibi de kendi hesabıyla aynı yolu kullanır. Mobil istemci ön kameradan beş JPEG kareyi HTTPS üzerinden gönderir.
- Go, tarama işini geçici bellekte tutar. Python ayrı bir tüketicide özel socket üzerinden işi alır ve müşteri kaydında kullanılan yüz modeliyle işler. Koltuk ataması gerekmez. Kareler canlı oturum analizine veya kalıcı olay kuyruğuna girmez.
- Başarılı tarama aktif üyelik ve kayıt sürümü yeniden doğrulanınca şablonları değiştirir. Silme sürümü artırır ve bekleyen taramayı iptal eder. Yüz kaydı durumu mobil bildirim kutusundaki hatırlatmayı belirler.


## Uzun molada araya başka birinin girmesi

- Worker aynı atamanın en fazla 20 geçmiş aralığını bellekte karşılaştırır. Dönüş başlangıcı önceki bitişten en fazla 900 saniye sonra olabilir. İlk 25 saniyede yeterli yüz yoksa aktif izde karşılaştırma sürer. Birden fazla uyumlu kişi, farklı açılış yüzü veya belirsiz ara oturum varsa kayıtlar ayrı kalır.
- İlk kilit isteğinde son doğrulama zamanı ve farklı kişilere ait olduğu doğrulanan ara olay kimlikleri özel socket üzerinden gönderilir. Geç doğrulamada API güncel bir ölçüm ister. Bekleyen ara kayıtlar açıkça belirtilmelidir. Araya onaylanmış hizmet girmesi veya zaman çakışması birleşmeyi engeller. Kilit alırken ve olay tesliminde kontrol tekrarlanır.
- Aradaki kaydı silme veya hizmet sayma kararını kamera vermez. Onay veya ret ilgili berbere aittir. Günlük ortalama, ilk hizmet aralığının süresi ile birleştirilen parçaların sürelerinin toplamını kullanır.

## Hizmet belirtilerine göre inceleme

- Puan yalnızca tamamlanmış kamera kaydının listeleneceği yeri etkiler. Yüz eşiği, çalışan kontrolü, 25 saniyelik başlangıç ve 45 saniyelik bitiş süreleri değişmez. Puan olasılık değildir. 12 kareden veya saniyede ortalama yarım gözlemden az veri varsa puan üretilmez.
- Başlangıç 50 puandır. Ölçümlerin en az %80’inde uzun ve dar gövde kutusu ayakta durma işareti olarak 25 puan düşürür. En az beş dakikalık süre 25, müşteri önerisi veya adaylar 35 puan ekler. Yakında tekrarlanan çalışan gözlemi veya hareket 35, yalnız tekrarlanan yakınlık 30 puan ekler. Bu son iki katkı birlikte uygulanmaz. Üst sınır 100'dür.
- İlk teslimde yalnız en az 60 saniye ve 300 saniyeden kısa süren, en fazla 25 puanlı, adaysız, bağlantısız ve eşleştirme hatası olmayan kayıtlar ayakta durma gerekçesiyle ayrılır. Bunlar normal bildirim ve eşleşmemiş müşteri sayısına dahil edilmez. Birleşme anında doğrulanan aradaki bağımsız, henüz incelenmemiş, adaysız ve beş dakikadan kısa kayıtlarda sınır 50 puandır.
- Kayıt beklemede kalır. Geri taşıma işlemi üye, işletme, durum, dönüş kilidi ve sürüm denetimiyle yapılır. Sürüm artar. Geri taşınan kaydı otomatik olarak tekrar ayırma. Yüz örnekleri için mevcut saklama süresi değişmez.
- Beş dakikadan kısa şüpheli oturumları, bitişten 15 dakika sonra normal sorgudan çıkar. Arşiv sorgusu aynı üyelik ve dönüş kilidi denetimini uygular. Arşivleme bir liste filtresidir. Kamera olayı kimliğini ve dönüş ilişkilerini korur, biyometrik örneklerin ömrünü uzatmaz.
- Toplu ret en fazla 100 seçili şüpheli oturumu tek işlemde sonlandırır. Sürüm, kilit veya üyelik uyuşmazlığında tamamını geri al. Otomatik arşivleme kamera hatası istatistiğine girmez, berberin hizmet verilmedi kararı girer.

## Kamera testi panelinde çalışanlar

Panel açıkken önizlemede diğer yüzler için ayrı bir iş parçacığı yalnızca çalışan eşleşmesi ister. Aynı yüze en erken iki saniye sonra tekrar bakar. İki olumlu sonuçtan sonra çalışan etiketi gösterilir ve kontrol aralığı altı saniyeye çıkar. Takip kaybolunca etiket temizlenir. Bu sonuçlar koltuk seçimine, müşteri önerisine veya oturum kararlarına aktarılmaz.
