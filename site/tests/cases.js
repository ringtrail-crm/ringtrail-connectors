// The builder's cases for run.mjs and browser.py: the answers the form gives, as generate() takes them.
// Between them they cover every choice the builder offers: each kind, each way a message comes,
// each check on who may send, each time format, words for status and direction, extras, ignore
// rules, fields never kept, recordings, events to an address the admin gives or a fixed one.
'use strict';

const leadMap = {
  external_id: {from: 'lead.id'},
  name: {from: 'lead.name'},
  phone: {from: 'lead.mobile, lead.phone'},
  email: {from: 'lead.email'},
  city: {from: 'lead.city'},
  message: {from: 'lead.message'},
  submitted_at: {from: 'lead.created_at', format: 'plain', zone: 'Asia/Kolkata'}
};

const cases = [
  {name: 'leads-key-in-address', answers: {
    kind: 'leads', name: 'Acme Leads', summary: '', leadSource: 'Portal',
    format: 'json', check: 'query', keyName: 'key', secretFrom: 'ringtrail', ownRanges: true,
    fields: leadMap,
    extras: [{label: 'Project', from: 'lead.project'}, {label: 'Budget', from: 'lead.budget'}],
    ignore: [{field: 'type', how: 'equals', value: 'test'}]
  }},
  {name: 'leads-header-from-service', answers: {
    kind: 'leads', name: 'Portal Hub', leadSource: 'Partner', maker: 'Acme Realty',
    format: 'json', items: 'data.leads', check: 'header', keyName: 'X-Portal-Key', secretFrom: 'service', ownRanges: false,
    example: JSON.stringify({event: 'new_lead', data: {leads: [{lead_id: 'PH-1', full_name: 'Someone', contact: {mobile: '9000000000', email: 'x@example.com'}, meta: {project: 'Sky Towers'}, created: '2026-01-01T10:00:00+05:30', api_token: 'xyz'}]}}),
    fields: {
      external_id: {from: 'lead_id'}, name: {from: 'full_name'}, phone: {from: 'contact.mobile'}, email: {from: 'contact.email'},
      submitted_at: {from: 'created', format: 'iso'}
    },
    extras: [{label: 'Project', from: 'meta.project'}],
    ignore: [{field: 'status', how: 'in', value: 'spam, duplicate'}],
    drop: 'api_token', askExtraFields: true
  }},
  {name: 'leads-form-address-only', answers: {
    kind: 'leads', name: 'Site form', leadSource: 'Web Site', setup: 'custom', version: '1.2.0',
    format: 'form', check: 'address', ownRanges: false,
    fields: {
      external_id: {from: 'form_id'}, name: {from: 'your-name'}, email: {from: 'your-email'}, phone: {from: 'your-phone'},
      message: {from: 'your-message'}, campaign: {from: 'utm_campaign'},
      submitted_at: {from: 'sent_at', format: 'dmy', zone: 'UTC'}
    },
    arrivals: '120', messageKb: '16', budget: '500',
    steps: '1. In your site, set the form to post here.\n2. Send a test.'
  }},
  {name: 'leads-get-ranges-unix', answers: {
    kind: 'leads', name: 'Ads Leads', leadSource: 'Campaign',
    format: 'query', check: 'query', keyName: 'token', secretFrom: 'service', ownRanges: true,
    senderRanges: '192.0.2.0/24, 198.51.100.16/28',
    fields: {
      external_id: {from: 'leadgen_id'}, name: {from: 'name'}, phone: {from: 'phone'},
      submitted_at: {from: 'ts', format: 'unix'}, campaign: {from: 'campaign'}
    }
  }},
  {name: 'leads-ringtrail-signature', answers: {
    kind: 'leads', name: 'Our Backoffice', leadSource: 'Other',
    format: 'json', check: 'ringtrail', ownRanges: true,
    fields: {
      external_id: {from: 'id'}, name: {from: 'name'}, phone: {from: 'phone'}, email: {from: 'email'},
      requirement: {from: 'requirement'}, listing_ref: {from: 'listing'}, campaign: {from: 'campaign'}, agent: {from: 'agent'},
      submitted_at: {from: 'submitted', format: 'custom', layout: 'Mon, 02 Jan 2006 15:04:05 -0700', zone: 'Asia/Kolkata'}
    },
    ignore: [{field: 'consent', how: 'empty'}]
  }},
  {name: 'calls-every-field', icon: true, answers: {
    kind: 'calls', name: 'Dial Desk', format: 'json', check: 'address', ownRanges: true, askNumbers: true, askAgents: true,
    fields: {
      external_id: {from: 'call.uuid'}, customer: {from: 'call.caller, call.from'}, virtual_number: {from: 'call.did'},
      agent: {from: 'call.agent.phone'}, talk_s: {from: 'call.billsec'},
      direction: {from: 'call.direction', words: {inbound: 'incoming, in', outbound: 'outgoing, out'}, fallback: 'inbound'},
      started_at: {from: 'call.start', format: 'custom', layout: '02/01/2006 03:04:05 PM', zone: 'Asia/Dubai'},
      ended_at: {from: 'call.end', format: 'custom', layout: '02/01/2006 03:04:05 PM', zone: 'Asia/Dubai'},
      status: {from: 'call.result', words: {answered: 'ANSWER, ANSWERED', missed: 'NOANSWER, CANCEL', busy: 'BUSY', failed: 'CONGESTION, CHANUNAVAIL', voicemail: 'VM'}, fallback: 'missed'},
      recording: {from: 'call.recording'}
    },
    recordingHost: 'files.dialdesk.example.com/recordings'
  }},
  {name: 'calls-form-json-signature', answers: {
    kind: 'calls', name: 'Cloud Calls', format: 'form_json', formField: 'data', items: 'calls',
    check: 'signature', sigHeader: 'X-Cloud-Signature', sigData: 'timestamp', sigEncoding: 'base64', sigTimestampHeader: 'X-Cloud-Time', sigWindow: '15m',
    secretFrom: 'service', ownRanges: true, senderRanges: '203.0.113.0/26', askNumbers: false, askAgents: false,
    fields: {
      external_id: {from: 'ucid'}, customer: {from: 'caller'}, started_at: {from: 'start', format: 'plain', zone: 'Asia/Kolkata'},
      status: {from: 'status', words: {answered: 'Answered', missed: 'NotAnswered'}, fallback: 'failed'},
      agent: {from: 'agent_number'}, talk_s: {from: 'talk'}
    },
    ignore: [{field: 'type', how: 'in', value: 'Chat, Mail'}],
    drop: 'Apikey, secret_code', arrivals: '600', recordingMb: '50'
  }},
  {name: 'calls-get-key-wildcard-host', answers: {
    kind: 'calls', name: 'Phone Pro', format: 'query', check: 'query', keyName: 'k', secretFrom: 'ringtrail', ownRanges: false,
    fields: {
      external_id: {from: 'CallSid'}, customer: {from: 'From'}, virtual_number: {from: 'To'},
      started_at: {from: 'StartTime', format: 'unix'}, status: {from: 'Status'}, direction: {from: 'Direction'},
      recording: {from: 'RecordingUrl'}, talk_s: {from: 'Duration'}
    },
    recordingHost: '*.phonepro.example.com', requestsPerMin: '30'
  }},
  {name: 'calls-form-header-example', answers: {
    kind: 'calls', name: 'Tele Box', format: 'form', check: 'header', keyName: 'Authorization', secretFrom: 'ringtrail', ownRanges: true,
    example: 'call_id=1796883125.4821903&caller=9876543210&did=918012345678&state=Answered&start=2026-12-10+11%3A42%3A05&end=2026-12-10+11%3A43%3A15&extra=1',
    fields: {
      external_id: {from: 'call_id'}, customer: {from: 'caller'}, virtual_number: {from: 'did'},
      status: {from: 'state', words: {answered: 'Answered', missed: 'Missed'}},
      started_at: {from: 'start', format: 'plain', zone: 'Asia/Singapore'},
      ended_at: {from: 'end', format: 'plain', zone: 'Asia/Singapore'}
    }
  }},
  {name: 'calls-list-index-paths', answers: {
    kind: 'calls', name: 'Legs Phone', format: 'json', check: 'address', ownRanges: false,
    example: JSON.stringify({payload: {id: 'x', customer_number: '+910000000000', legs: [{type: 'customer', phone_number: '+910000000000'}, {type: 'agent', phone_number: '+911111111111'}], status: 'bridged', started_at: '2025-12-23T12:21:05.779Z'}}),
    fields: {
      external_id: {from: 'payload.id'}, customer: {from: 'payload.customer_number'}, agent: {from: 'payload.legs.1.phone_number'},
      status: {from: 'payload.status', words: {answered: 'bridged'}},
      started_at: {from: 'payload.started_at', format: 'iso'}
    },
    ignore: [{field: 'event_type', how: 'in', value: 'call.initiated, call.answered'}]
  }},
  {name: 'events-admin-address', answers: {
    kind: 'events', name: 'Send to my system', events: ['lead.created', 'call.created', 'call.analysed'], dest: 'setting', sign: true
  }},
  {name: 'events-fixed-header-key', icon: true, answers: {
    kind: 'events', name: 'Sheet Sync', events: ['lead.created'], dest: 'fixed', url: 'https://api.sheetsync.example.com/v1/ringtrail',
    destKey: 'header', destKeyName: 'Authorization', destKeyPrefix: 'Bearer ', sign: false, sendsPerMin: '30', budget: '2000'
  }},
  {name: 'events-fixed-query-key', answers: {
    kind: 'events', name: 'Call Board', events: ['call.created', 'call.analysed'], dest: 'fixed', url: 'https://hooks.callboard.example.com/in',
    destKey: 'query', destKeyName: 'api_key', sign: true, summary: 'Each call on the Call Board wall the moment it is filed.'
  }},
  {name: 'events-fixed-no-key', answers: {
    kind: 'events', name: 'Leads Feed', events: ['call.analysed'], dest: 'fixed', url: 'https://feed.example.com/hook', destKey: 'none', sign: true
  }}
];

