# MyOperator

Every call on your MyOperator numbers in Ringtrail as it ends: who called, who took it and for how long,
with its recording once you add your MyOperator API token.

Brings in: **calls** · Plans: **Team and Business plans** · Made by **Ringtrail** · Engine level 1 (written for 2) · Runs its own program (for recordings)

## Set it up

1. Webhooks need MyOperator's API & Webhook access (on its SUV and Enterprise AI plans). If the
   APIs & Webhooks section says "Please contact support to use this feature", ask your MyOperator
   account manager to switch it on.
2. Here, enter your MyOperator numbers and connect. Copy this connection's address and the
   Webhook API key, which is shown once.
3. In MyOperator, open Admin Panel › APIs & Webhooks › Webhooks, the v2 tab, and press
   "+ Add Webhook". Paste this connection's address as the Webhook URL. Under Authentication choose
   API Key, then Header, with key name X-API-Key and the Webhook API key as its value. Don't add a
   Content-Type header: JSON is the default.
4. Under Events, open Call events and tick only "Call Ended". Press "Save Webhook"; it shows as Active.
5. Each telecaller's work number in Ringtrail should be their MyOperator contact number; for anyone
   else, add them under More options › Agents.
6. For call recordings: in MyOperator, open Developer API › Calling API › Manage and copy the
   Authentication token; paste it here as the MyOperator API token. Test connection says whether
   MyOperator takes it. Without it, calls come in without their recordings.
7. Make a short call to one of your MyOperator numbers. When it ends, it is listed under Recent
   arrivals, with its recording when MyOperator has it ready.

## What it asks for

| Setting | What it is | |
|---|---|---|
| Webhook API key | a secret, kept encrypted | Made when you connect and shown once. In MyOperator's webhook, choose Authentication › API Key › Header, key name X-API-Key, and paste it as the value. |
| MyOperator API token | a secret, kept encrypted | For call recordings: in MyOperator, Developer API › Calling API › Manage, copy the Authentication token. Without it, calls come in without their recordings. |
| Your MyOperator numbers | phone numbers | So a call the phone app also logs (from one of these numbers) isn't counted twice |
| Agents | names or numbers matched to your users | under More options. Only agents whose MyOperator contact number isn't their work number in Ringtrail: their number = the person |
| Only from these addresses | address ranges | under More options. MyOperator's sending addresses, if their support gives you the list |

## Who may send

Every connection has its own secret address; a message to any other address is never read.
- A token in the header `X-API-Key`.
- Only from your own address ranges, when you list them under More options.
- Only POST requests.

## What it reaches

- `developers.myoperator.co`

Over HTTPS only, never an address inside your network; your API token goes there only, to ask for each
call's recording link and for Test connection. The recording itself is fetched from the link
MyOperator gives, without your token.

## Limits

- Up to 300 messages a minute, 64 KB each.
- Recordings up to 100 MB.
- 5000 calls a day (Ringtrail can raise it for you).
