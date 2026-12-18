# BarbershopCustomerManagement — Güncel TODO

> Güncel çalışma dalı `main`. Aşağıda yalnızca açık işler var; tamamlanan maddeler incelendikten sonra listeden kaldırılır.

## Açık işler

1. **Üretim sunucusu kurulduğunda tahmin operasyonunu doğrula.** Üretim veritabanına `016_daily_activity_forecasts.sql` migration'ını uygula; tablo ve migration kaydının oluştuğunu kontrol et. Gerçek işletme verisiyle `analytics/publish_predictions.py --business-id <id> --history-from <tarih>` komutunu çalıştır; `daily_activity_forecasts` (işletme ve çalışan satırları), `intraday_forecasts`, `weekly_forecasts` ve `customer_return_forecasts` tablolarında güncel tahmin satırlarının yazıldığını doğrula. `deploy/systemd` günlük (00:15) ve haftalık (Pazar 22:00) zamanlayıcılarının kurulu ve aktif olduğunu, son çalışma zamanlarını ve günlüklerini kontrol et. Yetersiz geçmiş gibi nedenlerle tahmin üretilmiyorsa nedenini ve sonuçları aşağıya kaydet.

## Yerel doğrulama · 18 Aralık 2026

- Geçici PostgreSQL veritabanı 015'ten 016'ya yükseltildi. Tahmin tablosu, migration kaydı ve dosya sağlama toplamı doğrulandı. Komut tekrar çalıştırıldığında kayıt değişmedi.
- 170 günlük sentetik işletme geçmişinde yarın için bir işletme ve iki çalışan gelir, ziyaret ve yoğunluk tahmini, ayrı bir gün içi kaydı ve 21 Aralık haftası için bir haftalık kayıt doğrulandı. 48 müşteriye olasılık kaydı yazıldı, 47'sine kullanılabilir bir dönüş tahmini sunuldu. Ziyaret geçmişi olmayan ikinci işletmeye tahmin yazılmadı.
- Günlük ve haftalık systemd servis ve zamanlayıcı dosyaları doğrulamadan geçti. Geçici dizinde etkinleştirme bağlantıları ve İstanbul saatine göre çalışma saatleri kontrol edildi. Otomatik tetikleme ve servis günlükleri, üretim sunucusu kurulduğunda doğrulanacak.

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
