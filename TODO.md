# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Aşağıda yalnızca açık işler var; tamamlanan maddeler incelendikten sonra listeden kaldırılır.

## Açık işler

1. **Davet ve çalışan kartları düzenlemesi.** `Yönetim → Ekip ve davetler` ekranında:
   - İptal edilen davetler listede görünmeyecek (mevcut davranış korunacak).
   - Yeni oluşturulan davetler listenin en üstünde görünecek (`created_at` yeni → eski).
   - Kabul edilen davetler kullanım zamanı (`accepted_at`) ve daveti kullanan çalışanın bilgisiyle gösterilecek; kabul edilenler kendi içinde kullanım zamanına göre yeni → eski sıralanacak. İlgili backend listeleme sorgusu `accepted_at` sıralamasını doğru yapacak şekilde güncellenecek.
   - Davet kartlarına dokununca detaylar aşağında açılıp kapanacak şekilde düzenlenecek; kartın özeti görünür kalacak, açıldığında kullanım zamanı/çalışan bilgisi veya bekleyen davet için kod, geçerlilik ve aksiyonlar görünecek. Mevcut tasarım bileşenleri ve `Ekipten çıkar` işlemi korunacak; aynı çalışan için ayrı Ekip kartı oluşturulmayacak.
   - Davet sıralaması ve kabul bilgileri için entegrasyon testi eklenecek/güncellenecek (farklı oluşturulma ve kabul zamanlarıyla sıralamayı doğrula).

2. **Swagger davet listesi özetini düzelt.** `GET /api/businesses/{businessID}/invitations` için hâlâ “kabul edilmemiş davetleri listeler” diyen summary, iptal edilenler hariç bekleyen ve kabul edilmiş davetleri listelediğini anlatacak şekilde güncellenecek.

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
