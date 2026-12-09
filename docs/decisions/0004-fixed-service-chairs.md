# 0004 Sabit berber koltukları

**Durum** Kabul edildi

- Her işletme üyesine en fazla bir koltuk, her koltuğa bir kamera atanır. Kamera kimliği işletme içinde benzersizdir. Kamera kimliği cihazı tanımlar ve kimlik doğrulama bilgisi olarak kullanılmaz.
- Koltuk ataması yalnızca aynı işletmenin üyeliğine bağlanabilir. Üyeliği kapatılmış çalışanlar kamera olaylarında seçilemez.
- Kamera entegrasyonu başladığında cihazın işletmesi doğrulanır ve hizmet başlangıcında o kameraya atanmış aktif üye oturuma kaydedilir. Atama yoksa oturum işletmenin bekleyen onay listesine düşer.
- Hizmeti veren üye ve oturumu onaylayan üye ayrı tutulur. Kamera ataması değişse bile önceki ziyaretlerin çalışanı korunur.
