# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Aşağıda yalnızca açık işler var; tamamlanan maddeler incelendikten sonra listeden kaldırılır.

## Açık işler

1. **Hesap ekranı UI sadeleştirmesi (çalışan + işletme sahibi).** Yönetim → Hesap ekranındaki “Çalışan berber / İşletme sahibi” altındaki yan yana Ayarlar ve Çıkış yap butonları ile ayrı “Kalıcı işlemler” kutusu kaldırılsın. Ayarlar butonu bu ekrandan silinsin (Yönetim menüsündeki Ayarlar ve işletme seçici menüsündeki Ayarlar kalsın). Çıkış yap, Hesabı sil ve patron için İşletmeyi sil aynı dikey listede alt alta gösterilsin; sadece Hesabı sil (patron için ayrıca İşletmeyi sil) kırmızı kalsın. Ortak bileşen kullanıldığı için değişiklik hem çalışan hem patron hesabında geçerli olmalı; işletme seçicideki Hesap paneli de aynı düzene uymalı.
2. **Çalışan hesabı veri kapsamını doğrula ve düzelt.** Çalışan hesabında Özet, Raporlar, Müşteriler, Ziyaretler ve varsa tahmin ekranları yalnızca çalışanın kendi gelir/ziyaret/müşteri verisini ve kendi müşterileriyle ilgili AI tahminlerini göstermeli; işletme geneli başka çalışan/patron verisi görünmemeli. Backend’deki `employee_membership_id` / görünür müşteri filtrelerini tüm ilgili uçlarda ve mobil ekranlarda kontrol et; eksik kapsam olan yerler için gerekli API/UI düzeltmelerini yap ve test ekle. Bu değişiklik yalnızca çalışan kapsamına yönelik; ortak UI değişiklikleri patron hesabında da korunmalı.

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
