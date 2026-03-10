# Google Ads ↔ CRM Integration Architecture

## Overview

This document describes the integration between **Google Ads** and our **CRM platform** to enable full lead lifecycle tracking.

The integration allows us to:

- Capture leads generated from Google Ads
- Store attribution data in the CRM
- Send conversion events back to Google Ads when a lead becomes a customer

This allows marketing teams to measure **true Return on Ad Spend (ROAS)**.

The integration consists of three primary flows:

1. Website Lead → CRM
2. Google Lead Form Ads → CRM
3. CRM → Google Ads (Offline Conversion Upload)

---

# High Level Architecture

```mermaid
flowchart LR
    GA[Google Ads Platform] --> CLICK[User Clicks Ad]

    CLICK --> SOURCE{Lead Source}

    SOURCE --> WEBSITE[Website Landing Page]
    SOURCE --> LEADFORM[Google Lead Form]

    WEBSITE --> CAPTURE[Frontend Captures GCLID + UTM]
    CAPTURE --> FORM[Website Form Submission]

    LEADFORM --> GOOGLEWEBHOOK[Google Sends Lead Webhook]

    FORM --> CRMAPI[CRM Backend API]
    GOOGLEWEBHOOK --> CRMAPI

    CRMAPI --> CONTACT[Contact Created in CRM]
    CONTACT --> PIPELINE[Sales Pipeline]

    PIPELINE --> CLOSED{Deal Closed}

    CLOSED --> UPLOAD[Upload Conversion to Google Ads]

    UPLOAD --> GA
```

---

# System Components

## Frontend (Website)

Responsibilities:

- Capture `gclid` and UTM parameters from the landing page URL
- Persist attribution parameters during the session
- Send enriched form submissions to the CRM backend

Parameters captured:

- gclid
- utm_source
- utm_medium
- utm_campaign
- utm_term
- utm_content

Example landing page URL:

```
https://company.com/demo?gclid=XYZ123&utm_campaign=crm-demo
```

---

# CRM Backend

Responsibilities:

- Receive website leads
- Receive Google Lead Form webhook events
- Create CRM contacts
- Store attribution metadata
- Upload conversions to Google Ads

Primary endpoints implemented:

```
POST /webhooks/website-lead
POST /webhooks/google-lead
POST /conversions/upload
```

---

# Flow 1 — Website Lead → CRM

## Purpose

Capture leads from users who click a Google Ad and submit a form on the website.

Google automatically appends a **GCLID (Google Click Identifier)** to the landing page URL.

## Process

1. User searches for a keyword on Google.
2. Google displays an advertisement.
3. User clicks the ad.
4. User lands on the website with `gclid` in the URL.
5. Frontend captures attribution parameters.
6. User submits a form on the website.
7. Frontend sends the lead data to the CRM backend.

Example request:

Endpoint:

```
POST /webhooks/website-lead
```

Payload:

```json
{
  "name": "John Doe",
  "email": "john@test.com",
  "phone": "+12345678",
  "gclid": "XYZ123",
  "utm_source": "google",
  "utm_campaign": "crm-demo"
}
```

8. CRM stores the lead and attribution data.

---

# Flow 2 — Google Lead Form Ads → CRM

## Purpose

Capture leads submitted directly through **Google-hosted lead forms**.

Users submit the form inside the advertisement interface without visiting the website.

## Process

1. User clicks a Google Ad with a **Lead Form extension**.
2. Google displays a lead form.
3. User submits the form.
4. Google sends the lead data to our CRM webhook.

Webhook endpoint:

```
POST /webhooks/google-lead
```

Example payload:

```json
{
  "lead_id": "123456",
  "campaign_id": "456789",
  "created_time": "2026-03-09T10:30:00Z",
  "user_column_data": [
    { "column_name": "FULL_NAME", "string_value": "John Doe" },
    { "column_name": "EMAIL", "string_value": "john@test.com" }
  ]
}
```

5. CRM parses the webhook payload.
6. CRM creates a contact record.

---

# Flow 3 — CRM → Google Ads (Offline Conversion Upload)

## Purpose

Send conversion events back to Google Ads when a lead becomes a paying customer.

This allows Google Ads to optimize campaigns based on **actual revenue instead of just leads**.

## Process

1. Lead exists in the CRM with stored **GCLID**.
2. Lead progresses through the sales pipeline.

Example pipeline:

```
Lead Created
Qualified
Opportunity Created
Deal Closed
```

3. When a deal is marked as **Closed Won**, the CRM triggers a conversion upload.

---

# Google Ads Conversion Upload

Google Ads API endpoint:

```
POST https://googleads.googleapis.com/v16/customers/{customerId}:uploadClickConversions
```

Headers:

```
Authorization: Bearer <access_token>
developer-token: <developer_token>
Content-Type: application/json
```

Example payload:

```json
{
  "gclid": "XYZ123",
  "conversion_action": "Deal Closed",
  "conversion_time": "2026-03-09T10:30:00Z",
  "value": 10000,
  "currency": "USD"
}
```

Google matches the conversion using the stored **GCLID** and attributes revenue to the original ad click.

---

# End-to-End Flow

```
Ad Click
↓
Lead Captured (Website or Google Lead Form)
↓
Lead Stored in CRM
↓
Sales Pipeline
↓
Deal Closed
↓
Conversion Uploaded to Google Ads
↓
Google Attributes Revenue to Campaign
```

---

# Benefits

This integration enables:

- Accurate **Return on Ad Spend (ROAS)**
- Campaign optimization based on revenue
- Identification of high-performing keywords
- Improved marketing ROI