# Kurulum ve test

Linux, Docker Compose, Go 1.26, Node.js 24, npm, Python 3.11 veya 3.12, OpenSSL ve curl gerekir. Komutları proje kökünde çalıştır. İlk kurulum bağımlılıkları ve kamera modellerini indirir.

> Başlatma betiği API’yi internete açan geçici bir Cloudflare tüneli başlatır. Geliştirme için ayrı bir veritabanı ve örnek veriler kullan.

## Çalıştırma

- İlk kurulumda `.env.example` dosyasını `.env` olarak kopyala, değerleri düzenle ve `JWT_SECRET` değerini `openssl rand -hex 32` çıktısıyla doldur.
- Projeyi `./scripts/start.sh` ile başlat. Komut PostgreSQL'i hazırlar, eksik migration'ları uygular, backend, frontend, kamera servisi ve mobil HTTPS tünelini başlatır. Hazır olan servislerin adreslerini yazar.
- `./scripts/start.sh stop` proje servislerini ve PostgreSQL konteynerini durdurur. PostgreSQL verileri saklanır.
- İlk çalıştırmada mevcut şemadaki eski migration'lar tanınıp kaydedilir. Sonraki çalıştırmalarda yalnızca kayıtlı olmayan dosyalar uygulanır. Uygulanmış SQL dosyaları değiştirilmemeli.

Push token kaydı ve müşteri telefonu çakışması örneklerini denemek için yerel `postman/Barbershop.postman_collection.json` dosyasını içe aktar. Test hesabından aldığın Bearer token’ı ve ilgili test işletmesi, müşteri, hizmet ve oturum kimliklerini koleksiyon değişkenlerine gir.

## Mobil geliştirme için HTTPS

Proje kökünde `./scripts/start.sh` çalıştır. Docker ilk çalıştırmada Cloudflare tüneli imajını indirir. Tünel Cloudflare’a bağlanınca betik mobil sunucu adresini yazar.

Çıkan `https://…trycloudflare.com` adresini mobil uygulamadaki **Sunucu adresi** alanına gir. Her başlatmada adres değişebilir. Tünel açıkken API internetten erişilebilir. Sunumda test verileri kullan. Tünel sorunlarında `docker compose logs mobile-tunnel` çıktısını kontrol et.

## Telefon tekilliği migration'ı

`015_unique_customer_phone.sql`, aynı işletmede aktif profillerin haneye indirgenmiş telefonlarının son 10 rakamını karşılaştırır. Çakışma varsa migration etkilenen işletme kimliklerini bildirir ve işlem geri alınır. Operatör çakışan profilleri gözden geçirip düzeltince migration yeniden çalıştırılabilir. Telefonu boş ve silinmiş profiller tekillik kısıtı dışındadır. Müşteri oluşturma, profil güncelleme, ziyaret oluşturma ve oturum onaylama sırasında aktif bir telefon çakışırsa API `409` ve `Bu telefon numarası bu işletmede zaten kayıtlı` mesajını döndürür. Mobil form girilen değerleri korur.

## Mobil uygulamayı çalıştırma

Go API'yi başlat, ardından mobil projenin yapılandırmasını oluştur:

```bash
cd mobile
cp .env.example .env
npm ci
npm start
```

Push içermeyen akışları Expo SDK 58 ile uyumlu Expo Go’da deneyebilirsin. Gerçek push kurulumu için yukarıdaki Haftalık push bildirimleri bölümünü izle. Android emülatöründe API aynı bilgisayarda çalışıyorsa `EXPO_PUBLIC_API_URL=http://10.0.2.2:8080` kullan. iOS simülatöründe `http://localhost:8080`, fiziksel cihazda aynı ağdaki API bilgisayarının IP adresini ve portunu kullan. Üretimde HTTPS adresi kullan. `.env` dosyasını değiştirdiğinde Expo'yu yeniden başlat. Uygulama içinde sunucu adresini **Yönetim → Ayarlar** üzerinden de değiştirebilirsin.

İlk akış giriş, işletme seçimi, özet ve manuel ziyaret kaydıdır. Hizmet kataloğu, müşteri ve ziyaret geçmişi, ekip, davetler, hesap, istatistikler ve tahminler uygulama içinde bulunur. Açık ve koyu tema arasında giriş veya hesap ekranından geçiş yapabilirsin. Kamera atamaları ve bekleyen oturumlar için [kamera kılavuzuna](vision.md) bak.

