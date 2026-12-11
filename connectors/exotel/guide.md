# Exotel

Every call on your Exotel numbers in Ringtrail, with its recording, summary and follow-ups.

Brings in: **calls** · Plans: **Team and Business plans** · Made by **Ringtrail** · Engine level 1 (written for 1)

## Set it up

1. In Exotel, open each call flow (App Bazaar) and add a Passthru applet after the Connect applet.
   Paste this connection's address as its URL and tick "Make Passthru Async".
2. Here, enter your Account SID, API key and API token (Exotel › Settings › API Settings), your
   account's region, and your Exotel numbers. Test connection checks the keys.
3. Each telecaller's work number in Ringtrail should be the number Exotel dials for them; for anyone
   else, add them under More options › Agents.

## What it asks for

| Setting | What it is | |
|---|---|---|
| Account SID | text | required. Exotel › Settings › API Settings |
| API key | a secret, kept encrypted | required |
| API token | a secret, kept encrypted | required |
| Account region | one of a list: api.in.exotel.com, api.exotel.com | default: api.in.exotel.com. api.in.exotel.com for accounts in Mumbai, api.exotel.com for Singapore |
| Your Exotel numbers | phone numbers | So a call the phone app also logs (from one of these numbers) isn't counted twice |
| Agents | names or numbers matched to your users | under More options. Only agents whose Exotel number isn't their work number in Ringtrail: their number = the person |
| Only from these addresses | address ranges | under More options. Exotel's addresses, if their support gives you the list |

## Who may send

Every connection has its own secret address; a message to any other address is never read.
- Only from your own address ranges, when you list them under More options.
- Only GET and POST requests.

## What it reaches

- `api.in.exotel.com`
- `api.exotel.com`
- `*.exotel.com`
- `s3-ap-southeast-1.amazonaws.com/exotelrecordings/`

Over HTTPS only, never an address inside your network; for Test connection, catching up every 30 minutes, recordings.

## Limits

- Up to 300 messages a minute, 32 KB each.
- Recordings up to 100 MB.
- 5000 calls a day (Ringtrail can raise it for you).
