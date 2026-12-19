# 0002: Ziyaret, üyelik ve hesap kayıtlarının yaşam döngüsü

- **Durum:** Kabul edildi

## Karar

- İşletme sahibi aynı işletmedeki ziyaretleri, çalışan yalnızca kendi kaydettiği ziyaretleri düzeltebilir veya iptal edebilir. Düzeltmede müşteri, tarih ve hizmet listesi değişebilir. Listede kalan hizmetlerin kayıtlı fiyatı korunur. Yeni eklenen hizmetler katalogdaki güncel fiyatla kaydedilir. İptal zamanı saklanır. Geçmiş listeleri ve gelecekteki gelir/tahmin sorguları `cancelled_at IS NULL` filtresini kullanır.
- Ziyaretten bağımsız eklenen müşteri profili, profili açan üyeliğe bağlıdır. Çalışan bu profili ilk ziyaretten önce de görebilir, düzenleyebilir ve ziyaret kaydında seçebilir.
- Üyeler müşteri adı ve telefonunu güncelleyebilir. İşletme sahibi müşteriyi sildiğinde ad anonim bir değerle değiştirilir, telefon ve yüz vektörleri silinir. Ziyaret ve tutar kayıtları korunur. Müşteri aramaya, tekil geçmişe ve yeni ziyarete kapatılır.
- Müşteri segmenti İstanbul takvimine göre iptal edilmemiş ve gerçekleşmiş ziyaretlerden hesaplanır. Sahip işletme genelindeki, çalışan kendi ziyaretlerini kullanır. Aynı takvim günündeki ziyaretler tek ziyaret günü sayılır. Aralık medyanı hesaplanırken son dört aralık kullanılır.
  - `insufficient`: İkiden az ziyaret günü.
  - `lost`: Son ziyaretten bu yana en az 60 gün.
  - `at_risk`: Geçen süre medyanın 1,5 katını aştı veya en az 30 gün geçti ve medyan süre aşıldı.
  - `frequent`: En az üç ziyaret günü var ve medyan aralık en fazla 21 gün.
  - `regular`: Diğer müşteriler. Kurallar yukarıdaki sırayla uygulanır.
- Aktif ziyareti kaydeden üye müşterinin sonraki 30 gün içinde geri dönmesine ilişkin isteğe bağlı değerlendirmeyi kaydedebilir. Son yanıt ve zamanı tutulur. Ziyaretin iptali, ziyaretin başka müşteriye aktarılması veya müşteri profilinin silinmesi değerlendirmeyi kaldırır. İşletme silindiğinde değerlendirmeler ziyaretlerle birlikte silinir.
- İşletme sahibi çalışanları listeler ve üyeliği kapatır. Tarihsel ziyaretler ve oturum onayları eski üyeliğe bağlı kalır. Çalışan yeni bir davetle aynı üyelik üzerinden işletmeye dönebilir.
- Hesap silme mevcut parolayla doğrulanır. Bir kullanıcının sahip olduğu işletmelerin herhangi birinde aktif çalışan varsa istek reddedilir. Silinen kullanıcının kimlik bilgileri temizlenir, üyelikleri kapanır, eski tokenları geçersizleşir ve bekleyen işletme davetleri iptal edilir. Sahibi silinen işletmenin kayıtları saklanır. İşletmeye tekrar erişim için bu sürümde bir geri yükleme veya sahiplik devri akışı bulunmaz. İşletmeyi kalıcı silme mevcut ayrı işlemdir.
- Parola sıfırlama kodu Resend ile kayıtlı e-postaya gönderilir. Yalnızca kodun özeti saklanır. Kod 15 dakika geçerlidir ve tek kullanımlıktır. Başarılı sıfırlama önceki tokenları geçersiz kılar. Hesap varlığı istek yanıtından açıklanmaz. IP sınırına ek olarak PostgreSQL, hesap başına gönderim sıklığını ve tüm uygulamanın günlük gönderim sayısını sınırlar. Gönderim kuyruğu bellekte ve sınırlıdır. Başarısız gönderimler de kotaya sayılır, otomatik tekrar yapılmaz.

## Misafir kayıtlarını birleştirme ve kişisel notlar

- Notlar işletme, müşteri ve üyelikle sınırlıdır. Üyelik kapatıldığında veya müşteri silindiğinde notları veritabanı tetikleyicisi temizler.
- Sadece patron aynı işletmedeki telefonsuz misafiri aktif bir profile aktarabilir. İlk eşik olarak aynı modelde en az üç bağımsız örnek çifti için kosinüs uzaklığı en fazla 0,35 olmalıdır. Sonradan öğrenilmiş ve iptal edilmiş örnekler kullanılmaz. Bu eşik fiziksel kamera denemesiyle değerlendirilmelidir.
- Birleştirmede iki profil kimlik sırasıyla kilitlenir. Önizleme ve eşleşme yeniden kontrol edilir. Misafire bağlı bekleyen oturum veya açık yüz kaydı varsa işlem durur. Ziyaretler, geri dönüş değerlendirmeleri ve yazara özel notlar tek işlemde taşınır. Fiyat, hizmet ve ziyaret kimlikleri değişmez. Önceki müşteri tahminleri geçersizleştirilir. Kaynak misafir kapatılır ve yüz örnekleri silinir.