Mobilde **Özet**, **Ziyaretler**, **Müşteriler**, **Raporlar** ve **Yönetim** alt sekmeleri bulunur. Üstteki menü bu bölümlere, Ayarlar’a ve işletme seçimine kısayol sağlar. Özet ve Ziyaretler ekranlarındaki **Yeni ziyaret** düğmesi formu açar. Detay ve form ekranları ilgili sekmede açılır. Düzenleme sırasında geri çıkışta kaydedilmemiş değişiklikler için onay istenir.

Yan menü ve ayar panelleri açıldığında arka plan iOS ve Android 12 veya üstünde bulanıklaşır. Daha eski Android sürümlerinde arka plan karartılır. Cihazın hareketi azaltma ayarı geçişlerde uygulanır.

Özet ekranında bugünün geliri, son 7 veya 30 günün grafiği, bekleyen oturumlar ve son ziyaretler yer alır. Grafik üzerinde bir güne dokununca tarih ve değer görünür. İşletme sahibi üst çubuktaki bildirim kutusundan görülmemiş haftalık raporları açabilir.

Bekleyen oturumlarda yalnızca giriş yapan üyeye atanmış kayıtlar vardır. Onaylanan oturum ziyaret olarak kaydedilir ve uygulama Özet'e döner. Başka bir işlemde sonuçlanmış oturum için bekleyen liste yenilenir. Haftalık rapor açılınca o haftanın uyarısı görüldü olarak işaretlenir ve üst çubuktaki rozet yenilenir.

Ziyaretler İstanbul takvimine göre gruplanır ve yirmişer kayıt yüklenir. Ziyaretler ekranından tek gün seçilebilir. Ziyaret formunda birden fazla hizmet seçilebilir. Toplam tutar ve kaydetme düğmesi altta sabit kalır. Ziyaret düzenlerken tarih ve saat cihazın seçicileriyle İstanbul saatine göre girilir.

Tek işletmeye bağlı hesaplar girişte doğrudan o işletmeye açılır. Birden fazla üyelik varsa işletme seçici gösterilir. İşletmesi olmayan kullanıcı aynı ekrandan işletme oluşturabilir veya davetle katılabilir. Uygulama ikonu ve tema uyumlu sistem açılış ekranı yerel Android ve iOS derlemelerinde yer alır.

Özet, ziyaretler, müşteri listesi, raporlar, işletme seçimi ve yönetim listeleri aşağı çekilerek yenilenebilir. Kayıt sırasında bağlantı kesilirse uygulama işlem sonucunu kontrol etmek için ilgili listeye veya profile yönlendirir.

**Tanılama** ekranı **Yönetim → Ayarlar** bölümünden açılır. Ekran hatası yakalanırsa doğrudan açma seçeneği de gösterilir. Son olaylar cihazda tutulur. **Paylaş** ile tanılama metni gönderilebilir. Android işlemi doğrudan kapanırsa son kaydedilen olaylar bir sonraki açılışta görülebilir ve yerel Android hata günlüğü `adb logcat` üzerinden alınabilir.

## Demo test verisi

Demo hesaplarının parolaları betikte sabittir. Yalnızca ayrı bir test veritabanı kullan. Demo oluşturmadan önce herkese açık tüneli `docker compose stop mobile-tunnel` ile kapat. Başlatma betiği tüneli yeniden açabileceği için önce demo hesaplarını temizle.

Yerel PostgreSQL ve Go API çalışırken uçtan uca test için örnek işletme, iki çalışan, müşteriler, geçmiş ziyaretler, AI oturumları ve tahminleri oluştur:

```bash
python3 scripts/seed_demo.py
```

İlk kurulumda gerekirse analiz ortamı kurulur ve ortak model eğitilir. Sunum günü komutu önceden çalıştır. Komut yeni işletmeyi doğruladıktan sonra aynı demo hesabındaki eski **Demo Berber (Test)** verilerini ve kamera atamalarını siler. Önceden açık olan mobil oturumda işletme listesini yenileyip yeni demoyu seç. Giriş bilgileri terminale yazdırılır.

Patron hesabında günlük gelir, 6 misafir dahil 78 müşteri, Ahmet Yılmaz’ın tercih notu ve üç farklı bekleyen oturum bulunur. Güçlü eşleşme, iki aday ve eşleşme yok senaryoları simülasyondur. Betik yüz kaydı oluşturmaz. Canlı kamera denemesi için kendi yayın adresini kamera atamalarından ekle.

