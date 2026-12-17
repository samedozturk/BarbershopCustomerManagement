# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Bu güncellemenin uygulama planı aşağıda. Maddeler kodda tamamlandı ve otomatik testler geçti. Telefonda doğrulama bekliyor.

## Ziyaret, müşteri ve davet güncellemesi

- [x] **Ziyaret kartı işlemleri.** Genişletilen kartta yetki varsa Düzenle ve Ziyareti iptal et düğmelerini doğrudan göster. Ara İşlemler düğmesini kaldır.
- [x] **Dönüş tahmini geri bildirimi.** 404 nedenini API ve mobil akışta incele. İsteğe bağlı tahmin uç noktası 404 verirse nötr bir boş durum göster. Diğer hatalarda geri bildirim ve otomatik yenileme kalsın. Tahmin bölümündeki Tekrar yükle düğmesini kaldır.
- [x] **Ziyaret günü seçimi.** Filtre uygulanmadan günlere göre listelenen ziyaretleri aç. Mevcut tarih seçicisini koru, ayrı Bugün ve Tüm günler düğmelerini kaldır. Seçili tarihi bir temizleme simgesiyle kaldır.
- [x] **Müşteri silme konumu.** Mevcut sahip yetkisini ve silme onayını koruyarak düğmeyi profil düzenleme düğmesinin altına taşı.
- [x] **Müşteri ziyaret geçmişi filtresi.** Müşteri detayında ay/yıl seçimi ekle. API müşteri geçmişini İstanbul takviminde seçilen ay veya yılla sınırlasın; seçim değişince sayfalama sıfırlansın. Üye kapsamını ve filtrelenmiş toplamı test et.
- [x] **Davet ve çalışan kartları.** İptal edilen davetleri listeden çıkar. Kabul edilen davetleri kullanım zamanı ve ilgili çalışanın bilgileriyle yeni tarihten eskiye sırala. Aynı çalışan için ayrı kart çıkarmadan mevcut ekip işlemlerini koru. API, Swagger, Postman ve entegrasyon testlerini güncelle.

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
