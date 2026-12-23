# Ziyaret ve gelir tahminleri

Komutları proje kökünden çalıştır. Örnek komutlardaki işletme kimliğini ve tarihleri test verilerine göre değiştir. Mobil uygulamanın kullandığı uçlar [tahmin API’si kararında](decisions/0005-prediction-api.md) açıklanır.

## Günlük müşteri tahmini için referans ölçüm

Yerel PostgreSQL çalışırken proje kökünde aşağıdaki komutu kullan. İşletme kimliğini ve kayıtları tam tuttuğun geçmiş tarih aralığını seç. `--to` günü aralığa dahil değildir.

```bash
python3 analytics/daily_baseline.py --business-id 1 --from 2026-01-01 --to 2026-04-01 \
  --csv analytics/output/daily-customers.csv
```

Komut, İstanbul saatine göre her gün için iptal edilmemiş ziyaretlerdeki benzersiz müşteri sayısını çıkarır. Seçilen aralıkta ziyaret kaydı olmayan günler sıfırdır. Kayıtları eksik olduğunu bildiğin günleri `--exclude-date YYYY-MM-DD` ile hariç tutabilirsin. Bugün henüz tamamlanmadığı için değerlendirmeye girmez.

Her gün için önceki dört aynı hafta gününün medyanından tahmin üretilir. Çıktı değerlendirilebilen gün sayısını ve müşteri/gün cinsinden ortalama mutlak hatayı gösterir. İsteğe bağlı CSV yalnızca tarih ve günlük sayıları içerir. Örnekteki çıktı dizini Git dışında kalır. Bu komut, yerel veritabanına erişimi olan geliştirici içindir.

## Günlük tahmin modelini eğitme

Python 3.11 veya üstüyle, proje kökünde:

```bash
python3 -m venv analytics/output/.venv
analytics/output/.venv/bin/python -m pip install -r analytics/requirements.txt
analytics/output/.venv/bin/python analytics/train_daily.py --demo \
  --predictions analytics/output/demo-calibrated-predictions.csv \
  --model-out analytics/output/demo-calibrated-model.pkl
```

