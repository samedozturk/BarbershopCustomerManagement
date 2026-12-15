# 0004 Sabit berber koltukları

**Durum** Kabul edildi

- Her işletme üyesine en fazla bir koltuk, her koltuğa bir kamera atanır. Kamera kimliği işletme içinde benzersizdir. Kamera kimliği cihazı tanımlar ve kimlik doğrulama bilgisi olarak kullanılmaz.
- Koltuk ataması yalnızca aynı işletmenin üyeliğine bağlanabilir. Üyeliği kapatılmış çalışanlar kamera olaylarında seçilemez.
- Tamamlanan kamera olayı işletme sahibi yetkisiyle gönderilir. API, olay geldiğinde `camera_key` ile koltuğun aktif üyesini bulup oturuma kaydeder. Aktif eşleşme yoksa `409` döner.
- Yalnızca atanmış aktif üye oturumu görebilir, onaylayabilir veya reddedebilir. İşletme sahibi de kendi koltuğuna ait oturumlarda aynı akışı kullanır.
- Hizmeti veren üye ve onaylayan üye ayrı alanlarda saklanır. Kamera ataması değişse bile kaydedilmiş oturum ve ziyaretlerin çalışanı korunur. Önceki atamasız oturumlar onay listesine alınmaz.
