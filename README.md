# Berber Müşteri ve Gelir Takibi

İlk adım: Go API, React arayüzü ve PostgreSQL geliştirme veritabanı iskeleti.

## Çalıştırma

- Veritabanı: `docker compose up -d --wait db`
- İlk şema: `docker compose exec -T db psql -v ON_ERROR_STOP=1 -U barber -d barber < backend/migrations/001_initial.sql`
- API: `cd backend && go run .` (`http://localhost:8080/api/health`)
- Arayüz: `cd frontend && npm install && npm run dev`

Şu an müşteri veya gelir kaydı yapılmıyor. Bunları sonraki küçük adımlarda ekleyeceğiz.
