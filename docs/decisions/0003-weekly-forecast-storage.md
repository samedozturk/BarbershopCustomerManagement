# 0003 Haftalık tahmin ve uyarı kayıtları

**Durum** Kabul edildi

- Haftalar İstanbul saatine göre pazartesi başlar. İlk tahmin aralığı işletme ve hafta bazında korunur. Tahminin dönem başlamadan kaydedilmesi gerekir.
- Yerel üretim komutu işletmenin tamamlanmış İstanbul günlerindeki iptal edilmemiş ziyaretleri ve ziyaret anında kaydedilmiş hizmet fiyatlarını kullanır. Operatör düzenli kayıtların başladığı günü seçer. Bilinen kapalı günler sıfırdır. Eksik olarak işaretli günler eğitim hedeflerine girmez. İşaretlenmemiş günlerde kayıtlı toplam kullanılır. Aynı model 1, 7 ve 30 günlük tahmin üretir. Yalnızca 7 günlük pazartesi başlangıçlı aralık haftalık kayda yazılır.
- İşletmenin kayıtları tamamlandığında, iptal edilmemiş ziyaretlerden ve kayıtlı hizmet fiyatlarından gerçekleşen sonuç hesaplanır. Tahmin aralığının dışındaki ölçümler iki yönde de aynı işlemde işletme ve hafta başına tek uyarıya yazılır. Aralığın içindeki sonuçlar haftalık özette gösterilir. Geçmiş gelir aralığı önceki dört takvim haftasının ziyaretlerinden hesaplanır. Kayıtsız haftaların kayıtlı geliri sıfırdır.
- Uyarı oluştuğunda aktif işletme sahipleri için alıcı kaydı açılır. `notified_at`, uyarının hesapta kullanılabilir olduğu zamandır. `seen_at`, sahip ilk kez görüldü olarak işaretlediğinde yazılır. Eski uyarının alıcı kaydı eksikse ilk işaretlemede oluşturulur.
- İşletme kalıcı olarak silindiğinde tahmin, uyarı ve üye durumları yabancı anahtarlar üzerinden silinir.