// Answers the builder must refuse, and the field its message goes next to.
const invalid = [
  {name: 'no-name', field: 'name', answers: {kind: 'leads', fields: leadMap}},
  {name: 'bad-id', field: 'id', answers: {kind: 'leads', name: 'X', id: 'Bad_Id', fields: leadMap}},
  {name: 'lead-without-id-path', field: 'map-external_id', answers: {kind: 'leads', name: 'Acme', fields: {phone: {from: 'p'}}}},
  {name: 'lead-without-contact', field: 'map-phone', answers: {kind: 'leads', name: 'Acme', fields: {external_id: {from: 'id'}}}},
  {name: 'call-without-status', field: 'map-status', answers: {kind: 'calls', name: 'Acme', fields: {external_id: {from: 'id'}, customer: {from: 'c'}, started_at: {from: 's'}}}},
  {name: 'same-path-twice', field: 'map-email', answers: {kind: 'leads', name: 'Acme', fields: {external_id: {from: 'id'}, phone: {from: 'p'}, email: {from: 'p'}}}},
  {name: 'path-inside-another', field: 'map-name', answers: {kind: 'leads', name: 'Acme', fields: {external_id: {from: 'lead'}, phone: {from: 'p'}, name: {from: 'lead.name'}}}},
  {name: 'recording-without-host', field: 'recordingHost', answers: {kind: 'calls', name: 'Acme', fields: {external_id: {from: 'id'}, customer: {from: 'c'}, started_at: {from: 's'}, status: {from: 'st'}, recording: {from: 'r'}}}},
  {name: 'recording-host-with-scheme-port', field: 'recordingHost', answers: {kind: 'calls', name: 'Acme', recordingHost: 'http://files.example.com:8080', fields: {external_id: {from: 'id'}, customer: {from: 'c'}, started_at: {from: 's'}, status: {from: 'st'}, recording: {from: 'r'}}}},
  {name: 'bad-layout', field: 'map-started_at-layout', answers: {kind: 'calls', name: 'Acme', fields: {external_id: {from: 'id'}, customer: {from: 'c'}, started_at: {from: 's', format: 'custom', layout: '15:04'}, status: {from: 'st'}}}},
  {name: 'word-twice', field: 'map-status-missed', answers: {kind: 'calls', name: 'Acme', fields: {external_id: {from: 'id'}, customer: {from: 'c'}, started_at: {from: 's'}, status: {from: 'st', words: {answered: 'done', missed: 'done'}}}}},
  {name: 'bad-range', field: 'senderRanges', answers: {kind: 'leads', name: 'Acme', senderRanges: '10.0.0.300', fields: leadMap}},
  {name: 'drop-a-mapped-field', field: 'drop', answers: {kind: 'leads', name: 'Acme', drop: 'lead.email', fields: leadMap}},
  {name: 'ignore-a-normal-lead', field: 'ignore-0-field', answers: {kind: 'leads', name: 'Acme', fields: leadMap, ignore: [{field: 'lead.city', how: 'equals', value: 'Pune'}]}},
  {name: 'events-none-chosen', field: 'events', answers: {kind: 'events', name: 'Acme', events: []}},
  {name: 'events-http-url', field: 'url', answers: {kind: 'events', name: 'Acme', events: ['lead.created'], dest: 'fixed', url: 'http://api.example.com/x'}},
  {name: 'events-ip-url', field: 'url', answers: {kind: 'events', name: 'Acme', events: ['lead.created'], dest: 'fixed', url: 'https://10.0.0.5/x'}},
  {name: 'icon-with-script', field: 'icon', answers: {kind: 'events', name: 'Acme', events: ['lead.created'], icon: '<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>'}},
  {name: 'too-many-messages', field: 'arrivals', answers: {kind: 'leads', name: 'Acme', fields: leadMap, arrivals: '5000'}}
];

module.exports = {cases, invalid};