30 günlük grafiğin geçmiş tahminleri ve son dört tamamlanmış hafta her hedefin öncesindeki 56 günlük verilerle yeniden hesaplanır. Uyarılar haftalık aralık dışına çıkıldığında oluşur. Yarının ve gelecek haftanın tahminleri standart yayın akışından gelir.

Demo işletmeyi ve demo hesaplarını temizlemek için aşağıdaki komutu kullan.

```bash
python3 scripts/seed_demo.py --clean
```

## Testler

Mobil bağımlılıkları ve [analiz ortamını](analytics.md) kurduktan sonra komutları proje kökünden çalıştır.

```bash
./scripts/test-backend.sh
analytics/output/.venv/bin/python -m unittest discover -s analytics -p 'test_*.py'
(cd mobile && npm test && npx expo-doctor && npx expo export --platform android --platform ios)
```

`scripts/test-backend.sh` Docker, OpenSSL ve `backend/go.mod` ile uyumlu Go gerektirir. Boş bir PostgreSQL/pgvector konteyneri başlatır, migration’ları uygular, `BARBERSHOP_TEST_DATABASE_URL` ile Go testlerini çalıştırır ve çıkışta konteyneri kaldırır. Mobil API örnekleri yerel `postman/Barbershop.postman_collection.json` dosyasındadır.

## Haftalık push bildirimleri

- Expo Go ile push içermeyen akışları deneyebilirsin. Gerçek push için development build veya imzalı Android APK kullan. Derleme, bir EAS projesine ve platform gönderim kimlik bilgilerine (Android FCM v1 ve `expo.android.googleServicesFile`, iOS APNs) bağlı olmalı. Proje kimliğini `mobile/.env` içinde `EXPO_PUBLIC_EAS_PROJECT_ID` ile veya Expo yapılandırmasında `extra.eas.projectId` ile tanımla. Kimlik tanımsızsa cihaz kaydı devre dışı kalır.
- Uygulamayı gerçek cihazda işletme sahibi hesabıyla aç ve bildirim izni ver. Bir haftalık tahmin kapanışında uyarı oluşursa, kayıtlı cihazlara bildirim gönderilir. Bildirime dokununca ilgili işletmenin o haftaya ait tahmin raporu açılır.
- API runner'ının Expo Push API'sine (`https://exp.host/--/api/v2/push`) HTTPS erişimi gerekir. Expo projesinde ek push güvenliği etkinse backend `.env` dosyasına `EXPO_ACCESS_TOKEN` ekle; diğer kurulumlarda bu değer isteğe bağlıdır.
- Bearer oturumuyla `POST /api/push-tokens` çağrısına `token` ve `platform` (`ios` veya `android`) gönder. `DELETE /api/push-tokens` yalnızca oturum sahibinin cihaz kaydını kaldırır ve gövdede `token` alır. Her iki uç başarılı olduğunda `204` döner.
- Başarısız gönderimler gecikmeli olarak tekrar denenir. Expo yanıtlama makbuzları, platform sağlayıcısının teslimat durumunu izlemek ve artık kayıtlı olmayan cihazları temizlemek için sorgulanır.

## E-posta ile parola sıfırlama

`.env` dosyasında `RESEND_API_KEY` ve Resend'de doğrulanmış alan adına ait `RESEND_FROM` değerini ayarla. Örnek gönderici `RESEND_FROM='Berber Takibi <hesap@ornek.com>'`. İki ayar da boşsa parola sıfırlama e-postası kapalıdır.

1. `POST /api/auth/password/reset/request` adresine `{"email":"..."}` gönder. Kuyruğa alınan istekler için `202` döner. Aktif kayıt varsa ve sınırlar uygunsa kod kayıtlı adrese gönderilir.
2. `POST /api/auth/password/reset` adresine `{"email":"...","code":"...","new_password":"..."}` gönder. Kod 15 dakika geçerlidir. Sıfırlama kodu tüketir ve eski tokenları geçersiz kılar.

Kod isteme IP başına dakikada 3, sıfırlamayı doğrulama IP başına dakikada 5 istekle sınırlıdır. Hesap başına en az 2 dakika beklenir ve bir saatlik pencerede en çok 3 gönderim denenir. Tüm uygulama UTC gününde en çok 30 gönderim dener. Hesap ve uygulama sınırları PostgreSQL'de tutulur. Yerel `postman/PasswordReset.postman_collection.json` için mevcut bir test hesabının e-postasını ve gelen kodu kullan.

