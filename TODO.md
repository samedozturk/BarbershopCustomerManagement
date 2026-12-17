# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Aşağıda yalnızca açık işler var; tamamlanan maddeler incelendikten sonra listeden kaldırılır.

## Uygulanan işler ve kabul ölçütleri

1. **Rapor modülünü sıfırdan, mevcut uygulamayla uyumlu ve bağımsız bir yapı olarak kur.** Bu iş mevcut `mobile/src/reports.js` ekranında küçük bir düzeltme değildir; rapor alanı temelden yeniden tasarlanıp uygulanacak. **Yeni rapor modülü eski rapor ekranının/modülünün tamamen yerini alacak; eski rapor bileşenleri, rotaları ve kullanılmayan artıkları kaldırılacak.** Mevcut ekranın parçalarını yerinde yamalamak yerine; navigasyon, tema, işletme/rol değişimi, oturum, hata/boş durumlar ve diğer ekranlarla ilişkileri baştan doğru kurulacak. Mevcut API sözleşmeleri ve çalışan/patron veri kapsamı korunacak; yalnızca rapor için gerçekten gerekliyse backend ucu eklenecek/güncellenecek ve ilgili testler, Swagger ve mobil API dokümanı güncellenecek. `Workspace` Raporlar sekmesi, Özet’teki istatistik bağlantısı, haftalık rapor ve bildirim akışı yeni modülle sorunsuz çalışmaya devam edecek.

   **Teknik sınırlar ve entegrasyon:**
   - Rapor kodu kendi modülünde/dosyalarında organize edilecek; diğer ekranların iç bileşenlerine sıkı bağımlılık kurulmayacak, döngüsel import oluşturulmayacak.
   - Mevcut `Screen`, `Box`, `Button`, `Chip`, `Section`, `Stack`, `Result`, `BarChart`, `TrendChart`, `DateField` ve tema token’ları kullanılacak; yeni tasarım sistemi, ağır UI kütüphanesi, gradient/animasyon/süslü kart eklenmeyecek.
   - `Workspace` içindeki Raporlar sekmesi ve Özet’teki “İşletme istatistikleri / İstatistiklerim” bağlantısıyla sorunsuz çalışacak; işletme veya rol değişince eski işletmenin verisi görünmeyecek, yükleme durumları sıfırlanacak.
   - Rapor ekranı tek uzun sayfa olmayacak; kısa, taranabilir bölümlere/sekmelere ayrılacak. Sayılar, etiketler ve dönem bilgisi açık olacak; gereksiz tekrar ve işlevsiz görsel öğe bulunmayacak. Küçük ekran, büyük yazı, açık/koyu tema ve dokunma hedefleri kontrol edilecek.

   **Patron görünümü (`İşletme istatistikleri`):**
   - `Genel`: işletme toplam geliri, ziyaret sayısı, ortalama ziyaret tutarı, önceki döneme göre değişim ve dokunulabilir günlük gelir/ziyaret trendi.
   - `Dağılım`: çalışan bazlı gelir/ziyaret/ortalama/pay ve hizmet bazlı kullanım/gelir/pay; sade liste/çubuk gösterimi yeterli.
   - `Müşteriler`: yeni/tekrar gelen sayıları, tipik ziyaret aralığı, güncel segment dağılımı (dönemden bağımsız olduğu yazılacak) ve belirlenen gündür gelmeyenler listesi (sayfalı).
   - `Tahminler`: tarih seçici; gün içi yoğunluk, 1/30 günlük işletme tahmini, haftalık tahmin + hafta raporu erişimi ve dönüş adayları (30/60/120 gün). Yalnız işletme sahibine açık olacak.

   **Çalışan görünümü (`İstatistiklerim`):**
   - Yalnız kendi geliri, ziyaret sayısı/ortalaması, önceki döneme göre değişimi ve günlük trendi; işletme toplamı ve diğer çalışanlar görünmeyecek.
   - `Dağılım`: yalnız kendi sattığı hizmetlerin kullanım/gelir dağılımı; çalışan karşılaştırması olmayacak.
   - `Müşteriler`: yalnız erişebildiği müşteriler için yeni/tekrar, segmentler ve gelmeyenler.
   - `Tahminler`: yalnız erişebildiği müşterilere ait dönüş adayları; işletme geneli gün içi/işletme/haftalık tahminler kapalı kalacak.
   - Tüm rapor uçları ve ekranları çalışan kapsamını koruyacak; başka çalışan/patron verisi hiçbir koşulda gösterilmeyecek.

   **Test ve kabul:** Raporlar için yeni yapı üzerinden yükleme/hata/boş durum, dönem değişimi, işletme/rol değişimi, grafik dokunma değeri ve çalışan veri kapsamı testleri eklenecek/güncellenecek. Entegrasyon testleri (`./scripts/test-backend.sh`) ve mobil testler (`npm test`) geçmeli; cihazda açık/koyu tema ve küçük ekranda manuel kontrol yapılmalı.

   **Riskler ve dikkat edilecekler:**
   - Çalışan hesabında patron/işletme geneli veri sızıntısı oluşmaması; tüm rapor uçlarında rol ve üyelik kapsamının korunması.
   - İşletme değiştirildiğinde veya rol değiştiğinde önceki işletmenin rapor state’inin ve verisinin ekranda kalmaması.
   - Yeni modülün eski `reports` bileşenlerine bağlı diğer ekranlarda kırılma oluşturmaması; rapor bileşenleri ile `visits`/`alerts` arasında gereksiz bağımlılık veya döngüsel import oluşmaması.
   - Mevcut API sözleşmelerinin değişmesi durumunda Özet, haftalık tahmin raporu, bildirim kutusu ve müşteri detayı akışlarının bozulmaması.
   - Küçük ekran, büyük yazı, açık/koyu tema ve grafik dokunma etkileşimlerinde yerleşim/erişilebilirlik bozulması.
   - Otomatik testlerin UI etkileşimlerini tam kapsamaması; cihazda manuel doğrulama ihtiyacı.

