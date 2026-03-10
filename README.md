# Google Ads ↔ Aurasell Integration POC

A proof-of-concept Go backend that integrates Google Ads with a CRM (Aurasell), enabling full lead lifecycle tracking — from ad click to closed deal.

## What it Does

| Flow | Description |
|------|-------------|
| **Website Lead → CRM** | Captures form submissions with GCLID + UTM attribution from your website |
| **Google Lead Form → CRM** | Receives webhook payloads from Google Lead Form Ads |
| **CRM → Google Ads** | Uploads offline conversion events back to Google Ads when deals close |

## Quick Start

### Prerequisites

- Go 1.21+
- Google Cloud project with OAuth2 credentials and Google Ads API access

### Setup

1. **Copy the env file and fill in your credentials:**

```bash
cp .env.example .env
```

Edit `.env` with your Google Cloud OAuth2 client ID/secret and Google Ads developer token.

2. **Run the server:**

```bash
source .env && go run main.go
```

3. **Open the dashboard:**

Visit [http://localhost:8080](http://localhost:8080)

## API Endpoints

### Authentication

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/auth/google` | Starts OAuth2 flow — redirects to Google consent screen |
| GET | `/auth/google/callback` | OAuth2 callback (handled automatically) |
| GET | `/auth/status` | Returns current auth connection status |
| DELETE | `/auth/google` | Disconnects Google Ads account |

### Webhooks (Lead Ingestion)

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/webhooks/website-lead` | Receive a lead from your website form |
| POST | `/webhooks/google-lead` | Receive a lead from Google Lead Form Ads |

### Conversions

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/conversions/upload` | Upload an offline conversion to Google Ads |

### Contacts

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/contacts` | List all contacts |
| GET | `/contacts/{id}` | Get a single contact |
| PATCH | `/contacts/{id}/stage` | Update a contact's deal stage |

## Example API Calls

### Submit a website lead

```bash
curl -X POST http://localhost:8080/webhooks/website-lead \
  -H "Content-Type: application/json" \
  -d '{
    "name": "John Doe",
    "email": "john@example.com",
    "phone": "+1234567890",
    "gclid": "CjwKCAtest123",
    "utm_source": "google",
    "utm_campaign": "crm-demo"
  }'
```

### Simulate a Google Lead Form webhook

```bash
curl -X POST http://localhost:8080/webhooks/google-lead \
  -H "Content-Type: application/json" \
  -d '{
    "lead_id": "123456",
    "campaign_id": "789012",
    "created_time": "2026-03-10T10:30:00Z",
    "user_column_data": [
      {"column_name": "FULL_NAME", "string_value": "Jane Smith"},
      {"column_name": "EMAIL", "string_value": "jane@example.com"},
      {"column_name": "PHONE_NUMBER", "string_value": "+9876543210"}
    ]
  }'
```

### Update deal stage

```bash
curl -X PATCH http://localhost:8080/contacts/1/stage \
  -H "Content-Type: application/json" \
  -d '{"deal_stage": "closed_won"}'
```

### Upload offline conversion

```bash
curl -X POST http://localhost:8080/conversions/upload \
  -H "Content-Type: application/json" \
  -d '{
    "contact_id": 1,
    "conversion_action": "Deal Closed",
    "conversion_value": 10000,
    "currency": "USD"
  }'
```

## Project Structure

```
├── main.go                      # Server entry point + routing
├── internal/
│   ├── config/config.go         # Environment config loader
│   ├── database/db.go           # SQLite database + migrations
│   ├── models/models.go         # Data types and request/response structs
│   ├── handlers/
│   │   ├── auth.go              # Google OAuth2 connect/disconnect
│   │   ├── webhooks.go          # Website lead + Google lead form handlers
│   │   ├── conversions.go       # Offline conversion upload
│   │   └── contacts.go          # Contact CRUD operations
│   ├── googleads/client.go      # Google Ads API HTTP client
│   └── middleware/middleware.go  # CORS + request logging
└── web/index.html               # Dashboard UI
```

## Testing Without Google Credentials

The webhook and contact APIs work without Google OAuth credentials. You can:

1. Submit website leads and Google lead form webhooks
2. View and manage contacts
3. Update deal stages

The only features requiring real credentials are:
- OAuth2 connect flow
- Uploading conversions to Google Ads
