# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Bu tahmin güncellemesinin uygulaması tamamlandı. Telefonda ve üretim verisiyle doğrulama bekliyor.

## Tamamlanan tahmin işleri

- [x] **Gün içi yoğunluk yalnızca yarın gösterilsin.** Tahminler → Gün içi ekranında tarih seçiciyi kaldır. İstanbul takvimine göre yarının tarihini başlıkta göster ve sabah, öğleden sonra, akşam yoğunluğunu listele. Patron işletmenin toplam tahminini, çalışan yalnızca kendi ziyaret geçmişinden üretilen tahmini görsün. Tahmin üretimi ve API, çalışan kapsamını oturumun aktif üyeliğinden belirlesin. Yarın için yeterli veri yoksa boş durum göster. İstanbul gün sınırı, patron toplamı ve çalışan izolasyonunu test et.

- [x] **Gelir ve ziyaret tahminlerini gerçekleşenlerle aynı çizgi grafiğinde göster.** Gelir veya Ziyaret seçimine göre iki seri göster: gerçekleşenler bugünde, günlük AI tahmini çizgisi yarın sona ersin. Bugün henüz tamamlanmadıysa gerçekleşenin gün içi toplam olduğunu belirt. Geçmiş tahmin noktaları için hedef gün öncesinde kaydedilmiş tahminleri kullan. Eksik tahminleri sıfırla doldurma. Patron işletme toplamını, çalışan yalnızca kendi gerçekleşen gelir ve ziyaretlerini ve kendi verisinden üretilen tahminleri görsün. Grafik için tarihli serileri ve rol kapsamını API’de doğrula, gerçekleşen ve tahmin çizgilerini etiketle. `Son 7 gün` ve `Son 30 gün` geçmiş görünüm aralığını değiştirir. İki görünümde de yarın tek ileri tahmin noktasıdır.

- [x] **Yakında gelmesi beklenenler iki liste halinde gösterilsin.** Dönüş adayları ekranında zaman aralığı düğmelerini kaldır. Bugün başlayan `Önümüzdeki 7 gün` ve aynı dönemin devamı olan `8–30 gün içinde` listelerini birlikte göster. Müşteriyi tahmini dönüş tarihine göre tek bir gruba yerleştir ve en yakın tarihten başla. Aynı erişim kuralıyla adını, dönüş aralığını ve son ziyaretini göster; satırdan müşteri profiline git. Aralığı geçmiş, görünmez ve güncelliğini yitirmiş tahminleri dışarıda tut.

## Doğrulama

- Go/PostgreSQL, Python ve mobil testler geçti. Android ve iOS paketleri oluşturuldu.
- Tahmin yayıncı komutu, ayrı veritabanında sentetik ziyaretlerden işletme ve iki çalışan için yarının yoğunluk, gelir ve ziyaret tahminlerini yazdı.
- Telefon testi için güncel backend’e migration uygulandıktan sonra tahmin yayıncı komutu çalıştırılmalı.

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
