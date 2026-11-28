# Feedback records (T-11) — Design

Implements D-2 option A, with the details settled in the 2026-11-28 build session.

## Why

Developer feedback after testing (a bug they hit, a request, a question) was being forced into tasks. That lost three things: what the feedback was about (agents misused `depends_on` to mean "relates to"), questions (answered only in chat), and a lifecycle. Feedback is the developer's words. Tasks and decisions are what came of them.

## `.hopback/feedback.json`

```json
{
  "schema_version": 1,
  "items": [
    {
      "id": "F-1",
      "type": "bug",
      "text": "The export drops the last row",
      "about": ["T-4"],
      "status": "converted",
      "answer": "",
      "note": "",
      "converted_to": ["T-9"],
      "created_at": "2026-11-28T09:00:00Z",
      "updated_at": "2026-11-28T09:05:00Z",
      "source_session": "20261128T085854Z-a624eb",
      "recorded_by": "claude-code"
    }
  ]
}
```

| Field | Meaning |
|---|---|
| `id` | `F-n`, sequential |
| `type` | `bug`, `request` or `question` |
| `text` | The developer's words, verbatim (required) |
| `about` | Task IDs the feedback is about (optional; milestone links wait for T-6) |
| `status` | See below |
| `answer` | The answer to a question |
| `note` | How it was handled, or why it was dismissed |
| `converted_to` | Tasks (`T-n`) and decisions (`D-n`) it became. Links are only ever added |
| `source_session`, `recorded_by` | Attribution |

Empty optional fields are omitted. A missing `feedback.json` reads as an empty list (projects initialised before T-11). `hopback init` creates it.

## Statuses

| Status | Meaning | Requires |
|---|---|---|
| `raised` | Recorded, not acted on. The only open status | |
| `answered` | A question was answered | `answer` |
| `accepted` | A bug or request was dealt with, and no new record was needed | |
| `converted` | It became tasks or decisions | `converted_to` |
| `dismissed` | Withdrawn, not a bug, or won't be acted on (an addition to D-2's four) | `note` |

Any status may be set again later (for example, reopening to `raised`). `converted` can't be set on add. It is set by linking.

## Operations (one core, CLI and batch)

- `feedback_add` / `hopback feedback add`: `type`, `text`, `about`, `status` (default `raised`), `answer`, `note`.
- `feedback_update` / `hopback feedback update F-n`: partial update. `converted_to` adds links and marks the feedback converted. An explicit status other than `converted` alongside it is rejected.
- `from_feedback` on `task_add` / `decision_add` (`--from-feedback F-n`): creates the record, links it and marks the feedback converted, all atomically. An unknown feedback ID rejects the whole operation.
- Events: `feedback_recorded` and `feedback_updated` (with `feedback_id`).

## Where it shows

- `hopback context` returns `open_feedback` (raised items).
- The brief has an `OPEN FEEDBACK` section after `NEEDS YOUR DECISION`.
- `hopback feedback list [--all] [--json]`.
- HOPBACK.md template v5 gains a Feedback section and new rows in the recording table. These replace T-10's interim rule ("answer questions in chat; record an open decision if a choice remains").