`--demo` ilk çalıştırmada Fanaee-T (2013) [UCI Bike Sharing](https://archive.ics.uci.edu/dataset/275/bike-sharing-dataset) arşivini indirir (DOI 10.24432/C5W894, CC BY 4.0). `day.csv` içindeki tarih ve toplam kiralama sayısı `day,customer_count` biçimine dönüştürülür. Eğitim akışı PostgreSQL olmadan denenebilir. Bu deneyde hedef günlük bisiklet kiralamasıdır. Berber müşteri talebini değerlendirmek için gerçek işletme kayıtlarına ihtiyaç vardır.

Model, haftanın günü, ay ve geçmiş sayılardan üç Gradient Boosting tahmini (P10/P50/P90) üretir. Kayıtlar sırayla eğitim, aralık ayarı ve son test dönemlerine ayrılır. Orta dönemde aralığın dışında kalan gerçek değerlerin aralığa uzaklığı ölçülür. Buradan çıkan pay iki sınıra eklenir. Son testte referans ve model hatası, ham ve ayarlanmış aralığın kapsaması ve genişliği birlikte raporlanır. %80 bir hedeftir. Müşteri davranışı değiştiğinde gerçekleşen oran farklı olabilir. Yöntem [Conformalized Quantile Regression](https://arxiv.org/abs/1905.03222) fikrinden uyarlanmıştır. İsteğe bağlı `--model-out`, modelleri ve aralık payını yerel dosyaya kaydeder.

### Gerçek işletme verisini hazırlama

Pilot işletmeden, randevu veya kasa raporundaki **tamamlanmış hizmetlerin günlük benzersiz müşteri sayısını** al. Randevusuz gelenleri dahil et. İptal edilen ve gelmeyen randevuları çıkar. Günlük toplamı işletmede hesapla. İsim, telefon, fotoğraf veya müşteri kimliği paylaşmaya gerek yok.

[Örnek CSV](../analytics/shop-days-template.csv) biçimini kullan. `open` için gerçek sayıyı yaz. İşletme açıkken hiç müşteri gelmediyse sayı 0'dır. Kapalı gün `closed`, sayının bilinmediği gün `missing` olarak işaretlenir. Komut bu son iki grubu açık gün tahminlerinin eğitim ve testinden çıkarır. Kapalı günün müşteri sayısı planlama aşamasında doğrudan 0 olarak ele alınabilir. `status` sütunu verilmezse dosyadaki her gün gözlemlenmiş kabul edilir.

Dosyayı `analytics/output/shop-days.csv` olarak kaydet ve demo yerine şunu çalıştır:

```bash
analytics/output/.venv/bin/python analytics/train_daily.py --csv analytics/output/shop-days.csv \
  --predictions analytics/output/shop-predictions.csv
```

Projenin kendi PostgreSQL verisinden çıkan günlük CSV de doğrudan kullanılabilir. Bu durumda kayıtların tam olduğu bir dönem seç ve bildiğin kapalı veya eksik günleri `daily_baseline.py --exclude-date` ile çıkar. Dört önceki aynı hafta gününden sonra, eğitim, aralık ayarı ve test dönemlerine ayırmaya yetecek yaklaşık 100 veya daha fazla gözlemlenmiş gün gerekir.

## Yapay berber verisiyle deney

Üreteç 2024 ve 2025 için mahalle, sahil ve iş merkezi olmak üzere üç ayrı işletme oluşturur. Sık ve seyrek gelenler, yazın bölgeden ayrılanlar, sadece yazın gelenler ve bayrama farklı tepki veren müşteriler aynı veride yer alır. Dinî bayram tarihleri Diyanet'in [2024](https://vakithesaplama.diyanet.gov.tr/dinigunler.php?yil=2024) ve [2025](https://vakithesaplama.diyanet.gov.tr/dinigunler.php?yil=2025) takvimlerinden alınır. Millî bayramlar için [TÜİK takvimindeki](https://www.tuik.gov.tr/indir/GSYH/TakvimEtkileriYontem.pdf#page=6) 23 Nisan, 19 Mayıs, 30 Ağustos ve 29 Ekim kullanılır. Müşterilerin millî ve dinî bayram tepkileri birbirinden bağımsızdır. Açılış günleri, kapasite ve müşteri davranışları simülasyon varsayımlarıdır.

```bash
python3 analytics/generate_shop_data.py --output analytics/output/synthetic-shops --seed 42
analytics/output/.venv/bin/python analytics/train_daily.py --synthetic \
  --csv analytics/output/synthetic-shops/sahil/daily.csv \
  --holiday-calendar analytics/output/synthetic-shops/holiday-calendar.csv \
  --test-from 2025-03-01
```

Her işletmenin `daily.csv` dosyası açık, kapalı ve eksik kayıt günlerini ayrı gösterir. `visits.csv` dosyasında yapay müşteri anahtarları ve davranış grupları bulunur. Günlük tahmin yalnızca `daily.csv` ve isteğe bağlı olarak önceden bilinen bayram takvimini kullanır. Kişisel ziyaret desenleri bu modele girdi değildir. `--holiday-calendar` kaldırılırsa aynı dönem ve aynı veriyle takvimsiz sonuç ölçülebilir. Yeni bir üretim için farklı bir çıktı dizini seç.

### Kısa işletme geçmişine uyarlama

`--fit-shop` ile 14, 28 veya 42 takvim günlük işletme kaydından 120 günlük ayrı yapay geçmiş üret. Kaynak dizinde `daily.csv` gerekli, `visits.csv` isteğe bağlıdır. Ziyaretlerde saat dilimi içeren `started_at` ve kuruş cinsinden `prices_cents` varsa saat ve hizmet sepeti dağılımları da uyarlanır. Üreteç, kısa geçmişte haftanın günlerine göre talebi, gözlenebilen ziyaret aralıklarını ve tekrar eden kapanışları çıkarır. Az gözlemli örüntüler varsayılan dağılımlarla dengelenir.

```bash
python3 analytics/generate_shop_data.py --output analytics/output/shop-adaptation-example --seed 42
python3 analytics/generate_shop_data.py \
  --fit-shop analytics/output/shop-adaptation-example/mahalle \
  --fit-before 2025-11-30 --fit-days 28 \
  --output analytics/output/adapted-mahalle-timed --seed 42
```

Yapay `daily.csv` ve saatli `visits.csv` aynı ziyaretlerden oluşur. Günlük toplamlar ziyaret ve gelir tahmini, yapay müşteri kimlikleri dönüş zamanı ve `started_at` gün içi yoğunluk için kullanılabilir. `profile.json` uyarlama ve üretim tarihlerini, kullanılan gözlem sayılarını içerir. Çıktı yalnızca eğitim içindir ve kaynak müşteri kimliklerini içermez. Test sonuçlarını `--fit-before` tarihinden sonraki dönemden ölç. Yapay kayıtları üretim veritabanına ekleme.

## Müşterinin bir sonraki ziyaret zamanı

Yapay müşteri geçmişi, bir veya birkaç kez gelip ayrılanları, geçici ara verenleri ve ziyaret sıklığı zamanla değişenleri de içerir. Bu davranışların oranları simülasyon varsayımıdır. Referans tahmin müşterinin son dört gözlenmiş ziyaret aralığının medyanını kullanır. En az iki aralık gerekir. Aynı günün ziyaretleri, bir sonraki **ziyaret günü** tahmini için tek güne indirilir.

```bash
python3 analytics/generate_shop_data.py --output analytics/output/synthetic-customer-return --seed 42
python3 analytics/customer_return_baseline.py \
  --shop analytics/output/synthetic-customer-return/mahalle --test-from 2025-07-01
```

Sonuçlar gün cinsinden ortalama mutlak hatayı ve geçmiş aralıkların çeyrekliklerinden üretilen tahmin aralığının kapsamasını gösterir. Eksik kayıt gününden önce veya veri sonuna kadar dönüşü gözlenmeyenler ayrı sayılır. Hata ve kapsama yalnızca dönüşü gözlenen tahminler için hesaplanır. Tahminde yapay davranış etiketleri kullanılmaz.

Öğrenen model, 120 güne kadar günlük dönüş olasılığını tahmin eder. Bir müşterinin dönüşü gözlenmediyse yalnızca takip edilebildiği günler eğitimde kullanılır. Eksik kayıt günü ve test sınırı takibi keser. Tarih ve aralık, müşterinin 120 gün içinde dönmesi koşuluyla hesaplanır. Dönme olasılığı ayrıca ölçülür.

```bash
OMP_NUM_THREADS=2 analytics/output/.venv/bin/python analytics/customer_return_model.py \
  --shop analytics/output/synthetic-customer-return/mahalle --test-from 2025-07-01
```

Rapor tarih hatasını, model ve medyan referansı için aynı gözlenmiş dönüşlerde karşılaştırır. 30, 60 ve 120 günlük olasılık hatası (Brier skoru) sadece ilgili gün için sonucu bilinen kayıtlarda ve iki sonuç da gözlenmişse hesaplanır. Daha düşük değer daha iyidir.

120 günlük takip için mevcut yapay geçmişi aynı tohumla yeni dizine üret:

```bash
python3 analytics/generate_shop_data.py \
  --output analytics/output/synthetic-customer-return-follow-up --seed 42 --extend-follow-up
OMP_NUM_THREADS=2 analytics/output/.venv/bin/python analytics/customer_return_model.py \
  --shop analytics/output/synthetic-customer-return-follow-up/mahalle \
  --test-from 2025-07-01 --test-to 2026-01-01
```

Takip 30 Nisan 2026 dahil sürer ve [Diyanet'in 2026 bayram takvimini](https://vakithesaplama.diyanet.gov.tr/dinigunler.php?yil=2026) kullanır. `--test-to` yalnızca tahminin yapıldığı ziyaretleri sınırlar. Sonraki günler sonucu gözlemek için kullanılır. 120 günlük karşılaştırmada modelin eşiği %50, medyanınki 120 gündür. Aynı ziyaretlerde doğru sınıflanan sonuçlar ve doğru saptanan dönüş yokluğu ayrı gösterilir.

Eksiksiz takip senaryosu için veri üretirken `--complete-records-from 2025-07-01` ekle ve ayrı bir çıktı dizini kullan. Bu seçenek yalnızca yapay kayıpları kaldırır. Kapalı günler yine kapalı kalır.

Rapor sık gelen müşterileri ayrıca gösterir. Eldeki son üç veya dört gözlenmiş aralığın medyanı en çok 21 günse müşteri sık gelen gruba girer. Bu aralıkların en uzunu ile en kısası arasındaki fark en çok 7 günse düzenli, daha fazlaysa değişken sayılır. Düzenli grup için ayrı tarih modeli, test başlamadan dönüşü tamamlanmış örneklerle ortalama mutlak hatayı azaltacak şekilde eğitilir. Bu model, günlük olasılık modeli ve medyan aynı gözlenen dönüşler üzerinde gün hatası ve ±4 gün içinde kalan tahmin oranıyla karşılaştırılır.

Yerel komuta `--customer-id` ve `--as-of` ekleyerek tek müşteri için tahmin alabilirsin. Medyan için müşterinin en az iki gözlenmiş ziyaret aralığı gerekir. Düzenli müşterilerde, işletmenin en az 40 eğitim dönüşü ve tarih aralığını hesaplamak için 40 ayrı değerlendirme dönüşü varsa AI tahmini tercih edilir. AI ile medyanın tarih tahminleri 7 günden fazla ayrışırsa medyan kullanılır. Veri azsa medyan devrede kalır. Yayınlanan sonuçlar [tahmin API’sinden](decisions/0005-prediction-api.md) okunur. Mobil müşteri detayında son ziyaretten itibaren 30, 60 ve 120 günlük dönüş olasılıkları gösterilir. Raporlar ekranında üyenin erişebildiği geri dönüş adayları seçilen süreye göre sıralanır.

Yapay geçmişin etkisini ölçmek için aynı test komutunu `--synthetic-training` ile ve bu seçenek olmadan çalıştır. Yapay geçmişi test başlangıcından önceki kayıtlara uyarlamak için üreteçte `--fit-before` ile `--test-from` için aynı tarihi kullan. Yapay müşteriler ayrı okunur ve test kümesine girmez. Raporda tarih hatası ve ±4 gün isabeti aynı dönüşlerde karşılaştırılır.

## Gün içi ziyaret yoğunluğu

Saatli `visits.csv` ile ilk model İstanbul saatine göre sabah (12.00'den önce), öğleden sonra (12.00–17.00) ve akşam (17.00 ve sonrası) için beklenen ziyaret başlangıçlarını verir. Son sekiz haftaya bakar ve en az dört aynı hafta günü gözlemi kullanır. Eksik günleri eğitimden çıkarır, saatli kayıt toplamı günlük toplamla uyuşmazsa hata verir. Kusursuz geçmiş varsayımıyla yaklaşık dört haftadan sonra tahmin alınabilir.

```bash
python3 analytics/intraday_forecast.py \
  --shop analytics/output/shop-adaptation-example/mahalle --test-from 2025-07-01
python3 analytics/intraday_forecast.py \
  --shop analytics/output/shop-adaptation-example/mahalle --start 2025-12-24
```

`--start` verilmezse komut veri setinin son gününden sonraki günü tahmin eder. Geçmiş testi her dilimin ziyaret hatasını dört önceki aynı hafta gününün medyanıyla karşılaştırır.

## İşletme talebi ve gelir deneyi

Yeni yapay veride her ziyaret ayrı bir satırdır. Aynı kişi aynı gün iki ayrı ziyaret yaptığında talep hesabında iki geliş olarak sayılır. Bir ziyaretteki hizmet sepeti ve o gün geçerli hizmet fiyatları kuruş olarak saklanır. Günlük gelir, bu sepetlerin toplamıdır.

```bash
python3 analytics/generate_shop_data.py --output analytics/output/synthetic-demand --seed 42
analytics/output/.venv/bin/python analytics/shop_forecast.py \
  --csv analytics/output/synthetic-demand/sahil/daily.csv \
  --test-from 2025-03-01 --report analytics/output/synthetic-demand/sahil/demand-report.json
```

Komut 1, 7 ve 30 takvim günü için ziyaret sayısını ve toplam geliri ayrı ayrı değerlendirir. Takip eden dönemle çakışan eğitim ve aralık ayarı hedefleri çıkarılır. Gelecek dönemden özellik olarak yalnızca bilinen kapanış ve bayram tarihleri kullanılır. Bilinmeyen bir gün içeren hedef aralık skora girmez. Ziyaret hatası geliş, gelir hatası TL cinsindendir. Çıktı bir model değerlendirme raporudur. API'de henüz işletmelere sunulmaz.

JSON raporunda `metrics` değerlendirme ölçümlerini, `latest_week` dosyadaki son yedi günün karşılaştırmasını içerir. Ziyaret sayısı ve toplam gelir, tahmin aralığının altında, içinde veya üstünde olarak işaretlenir. Aralığın dışındaki her ölçüm için uyarı eklenir. Önceki dört hafta eksiksizse toplam gelir onların en düşük ve en yüksek haftalık gelirleriyle de karşılaştırılır. Önceki sekiz haftadan en az dördünde eksiksiz kayıt ve ziyaret varsa, ziyaret başına gelir de karşılaştırılır. Son yedi günde eksik kayıt varsa veya o dönem için test tahmini yoksa `latest_week` boş kalır.

Gelir için `recent_ticket_comparison`, beklenen ziyaret sayısı ile önceki 28 takvim günündeki kayıtlı ziyaret başına ortalama gelirin çarpımını değerlendirir. Ziyaret tahmini yöntemi, her süre için test döneminden önceki aralık ayarı verisinde düşük hatayı veren yöntemdir. Gelir yöntemlerinin ortalama mutlak hataları aynı test pencerelerinde TL olarak karşılaştırılır. Bu deney nokta tahminini ölçer. Haftalık uyarı, mevcut aralıklı tahmini kullanır.

## Haftalık tahmin ve uyarı kayıtları

`GET /api/businesses/{businessID}/forecasts/weekly?week_start=2026-12-14` aktif işletme sahibine kayıtlı tahmin aralığını ve varsa kapanış sonucunu döndürür. `week_start` İstanbul takvimine göre pazartesi olmalıdır ve `week_end` hariçtir. Gelir kuruş cinsindendir. `status` alanı `unavailable`, `pending_close` veya `finalized` olur. Tahmin yoksa `forecast`, hafta kapanmadıysa `actual` değeri `null` gelir. Diğer tahmin uçları `docs/decisions/0005-prediction-api.md` dosyasındadır.

Aktif işletme sahibi kapanış uyarılarını `GET /api/businesses/{businessID}/alerts` ile listeler. `?unseen=true` ile yalnızca görülmemiş uyarıları alır. `POST /api/businesses/{businessID}/alerts/{weekStart}/seen` ilk görülme zamanını üyelik bazında kaydeder.

Ortak modeller ilk ihtiyaçta 30 sanal işletmenin 1 Temmuz 2025 öncesi kayıtlarından otomatik eğitilir. İlk çalıştırmayı hızlandırmak için önceden `OMP_NUM_THREADS=2 analytics/output/.venv/bin/python analytics/hybrid_models.py` çalıştırabilirsin. Önbellek kullanıcıya özel `$XDG_CACHE_HOME/barbershop-forecasts` dizinindedir (varsayılan `~/.cache/barbershop-forecasts`). Eğitim veya önbellek kullanılamazsa yeterli geçmişi olan işletmeler kendi modelleriyle devam eder. Deneyi tekrarlamak için yeni bir çıktı diziniyle `OMP_NUM_THREADS=2 analytics/output/.venv/bin/python analytics/compare_synthetic_shops.py analytics/output/comparison` çalıştır.

Mobil API için tahminleri yayınlamak üzere migration'ları uyguladıktan sonra proje kökünde işletmenin kayıt başlangıcını ver:

```bash
OMP_NUM_THREADS=2 analytics/output/.venv/bin/python analytics/publish_predictions.py \
  --business-id 1 --history-from 2026-06-01
```

Komut bugünden başlayan 1 ve 30 günlük işletme tahminlerini, yarının gün içi yoğunluğunu ve güncel müşteri dönüş tahminlerini yayınlar. Gün içi hesap, ziyaretin kayıtlı `visited_at` saatini kullanır. Komut ayrıca yarının ziyaret, gelir ve yoğunluk tahminlerini `daily_activity_forecasts` tablosuna işletme ve aktif çalışan kapsamlarıyla yazar. Çalışan serisi yalnız o üyeliğin tamamlanmış ziyaretlerinden hesaplanır. Grafik geçmişi günlük yayın sırasında birikir ve geçmiş günlere sonradan tahmin yazılmaz. Yeterli geçmişi olmayan sonuçlar oluşturulmaz. Bilinen eksik günler için `--day-status` kullanılabilir. Kalıcı kurulum için aşağıdaki zamanlayıcıları kullan. Haftalık üretim ve kapanış ayrı komutlardır.

Mobildeki 1 ve 30 günlük işletme tahmininde gelir, son 28 tamamlanmış günün gelir paylarına göre çalışanlara dağıtılır. Bu dağıtım mevcut işletme tahminini kullanır. Çalışanlara atanmamış ziyaretlerin payı ayrı gösterilir.

Müşteri dönüş tahmini, yeterli veri varsa son ziyaretten itibaren 30, 60 ve 120 günlük olasılıkları da yayınlar. İşletme sahibi mobilde bu oranları müşteri profilinde ve Tahminler ekranındaki aday listesinde görebilir.

Yerel PostgreSQL çalışırken, yukarıdaki Python ortamıyla işletmenin kendi ziyaretlerinden 1, 7 ve 30 günlük tahmin alabilirsin. Komut bugünden başlayan dönemlerin ziyaret sayısı ve toplam geliri için nokta tahmini ve aralık döndürür. Gelir kuruş cinsindendir. İsteğe bağlı `--start` ile ileri bir tarih seçebilirsin.

```bash
analytics/output/.venv/bin/python analytics/live_shop_forecast.py \
  --business-id 1 --history-from 2026-06-01
```

`--history-from` için düzenli kayıtların başladığı günü seç. İstanbul saatine göre tamamlanmış günler kullanılır. İptaller hariç her ziyaret ayrı sayılır. Gelir ziyaret sırasında kaydedilen hizmet fiyatlarından hesaplanır. Hibrit tahmin ilk ziyaretten itibaren son 28 tamamlanmış gün içinde her hafta gününden en az iki geçerli gözlem ve en az bir ziyaret ister. En erken 14 günde tahmin alınabilir. Eksiksiz geçmişte işletmeye özel model 1 ve 7 günlük hedeflerde 96, 30 günlük hedefte 166 günde devreye girer. Sonraki 90 uygun eğitim örneğinde yerel ağırlık kademeli olarak %100’e çıkar. Yeterli geçmişi olan dönemleri seçmek için `--horizon 1 7` kullanabilirsin.

Kısa geçmiş deneyi, üç yapay işletme ve iki tohumda aynı hedef günleri kullandı. Günlük eşik 108'den 96'ya inerken ziyaret hatası %2,5, gelir hatası %7,8 arttı. Haftalık eşik 120'den 96'ya inerken ziyaret hatası %7,0, gelir hatası %10,8 azaldı. Kapsama ve aralık genişliği de aynı pencerelerde ölçüldü. Sonuçlar eksiksiz yapay geçmiş içindir.

Bilinen kapalı ve eksik günleri PostgreSQL tahminine, haftalık `generate` komutuna ve geçmiş testine `--day-status analytics/output/day-status.csv` ile verebilirsin. Dosyanın biçimi:

```csv
day,status
2026-06-07,closed
2026-06-08,missing
```

`closed` doğrulanmış sıfırdır. PostgreSQL geçmişinde bu tarihte kayıt varsa tahmin komutu durur. `missing` eksik veya güvenilmez kayıttır ve kısmi toplam olsa bile eğitim hedefinden çıkarılır. Dosyada işaretlenmeyen günlerde kaydedilmiş toplam kullanılır. Gelecekteki kapanışlar bu dosyadan tahmin edilmez. Aynı dosyayı `finalize --day-status ...` ile verdiğinde hedef haftada eksik gün varsa kapanış yapılmaz.

Gerçek işletme geçmişi olmadan aynı üretim yolunu yapay veride deneyebilirsin. CSV'deki `open`, `closed` ve `missing` durumları doğrudan kullanılır. Komut `--start` öncesindeki kayıtlarla yeniden eğitir. Tarih verilmezse tahmin CSV'nin son gününden sonraki gün başlar.

```bash
analytics/output/.venv/bin/python analytics/live_shop_forecast.py \
  --csv analytics/output/synthetic-demand/mahalle/daily.csv --start 2025-12-22
```

### Canlı yöntemi geçmişte ölçme

```bash
analytics/output/.venv/bin/python analytics/backtest_shop_forecast.py \
  --csv analytics/output/synthetic-demand/sahil/daily.csv \
  --from 2025-09-01 --to 2025-12-29 --horizon 7
```

PostgreSQL için `--csv` yerine `--business-id 1 --history-from 2026-01-01` kullan ve test tarihlerini işletmenin geçmişine göre seç. `--to` hariçtir. `--horizon` verilmezse üç süre de ölçülür. İlk hedef tarihten önce modelin eğitimi için yeterli geçmiş bırak. Haftalık test pazartesi başlar ve pazar günü üretimini taklit eder. Diğer sürelerde hedefin ilk gününden önceki tamamlanmış kayıtlar kullanılır. Aynı süreye ait ölçüm pencereleri çakışmaz.

Çıktı model ve aynı hafta günü medyanı için ortalama mutlak hatayı, model aralığının kapsamasını ve ortalama genişliğini gösterir. Gelir için ayrıca modelin ziyaret tahmini ile önceki 28 günün ziyaret başına ortalama gelirinin çarpımı ölçülür. Gelir değerleri kuruş cinsindendir. Gerçekleşen sonucu eksik olan pencereler puanlanmaz. Geçmişte eksik gözlemler çıkarılır ve aynı hafta günü medyanı için daha eski kayıtlar kullanılır. PostgreSQL testi bugün kayıtlı toplamları kullanır. Geçmiş kayıtların sonradan düzeltilmeden önceki hâlini yeniden kurmaz.

`008_weekly_forecasts.sql`, İstanbul saatine göre pazartesi başlayan haftaların tahminini, kapanış sonucunu ve uyarısını PostgreSQL'de saklar. `generate` 7 günlük aralığı üretip kaydeder. `save` bilinen sınırları elle girmek için kullanılabilir.

```bash
analytics/output/.venv/bin/python analytics/weekly_forecasts.py --business-id 1 \
  --week-start 2026-12-14 generate --history-from 2026-06-01
python3 analytics/weekly_forecasts.py --business-id 1 --week-start 2026-12-14 \
  save --visits 23 38 --revenue-cents 950000 1450000
python3 analytics/weekly_forecasts.py --business-id 1 --week-start 2026-12-14 finalize
```

Tahmini hafta başlamadan kaydet. İlk aralık korunur. `finalize` komutunu hafta kapandıktan ve kayıtların tam olduğu doğrulandıktan sonra çalıştır. Komut iptal edilmemiş gelişleri ve ziyaret anındaki hizmet fiyatlarını toplar. Kapanış özeti her ölçümün tahmin aralığının altında, içinde veya üstünde olduğunu gösterir. Aralığın dışında kalan ölçümler aynı işlemde tek uyarıya yazılır. Gelir, önceki dört takvim haftasının ziyaret kayıtlarından hesaplanan en düşük ve en yüksek haftalık gelirle de karşılaştırılır. Kayıt bulunmayan haftaların kayıtlı geliri sıfır kabul edilir. Aynı haftayı tekrar kapatmak ikinci uyarı oluşturmaz.

`--week-start auto`, İstanbul saatine göre `generate` için bir sonraki pazartesiyi, `finalize` için son tamamlanmış haftanın pazartesisini seçer. Kaçırılmış eski haftaları kapatmak için tarihlerini açıkça gir.

### Sunucuda kalıcı zamanlama

`deploy/systemd/` dosyaları her işletme için iki görev tanımlar. İstanbul saatine göre günlük yayın **00.15'te**, gelecek haftanın üretimi **pazar 22.00'de** çalışır. Sunucu kapalı kalırsa günlük görev açılışta yalnızca güncel sonucu üretir. Pazar görevi başka bir güne taşınmaz. Hafta kapanışını ziyaret kayıtlarının tamamlandığını doğruladıktan sonra `finalize` ile yap.

Sunucuda proje dizininden, Docker Compose veritabanına erişebilen kullanıcıyla çalıştır. PostgreSQL çalışıyor ve migration'lar uygulanmış olmalı. Python ortamı `analytics/output/.venv` içinde hazır olmalı. Örnekteki `1` değerini işletme kimliğinle, geçmiş başlangıcını da işletmenin düzenli kayıt tutmaya başladığı tarihle değiştir.

```bash
mkdir -p ~/.config/systemd/user ~/.config/barbershop
install -m 644 deploy/systemd/barbershop-forecast-* ~/.config/systemd/user/
cat > ~/.config/barbershop/forecast-1.env <<EOF
BARBERSHOP_PROJECT_DIR="$PWD"
BARBERSHOP_HISTORY_FROM=2026-06-01
EOF
systemctl --user daemon-reload
systemctl --user enable --now barbershop-forecast-daily@1.timer barbershop-forecast-weekly@1.timer
systemctl --user list-timers 'barbershop-forecast-*'
```

Kullanıcı oturum açmadan görevlerin çalışması için sunucu yöneticisi ilgili hesapta `loginctl enable-linger` ayarını etkinleştirmeli. Veritabanı ayarları proje kökündeki `.env` dosyasında kalır. Eksik gün dosyası kullanılıyorsa işletmenin ayarına `BARBERSHOP_DAY_STATUS_ARGS='--day-status "/mutlak/yol/day-status.csv"'` satırını ekle. Günlük görevi hemen denemek için `systemctl --user start barbershop-forecast-daily@1.service`, çıktısını görmek için `journalctl --user -u barbershop-forecast-daily@1.service` kullan.

Üretimde belirli bir işletmeyi doğrulamak için zamanlayıcıların son çalışma zamanlarını ve günlüklerini kontrol et. Uygulama veritabanında aynı işletme kimliğine ait `business_forecasts.generated_at`, `intraday_forecasts.generated_at`, `customer_return_forecasts.generated_at` ve `weekly_forecasts.created_at` değerlerini beklenen yayın zamanlarıyla karşılaştır. Aynı işletmenin tamamlanmış İstanbul günlerinde iptal edilmemiş ziyaretleri ve kaydedilmiş hizmet tutarları olmalı. Model için yeterli geçmiş yoksa ilgili tahmin eksik olabilir. Haftalık kayıt oluştuğunda `week_start` hedef pazartesiyi göstermeli.

17 Aralık 2026’da günlük yayın ve haftalık üretim komutları ayrı PostgreSQL veritabanında 170 günlük sentetik ziyaret geçmişiyle çalıştırıldı. Sırasıyla 2 işletme, 1 gün içi, 1 haftalık ve 48 müşteri tahmin kaydı doğrulandı. Gerçek işletmelerin sunucu günlükleri ve tahmin satırları üretim ortamında ayrıca doğrulanmayı bekliyor.
