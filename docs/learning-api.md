# Learning API v1

Base URL locally: `http://localhost:8080`. UTF-8 JSON. Authenticated routes require `Authorization: Bearer <access_token>`. IDs are opaque database IDs: discover them from API responses. Do not assume track IDs are 1–3.

## Authentication

| Method | Path | Body / behavior |
|---|---|---|
| POST | `/auth/signup` | `{ "email": "learner@example.com", "password": "a-long-password", "name": "یادگیرنده" }` → 201 with user, access_token, refresh_token |
| POST | `/auth/login` | `{ "email": "learner@example.com", "password": "a-long-password" }` → 200 with same shape; new independent session |
| POST | `/auth/refresh` | `{ "refresh_token": "..." }` → new pair; old refresh token cannot be reused |
| POST | `/api/auth/logout` | revoke current session → 204 |
| GET | `/api/profile` | current user's public profile |
| PATCH | `/api/profile` | optional name, position, email, password; current_password required for email/password changes |

Save the newly returned refresh token atomically. Sessions expire **seven days after login**, even when refreshed. Serialize refresh requests in the client. Reauthenticate after 401. Password changes return `reauthenticate: true` and revoke all sessions. The public signup role defaults to student; legacy candidate/employer remain supported.

## Learning

| Method | Path | Result |
|---|---|---|
| GET | `/api/tracks` | Public `{tracks: [...]}` ordered by position; slugs economics, investing, markets-trading |
| GET | `/api/tracks/:id` | Authenticated `{track, modules: [{id,title,position,lessons: [...]}], progress: {completed,total}}` |
| GET | `/api/lessons/:id` | Unlocked published lesson, including plain-text content; 403 if locked, 404 if draft |
| GET | `/api/lessons/:id/quiz` | `{lesson_id, revision, pass_percent, questions: [{id,lesson_id,prompt,options,position}]}`; no answer key or explanations |
| POST | `/api/lessons/:id/attempts` | Submit all answers; returns `{attempt: {id,lesson_id,revision,score,passed,feedback,created_at}}` |
| GET | `/api/progress` | Current user's `{progress: [{lesson_id,best_score,completed_at,updated_at}]}` |
| GET | `/api/motivation` | Derived from real progress, no extra storage: `{xp,level,level_xp,level_target,completed,streak,today_done,days:[{date,active}],badges:[{id,title,description,earned}],review_lesson_id,review_title}`. 50 XP per distinct completed lesson (replays add none), a level per 150 XP, activity days are passed attempts in Asia/Tehran; absence never removes XP or earned badges. `review_lesson_id` rotates daily over completed lessons (0 when none). |
| GET | `/api/attempts?page=1` | Current user's history, newest first; 20 rows per page |

Lesson cards contain `id, title, summary, position, minutes, revision, unlocked, completed, best_score`. Locked content is not returned. Completion is scoped to the authenticated user, never a user ID from request input. No enrollment call is needed; learners can begin the first published lesson in any independent track.

Example attempt (replace IDs and revision with those from the quiz):

```json
{
  "request_id": "a-new-client-generated-uuid",
  "revision": 1,
  "answers": [{"question_id": 12, "option": 1}]
}
```

`option` is zero-based. Exactly one valid option per question is required. Keep the same request ID and identical body when retrying a network failure. A reused key with a different body/lesson returns 409. Use a new key for an intentional new attempt. Scores are integer percentages rounded down; pass/fail uses the exact fraction against `pass_percent`. Feedback contains `{question_id, correct, explanation}` after submission, including for failed attempts, to support learning. Concurrent retries are serialized per learner.

## Content authoring (admin/editor only)

| Method | Path | Behavior |
|---|---|---|
| GET | `/api/admin/modules` | All modules ordered by track and position |
| POST | `/api/admin/modules` | `{ "track_id": 1, "title": "مبانی اقتصاد" }`; appends a module to that track |
| GET | `/api/admin/lessons?page=1` | Draft and published lessons, 50 per page |
| GET | `/api/admin/lessons/:id` | `{lesson, questions, prerequisites}` including correct_index and explanation |
| POST | `/api/admin/lessons` | Create lesson, automatically append within module |
| PUT | `/api/admin/lessons/:id` | Replace content/quiz/prerequisites using current revision; returns incremented revision |

Create/edit body:

```json
{
  "module_id": 1,
  "title": "کمیابی و انتخاب",
  "summary": "آشنایی با هزینهٔ فرصت",
  "content": "منابع ما محدودند و هر انتخاب می‌تواند به معنای گذشتن از یک فرصت دیگر باشد.",
  "minutes": 5,
  "pass_percent": 80,
  "published": true,
  "revision": 1,
  "prerequisites": [],
  "questions": [
    {
      "prompt": "هزینهٔ فرصت چیست؟",
      "options": ["قیمت هر کالا", "ارزش بهترین گزینه‌ای که از آن می‌گذریم"],
      "correct_index": 1,
      "explanation": "هزینهٔ فرصت ارزش بهترین گزینهٔ کنارگذاشته‌شده است."
    }
  ]
}
```

`revision` is required to update an existing lesson; creation starts at 1. A published lesson needs nonempty content and 1–100 questions. Each question has 2–8 options. Content is plain text, **not trusted HTML**; render it as text (or sanitize separately if adding rich text later).

The prerequisite list contains lesson IDs and can span tracks. Referenced lessons must already be published. Cycles through either explicit prerequisites or implicit sequential predecessors are rejected. Tracks and ordering are deliberately stable in v1: modules/lessons append; moving/reordering lessons and unpublishing published lessons are not supported. Questions are replaced on edit and receive new IDs; stale submissions receive 409 and must fetch the current quiz. Completed lessons remain completed after editorial updates; past attempts retain their original feedback and revision.

Drafts are omitted from learner paths. Publishing an earlier draft can introduce a new prerequisite for learners who have not yet completed later lessons. The full graph is validated during publication to prevent cycles. Already completed lessons remain available for review.

## Status codes and operations

- 400: invalid body, incomplete answers, invalid authoring operation/cycle.
- 401: missing/expired/revoked authentication.
- 403: insufficient role or incomplete prerequisites.
- 404: missing resource or unpublished learner lesson.
- 409: stale revision, conflicting retry key, duplicate email.
- 429: authentication rate limit (30 requests/minute/IP across signup/login/refresh).
- 500/503: service or database failure; do not treat this as learner failure.

`/healthz` checks the process; `/readyz` checks the database. Requests are capped at 1 MiB. Errors are JSON `{ "error": "..." }`. Public clients must never receive admin tokens or correct-answer fields.
