# Mobil doğrulama

Android telefon ve iOS cihaz veya simülatörde bu listeyi ayrı ayrı çalıştır. Test API’sinde bir işletme sahibi, davetle katılan bir çalışan, ikinci bir işletme ve örnek hizmetler oluştur. Parola sıfırlama için erişebildiğin bir test posta kutusu kullan.

| Kontrol | Beklenen sonuç | Android | iOS |
| --- | --- | --- | --- |
| Kayıt, giriş, parola sıfırlama ve çıkış | Sıfırlama kodu gelir. Parola yenilendiğinde önceki oturum yeniden giriş ister. | Bekliyor | Bekliyor |
| İşletme oluştur, davetle katıl ve işletme değiştir | Tek üyelik doğrudan açılır. Birden fazla üyelik seçiciye gider. Önceki işletmenin verisi görünmez. | Bekliyor | Bekliyor |
| Özet ve Raporlar | Bugünkü gelir, ziyaret sayısı ve son yedi gün görünür. Tarih dönemi raporu değiştirir. Çalışan kendi verisini, sahip işletme genelini görür. Veri yokken ilgili boş durum gösterilir. | Bekliyor | Bekliyor |
| Ziyaret oluştur, düzenle ve iptal et | Mevcut veya yeni müşteri seçilebilir. Birden fazla hizmetin toplamı altta güncellenir. Tarih ve saat İstanbul’a göre kaydedilir. | Bekliyor | Bekliyor |
| Müşteri ara, filtrele, oluştur, düzenle ve sil | Profil aramadan bağımsız açılır. Dönüş olasılıkları veri olduğunda görünür. Sahip silme işlemini gerçekleştirebilir. | Bekliyor | Bekliyor |
| Bekleyen oturum ve haftalık uyarı | Üye kendi oturumunu onayladığında Özet’e döner. Çakışmada liste yenilenir. Sahip uyarıyı görüldü işaretleyince zil sayısı azalır. | Bekliyor | Bekliyor |
| Müşteri telefonu ve profil düzenleme | Telefon kartlarda biçimli görünür. Çakışma formu açık bırakır. Profil ayrı ekranda düzenlenir, başarı bildirimi kaybolur ve ziyaret geçmişi güncel kalır. | Bekliyor | Bekliyor |
| Haftalık push bildirimi | Bildirim ön planda görünür. Arka planda veya soğuk açılışta bildirime dokununca doğru işletmenin Haftalık uyarılar ekranı açılır. İzin reddi ve çıkış akışları doğrulanır. | Bekliyor | Bekliyor |
| Yönetim ve Ayarlar | Sahip hizmeti düzenleyebilir, daveti paylaşabilir ve iptal edebilir, çalışanın erişimini kapatabilir. Çalışan ekip bölümünü görmez. Tema ve sunucu adresi ayarlanabilir. | Bekliyor | Bekliyor |
| Hesap ve işletme silme | Yalnızca geçici test kayıtları kullanılır. Hesap silme parola ister. İşletme silme yalnızca sahibin hesabında görünür. Aktif çalışan varsa hesap silme engellenir. | Bekliyor | Bekliyor |
| Tema, küçük ekran, büyük yazı ve geri hareketi | Açık ve koyu temada içerik taşmaz. Android geri tuşu ve iOS geri hareketi önceki ekrana döner. Kaydedilmemiş düzenleme varsa onay sorulur. | Bekliyor | Bekliyor |
| Kayıt sırasında bağlantı kesintisi | Uçak moduna geçildiğinde belirsiz sonuç mesajı ve listeyi kontrol etme seçeneği görünür. Yeniden bağlantı kurup listeyi kontrol ettiğinde kayıt yinelenmez. | Bekliyor | Bekliyor |

## Örnek verili önizlemeler

Dar ekran, açık ve koyu tema, ziyaret onayı, uyarı, çalışan yetkisi ve bağlantı kesintisi örnek verili önizlemede denendi. Android ve iOS cihaz doğrulamaları tabloda bekliyor. Görsellerdeki işletme ve müşteri kayıtları test verisidir.

- [Özet, açık tema](screenshots/ozet-acik.png)
- [Haftalık uyarılar, açık tema](screenshots/uyarilar-acik.png)
- [Çalışan yönetimi, koyu tema](screenshots/calisan-yonetim-koyu.png)
- [Ziyaret onayı, koyu tema](screenshots/ziyaret-onayi-koyu.png)