2. **Müşteri ziyaretlerinde tarih seçimi.** `Tarih seç` düğmesi, biri yıl biri ay için iki seçim alanı açacak. Ay seçimi `Yılın tamamı` ile başlayacak ve aylar yalnızca açılan listede görünecek. Onaylanan dönem mevcut `period` parametresini kullanacak.
3. **Ziyaretlerde gün filtresi.** Seçilen gün İstanbul takvimine çevrilerek `date=YYYY-MM-DD` parametresiyle ilk sayfa yüklenecek. Seçilen tarih ve filtreyi temizleme yolu belirgin olacak. Bugünün seçilmesi, boş sonuç ve İstanbul gün sınırı doğrulanacak.
4. **Müşteri segment seçimi.** Segment düğmeleri yerine varsayılanı `Tümü` olan tek seçim alanı kullanılacak. Seçim mevcut `segment` sorgu parametresini ve ilk sayfayı kullanacak.

## Doğrulama durumu

- Rapor modülü yeniden kuruldu ve üç filtre güncellendi. Go/PostgreSQL entegrasyon testleri, mobil sözleşme testleri ve Android/iOS paketleme kontrolü tamamlandı.
- Açık/koyu tema, küçük ekran, büyük yazı ve dokunma davranışının fiziksel cihazda manuel doğrulaması bekliyor.

## Tasarım koruma kuralı

- Mevcut mobil tasarımı, tema token’larını, renk paletini, navigasyonu, kart/buton/başlık bileşenlerini, blur/animasyon ve yerleşim düzenini değiştirme. Yeni tasarım kararı veya yeni stil sistemi kurma.
- Yeni ekran ve geri bildirimler mevcut `Screen`, `Box`, `Banner`, `Button`, `Field`, `Title`, `ScreenHeader`, `Section`, `Stack`, `useAction`, `useDraftGuard`, `theme.js` bileşen ve kalıplarıyla aynı görünümde olacak.
- Sadece istenen davranışı değiştir; mevcut ekranların geri kalan görünümüne dokunma.

## Test komutları

```bash
./scripts/test-backend.sh
analytics/output/.venv/bin/python -m unittest discover -s analytics -p 'test_*.py'
(cd mobile && npm test)
```

`KONTROL-EDILECEKLER.md` kullanıcı doğrulaması içindir; Git’e ekleme/commit etme.
