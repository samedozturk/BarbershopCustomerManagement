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

- Görüntü işleme koltuk izini aynı oturumdaki geçici yüz örnekleriyle destekler. Kesin olmayan geçişlerde hizmet aralıkları ayrı kalır. 45–300 saniye içinde güçlü biçimde doğrulanan dönüş, bekleyen ilk oturumla aynı transaction içinde birleşir. Berber hizmet sonunda müşteri ve hizmetleri onaylar.
- Üye ad veya telefon olmadan bir oturumu yeni misafir profiline bağlayabilir. Uygun yüz örnekleri 15 dakikaya kadar bellekte bekler ve onay işlemi sırasında bu profile kaydedilir. Profil bilgileri sonradan aynı müşteri kaydına eklenir.

## Çalışanın telefonla yüz kaydı

- Aktif üyelik kendi işletmesindeki çalışan şablonuna erişir. İşletme sahibi de kendi hesabıyla aynı yolu kullanır. Mobil istemci ön kameradan beş JPEG kareyi HTTPS üzerinden gönderir.
- Go, tarama işini geçici bellekte tutar. Python ayrı bir tüketicide özel socket üzerinden işi alır ve müşteri kaydında kullanılan yüz modeliyle işler. Koltuk ataması gerekmez. Kareler canlı oturum analizine veya kalıcı olay kuyruğuna girmez.
- Başarılı tarama aktif üyelik ve kayıt sürümü yeniden doğrulanınca şablonları değiştirir. Silme sürümü artırır ve bekleyen taramayı iptal eder. Yüz kaydı durumu mobil bildirim kutusundaki hatırlatmayı belirler.
