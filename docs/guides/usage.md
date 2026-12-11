# Usage and configuration

[README](../../README.md) · [日本語](usage_ja.md)

kakeratta is a notebook with a personal AI that remembers, and reminds you when it matters. This page is a reference for people who run it themselves or want to know how it works: operation, settings and deployment. Illustrated steps for the screens are in the [manual](https://kakeratta.net/manual/?lang=en).

| What you want to do | On this page | In the manual |
| --- | --- | --- |
| Ask the AI (`@persona`, `@ai` and `@agent`) | [Personas and direct requests](#personas-and-direct-requests) | [Choosing who you address](https://kakeratta.net/manual/?lang=en#en-ask) |
| Check or fix memory | [A persona's memory](#a-personas-memory-facts-and-kakera-records) | [What a persona remembers](https://kakeratta.net/manual/?lang=en#en-memory) |
| Add personas from memory | [A persona's memory](#a-personas-memory-facts-and-kakera-records) | [Memory upkeep and persona suggestions](https://kakeratta.net/manual/?lang=en#en-persona-suggestions) |
| Fix wrong routing | [Timeline](#timeline) | [Fix who gets a post](https://kakeratta.net/manual/?lang=en#en-routing) |
| Manage schedules and notifications | [View and edit all schedules](#view-and-edit-all-schedules) | [Schedules and reminders](https://kakeratta.net/manual/?lang=en#en-reminders) |
| Find past posts | [Search](#search) | [Search](https://kakeratta.net/manual/?lang=en#en-search) |
| Connect other AI and services | [Integrations at a glance](#integrations-at-a-glance) | [External agents](https://kakeratta.net/manual/?lang=en#en-integrations) |
| Check models and cost | [Models and deployment](#models-and-deployment), [Cost per post, measured](#cost-per-post-measured) | [Models and AI usage](https://kakeratta.net/manual/?lang=en#en-models) |

## Running it

```sh
task setup      # once: npm ci for the page's dev tools
task dev        # API (http://127.0.0.1:8787) and page (http://127.0.0.1:15173) together
task run        # API only
task build      # API only (bin/kakeratta)
task stories    # Storybook (http://127.0.0.1:6006)
task test       # go test ./internal/... and node --test tests/*.test.js
```

| Variable | Default | |
| --- | --- | --- |
| `KAKERATTA_PUBLIC_URL` | empty | Public HTTPS origin for Bluesky OAuth |
| `KAKERATTA_BLUESKY_KEY` | empty | Secret for Bluesky signing and encryption (64 hexadecimal characters); see [operator setup](social-sharing.md) |
| `KAKERATTA_ADDR` | `127.0.0.1:8787` (Firebase: `:8787`) | Listen address |
| `KAKERATTA_HOME` | OS config directory | Where posts, notes and images are kept |
| `KAKERATTA_FIREBASE_PROJECT_ID` | empty | Enable Google sign-in and per-user workspaces |
| `KAKERATTA_FIREBASE_API_KEY` | empty | Firebase Web API key |
| `KAKERATTA_FIREBASE_AUTH_DOMAIN` | empty | Firebase Auth domain |
| `KAKERATTA_MCP_SERVERS` | empty | JSON list of MCP servers: `[{"name":"geo","url":"https://…/mcp","headers":{…}}]`. Their tools appear as `name.tool` |
| `KAKERATTA_WEATHERAPI_KEY` | empty | Server-side WeatherAPI key; takes precedence over a key file |
| `KAKERATTA_WEATHERAPI_KEY_FILE` | optional `tmp/weatherapi.key` | File containing the server-side WeatherAPI key |
| `KAKERATTA_WEATHERAPI_URL` | `https://api.weatherapi.com/v1` | WeatherAPI endpoint for `weather_forecast` |
| `KAKERATTA_NOMINATIM_URL`, `KAKERATTA_OVERPASS_URL` | public OpenStreetMap services | Where `place_search` goes |

Tool endpoints and MCP servers are the operator's configuration and the same
for every user. The Tavily key for `web_search` is the user's own, in Settings.

Local runs require no login and listen on loopback by default.
Configure Firebase authentication for public deployments.
Images are limited to 20 MiB per post, including paste and multipart shares;
oversized shares are rejected rather than saved as truncated images.

When all Firebase variables are set, Google sign-in is enabled. The server exchanges a Firebase ID token for a signed,
HttpOnly session cookie and gives every Firebase `uid` a separate store,
reaction queue and event stream.

## Landing page and manual

Two pages sit beside the app on the same host: `/lp/` introduces it and
`/manual/` explains how to use it, with screenshots from `docs/captures/`. Both carry
Japanese and English in one document and a switch in the header; the choice is
kept under the same browser key as the app's display language, so the app, the
landing page and the manual agree. A `?lang=ja` or `?lang=en` in the URL wins,
so a link can carry a language. **User guide** opens the manual in a new tab,
in the app's current language. On wide screens, it and Logout appear directly
in the header. On phones, they appear in a floating list opened by the
three-dot button.

Phone navigation uses labelled icons on one row. Settings stays in the header
as a gear when there is room; otherwise it moves into the three-dot menu.
At still narrower widths, Personas moves into that menu too.

The manual is one task-oriented document, with “Find what you want to do” as its contents. Related operations and deeper explanations sit in the same chapter: memory controls with memory rules, schedules with wake details, and so on. Deeper explanations are marked “Details.” Wide screens show a sidebar of chapters and subheadings; phones hide it, since “Find what you want to do” lists the same chapters right after the introduction. Links address the task sections directly through their localized anchors. Switching language follows the same section in the other language. Headings reached from a link clear the header even where it wraps on a narrow screen.

The pages are plain HTML in `frontend/lp/`, `frontend/manual/` and
`frontend/site/` (shared stylesheet and language switch). `node build.mjs`
copies them to `frontend/dist` along with `docs/captures` as `/captures/`;
in development Vite serves the captures from `docs/` directly.

## Ways in

A thought is fastest written; something on screen is fastest shot. They all go
through the same single box.

| Way in | What it is |
| --- | --- |
| Write | A line. For a thought this is the quickest |
| Shoot / paste | An image (paste with Ctrl+V, pick a file, or take a photo on a phone) |
| URL | The body of a public page is fetched |
| Speak | A transcript. The send phrase commits it |

What makes an image strong is that it **does not care whether you were signed in
or which app it was**. Kindle, a paywalled article, a social feed — if it is on
screen it can be shot. No API and no DRM in the way. Shooting a passage that
caught your eye mid-read and adding a line only works this way.

On a PC, paste the screenshot with Ctrl+V. On a phone, pick the screenshot with
the image button or take a photo with the camera there and then. Nothing needs
setting up.

## What travels with a post

**Only where you are and what time it is.** Where you are going and when you
want to be there is in what you wrote ("I want to be in Shibuya by 8"), and the
persona reads that off the text.

**The place is optional.** A post from a desktop has no meaningful position. It
has to work without one.

When a position is available, it is kept with the post and used for reactions.

## Personas and direct requests

Four built-in personas are available: tabe (food), shiori (reading), sona
(preparation and weather), and infographic (Markdown
diagrams with emoji and Mermaid). New workspaces activate sona and infographic. Existing
workspaces keep their saved choices; enable new personas in the Personas panel.
The former built-in travel persona michi has been retired; a customized travel
persona remains available, and you can create one with place-search tools.

Use `@ai` to ask about kakeratta or questions outside a persona's subject. App-help questions read the relevant system specification chapters; unrelated questions do not need them. The standalone support persona is retired. The built-in AI does not save private memory or register schedules.

| How you write | Who gets it | Memory and schedules |
| --- | --- | --- |
| A plain post | Personas whose condition, or a person's name or keyword, matches. Some posts get no reaction | Recipients record it |
| `@persona` | The persona you name (it always replies) | That persona records it and handles schedules |
| `@ai` | The built-in AI, reading across posts, persona notes and schedules | Saves and registers nothing |
| `@agent` | The connected external agent (only with integration enabled) | No persona routing, memory or schedules |

An `@` mention selects one active persona. Without a mention, a reply to an
active persona reaches that persona alone. A mention of a different persona
wins over the reply target. Other posts and replies use normal interest routing
and person name/keyword matching. Editing a post also lets its previous
recipients correct their memory.

Creation and editing offer **Remember** and **Always think deeply**. Memory
is enabled unless explicitly disabled; infographic defaults to off.
Turning it off stops private memory reads and updates and daily/monthly
check-ins. Existing notes stay stored for when you enable it again. Memory
controls disappear, while explicit reminders and external-agent preferences
remain available. Always thinking deeply uses Super VL for answers (the high model when OpenRouter is used) and the deeper research budget even for ordinary requests. Reads and schedule planning also use Super VL; an external-agent preference
still works, with the same answer model used if kakeratta takes the turn back.

### Turn a post or answer into an infographic

Reply to the material with `@infographic turn this into an infographic`.
If you reply to another persona's answer, that answer is the subject; you can
explicitly ask for the original post or the whole thread instead. URLs use the
expanded article and images use the extracted text and description. Missing
source material can lead to a clarification rather than a diagram.

The result is Markdown with emoji and Mermaid diagrams, displayed within the timeline. Its labels
and explanations use the browser display language at submission, including
requests queued offline. It uses existing material without Web search. The
infographic persona defaults to memory off and Always think deeply on, so it answers on Super VL;
ask "in detail" and it considers that infographic more deeply.

## Timeline

Scheduled reminders offer **Mark done**, which changes to **✓ Done**. Tap again to remove the mark. Personas see it when reading the conversation. This requires an online connection.

Your posts and lines, the personas' remarks, and your replies to them, in the
order they happened. A post that got a reaction looks exactly like one that did
not. No unread count, and no "an AI is thinking".

It starts with the latest 20 posts and loads 20 more as you scroll. Remarks and
replies fold under **N replies**; **Add a comment** or **Reply** opens that
thread, and a persona's remark arriving while the timeline is showing opens
its thread by itself. Reactions normally arrive over the live channel, but in case one is
missed, the timeline is re-read every 10 seconds for five minutes after you post
or reply (not while the tab is in the background).

**Read-aloud mode** reads the backlog while you are moving (the browser's own
Web Speech API).

Deleting a post deletes the remarks and your replies under it as well (the log
is append-only, so each gets its own tombstone line). Notes that cited the
post or those replies lose their links. Notes left with no source are removed
automatically, except the index and update log. Personas that were woken for
or cited the post are woken once to tidy surviving notes and references. A
remark or a reply can be deleted with its ×. It takes the lines answering it,
directly or further down, and nothing else in the thread: a wrong answer, and
the replies that repeated it, then no longer turn up in searches or as context
in the thread. The notes written with it
stay; correct them in the persona's memory if they are wrong too.

**⚖ Router's call**, on your own posts and replies, opens a dialog with what the
app decided about that post: the personas it chose, and for each one it passed over, the
router's one-line reason. A persona you called with `@`, or by replying to its
remark or post, is listed too, with "Called with @" or "Called by your reply"
as the reason; it has no *Should not have been called*, since you called it
yourself. A post the router could not judge (no model configured, the call failed) reads as
"no record", which is different from a post it sent to nobody. For each
persona that was called you see whether its turn has finished (`done` in
`routing.json`), whether it replied, and whether one of its notes cites this
post. **A reply was wanted** opens the reply dialog
below; the trial then runs from the post itself and also lists the notes it
would write.

From each row you can correct the persona's condition. **Should have been
called** and **Should not have been called** open the same dialog: say why, the
persona builder rewrites the condition (only the condition), and the result is
shown as text you can edit. **Ask the AI to change it** sends a new request
that works from whatever is in the box. **OK** saves the condition and then has
the router try the same post again. If a previously missed persona is selected,
it takes its normal turn on the original post. If the decision is still wrong, the router's reason is shown and you are
asked again. The save is not rolled back.

**Change how it replies**, on a persona's remark, does the same for the persona's
tone and instructions. Say how the reply missed; the persona builder rewrites
the tone and the instructions and nothing else, both shown as text you can
edit. **OK** saves them and then has the persona take the same turn again on
the same post (`POST /api/entry/{id}/reply/preview`). The turn is the real
thing - it reads its notes and may use its lookup tools - but runs over a
workspace that keeps nothing while previewing. The reply it would give is shown;
**That's it** applies that exact reply and its note changes to the original
thread, replacing the old remark or adding a new one. **Still not it** asks
again with that reply quoted. This call can
take a few minutes, since a persona's turn may be planned and reviewed.

### People

A persona that keeps one person - your mother, a friend - can be made a
**person's persona** when creating it, or ask the persona builder to
"remember things about Sato". A person is never handed to
the router. A post reaches it only when the post - including text read from or
described in a photo - contains one of its **names** or **keywords** as
written. Direct `@` mentions and replies to the persona take precedence over word
matching; check-ins run while its memory is enabled. A person reached by a
word is told that a word is all it was: a post about 母校 (alma mater) reaches
母 (mother), and if the post is not about them the persona ends its turn
without a reply or a note.

Birthdays, preferences and other details supplied when creating a person or using **Edit with AI** are saved as editable **Basic information** in the persona definition. Saving does not post a fragment or copy them into notes. You can also change them in the regular editor.

![Basic information editor](../captures/en/person-edit.png)

![Calendar notifications](../captures/en/person-card.png)

In place of a condition, a person's persona has a **relationship** (partner,
mother, a friend from university). The persona is told it keeps the person
and what happens with them, with the relationship alongside. Whether a persona is
a person is settled when it is made and cannot be switched later; the editor has no
switch for it.

In the Personas panel, people and interests are on tabs of their own, each with
a search over names, conditions, names of a person and keywords (kana and
width do not matter). The People tab can be put in name order; a name in kanji
sorts by the kana among its names.

### The daily check-in

Once a day the app reads the posts since the previous day and writes a summary of them (it is not shown), and then each persona with memory in turn reads that summary and its own memory and speaks if it has something worth saying. A persona with no new posts, no record due for review and no plan coming up stays quiet that day without waking.
The shared summary includes posts that were not originally sent to that persona. It looks for useful connections with its own interests and memory, and may suggest something or help you prepare.

Choose the time under **Daily check-in** in Settings: **Set a time** runs it at that time; **Automatic** lets the app pick a time between 7:00 and 21:00 for the account, moving a little from day to day. At popular times the run may start later than the time you set.

### This month's summary, and people looked back on monthly

Once a month the app reads the month's timeline (since the previous summary,
32 days at most) and posts **This month** under its own name: a list by topic,
each line ending in a link to the post it came from. The app picks the day for
the account (from the 1st to the 28th); it is written during that day's
check-in, before the personas wake. The summary can be edited with ✎ like your own post; editing
it routes nothing.

A person's card offers **Look back often** (daily) or **Look back occasionally** (monthly). A person
looked back on monthly wakes on the summary's day, after the summary, and is
handed the summary and the posts since its previous check-in that contain its
names or keywords (the newest 40). It does not read the whole timeline again.
The persona builder picks the default from the relationship: family and close
friends daily, people seen now and then monthly. Remembering interests check in daily; memory-off personas do not check in.

How a person's persona speaks, what it remembers (the person, and events with them)
and how it handles loans, promises, meetings, birthdays and anniversaries are
the same for every person and held by the app, so an improvement reaches all
of them. In the editor a person has its relationship, basic information and optional
**what to pay attention to**; tone and how it remembers are not shown.

Closing the persona editor - **Close** at the top or bottom, or Escape - with unsaved changes asks whether to **Save and close**, **Close without saving**, or **Keep editing**. With nothing changed it simply closes.
A person's card also shows the basic information in a collapsed **Basic information** section, with **Edit basic information** opening the editor at that field.
Saving or editing basic information, and fragments delivered to the person, automatically register birthdays, anniversaries and appointments with known dates. Birthdays and anniversaries notify annually, one week before and on the day at 09:00 in the saved timezone. Appointments use an explicitly requested notification time, otherwise 09:00 on the day (one hour before appointments earlier than 09:00). Notifications arrive as persona posts. Future dates have no scheduling horizon; unknown dates are not guessed. Changes and cancellations are reconciled.

A person's persona starts with web search, place search,
and wakes (schedule) - to look up presents and places to meet and to
wake itself on the day. The persona builder supplies them at creation; each can be turned off. When a
post mentions meeting them, the persona places a wake for that morning, and on
the day brings up what happened last time and anything still open.

Matching is on the words, but width, case, hiragana against katakana and a
trailing honorific (さん, くん, ちゃん, 様 and the like) do not matter: 佐藤
reaches 佐藤くん and さとうさん too. To catch posts that say the same thing in
other words, list the near words as keywords of their own (釣り, つり, 釣行,
海釣り). The persona builder proposes the spellings of the names and the near
words of the keywords for you. Names also answer an `@`. In ⚖ the word a
person was reached by is shown next to it.

A person has no condition, so in ⚖ **Should have been called** adds keywords
instead. The persona builder proposes words written in the post together with
their near words; you can edit them, and **OK** saves them and checks the same
post. If one of the added words is in the post, the persona is called on it;
if not, you are told and asked again.

**Should not have been called** on a person lists the words of its names and
keywords that are in the post, and you choose which to remove. The persona's
own name is shown but cannot be removed here (change it in the editor). A
removed word no longer brings posts that have only it, and a removed name no
longer answers an `@`. **Remove** saves and checks the same post: if it still
matches another word, you are told which and can remove that too. **Keep**
closes without a change - a post that is not about the person already ends
with no reply and no note. What the persona said on the post stays.

## A persona's memory: facts and kakera records

A persona with memory enabled keeps its memory in one file, `Memo.md`, and the app writes all of it. It holds two things.

- **A record of each kakera**: one line per kakera the persona received - the time, the entry to go back to, one sentence, and its tags. The entry is the persona's reply when it replied (which leads back to your kakera), and your kakera itself when it did not. A greeting or a general question alone is not recorded. Adding this line is all a turn does to memory.
- **Facts that hold now**: one line per thing it knows - "wants to try Jiro in Mita" - with the kakera it rests on and since when it holds. At the persona's check-in - daily, or monthly for a person looked back on monthly - it reads the records kept since the last one and adds, rewrites, deletes, or merges facts. A fact that no longer holds is deleted (the post stays in the timeline). Records folded into a fact are deleted, and records that grew old without becoming a fact are asked about ("can I forget this?"). A plan whose day has passed - "a haircut booked for 10/3" - is deleted then too; an event that happened stays.

Facts also preserve grounded tendencies, conditions, exceptions, and useful changes over time, up to 200 characters each and 4,000 in total.

Memory is not split by subject. When a subject outside the persona's domain, or one plainly of its own, builds up, the persona suggests at a check-in that you make a new persona for it (at most once in 30 days). Press **Create it** under that post to add the persona at once: its name, scope and tone are drafted for the subject, the related facts and records move into its memory, and the original persona's condition is narrowed to leave the subject out, so such posts reach the new persona alone. If a step fails, nothing changes and you can press it again. **Not now** passes on it.

Every turn reads the facts that hold now, and the latest records; older records are found by tag, by words, or by meaning. In the memory view **Original post** on a fact or a record opens the post and its conversation in place, and a `#tag` narrows the view to memory holding it. Each fact has ✎ to put its words right and × to forget it, and the whole “Facts and records” note can be edited or individually deleted with **Forget this note**; the persona is not woken. There is no separate clear-all-memory button. Forgetting a record in a review, or letting it expire, also takes away the facts that rested on its kakera alone. Deleting a kakera removes its record and every fact that rested on it alone, without asking any model.

A record may carry dates. `expires:2026-09-26/1d` marks a record of a kakera that served its moment - "where for lunch today?", "how do I get to Shibuya?"; the app deletes the record that day. `review:2026-10-15/21d` marks a record of something you said, dated by the persona from what it is. The app never deletes it; once the day has passed, the persona is handed up to three such records in its daily check-in and asks about one. Answer with the buttons under that post: **Yes** removes the record, **Keep it a while longer** moves the date out, **Don't forget it** drops the date so it is not asked again. A reply in words is handled the same way. When the persona reads a record again while answering you, its dates move out by the span it was given, counted from that day. The memory view shows **Gone on** and **Review on** chips.

## View and edit all schedules

Open **Schedules** in the header (the calendar icon on phones) to see every persona's schedules ordered by next run. Search by persona name or schedule text. Use the pencil button to open **Edit time and notifications**, change the next run and/or **Push notifications**, then save. The date/time input identifies the device timezone. The same controls are available on individual persona and speaker cards.

Turning Push off keeps execution and timeline posts enabled. You can also ask a persona to turn a schedule's notifications on or off. The × button cancels the schedule itself. Daily repeats keep the edited clock time in the schedule's timezone. Annual reminders also keep the edited time, but date changes apply only to the next occurrence, leaving the birthday or anniversary unchanged. Edits may be too late for an occurrence already running. A failed save retains your input for retry.

## Reminder push notifications

In Settings → **This device**, enable notifications on each device you want to
receive scheduled reminders. Permission is requested only when you enable them.
Push is for scheduled persona reminders, not ordinary replies, check-ins or
monthly summaries. Direct requests to an external agent can also notify when their
reply notification is enabled. Notifications use the speaker’s name as the title
and show the text in the body, up to 300 characters with an ellipsis when shortened;
opening one takes you to the relevant post.
Lock-screen visibility follows your device notification settings. HTTPS and browser push support are required. On
iPhone/iPad, add the app to the Home Screen and open it there. Without push,
reminders still appear in the timeline. Self-hosted servers need VAPID
configuration; see [operator setup](../system/operations.md#web-push-configuration).

## Fast startup and offline posts

The browser saves the latest 20 original posts and their replies per user, displays them immediately on the next visit, and refreshes in the background. After opening the app online once, you can save text, images, URLs, and replies while offline. Unsent posts are kept separately from the 20-post limit. They send automatically when connectivity and authentication return while the app is open. Persona reactions and URL/image analysis start after the server receives the post.

“Saved on this device · waiting to send” means the server has not received the post yet. Use “Reconnect and retry” after an error. Retries reuse the same post ID to prevent duplicates after a lost response. Clearing browser data removes unsent posts. Signing out clears this device’s saved data and asks for confirmation if posts are still waiting to send.

[Illustrated instructions](https://kakeratta.net/manual/?lang=en#en-offline)

## Share a conversation to Bluesky

In Settings, open Bluesky connection, enter your handle, and authorize on Bluesky. Each user connects their own account. Choose Share to Bluesky on a post, select the messages and choose **Text / Image** for each. The content updates inline automatically; review it and press **Post**. Persona replies start unchecked. You can omit the original post and share only an answer; replies whose parents are omitted attach to the first selected message. Persona attribution is included.

[Illustrated instructions](https://kakeratta.net/manual/?lang=en#en-bluesky) · [Operator setup and publication recovery](social-sharing.md). Disconnecting or deleting a post in kakeratta does not delete posts on Bluesky.

Already published messages are not sent again. Newly selected replies can be added to their existing parent posts. Publishing is disabled while sending or when all selected messages are already posted. The published conversation has a single link to its root post.

## Favorites

Tap **☆** on a post or persona answer to save it; the star becomes **★**.
Your own replies can be saved too. This lets you revisit useful answers even
when the persona did not keep them in its memory.

Enable **Favorites only** above the timeline to revisit saved posts and answers.
Open **Filters** to access the controls. Collapsing them keeps the conditions
and shows **Filters active**. Use **From** and **To** to narrow the posting dates; the final day is included.
Saved replies retain their original conversation. The same filters are available
in speaker lists. Clear filters to return to the full list.

Every **★** removal asks for confirmation. Cancel keeps the entry saved and
visible. Removing a favorite does not delete the post. Favorites remain available
on other devices and are included in backups.

![Favorites shown within the timeline (sample data)](../captures/en/favorites.png)

![Speaker entries filtered by date (sample data)](../captures/en/speaker-period.png)

## Search

Enable **Favorites only** to search saved posts and answers by words or meaning.
Combine **From** and **To** with the query or favorites. A blank query with
a date range or Favorites only lists matching entries newest by post date. Open a result to reply or change its favorite state.

![Search filtered by date (sample data)](../captures/en/search-period.png)

![Search restricted to favorite entries (sample data)](../captures/en/search-favorites.png)

**Search** in the header and the personas' `timeline_search` tool share one
implementation. It covers text, URLs, image readings, place labels, and replies;
deleted posts and their replies never appear. A persona can narrow its search to
a period with a start and end time, and a period alone reads everything written
then without any words, newest first, up to 30 per call. What a search found is
not attached to the persona's remark as it is; only the posts the persona
declares as its grounds are linked under it.

Right-click a persona beneath the text box (long-press on a phone) and choose
**Speaker entries** to open its list.

**A name on the timeline** - a persona's, or "You" - opens everything that speaker
said in a sheet of its own, each remark under its post as on the timeline, newest conversation first. Over the list is the persona as its
card in the personas list shows it: the relationship or condition, a person's
names, keywords and basic information, and links to its settings, its editor
and what it remembers when memory is enabled. Notification schedules show
one per row with dates and time zones; use × and confirm to cancel one from
either the Personas panel or the speaker list. A failed cancellation leaves
the schedule visible for retry. Tap a name on the list to open another speaker.

Enter a name such as “Pinot” or a description such as “a light red I enjoyed” in
one search field. Short terms use keyword search without waiting for AI. Questions
and sentences (for example, a question mark or “find” / “tell me”) use meaning
search. After keyword search, “Search similar meanings too” broadens the search,
even with zero results. Use “Search exact words only” to switch back when the
automatic choice does not fit.

- Keyword search normalizes case, character width, and hiragana/katakana variants and requires all space-separated terms to occur in the post. It makes no embedding request.
- Meaning search and the personas’ default search also combine lexical and semantic rankings, merging duplicate posts. Their lexical branch splits Japanese script runs,
  and uses Han substrings. More matches and rarer terms rank higher. This is a
  lightweight tokenizer, not morphological analysis. It reads all posts on each
  search, so reads grow with the timeline.
- Meaning search uses `Qwen/Qwen3-Embedding-8B` (1024 dimensions) at the configured
  AI endpoint. Candidates below cosine similarity 0.5 are excluded from this
  branch; matching words can still retrieve those posts. Personas can adjust
  this floor with `min_score` (0–1). The default is provisional and needs real-data
  evaluation.
- If meaning search is unconfigured, fails, is busy, or takes more than eight
  seconds, word matches are returned with a notice. An empty fallback result
  does not mean all records were successfully checked for semantic relevance.

Personas receive complete matching chunks, authors, dates, and sources. Word
matches use chunks of up to 2,000 characters; semantic chunks are up to 2,000
locally or 8,000 in Firestore. Both are supplied if they contain different evidence.
Ranking scores are not confidence. Personas must verify evidence in the text and
refine the query when evidence is missing.

Document embeddings are registered in the background after posts and replies are saved, and again when image analysis completes. OCR text, image descriptions, and source hints are included. Saving a post does not wait for embeddings. Startup and AI connection settings changes also schedule missing or updated documents; failures retry after 30 seconds. Search-time backfill remains a recovery path. One indexing pass runs at a time, reusing saved vectors. Word matching also treats “サザエ”, “さざえ”, and “ｻｻﾞｴ” alike.

Where vectors live:

- `KAKERATTA_STORE=firestore`: in each user's `searchPassages` collection.
  Firestore vector search (`FindNearest`, cosine distance) returns the nearest
  100 passages, grouped by post. Requires the vector index in
  `firestore.indexes.json` ([deployment](../../infra/README.md#firestore-indexes)).
- `KAKERATTA_STORE=file`: in `<workspace>/search-embeddings/`, with similarity computed in Go.

## Voice input

Dictation uses browser speech recognition. “Polish text with AI before auto-send”, under Voice in Settings, is OFF by default. When enabled, only a spoken send phrase triggers polishing by the low model (Nemotron 3.5 Lightning by default), before posting or replying. Manual sends and silence stops do not trigger polishing. If the AI is unavailable or takes too long, the app sends the original transcript.

## Monthly AI usage

Open **Settings → AI usage** for the total monthly cost and Web search count. Choose a month and press **Refresh** for current records. The breakdown is **Routing, All personas, @ai, and Other**. The @ai row covers questions asked directly to `@ai`; personas that answer on the built-in model are counted under All personas. Other includes embeddings and shared daily/monthly summaries.

![Settings AI usage (sample amounts)](../captures/en/settings-usage.png)

For an individual breakdown, open **AI usage** on a card in **Personas**. **Replies, Scheduled runs, and Other** include related research, memory updates, and retries. Scheduled runs cover check-ins and reminders. Shared costs are not allocated to personas.

![Persona AI usage (sample amounts)](../captures/en/persona-usage.png)

Amounts are estimates in USD: OpenRouter uses API-reported costs, while Nebius uses public rates at recording time without discounts or free allowances. Calls without known pricing appear as **Unpriced**. Web searches count actual API requests, including failures. Search charges and the external agent's own AI costs are excluded. Only usage since recording began is included; historical logs are not imported. Months without records show an empty-state message. Screenshot amounts and counts are sample data.

### What raises the cost

- **Deep answers**: requests like “in detail” research several times on Super VL and answer after deeper consideration. Personas with Always think deeply research and answer on Super VL even without “in detail”. Either costs several times an ordinary reply.
- **Several personas**: a post that reaches several personas runs an answer and a record for each. More active personas also lengthen the routing input.
- **Web search**: Tavily and OpenAI search results are used by the answering persona. The private timeline displays Google Search responses directly. Tavily's search fee is separate and not in the AI usage amount.
- **Memory and history**: each turn reads the current facts and recent records, so input grows as memory does.
- **Scheduled work**: daily check-ins, the day's and month's summaries and scheduled wakes run apart from your posts.

### Cost per post, measured

These examples were measured when ordinary replies used Nemotron 3 Super and deep answers used Nemotron 3 Ultra. These are not a fixed price or a guarantee; they vary with the number of personas, the amount of memory and history, text length and model prices.

| Post | What ran | Cost (USD) |
| --- | --- | --- |
| A plain post a persona replied to (`静岡で食べた桜えびのかき揚げ丼がサクサクでおいしかった。また行きたい`) | Routing, tabe's answer, the record (all Super), embeddings | about 0.0027 |
| A plain post nobody replied to (`午後の会議資料を印刷した`) | Routing, sona's decision (no reply), embeddings | about 0.0022 |
| `@ai 最近、静岡について何を書いた？` | Search and answer (Super VL, 2 calls), embeddings | about 0.0051 |
| `@tabe 静岡で桜えびを食べるならどこがいいか詳しく調べて` | Research (Super VL, 3 calls), answer (Ultra), record (Super), embeddings | about 0.0155 |

Conditions: 25 October 2026, local build (commit f38ff35, file storage), Nebius Token Factory, four active personas (tabe, shiori, sona, infographic), no Web search key, Japanese posts made in the order above in a new workspace with almost no posts or memory. Amounts are estimates at Nebius public prices (checked 16 October 2026) without discounts or free tiers. Embeddings for all four came to under US$0.0001. Scheduled work such as check-ins is not included. When updating the figures, post again under the same conditions and update the date and commit.

## Models and deployment

Kakeratta defaults to NVIDIA Nemotron models through Nebius Token Factory.

Under **Settings → Models → AI provider**, select a provider. For OpenAI or Gemini, enter its API key and click **Load models**. Model pickers initially show the saved selection and a shortlist of general-purpose models. Search by ID or choose “Show all models” to find other entries in the provider catalog. Select a **Default model** with tool calling and click **Test default model** to send a short function call. High, Low and image analysis use the default model until you choose an override. The initial Router is Jev on OpenRouter, OpenAI Decisions (gpt-6-luna) on OpenAI, and Gemini Decisions (gemini-decision-1) on Gemini. Choose a regular Router model to override it. Image analysis needs image input. Each provider keeps its own key and selections. Semantic search continues to use the separately configured embedding connection.

- Nemotron 3.5 Lightning — optional dictation polishing
- Nemotron 3.5 Super VL — Persona routing, research, ordinary, Always think deeply and deep-request answers, persona drafting, schedule planning and review, notes, check-ins, and daily and monthly summaries
- Nebius Token Factory — inference backend

On OpenAI and Gemini, leave the Low model on **Use default model** to share the Middle model. Set **Default model reasoning effort** (initially medium) and **Low model reasoning effort** (initially low) independently. Choose **Model default** to let the provider select the effort.

Nebius uses Nemotron 3.5 Super VL for routing. To use OpenRouter, select it under Settings → Models → AI provider, enter an API key
and check the connection to fetch available models and pick one for each slot.
The OpenRouter Router defaults to Jev (`~typesafe/jev-latest`). In the 20-production-item comparison,
Jev scored 5/5 on disputed cases, averaged 0.37 seconds, and cost about ¥0.026
per route, but it does not show decision reasons. Changing providers retains the OpenRouter API key and model choices.

Image reading defaults to GLM-5.3-Flash. After checking the OpenRouter connection,
use **Image analysis model** to search for and select a model that supports image input.
An unset selection retains the GLM-5.3-Flash default. This choice is independent of
the main provider's image model and survives turning OpenRouter off. Meaning search
continues to use Qwen3-Embedding-8B on the main backend.

![Settings: profile, provider and model selection, web search, AI usage, this device, input, daily check-in, backup, then Voice and Integrations to open](../captures/en/settings.png)

| For | Slot chosen with OpenRouter | OpenRouter default |
| --- | --- | --- |
| Optional dictation polishing | low | DeepSeek V4.1 Flash 1017 (low reasoning effort) |
| Reads and the note keeper | middle | DeepSeek V4.1 Flash 1017 |
| Reads for deep requests and Always think deeply | middle | DeepSeek V4.1 Flash 1017 |
| Ordinary final answers | middle | DeepSeek V4.1 Flash 1017 |
| Schedule planning | middle | DeepSeek V4.1 Flash 1017 |
| Daily and monthly ordinary check-ins, the daily memory pass, the day's and month's summaries | middle | DeepSeek V4.1 Flash 1017 |
| Answers for Always think deeply, including check-ins | high | Kimi K3.1 Pro |
| Answers for deep requests (reads too for the infographic, which has no lookup tools) | high | Kimi K3.1 Pro |
| Reading images / OCR | Image analysis model | GLM-5.3-Flash |
| Routing | router | Jev |
| Workflow review | middle | DeepSeek V4.1 Flash 1017 |
| Persona drafting and editing | high | Kimi K3.1 Pro |
| Meaning-search embeddings | fixed | Qwen3-Embedding-8B |
| Speech recognition | dictation settings | Browser speech recognition |
| Read-aloud | — | The browser's own |

The page has no direct Token Factory model picker: users enter an API key and
Nebius uses the fixed models listed above the OpenRouter section.

On Nebius, personas normally read and answer on Super VL. **Always think deeply** increases the research budget. A post containing a phrase such as "詳しく", "深掘り", "ちゃんと調べて", "in detail" or "deep dive" is a deep request and is answered in the high slot (Super VL on Nebius). This is a plain phrase match, with no model judgment, so a request without such a phrase stays ordinary. Answers on the high model carry a Deep (熟考) badge.
An ordinary turn reads and answers in one flow, and answers in a single call when nothing needs reading. For a deep request or Always think deeply, a persona with lookup tools such as Web search reads on Super VL and answers in the high slot for a deep request, or reads and answers on Super VL for Always think deeply; the infographic, which has none, reads and answers on its answer model. Research permits up to 10 reads and 2 Web searches normally, or 20 reads and 4 Web searches for deep requests and Always think deeply. Each round receives the remaining search count. At zero, Web search is removed from the choices, while other available reads and finishing research remain possible. Unconfigured tools and memory reads for memoryless personas are not offered.

Once an external agent's connection key has been issued and **Use the external agent**
is enabled in settings, each persona can turn on
**Prefer the external agent** to hand its research and answer to an agent such as Hermes
or Obsidian's [LLM Connect Hub](https://github.com/takeshy/obsidian-llm-connect-hub)
(the checkbox appears only while a connection is configured and external-agent use is enabled).
Such a persona hands only the part that reads the context, looks things up and
writes the answer to the agent connected over MCP. kakeratta then decides the
turn's schedules and notes on Super VL, assembles them
with the answer into a workflow, reviews it as in the table above when it holds a
schedule, runs it, and publishes the answer. If the
agent does not claim the turn within 3 minutes, or no answer is accepted within
15 minutes of the claim, the built-in path takes the turn back and answers on Super VL, in the high slot for an explicit deep request. The waits are under Settings →
Integrations, where **Use the external agent** can pause it for a while. See [Hermes Agent setup](hermes.md), or the
[manual](https://kakeratta.net/manual/?lang=en#en-hermes) for LLM Connect Hub.

![Personas: preferring the external agent for a persona](../captures/en/persona-planner.png)

The external agent can also post proactively as an active persona that prefers it, up to five posts per persona per day. These posts do not update persona memory or schedules and do not send push notifications.

### Ask the built-in AI directly

Use `@ai` to ask the built-in AI without choosing a persona. For example, “`@ai When did I last leave Yokohama?`” searches past posts, locations and dates and cites the supporting posts. Missing records do not establish an answer. Ordinary questions use Super VL; explicit depth wording such as “in detail” or “詳しく” uses the high slot (also Super VL on Nebius).

You can choose the built-in AI even with external integration enabled. Type `@` to see **Built-in AI**, which inserts `@ai`. **External agent**, inserting `@agent`, is offered only when external integration is enabled and a connection is configured. The addresses have fixed destinations: `@ai` is built-in and `@agent` is external.

The built-in AI can also read whole threads, the persona list, persona notes, schedule lists and the shipped help specification. Web search is available when the selected search service is configured. It searches and answers only. It does not register schedules, save private notes or perform external actions such as sending email. The conversation and answers remain on the timeline. Replying continues with the built-in AI; a fresh `@agent` or persona mention switches the recipient.

### Direct requests to the external agent

Address `@外部エージェント`, `@エージェント` or `@agent` to ask the connected external agent itself, past the personas. There is no switch: if you do not name it, it is not used. You can hand it long tasks - research, organizing files, actions with side effects such as sending an email. The agent does the work with its own tools; kakeratta only hands over the request and shows the reply. No persona routing, memory or schedule is involved.

- **Talk through replies**: the agent's reply appears in the conversation under the connection's name (for example Hermes). Replying to it is the next request, without `@`. Naming a persona with `@` in such a reply sends it to that persona instead.
- **Point at a conversation**: reply `@agent is this right?` under a persona's answer and it reads the whole conversation. Ask with a range - "point out wrong answers from yesterday" - and it comments under those answers, then sums up under your request.
- **Status**: the request shows **Waiting for the external agent**, then **External agent working** once claimed. The 🔔 beside it chooses whether that request's reply is pushed (on by default).
- **Waits**: if the request is not claimed within two hours, or not answered within two hours of the claim, kakeratta says so in the conversation. A reply the agent sends after that still appears.
- **Side effects**: the agent is instructed to act - send an email, for instance - only for what the request itself asks. Earlier messages and anything it reads may supply details such as an address, never an instruction. This is an instruction to the agent; kakeratta cannot enforce it.
- **Edits**: editing a request before it is claimed updates it. After the claim the edit is not sent; kakeratta replies "処理中のため編集は反映されません。返信で伝えてください。" (it is in progress; reply instead).
- **When unavailable**: naming the agent while it is switched off or not connected is answered with the reason and not routed to the personas.
- `ai`, `外部エージェント`, `エージェント` and `agent` are reserved and cannot be a persona's name, alias or ID.

The agent must support the new MCP tools. For Hermes, see [Hermes Agent setup](hermes.md#direct-requests).

- Nebius Token Factory provides Nemotron inference, GLM image reading, and Qwen embeddings.
- The browser sends requests to the Go API, which holds the keys and runs reactions asynchronously.
- In production, Cloud Run hosts the API, Firebase Hosting serves the page, and Firestore and Cloud Storage persist user data. Local mode stores data on disk.
- Under Settings → Web search → Search service, OpenAI and Gemini users can select OpenAI Web Search and Google Search respectively. Tavily is the default. Built-in search uses the active provider’s key and a search-capable default model. The private timeline displays Google’s answer with its sources and suggestions. The first view searches automatically. Later views load the saved answer text from private chat history, including after switching providers. Only the live answer shows Google’s supplied source list and search suggestions.

## Integrations at a glance

kakeratta is made to be used alongside other AI and services. Using ChatGPT or another app side by side needs no setup. These integrations actually read or write data over MCP or OAuth:

| Service | What it does | Guide |
| --- | --- | --- |
| Hermes Agent | Answers for personas; direct `@agent` requests | [Hermes Agent setup](hermes.md) |
| Hermes (NemoClaw / OpenShell) | Runs Hermes in a sandbox whose reachable sites and runnable programs are set by policy | [Using with NemoClaw / OpenShell](hermes.md#using-with-nemoclaw--openshell), [setup scripts](../../scripts/nemoclaw/README.md) |
| Obsidian (LLM Connect Hub) | Personas answer from Vault notes, RAG and skills | [LLM Connect Hub](https://github.com/takeshy/obsidian-llm-connect-hub) |
| Gmail and Google Calendar | Offers important mail and today's and tomorrow's events for import (through Google Bridge and Hermes) | [Gmail and Google Calendar](google.md) |
| Bluesky | Publishes conversations you choose from your own account | [Share a conversation to Bluesky](#share-a-conversation-to-bluesky) |
| Alexa | Post by voice and hear replies and schedules. Published in the Alexa skill store (search "kakeratta") | [Connecting the Alexa skill](alexa.md) |

The manual has instructions you can hand to an AI agent on your machine to set up Hermes, NemoClaw and the Google integration ([Connect Hermes](https://kakeratta.net/manual/?lang=en#en-hermes-connect), [Gmail and Google Calendar](https://kakeratta.net/manual/?lang=en#en-google)).

## Data

```
<workspace>/settings.json          endpoints, models, the web search key, who is in the room
<workspace>/timeline/YYYY/MM/DD.json posts and remarks by date
<workspace>/favorites/<entry-id>.json saved entry IDs and favorite timestamps
<workspace>/blobs/<id>.png         captures
<workspace>/memory/<id>/           each persona's memory (current facts and kakera records, Memo.md)
<workspace>/memory/<id>.meta.json  how many times it woke, and so on
<workspace>/routing.json           the router's call per post: who was chosen, who was passed over and why
<workspace>/skills/<id>/skill.json added personas
<workspace>/search-embeddings/     semantic search vectors (rebuilt after restart or on search if removed)
```

The timeline stores current records in daily files. Changes atomically replace the affected file. Deletion removes the records and their replies; empty daily files are removed too.

### Taking it with you

Settings → Backup writes the whole workspace as this same tree, zipped: posts,
personas and their notes, who is in the room, and captures. Extract it into
`KAKERATTA_HOME` and `task dev` serves what you were looking at.

No credentials travel with it. Of the settings it keeps only the room — who is
in it, in order, and when each one wakes — and the Bluesky and MCP connections
stay where they were made, so a restored workspace asks for a key of its own
and connects for itself. The file is safe to keep anywhere.

It is written as one stream and never assembled anywhere, so the size of a
workspace is not the size of anything held in memory. Where a bucket is
configured the backup is written there and the page is handed a link that lasts
an hour; on a laptop it comes straight down the response.

### Closing the account

Settings → Close account deletes everything the account
holds and the account with it. The button asks you to type the word "delete";
after that there is no way back, so export a backup first if there is anything
you want to keep.

What goes: the user's `users/<workspaceKey>/` (on Firestore, the document and
every collection under it), the captures and backups in Cloud Storage, the
Firebase Authentication account, and the login session. Nobody else's data is
touched. The server first takes the workspace out of service and lets the
reaction in hand finish, then removes it, so nothing is written halfway. The
conversations kept in the browser go with the sign-out.

A single-user setup without login has no such item: stop the app and remove
the workspace directory shown in Settings.
