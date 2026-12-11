# IndiaMART

Every IndiaMART enquiry in Ringtrail as a lead, the moment it comes, for your telecallers in turn.

Brings in: **leads** · Plans: **every plan** · Made by **Ringtrail** · Engine level 1 (written for 1)

## Set it up

1. In IndiaMART's Seller Panel, open Lead Manager, then ⋮ › Import/Export Leads › Push API.
2. Choose "Other", name it Ringtrail, paste this connection's address as the Webhook Listener URL,
   and confirm with the code IndiaMART sends to your mobile. (Push API needs a paid IndiaMART plan.)
3. Optional: under More options, paste your CRM key from Lead Manager › CRM API, so Ringtrail
   also catches up on anything a push missed.

## What it asks for

| Setting | What it is | |
|---|---|---|
| CRM key (optional, to catch up) | a secret, kept encrypted | under More options. Lead Manager › CRM API. With it, Ringtrail also fetches every 15 minutes anything a push missed. Unused for 7 days, IndiaMART expires the key. |

## Who may send

Every connection has its own secret address; a message to any other address is never read.
- Only POST requests.

## What it reaches

- `mapi.indiamart.com`

Over HTTPS only, never an address inside your network; for catching up every 15 minutes.

## Limits

- Up to 120 messages a minute, 64 KB each.
- 2000 leads a day (Ringtrail can raise it for you).
