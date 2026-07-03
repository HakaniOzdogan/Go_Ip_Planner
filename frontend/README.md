# IP Planner Frontend

Vue 3 + Vite frontend for the Go IP calculator backend.

## Run

```text
cd frontend
npm install
npm run dev
```

Default frontend URL:

```text
http://127.0.0.1:5173
```

This workspace currently uses `frontend/.env.development` to proxy API requests to:

```text
http://localhost:18080
```

If your backend runs on `8080`, update `VITE_API_PROXY_TARGET` in `.env.development`.

## Build

```text
npm run build
```

## Main UI pieces

- Calculator form
- Result summary
- Binary line view
- Subnet map
- Subnet table
- History panel
- Host planner
- Plan comparison
- Export actions
