<p align="center"><img src="web/static/icon.svg" width="72" alt="Earshot logo"></p>
<h1 align="center">Earshot: Nomi AI alternative in Go</h1>
<p align="center">One self-hosted AI host for a whole club, class or team. Each member decides what it may remember, and who may hear it.<br>Full source code: public site, user panel, team roles, billing, support desk and admin.</p>

![A room: the host answers with something a member shared with this room, and another member is asked how far a new memory may carry](docs/screenshots/room.jpg)

## What it does

Nomi is known for AI companions with a long memory, group chats and a map of what they know. Earshot takes the part that groups need: rooms where several people talk, one friendly host, and memory by consent.

What you keep for yourself is **not in the request** that goes to the language model for a room. The server decides that before anything is sent. It does not depend on a model that keeps a secret.

- **Rooms**: open rooms, private rooms, and a corner for each person where only that person and the host talk
- **Memory by consent**: the host remembers a thing about you after your yes. You choose who may hear it: only me, this room, or everyone here
- **Map of memories**: people, topics and places with the lines between them. Open a memory to see the message it came from and the answers that used it
- **Correct, narrow, erase**: a change counts at once, also while an answer is being written. Answers that repeated an erased memory disappear with it, and so do the stored requests
- **Named by somebody else?** Members see shared memories that name them and can ask for their name to be taken out. The memory rests until then
- **When the host speaks**: when it is called by name, or by the rule of the room: open questions, at most so often, not in quiet hours, or never
- **Rounds**: question of the week, two truths and a tale, a quiz from your own questions, and votes for the next book or film
- **Introductions**: two members share an interest. Both are asked, and neither learns who the other is before both said yes
- **What I missed**: who wrote, which questions came up, where you were named. A written summary is optional
- **Care**: report, hide, mute and remove, each with a reason that the person concerned can read, and a record of decisions
- **The host**: one sheet with numbered versions, and the exact text of every request for the people in the room
- **In and out**: your own memories and messages as JSON, an export of the group for managers, and a REST API for open rooms

| Rooms | What it knows about you |
| --- | --- |
| ![Rooms with new messages, open rounds and three rings for the reach of memories](docs/screenshots/desk.jpg) | ![A suggested memory that waits for a yes, and the list of memories](docs/screenshots/memories.jpg) |

| The map | One memory: correct, narrow, erase |
| --- | --- |
| ![People, topics and places around you](docs/screenshots/map.jpg) | ![The text of a memory, who may hear it, and the message it came from](docs/screenshots/memory.jpg) |

| What the host was given | My corner |
| --- | --- |
| ![The fixed rules and the memories allowed in this room](docs/screenshots/sent.jpg) | ![A private talk with the host](docs/screenshots/corner.jpg) |

| Two truths and a tale | What I missed |
| --- | --- |
| ![Sentences of two members to guess from](docs/screenshots/round.jpg) | ![Questions, writers, rounds and a written summary](docs/screenshots/missed.jpg) |

| Introductions | Care |
| --- | --- |
| ![Two members like the same thing](docs/screenshots/introductions.jpg) | ![A reported message, members and the record of decisions](docs/screenshots/care.jpg) |

| The host and its versions | Rounds |
| --- | --- |
| ![The sheet of the host with changes](docs/screenshots/host.jpg) | ![Open and finished rounds](docs/screenshots/rounds.jpg) |

| Home page | On a phone |
| --- | --- |
| ![Home page](docs/screenshots/home.jpg) | <img src="docs/screenshots/mobile.jpg" width="280" alt="A room on a phone"> |

| Billing | Team | Administration |
| --- | --- | --- |
| ![Plans, usage and invoices](docs/screenshots/billing.jpg) | ![Members and roles](docs/screenshots/team.jpg) | ![Platform overview](docs/screenshots/admin.jpg) |

The answers in these pictures come from a stand-in model with prepared sentences. A real model writes its own.

## Who sees what

| | The person | People in that room | Everyone in the group | Managers and administrators |
| --- | --- | --- | --- | --- |
| Memory “only me” | Yes | No | No | No |
| Memory “this room” | Yes | Yes | No | Only if they are in the room |
| Memory “everyone here” | Yes | Yes | Yes | As members |
| My corner | Yes | – | No | No |
| Private room | If invited | Yes | No | Only if invited |
| A reported message | If they can open it | If they can open it | No | That message only |

This is about the app. Whoever runs the server can read its database, and a language model provider receives the requests you see on “What Sam was given”.

## Rules for the host

- It is always labelled as AI. The question whether it is a person is answered by a fixed text and not by a model
- Answers that claim to be human, claim feelings or ask people to come back are thrown away
- No romance and no sexual content: in the terms, in every request, and in a word check on both sides
- No streaks, no guilt, no messages that ask you to return
- When a text reads as if somebody may hurt themselves, only that person sees a note with help near them. The text is not stored, not sent to a model, and nobody else is told. Managers can add local numbers
- For adults. There is no setting for groups with minors

