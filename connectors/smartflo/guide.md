# Tata Tele Smartflo

Every call on your Smartflo numbers in Ringtrail, with its recording, summary and follow-ups.

Brings in: **calls** · Plans: **Team and Business plans** · Made by **Ringtrail** · Engine level 1 (written for 1)

## Set it up

1. Webhooks are switched on by Smartflo's support team: ask them to enable Webhook for your account.
2. In Smartflo, open API Connect › Webhook › Add Webhook and fill it in:
   Name: Ringtrail. Trigger: Call hangup (Missed or Answered). URL: this connection's address.
   Request: POST. Call Type: Inbound. Content-Type: application/json. My Numbers: your numbers.
   Date Time Format: Default. Time Zone: IST.
3. Under Headers, add the key Authorization with this connection's webhook token as its value.
4. Paste this as the body, exactly:
   {"call_id": "$call_id", "direction": "$direction", "call_status": "$call_status",
    "caller_id_number": "$caller_id_number", "call_to_number": "$call_to_number",
    "customer_number_with_prefix": "$customer_number_with_prefix",
    "answered_agent_number": "$answered_agent_number", "start_stamp": "$start_stamp",
    "end_stamp": "$end_stamp", "billsec": "$billsec", "recording_url": "$recording_url"}
   Press Save.
5. For outgoing calls, add a second webhook the same way with Call Type: Outbound and the
   Outbound Type you use (Click to Call, Call Broadcast or Dialer).
6. Here, enter your Smartflo numbers. Each telecaller's work number in Ringtrail should be the
   number Smartflo rings for them; for anyone else, add them under More options › Agents.
7. Call one of your Smartflo numbers and hang up: the call shows in Ringtrail within a minute.
   If it doesn't, Smartflo's Webhook Logs show what was sent and the answer it got.

## What it asks for

| Setting | What it is | |
|---|---|---|
| Webhook token | a secret, kept encrypted | Made when you connect and shown once. In Smartflo's webhook, under Headers, add the key Authorization with this as its value. |
| Your Smartflo numbers | phone numbers | So a call the phone app also logs (from one of these numbers) isn't counted twice |
| Agents | names or numbers matched to your users | under More options. Only agents whose Smartflo number isn't their work number in Ringtrail: their number = the person |
| Only from these addresses | address ranges | under More options. Smartflo's addresses, if their support gives you the list |

## Who may send

Every connection has its own secret address; a message to any other address is never read.
- A token in the header `Authorization`.
- Only from your own address ranges, when you list them under More options.
- Only POST requests.

## What it reaches

- `cloudphone.tatateleservices.com/file/`

Over HTTPS only, never an address inside your network; for recordings.

## Limits

- Up to 300 messages a minute, 32 KB each.
- Recordings up to 100 MB.
- 5000 calls a day (Ringtrail can raise it for you).
