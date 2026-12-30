# BillEvents

Event discovery and ticketing for Ethiopia: concerts, festivals, theatre and more.

- **Customers** find events, buy tickets and show a QR code at the door.
- **Organizers** verify with Fayda, create events and check tickets.
- **Staff** review organizers and events in the back office.

In development. Payment is simulated. See [docs/STATUS.md](docs/STATUS.md) for progress and [docs/HANDOFF.md](docs/HANDOFF.md) for technical details.

## Built with

Go, PostgreSQL, React, Vite, Tailwind CSS, Docker.

## Run it

You need Go, Node.js and Docker Desktop.

```powershell
cd backend
Copy-Item .env.example .env     # then fill it in
docker compose up -d
go run ./cmd/migrate up
go run ./cmd/seed
go run ./cmd/api
```

Then, in a new window for each site:

```powershell
cd frontend       # or organizer, or backoffice
npm install
npm run dev
```

| App | Address |
|---|---|
| Customer site | http://localhost:5173 |
| Organizer portal | http://localhost:5174 |
| Back office | http://localhost:5175 |
| API | http://localhost:8080 |

To use the back office, sign up on the customer site, then run `go run ./cmd/staff grant <email> owner` in `backend`.