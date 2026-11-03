# Berber Müşteri ve Gelir Takibi

Berber işletmelerinin müşteri, ziyaret ve gelir takibi için geliştirilen çok işletmeli uygulama.

## Mimari

Backend tek bir Go uygulaması olarak kalır (**modüler monolit**). Kod, teknik katmanlar için dev genel klasörlere değil, özelliklerine göre düzenlenir. Bir özellik gerektiğinde kendi `handler.go`, `service.go` ve `repository.go` dosyalarını alır; kullanılmayan katmanlar önceden oluşturulmaz.

```text
BarbershopCustomerManagement/
├── backend/
│   ├── cmd/api/main.go                 # Uygulamayı başlatır; veritabanı ve HTTP yollarını bağlar
│   ├── internal/
│   │   ├── auth/                       # Kayıt, giriş ve token üretimi
│   │   ├── health/handler.go           # Sağlık kontrolü HTTP endpoint'i
│   │   ├── platform/database/          # PostgreSQL bağlantı havuzu ve ortak altyapı
│   │   ├── customer/                   # Sonra: müşteri uçları, kuralları ve sorguları
│   │   ├── visit/                      # Sonra: ziyaret ve hizmet kayıtları
│   │   └── prediction/                 # Sonra: tahmin özelliğinin Go tarafı
│   ├── migrations/                     # Sıralı SQL veritabanı değişiklikleri
│   └── go.mod, go.sum                  # Go bağımlılıkları
├── frontend/
│   ├── src.jsx, style.css              # Şimdiki küçük arayüz
│   └── package.json                    # React/Vite bağımlılıkları ve komutları
├── analytics/                          # Sonra: Python analiz/tahmin servisi
├── reports/                            # Haftalık raporlar; Git tarafından izlenmez
│   └── 1. hafta/
├── .env.example                        # Ortam değişkenleri için örnek şablon
├── AGENTS.md                            # Kod katkıları için kalıcı proje kuralları
├── docs/decisions/                      # Kabul edilen mimari karar kayıtları
│   └── 0001-modular-monolith.md
├── compose.yaml                        # Yerel PostgreSQL/pgvector
└── README.md
```

`customer`, `visit`, `prediction` ve `analytics` klasörleri ihtiyaç doğduğunda açılacak; şimdilik planlanan yerlerini gösteriyor. AI tahminleri Python tarafında çalışır; Go `prediction` özelliği gerektiğinde Python servisiyle iletişim kurar.

### Kod düzeni kuralları

- Akış: **HTTP handler → özellik service'i → repository → PostgreSQL**. Service yalnızca iş kuralı gerektiğinde eklenir.
- Her özellik kendi kodunu ve veritabanı sorgularını sahiplenir; müşteri kodu ziyaret veya tahmin paketine dağılmaz.
- `cmd/api` bağımlılıkları kurar. İş kuralları başka özellikleri veya HTTP framework'ünü doğrudan başlatmaz.
- Ortak kod yalnızca gerçek tekrar oluştuğunda çıkarılır; genel amaçlı `utils`/`common` klasörü açılmaz.
- İşletmeye ait sorgular `business_id` ile kapsamlandırılır; başka işletmenin verisine erişim API'de engellenir.
- Veritabanı yapısı migration dosyalarıyla değiştirilir. Hassas/ortama özel değerler `.env` içindedir; repoya eklenmez.
- Kabul edilen mimari kararlar `docs/decisions/` içinde tutulur; yeni kararlarda ilgili kayıt eklenir.

## Çalıştırma

- Ortam değişkenleri: `cp .env.example .env` (gerekli değerleri `.env` içinde düzenle)
- Veritabanı: `docker compose up -d --wait db`
- Yeni/boş veritabanında, proje kök dizininde tüm migration'ları sırayla uygula:

  ```bash
  set -a
  source .env
  set +a
  for migration in backend/migrations/*.sql; do
    docker compose exec -T db psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" < "$migration" || exit 1
  done
  ```

- Mevcut veritabanını yükseltirken daha önce uygulanmış migration'ları tekrar çalıştırma; yalnızca yeni migration dosyalarını sırayla uygula. Uygulanan migration dosyalarını değiştirme.
- API: `cd backend && set -a && source ../.env && set +a && go run ./cmd/api` (`http://localhost:8080/api/health`)
- Arayüz: `cd frontend && npm install && npm run dev`

Şu an müşteri veya gelir kaydı yapılmıyor. Bunları sonraki küçük adımlarda ekleyeceğiz.

İlk açılışta `.env` içindeki `JWT_SECRET` değerini `openssl rand -hex 32` çıktısıyla doldur. Hesap uçları `POST /api/auth/register` ve `POST /api/auth/login` adresleridir; ikisi de `{ "email": "...", "password": "..." }` JSON gövdesi alır. Kayıt şu an kullanıcı hesabı oluşturur; işletme oluşturma ve rol atama sonraki adımdır.
