# Custom webhook

Leads from your own website, app or another system, straight into Ringtrail.

Brings in: **leads** · Plans: **every plan** · Made by **Ringtrail** · Engine level 1 (written for 1)

## Set it up

1. Send a POST with a JSON body to this connection's address:
   {"id": "your id for it", "name": "Ravi Kumar", "phone": "+91 98765 43210", "email": "", "city": "Pune",
    "message": "what they wrote", "requirement": "what they're looking for", "campaign": ""}
   (phone or email is needed; send {"leads": [ … ]} for several at once).
2. To sign: HMAC-SHA256 of the Unix time, a dot and the exact body, with your signing secret, as hex
   in X-Ringtrail-Signature, and the same Unix time in X-Ringtrail-Timestamp. Then turn on
   "Only signed messages".
3. An answer of 200 means it is kept; anything else, send it again later.

## What it asks for

| Setting | What it is | |
|---|---|---|
| Signing secret | a secret, kept encrypted | Made when you connect and shown once. Sign each message with it (see the setup steps). |
| Only signed messages | on or off | default: off |
| Extra fields | fields matched to the lead's | under More options. Your own fields to keep on the lead: your-field = the label it gets |
| Only from these addresses | address ranges | under More options |

## Who may send

Every connection has its own secret address; a message to any other address is never read.
- A signature: HMAC-SHA256 in `X-Ringtrail-Signature`, checked when you turn on “Only signed messages”, no older than 5 minutes.
- Only from your own address ranges, when you list them under More options.
- Only POST requests.

## What it reaches

Nothing: it only receives.

## Limits

- Up to 60 messages a minute, 64 KB each.
- 1000 leads a day (Ringtrail can raise it for you).
