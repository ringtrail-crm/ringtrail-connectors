# Webhook out

Every new lead and call sent to your own system the moment it happens, signed.

Brings in: **events out** · Plans: **every plan** · Made by **Ringtrail** · Engine level 2 (written for 2)

## Set it up

1. Enter your system's address (https). Ringtrail sends it a POST with a JSON body for each new lead,
   each call filed and each call analysed: {"v": 1, "event": "lead.created", "id": "evt_…", "at": "…",
   "lead": {…}, "call": {…}}.
2. Keep the signing secret shown when you connect. Each message has X-Ringtrail-Timestamp (Unix time)
   and X-Ringtrail-Signature: the HMAC-SHA256, as hex, of the timestamp, a dot and the exact body.
   Refuse a message whose signature doesn't match or whose time is more than 5 minutes off.
3. Answer 2xx when you have it. Anything else is sent again (up to 6 times over a day); the same
   Ringtrail-Event header means the same event, so keep the first.
4. Test connection sends a test event now.

## What it asks for

| Setting | What it is | |
|---|---|---|
| Send to | an https address | required. Your system's address: https only, a name, not an IP address. |
| Signing secret | a secret, kept encrypted | Made when you connect and shown once: check each message's X-Ringtrail-Signature with it. |

## What it reaches

- the host of the address you give

Over HTTPS only, never an address inside your network; for sending events.

## Limits

- Up to 60 events sent a minute.
- 5000 events sent a day (Ringtrail can raise it for you).
