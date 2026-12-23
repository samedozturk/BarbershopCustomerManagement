# Barbershop Management System

A React Native app for barbers who track visits, manage customer histories and review shop revenue.
One account can belong to several shops, with a separate role and customer list in each.

Barbers can record a visit manually or review a session detected by a chair camera.
**A camera session counts toward revenue only after the assigned barber confirms the customer and services.**

| Daily overview | Visit confirmation | Weekly alerts | Staff view |
| :---: | :---: | :---: | :---: |
| ![Daily revenue and seven-day trend](docs/screenshots/ozet-acik.png) | ![Selected services and visit total](docs/screenshots/ziyaret-onayi-koyu.png) | ![Expected and actual weekly revenue](docs/screenshots/uyarilar-acik.png) | ![Employee management menu](docs/screenshots/calisan-yonetim-koyu.png) |

The mobile interface is in Turkish. The screenshots use sample data.

## How a visit works

1. **Choose a customer.** Search by name or phone, open a returning customer's history, or register a guest.
2. **Select services.** Review the total before saving. Each visit keeps the prices charged that day, even after a catalog update.
3. **Review the day.** Compare visit count, unique customers, revenue and peak hours. Cancelled visits are excluded from totals.

Owners manage invitations, staff access, service prices and camera assignments.
Employees can correct their own visits. The API checks active membership and permissions for each shop.

## Forecasts and alerts

Python jobs use completed visits to estimate demand and revenue over 1, 7 and 30 days.
The app also shows expected demand by time of day and customer return probabilities over 30, 60 and 120 days.

A shop owner can compare a closed week with the forecast saved before it began.
If visits or revenue fall outside the expected range, the owner receives a weekly alert.
Missing history can leave a forecast unavailable.

## Architecture

```mermaid
flowchart TD
    App["React Native · Expo"] -->|HTTPS| API["Go REST API"]
    Camera["Chair camera"] -->|MJPEG or RTSP| Vision["Python vision worker"]
    Vision <-->|Unix socket| API
    API --> DB[("PostgreSQL · pgvector")]
    DB -->|Visit history| Jobs["Python forecast jobs"]
    Jobs -->|Forecasts and alerts| DB
    API -->|Notifications| Push["Expo Push Service"]
```

The Go API is a modular monolith. Feature packages own their queries and business rules.
The vision worker runs on the API host. Forecast jobs run separately so the app can read saved results without waiting for model training.

| Directory | Responsibility |
| --- | --- |
| [mobile](mobile/) | Android and iOS screens, session storage and native camera guidance |
| [backend](backend/) | Authentication, shop access, visits, reporting, notifications and SQL migrations |
| [vision](vision/) | Chair occupancy, face matching and local camera diagnostics |
| [analytics](analytics/) | Synthetic data, model evaluation and forecast publishing |
| [frontend](frontend/) | React and Vite landing page |
| [scripts](scripts/) | Local startup, migrations, demo data and test tooling |
| [deploy/systemd](deploy/systemd/) | Scheduled forecast jobs |

## Run locally

Use Linux with Docker Compose, Go 1.26, Node.js 24, npm, Python 3.11 or 3.12 with venv, OpenSSL and curl.
Run these commands from the repository root on first setup.

```bash
cp -n .env.example .env
openssl rand -hex 32
```

Set `JWT_SECRET` in `.env` to the generated value. Set a database password and update `DATABASE_URL` to match.

> **Development tunnel**
>
> The startup script opens a temporary public Cloudflare URL for the API.
> Use an isolated test database. Close the tunnel before loading the [demo accounts](docs/installation.md#demo-test-verisi), which use fixed passwords.

```bash
./scripts/start.sh
```

The first run downloads the vision models, starts PostgreSQL, applies migrations and launches the API, vision worker and landing page.
Open [Swagger UI](http://localhost:8080/swagger/) to explore the API.

### Connect the mobile app

```bash
cd mobile
cp -n .env.example .env
npm ci
npm start
```

Open the project in a compatible Expo Go client and enter the printed HTTPS URL under **Sunucu adresi**.
Create an account and a shop, add a service, then choose **Yeni ziyaret** to record a first visit.
Push notifications and native face guidance require a custom build.

From the repository root, run `./scripts/start.sh stop` to stop the local services and keep the database volume.
Stop the Expo development server separately with Ctrl+C.

## Development status

The repository includes an [Android test APK workflow](.github/workflows/android-test-release.yml).
Physical camera calibration and validation of forecasts against real shop data are ongoing.
The [development log](docs/TODO.md) records completed checks and open tasks.

## Documentation

The detailed guides are in Turkish.

- [Installation, demo data, tests and Android signing](docs/installation.md)
- [Backend architecture and API behavior](docs/architecture.md) · [Design decisions](docs/decisions/)
- [Mobile integration checklist](docs/mobile-api.md) · [OpenAPI specification](backend/internal/swagger/openapi.yaml)
- [Camera setup and session review](docs/vision.md)
- [Forecast training, evaluation and scheduling](docs/analytics.md)