## Android test APK'sı

Geliştirme dalı `main`. Bu dalda `mobile/**` veya Android iş akışı değiştiğinde GitHub Actions imzalı `android-test-apk` test çıktısı üretir. Elle başlatmak için **Actions → Android APK test release → Run workflow** ekranında `main` dalını seç. Çalıştırmanın **Artifacts** bölümündeki ZIP'i 14 gün içinde indirip içindeki APK'yı kur. `android-test-v*` etiketiyle başlatılan derleme ayrıca GitHub Releases'te ön sürüm yayınlar.

İş akışı yalnızca asıl depoda (GitHub ID `1444274582`), `main` dalında veya yukarıdaki test etiketlerinde çalışır. Pull request açılması derlemeyi tetiklemez. Derleme en fazla 40 dakika, imzalama ve ön sürüm yayınlama ayrı ayrı en fazla 10 dakika sürer. Bu süreler tek çalıştırmadaki işlerin sınırlarıdır. Aylık harcama sınırını GitHub hesabının [bütçe ayarlarından](https://github.com/settings/billing/budgets) yönetebilirsin.

Bilgisayarında Go API'yi aynı daldan çalıştır ve telefonu aynı Wi-Fi ağına bağla. Uygulamadaki **Sunucu adresi** alanına bilgisayarının yerel IP adresini ve API portunu yaz. Örnek adres `http://192.168.1.42:8080`. Adresi girişte veya **Yönetim → Ayarlar** üzerinden güncelleyebilirsin.

APK yerel ağda HTTP bağlantısına izin veren, ayrı paket kimliğine sahip bir test sürümüdür. HTTPS adresleri de kabul edilir. Geliştirme imzalı eski APK’dan sabit imzaya geçerken uygulamayı bir kez kaldırıp yeniden kur. Sonraki APK'ları aynı anahtarla ve artan Android sürüm koduyla mevcut kurulumun üzerine yükleyebilirsin. Android her kurulum için onay ister.

### İmzalama anahtarını bir kez kurma

Her iki kurulum betiği de `samedozturk/BarbershopCustomerManagement` deposunun kimliğini ve yönetici yetkisini doğrular. Kurulum hem private hem public depoda çalışır. Görünürlük değiştiğinde mevcut imzayı kullanmaya devam et. Yalnız ilk kurulumda veya özgün anahtardan ayarları geri yüklerken aşağıdaki betiklerden birini çalıştır.

Fedora'da Java ve GitHub CLI eksikse `sudo dnf install java-21-openjdk-devel gh` çalıştır. Ardından repo kökünde:

```bash
./scripts/setup-android-signing.sh
```

Betiğin ilk çalıştırması GitHub oturumunu açabilir. Depo sahibi hesabıyla devam et. Şifreli anahtar `~/.berber-signing/berber-test.p12` konumunda tutulur.

Windows'ta Java 21 ve GitHub CLI kurulu olmalı. Repo kökünde PowerShell'i açıp betiği çalıştır. GitHub oturumu yoksa betik tarayıcıda giriş başlatır. Depo sahibi hesabıyla devam et.

```powershell
powershell -NoProfile -ExecutionPolicy RemoteSigned -File .\scripts\setup-android-signing.ps1
```

Betik `%USERPROFILE%\.berber-signing\berber-test.p12` dosyasını oluşturur veya aynı dosyayı tekrar kullanır. İlk çalıştırmada Java anahtar parolasını belirlemeni ister. Betik daha sonra parolayı gizli alır, anahtarı doğrular ve GitHub Actions ayarlarını günceller. GitHub'da başka bir sertifika parmak izi varsa durur. Eski anahtarın yerine yeni bir anahtar oluşturmaz.

Parolayı parola yöneticisine, şifreli PKCS12 dosyasının yedeğini ayrı bir güvenli konuma kaydet. Gelecekteki güncellemeler aynı anahtara bağlıdır. Anahtar dosyasını ve parolayı sohbet, depo dosyası veya yayın eki olarak paylaşma.

APK derleme işi imza sırlarını almaz. Ayrı imzalama işi APK'yı imzalar, imzasını doğrular ve sertifika özetini `ANDROID_SIGNER_SHA256` ile karşılaştırır. Özet farklıysa yayın durur.
