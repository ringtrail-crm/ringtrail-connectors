# Ozonetel

Every call of your Ozonetel CloudAgent campaigns in Ringtrail as it ends, with the agent who took it and follow-ups.

Brings in: **calls** · Plans: **Team and Business plans** · Made by **Ringtrail** · Engine level 2 (written for 2)

## Set it up

1. In CloudAgent, open Admin › Settings › Admin settings › Account Settings › System Settings and
   paste this connection's address as the Callback URL. A campaign with its own "URL to Push" sends
   there instead: paste the address there too, or clear it.
2. Under General Settings, turn on "Send callback immediately" so each call comes as it ends
   (otherwise it comes five minutes later).
3. Here, enter your Ozonetel numbers (your campaigns' DIDs). Each agent's work number in Ringtrail
   should be their CloudAgent phone number; for anyone else, add them under More options › Agents.
4. Recordings stay in CloudAgent for now; they aren't brought in.
5. Make a short call to one of your Ozonetel numbers and hang up: it shows in Ringtrail as a call.

## What it asks for

| Setting | What it is | |
|---|---|---|
| Your Ozonetel numbers | phone numbers | Your campaigns' DIDs, so a call the phone app also logs isn't counted twice |
| Agents | names or numbers matched to your users | under More options. Only agents whose CloudAgent phone number isn't their work number in Ringtrail: their number (or agent ID, if they have no number) = the person |
| Only from these addresses | address ranges | under More options. Ozonetel's addresses, if their support gives you the list |

## Who may send

Every connection has its own secret address; a message to any other address is never read.
- Only from your own address ranges, when you list them under More options.
- Only POST requests.

## What it reaches

Nothing: it only receives.

## Limits

- Up to 300 messages a minute, 32 KB each.
- Recordings up to 100 MB.
- 5000 calls a day (Ringtrail can raise it for you).