The checks look for words and phrases. **They are not complete**: they miss things, and sometimes stop something harmless. People still have to look after each other.

## Example: write in a room from a program

```bash
curl -X POST http://127.0.0.1:8080/api/v1/rooms/1/messages \
  -H "Authorization: Bearer $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"text": "The parcel for the club has arrived."}'
```

Create the key under **API keys**. Memories of persons, corners and private rooms are not available over the API, for no key and no role. More examples are on the `/docs` page.

## Business features in every workspace

| Area | What is included |
| --- | --- |
| Public site | Home, features, pricing, about, FAQ, blog, contact, status, API docs, terms, privacy, sitemap |
| Accounts | Sign-up, sign-in, password reset, device list, rate limits |
| Teams | Several workspaces per user, email invitations, seat limits |
| Billing | Plans with enforced limits, invoices, manual payment approval, Stripe Checkout with signed webhooks |
| Support | Ticket threads between customers and staff |
| API | REST API, scoped keys (read-only or read and write), 120 requests a minute per key |
| Data | Search, filters and CSV export in every module |
| Administration | Users, workspaces, invoices, support desk, messages, blog, email log, audit log, settings |
| Live updates | Notifications over server-sent events |

## Roles

| Role | Access |
| --- | --- |
| Owner | Everything in the workspace, including plan and payments |
| Manager | Team, API keys, model connection, activity log, the host, house rules, care |
| Editor | Write in rooms, open rooms, start rounds, notes about the group |
| Viewer | Read open rooms, use the own corner, decide about own memories |
| Support (platform) | Users and workspaces (read), tickets, contact messages |
| Administrator (platform) | The whole installation |

## Quick start

You need Go 1.27 or newer, or Docker.

```bash
git clone https://github.com/imranbru99/nomi-ai-alternative-source-code.git
cd nomi-ai-alternative-source-code
go run . -demo
```

Open http://127.0.0.1:8080 and sign in with `owner@demo.test` and `demo-pass-2026`. The same password works for `admin@`, `support@`, `manager@`, `editor@` and `viewer@demo.test`. The `-demo` flag is for local testing only.

### Production

```bash
cp .env.example .env
# set BASE_URL, ADMIN_EMAIL and ADMIN_PASSWORD in .env
docker compose up -d --build
```

Put a reverse proxy with HTTPS in front of port 8080 and set `TRUST_PROXY=true` in `.env`, so that limits count each visitor and not the proxy. The proxy has to add the visitor's address to `X-Forwarded-For`, and port 8080 should be reachable only through it. Back up the `data` volume: it holds the database and the encryption key.

## Connecting a language model

**You do not need one to begin.** Rooms, memories, the map, rounds, introductions, the counted summary and care work by rules. Without a model the host gives no free answers and writes no summaries, and the app says so.

Any service with an OpenAI-compatible chat interface works, also one on your own computer. One request at a time leaves for each room. After a crash or restart, a request that was out is not sent again by itself, because it may already have been counted: somebody has to press “Ask again”.

Set it for the whole server with `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`, or per workspace under **Settings**. Keys are stored encrypted with AES-GCM.

To let workspaces use a model on a private address, set `ALLOW_PRIVATE_NETWORK=true`. It is off by default so that users cannot reach your internal network.

## Technology

- Go with the standard library HTTP server, router and templates
- SQLite in WAL mode through a pure Go driver, so there is no CGO and no separate database
- Server-rendered pages with a small amount of plain JavaScript, no front-end build step
- One binary with every template and asset embedded
- PBKDF2 password hashing, cross-origin request protection, content security policy, private-address blocking for outgoing requests

```
main.go              start-up and shutdown
internal/platform    accounts, roles, billing, support, administration, module engine
internal/agent       model client and network safety
internal/app         product modules
web                  templates, styles, scripts
```

Run the checks with `go vet ./... && go test ./...`.

## Known limits

- The checks used a stand-in for the language model. How well a real model follows the rules depends on the model.
- Offers to remember something come from simple English sentence patterns. Other sentences can be added by hand.
- “Said it” is found by comparing words. An answer that repeats a memory in quite different words is not recognised, so look at the room after you erase something important.
- A language model provider may keep what it received. Erasing here does not reach it.
- One server process per database. SQLite suits small and medium teams, not multi-server clusters.
- Paid plans last one month and are renewed by a new payment. There is no automatic card renewal.
- The Docker files are provided as a starting point and were not run in the release checks.
- Stripe and email need your own accounts and keys. Test them with your credentials before launch.
- The terms and privacy pages are templates and need legal review.

## License

[MIT](LICENSE)

## Notice

This is an independent project. It is not affiliated with, endorsed by or connected to Nomi or its makers, and it contains none of their code, names of characters, texts or images. Names are used only to describe what kind of product this is an alternative to. All people and messages in the demo are invented.

## Contact

Built and maintained by **Imran Ahmed**. For custom development, installation, integrations or a tailored version of this project:

- Contact: https://imrandev.bd/contact
- Website: https://imrandev.bd
- GitHub: https://github.com/imranbru99
