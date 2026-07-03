# Go IP Calculator Backend

Backend API for the Go + GORM + Vue subnet calculator project.

## Run

```text
cd backend
go mod download
go run ./cmd/api
```

Default API address:

```text
http://localhost:8080
```

If port `8080` is already used locally:

```text
HTTP_PORT=18080 go run ./cmd/api
```

## Main endpoints

- `GET /healthz`
- `POST /api/v1/ip-calculations`
- `GET /api/v1/ip-calculations`
- `GET /api/v1/ip-calculations/{id}`
- `PATCH /api/v1/ip-calculations/{id}`
- `DELETE /api/v1/ip-calculations/{id}`
- `GET /api/v1/ip-calculations/{id}/export?format=json`
- `POST /api/v1/ip-plans/suggest`
- `POST /api/v1/ip-plans/compare`

## Example request

```json
{
  "address": "192.168.0.1",
  "mask": "24",
  "secondaryMask": "26",
  "saveHistory": true
}
```

## Environment

```text
HTTP_PORT=8080
DATABASE_DRIVER=sqlite
DATABASE_DSN=ipcalc.db
CORS_ALLOWED_ORIGINS=http://localhost:5173
CALCULATION_HISTORY_ENABLED=true
MAX_SUBNET_RESULTS=1024
```
