# 0005 Tahmin API'si

**Durum** Okuma uçları ve yerel yayın komutu uygulandı.

| Yol | Erişim | Dönen veri |
|---|---|---|
| `GET /api/businesses/{businessID}/forecasts/weekly?week_start=YYYY-MM-DD` | Aktif işletme sahibi | Haftalık ziyaret ve gelir aralığı, kapanmışsa gerçekleşen toplamlar ve aralığa göre durum |
| `GET /api/businesses/{businessID}/forecasts/business?start_date=YYYY-MM-DD&days=1` | Aktif işletme sahibi | 1 veya 30 günlük ziyaret ve gelir nokta tahmini, aralığı ve hesaplanma zamanı |
| `GET /api/businesses/{businessID}/customers/{customerID}/forecasts/return` | Müşteri profiline erişebilen aktif işletme üyesi | Beklenen dönüş tarihi ve aralığı, kullanılan yöntem, olasılıklar ve hesaplanma zamanı |
| `GET /api/businesses/{businessID}/customers/return-candidates` | Aktif işletme üyesi | Üyenin erişebildiği güncel tahminlerin 30, 60 veya 120 günlük olasılık sıralaması |
| `GET /api/businesses/{businessID}/forecasts/intraday?date=YYYY-MM-DD` | Aktif işletme sahibi | İstanbul saatine göre sabah, öğleden sonra ve akşam beklenen ziyaret başlangıçları, hesaplanma zamanı |

- Go, kimliği mevcut Bearer token doğrulamasından alır. Sorgu aynı işletmede aktif üyeliği ve uç için gerekli rolü kontrol eder. Dönüş tahmini ve aday listesi müşteri profiliyle aynı erişim kuralını kullanır. Çalışan kendi açtığı veya iptal edilmemiş ziyaretinde yer alan silinmemiş müşterileri görebilir. Tahmin bu müşterinin işletmedeki geçmişinden üretilir.
- GET uçları PostgreSQL'deki hazır sonuçları okur. Eğitim ve tahmin üretimi istek dışında çalışır. Her uç işletme ve hedef tarih veya müşteri anahtarıyla tek sonuç okur. Yayın komutu bir işletmenin PostgreSQL ziyaretlerini tek sorguda alır ve yeni sonuçları bir işlemde yazar. Daha eski çalıştırma, yeni bir sonucu ezemez. Yapay kayıtlar yayın komutunun girdisi değildir.
- Yetkili kullanıcı için sonuç yoksa `200` ve `unavailable` durumu döner. Geçersiz istek `400`, geçersiz oturum `401`, bulunamayan kaynak veya eksik işletme yetkisi `404` döner. Özel yanıtlar önbelleğe alınmaz.
- Tarihler İstanbul takvimine, parasal alanlar tam sayı kuruşa dayanır. Haftalık bitiş tarihi hariçtir. Haftalık gerçekleşen sonuç yalnızca kapanıştan sonra gösterilir.
- İşletme gelir tahmini `employee_revenue` alanında son 28 tamamlanmış İstanbul gününün kayıtlı gelir paylarına göre dağıtılır. Eksik işaretli günler ve iptal edilmiş ziyaretler hesaba girmez. Model işletme düzeyinde çalışır ve çalışan satırları bu tahminden türetilir. Atanmamış ziyaretlerin payı ayrı satırda gösterilir. Kuruş farkları dağıtımda dengelenir ve nokta, alt ve üst toplamları işletme tahminiyle eşleşir. Sıfır kayıtlı gelirde dizi boştur. Üye e-postası okuma sırasında güncel üyelikten alınır.
- Müşteri tahmini yanıtı kişisel bilgileri tekrarlamaz. Ziyaret eklenince, iptal edilince, tarihi değişince veya başka müşteriye taşınınca ilgili müşterinin sürümü değişir. Eski sonuç bir sonraki yayına kadar API'de görünmez. Silinen müşteri ve süresi geçmiş tahmin de gösterilmez. Yeni tablolar işletme veya müşteri kalıcı olarak silindiğinde yabancı anahtarlar üzerinden temizlenir.
- Yayın komutu günlük geri dönüş modelini İstanbul hesaplama gününden önce bilinen ziyaret olaylarıyla işletme başına bir kez eğitir. En az 20 gözlenmiş dönüş ve dönüş olmayan örnek günler gerekir. Olasılıklar son ziyaretten itibaren 30, 60 ve 120 gün için kümülatiftir. Müşteri geçmişi yetersizse veya takip döneminde kayıt eksiği varsa olasılık hesaplanmaz.


- Günlük gelir ve ziyaret karşılaştırmasında 7 veya 30 günlük geçmiş aynı zaman ekseninde gösterilir. Gerçekleşenler bugünün o ana kadarki toplamıyla biter. Yarın için işletme ve aktif çalışan tahminleri ayrı üretilir ve hedef İstanbul günü başlamadan yazılır. Grafik, hazır tahminleri kullanır ve boş günleri tahminle doldurmaz.
- Yaklaşan müşteri dönüşleri tahmini dönüş gününe göre ilk 7 gün ve 8–30. günler olarak ayrılır. Bugün birinci gündür. Aralığı geçmiş veya güncelliğini yitirmiş sonuçlar alınmaz. Çalışanın gördüğü son ziyaret zamanı kendi ziyaret kapsamındadır.
