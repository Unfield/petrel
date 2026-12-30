<p align="center"><img src="brand/icon.svg" width="72" height="72" alt=""></p>
<h1 align="center">Petrel</h1>
<p align="center">Modern, open-source webmail. JMAP, IMAP, POP3 and SMTP, in one fast inbox you can self-host.</p>

> **Status: feature-complete first version.** Petrel reads and sends real mail over JMAP, IMAP and POP3, with drafts, attachments, labels, snooze, address suggestions, live updates, OAuth for Gmail and Outlook, and two sign-in modes. It's young: try it with the dev mail server first, and report what breaks.

## Goals

- **Every protocol:** JMAP (RFC 8620/8621) for speed, IMAP4rev2 and POP3 for everything else, SMTP submission for sending. Every protocol plugs into one JMAP-shaped interface in Go.
- **Two sign-in modes**, chosen per installation:
  - `direct`: log in with your mailbox credentials, like Roundcube.
  - `accounts`: Petrel accounts with passkeys and two-step sign-in, plus any number of connected mailboxes.
- **Private by default:** HTML mail is sandboxed, remote images are blocked until you allow them, and credentials are encrypted at rest.
- **Fast and keyboard-friendly:** Gmail-style shortcuts, a ⌘K command palette, instant actions with undo, and live updates through JMAP push and IMAP IDLE.
- **Make it yours:** light, dark and system mode, theme presets, accent colors, three density levels, three reading-pane layouts, English and German, with a layout ready for right-to-left languages.
- **One binary:** Go and Svelte built with [Tern](https://github.com/Unfield/Tern), with SQLite next to it. Also available as a Docker image.

See [docs/design.md](docs/design.md) for the design decisions so far.

## Develop

You need Go 1.26+ and Node.js 22+.

```sh
npm install
npm run dev        # or: go tool tern dev
```

Open <http://localhost:5173> and create an account. Without `SMTP_HOST`, account emails (verification, password reset) aren't sent: their links are in the server's log.

### A mail server to develop against

`cmd/devmail` is an IMAP and SMTP server in memory, with two mailboxes of sample mail (threads, HTML newsletters with tracking pixels, attachments, inline images, spam). No Docker needed:

```sh
go run ./cmd/devmail
PETREL_ALLOW_PRIVATE_HOSTS=true npm run dev
```

In Petrel, go to **Settings → Mailboxes** and click **Use the dev mail server**. Sign in as `sam@petrel.test` or `sam.taylor@northwind.test`, password `petrel`. Mail you send to either address arrives in its inbox, and a new message arrives a minute after the server starts, so you can see live updates.

### Tests

```sh
go test ./...      # IMAP, POP3, SMTP and the whole API against in-memory servers
go tool tern check # Svelte and TypeScript
```

To also test JMAP, and IMAP, POP3 and SMTP over TLS, against a real mail server, start [Stalwart](https://stalw.art) in Docker and point the tests at it:

```sh
./scripts/stalwart-test.sh
PETREL_JMAP_URL=http://127.0.0.1:8080/.well-known/jmap \
PETREL_JMAP_USER1=sam@petrel.test PETREL_JMAP_USER2=lena@petrel.test PETREL_JMAP_PASSWORD=petrel-jmap-test \
PETREL_REAL_IMAP=127.0.0.1:2993 PETREL_REAL_SMTP=127.0.0.1:2465 PETREL_REAL_POP3=127.0.0.1:2995 PETREL_REAL_SIEVE=127.0.0.1:24190 \
go test ./internal/mail -run 'JMAP|RealServers' -v
```

Remove the server afterwards with `docker rm -f petrel-stalwart`.

To try the original UI prototype without the server: `python3 -m http.server 4321 --directory mockup`.

## Build

```sh
npm run build      # or: go tool tern build
./build/petrel
```

The binary listens on `PORT` (default 3000) and keeps its data in `app.db` (`DATABASE_PATH`). The Dockerfile builds the same binary into a small image.

## Settings

Petrel reads its settings from the environment, and `tern dev` also from a `.env` file (copy `.env.example`).

| Variable | |
|---|---|
| `BASE_URL` | Petrel's address, such as `https://mail.example.com`: for links in emails and for passkeys |
| `DATABASE_PATH` | the SQLite database, `app.db` by default |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `MAIL_FROM` | how Petrel sends its own account emails |
| `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET`, `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `OAUTH_SECRET` | sign-in with GitHub or Google (optional) |
| `TRUSTED_PROXIES` | your reverse proxies' addresses, comma-separated |
| `PETREL_SECRET_KEY` | at least 32 random characters: encrypts saved mailbox passwords. Without it, Petrel makes `petrel.key` beside the database; back it up with the database |
| `PETREL_ALLOW_PRIVATE_HOSTS` | `true` lets mailboxes on private addresses and any port connect, for local test servers. Never set it on a public instance |
| `PETREL_EXTRA_PORTS` | more ports Petrel may connect to on public addresses, separated by commas, such as `8443` for a calendar server there. Mail ports, 80, 443 and 4190 are always allowed |
| `PETREL_AUTH_MODE`, `PETREL_DIRECT_SERVERS` | sign in with the mailbox itself: see [Direct sign-in](#direct-sign-in) |
| `PETREL_KEEL_ISSUER`, `PETREL_KEEL_CLIENT_ID`, `PETREL_KEEL_CLIENT_SECRET`, `PETREL_KEEL_JMAP_URL`, `PETREL_KEEL_CALDAV_URL`, `PETREL_KEEL_ONLY` | sign in with keel, with every mailbox of the account: see [Sign-in with keel](#sign-in-with-keel) |
| `PETREL_NAME` | The product's name in the top bar, the sign-in pages and the window titles. Default `Petrel` |
| `PETREL_APPS` | The provider's other web apps for the app switcher in the top bar, as `Name=https://…` pairs, comma-separated, e.g. `Office=https://office.keel.run,keel.run=https://app.keel.run`. A symbol can follow the name after a bar: `Office|file=https://…`; known are `chart`, `file`, `mail`, `calendar` and `chat`, others get the generic one. A pair without an address, such as `Mail=`, is Petrel itself and puts it at that place with that name; otherwise Petrel comes first. Empty, or no other app: no switcher |
| `PETREL_FILES` | The provider's file picker, as one `Name=https://…` pair, e.g. `keel Office=https://office.keel.run/pick`. Compose gets a button to attach files from it, as attachments or as links, and the reader buttons to save attachments to it and to open a copy of an Office attachment in it. Calendar events link to files from it. The picker runs in a popup and talks to Petrel with `postMessage` (see “File picker” below). Empty: no buttons |
| `PETREL_FILES_INVOICES` | `true`: PDF and XML attachments up to 25 MB get a “File as invoice” button that hands them to the file picker in `mode=invoice` (keel's invoices), with the same messages as a save. Needs `PETREL_FILES`. Default off |
| `PETREL_REPORT_ADMINS` | `true`: “Report as suspicious” says that the workspace's admins are told, for keel's own mailboxes (`PETREL_KEEL_ISSUER`). Turn it on only where the server acts on the `$phishing` keyword. The action itself is there for every mailbox. Default off |
| `PETREL_SHARED_THEME_COOKIE`, `PETREL_SHARED_LANG_COOKIE`, `PETREL_SHARED_COOKIE_DOMAIN` | Theme and language shared with other apps on a parent domain, e.g. `keel_theme`, `keel_lang` and `keel.run`. The theme cookie holds `light`, `dark` or `system`, the language cookie `de` or `en`; while they do, they win over Petrel's own settings from the first byte, Petrel writes them when the user changes either, and an open tab follows a change made elsewhere when it gets focus. Other values are ignored. Empty: off |
| `PETREL_TEAMS` | `true` shows teams: invitations, roles and a Team page. Off by default; everyone has a team of their own either way |
| `PETREL_PUSH_CONTACT` | who push services may contact about this instance's notifications, a `mailto:` or `https:` URL. Defaults to `BASE_URL` |
| `PETREL_CA_FILE` | a PEM file of extra certificate authorities to trust for mail servers, such as a company's own CA or a local test server's self-signed certificate |
| `APP_NAME` | the name shown by authenticator apps and passkey prompts |

## Push notifications

Petrel is a web app you can install: Chrome and Edge offer it in the address bar or menu; on iPhone and iPad, Share, then “Add to Home Screen”. Settings has a switch for push notifications on each device.

While a device has them on, the server watches its user's mailboxes the way an open tab does, and sends each new unread inbox message to the browser's push service with Web Push: sender, subject and the start of the text, encrypted for that device. Several at once become one notification that counts them. Nothing is set up for this: Petrel makes its VAPID keys on first start and keeps them in the database, the private key encrypted.

- Notifications need HTTPS, and the service worker, which only a production build (`tern build`) registers.
- On iOS and iPadOS they need 16.4 or later and Petrel opened from the home screen.
- Petrel sends only to the push services of Chrome, Firefox, Safari and Edge, so a subscription can't make it call other addresses.
- Each instance watches on its own: with several replicas, a device may get a notification twice.
- Watching keeps a connection to each mailbox open while a device of its user has notifications on.

## How it works

- **`internal/mail`** talks to mail servers. JMAP, IMAP and POP3 each implement one `Provider` interface, shaped after JMAP: mailboxes with roles, messages with keywords, paged queries.
  - **IMAP:** keeps a connection per account and a second one in IDLE for push.
  - **JMAP:** batches method calls over HTTPS.
  - **POP3:** keeps seen and starred in Petrel's database, because POP3 has neither.
  - **Sending:** SMTP submission for IMAP and POP3, `EmailSubmission` for JMAP.
- **Security:**
  - Mailbox passwords are encrypted at rest with Tern's `sealed`.
  - Every connection to a user-given server goes through a guard that refuses private addresses and non-mail ports.
  - Mail HTML is sanitized, then shown in a sandboxed frame whose Content-Security-Policy blocks scripts and, until you allow them, remote images and tracking pixels.
- **Live updates:** IMAP IDLE (or polling for JMAP and POP3) publishes changes on Tern's `realtime` hub. The open tabs receive them over server-sent events.
- **The mail app** is `/mail`: Svelte 5, ported from the approved prototype. Appearance settings live in a cookie, so the page renders in your theme from the first byte, with no flash.

```
main.go              plugins: migrations, jobs, accounts, sign-in with other providers
cmd/devmail/         IMAP + SMTP server in memory, for development
internal/mail/       protocols: imap.go, jmap.go, pop3.go, smtp.go, discover.go, sanitize.go
internal/app/        database, accounts, mail accounts, the views the API returns
migrations/          SQL migrations, applied at start
src/routes/
  mail/              the mail app
  api/mail/          JSON API: accounts, messages, message, actions, send, attachment, events, discover
  app.group/         settings: mailboxes, profile, security
  auth.group/        sign in, sign up, two-step code, password reset
src/lib/mail/        the mail app's components, store and styles
src/locales/         translations (en, de)
brand/               logo and app icon (SVG)
mockup/              the clickable UI prototype
docs/                design notes
```

## Features

- **Protocols:**
  - **IMAP:** with IDLE push.
  - **JMAP:** with EventSource push and EmailSubmission.
  - **POP3:** over TLS or STARTTLS, with flags kept by Petrel.
  - **SMTP submission.**
  - **OAuth:** XOAUTH2 for Gmail and Outlook.
- **Reading:**
  - unified inbox and conversations
  - search with filters
  - sanitized HTML with remote images blocked
  - attachments and inline images
- **Writing:**
  - rich text, attachments (picker, drag and drop, paste), address suggestions
  - reply, reply all, forward (forward keeps the attachments)
  - drafts that save to the server as you type
  - several names and addresses per mailbox (aliases), each with its own signature and Reply-To
  - undo send
- **Organizing:**
  - archive, delete and spam with undo; move to any folder
  - star; labels, stored as IMAP and JMAP keywords
  - make, rename and delete folders; empty Trash and Spam; mark all as read
  - unsubscribe from mailing lists (one click where the list allows it), block senders
  - print, show the original, download as .eml
  - snooze: messages come back to the inbox, unread, on time
  - templates: canned text to insert while writing, kept on the server
  - send later: the server sends a scheduled message on time, also with no browser open; cancel it back into Drafts
  - filters and a vacation reply, run by the mail server as Sieve (ManageSieve for IMAP, JMAP Sieve and VacationResponse for JMAP)
- **OpenPGP:** encrypt and sign as PGP/MIME; read PGP/MIME and inline PGP and check signatures; keys from Web Key Directories, Autocrypt and attachments. See [OpenPGP](#openpgp)
- **Calendar:** day, week, month and agenda views of your provider's CalDAV calendars, signed in like your mail; create, change and delete events, repeating ones included. Invitations in mail show as cards: answer yes, maybe or no, and Petrel replies to the organizer and adds the event. Booking pages let others pick a free time by a link, without an account
- **Contacts:** an address book with groups (distribution lists) and vCard import and export, beside the people learned from your mail
- **An installable app** with **push notifications** of new mail, even while Petrel is closed. See [Push notifications](#push-notifications)
- **Yours:**
  - light, dark and system mode; four themes; accent colors; three densities; three layouts
  - English and German, plus a mirrored right-to-left layout
  - storage used and the quota, from IMAP QUOTA or JMAP Quota
  - preferences saved to your account
- **Sign-in:**
  - **Petrel accounts** (default): passwords, passkeys, two-step, GitHub or Google sign-in.
  - **Direct mode:** sign in with the mailbox itself.
- **Safe to run in public:**
  - mailbox passwords encrypted at rest; deleting an account deletes them
  - no connections to private addresses or non-mail ports
  - failed mailbox sign-ins limited per address and per client; settings lookups and connection tests limited per user

### Direct sign-in

Set `PETREL_AUTH_MODE=direct` and list your servers in `PETREL_DIRECT_SERVERS` (JSON, or `@path/to/file.json`). Domain `*` matches any address:

```json
[{ "domain": "example.com", "protocol": "imap",
   "incoming": { "host": "imap.example.com", "port": 993, "security": "tls" },
   "smtp": { "host": "smtp.example.com", "port": 587, "security": "starttls" } }]
```

People then sign in with their email address and its password. Petrel keeps the password, encrypted, only until they sign out.

### Sign-in with keel

[keel](https://keel.run) hosts mailboxes and is an OpenID Connect provider. One sign-in with a keel account connects every mailbox the account owns, and switching between them needs no new sign-in. Petrel keeps no mailbox password, only the keel sign-in (its tokens, encrypted), once per user.

| Variable | |
|---|---|
| `PETREL_KEEL_ISSUER` | keel's API, `https://api.keel.run` |
| `PETREL_KEEL_CLIENT_ID`, `PETREL_KEEL_CLIENT_SECRET` | the client configured in keel, with the redirect URL `<BASE_URL>/auth/keel/callback` |
| `PETREL_KEEL_JMAP_URL` | keel-mail's JMAP session, `https://jmap.<mail domain>/.well-known/jmap` |
| `PETREL_KEEL_CALDAV_URL` | keel-mail's calendars, `https://dav.<mail domain>/dav/cal/` (optional). Petrel names the mailbox in a `Keel-Account` header |
| `PETREL_KEEL_ONLY` | `true`: keel is the only way to sign in. Passwords, passkeys, sign-up, GitHub and Google are off, and mailboxes come from keel alone. Users from before are signed out at start |
| `OAUTH_SECRET` | at least 32 random characters, as for GitHub and Google |

It works in accounts mode (`PETREL_AUTH_MODE` unset or `accounts`); in direct mode it is off. Users are found by their keel ID, never by address. Mailboxes added or removed in keel show up within 15 minutes while in use. Signing out on the last device ends the keel sign-in.

### OpenPGP

Petrel does OpenPGP on the server, as Roundcube's Enigma does, not in the browser as Mailvelope does. Your private keys are stored locked with your passphrase, and sealed again with Petrel's key. Entering the passphrase opens them in Petrel's memory for 30 minutes from their last use; signing out closes them. Encrypting to others needs only their public keys.

This protects your mail from your mail provider and everyone on the way. It doesn't protect it from whoever runs your Petrel: they could read it while your key is open, as they could read your mail at any time. Run Petrel yourself, or trust whoever runs it.

### Gmail and Outlook

Register an OAuth app with Google or Microsoft and set `PETREL_GOOGLE_CLIENT_ID` / `PETREL_GOOGLE_CLIENT_SECRET` or `PETREL_MICROSOFT_CLIENT_ID` / `PETREL_MICROSOFT_CLIENT_SECRET`. The redirect URL is `<BASE_URL>/api/mail/oauth/callback`. **Connect Gmail** and **Connect Outlook** buttons then appear in Settings → Mailboxes.

## Contributing

Issues and pull requests are welcome. Petrel is early, so for anything bigger than a fix, please open an issue first so we can agree on the approach.

If your change is something people running Petrel would notice, add a line under **Unreleased** in [CHANGELOG.md](CHANGELOG.md).

## License

[MIT](LICENSE)

## File picker

With `PETREL_FILES`, Petrel opens the picker in a popup at `<url>?mode=open|save|edit|link|invoice&origin=<Petrel's origin>` (`invoice` only with `PETREL_FILES_INVOICES`; it runs as a save). The picker should accept messages only from that origin and only from its opener, and send its answers to that origin only:

- The picker sends `{type: "filepicker.ready", mode}` once it listens.
- `mode=open`: it answers `{type: "filepicker.files", files: [{name, type, data: Blob}]}`, which Petrel attaches, or `{type: "filepicker.links", links: [{name, url}]}`, which Petrel puts into the message as links (https only).
- `mode=save`: Petrel sends `{type: "filepicker.save", files: [{name, type, data: Blob}]}`, and the picker answers `{type: "filepicker.saved", count, location}`.
- `mode=edit` (an Office attachment's “Open a copy in …” button, in a tab): as `save`, with one file. The picker keeps a copy, answers `{type: "filepicker.saved", count, location, items: [{id, name, url}]}` and goes to the copy's editor itself. A picker that answers `filepicker.ready` with another mode doesn't know `edit`: Petrel then loads it again with `mode=save`.
- `mode=link` (files too large to attach): as `save`, but the picker answers `{type: "filepicker.links", links: [{name, url}]}` with a link to each file it kept, for anyone who has the message. A picker that doesn't know `link` is loaded again with `mode=save`, as with `edit`; the user then picks the link in `mode=open`.
- `{type: "filepicker.cancel"}` closes it without a result.

The native app can't host the popup: it opens `/native/files` in the browser, which runs the picker there and passes the picked files on to the app as uploads (`/api/native/picked`).

So the popup keeps its opener, Petrel then sends `Cross-Origin-Opener-Policy: same-origin-allow-popups`, and the picker's page has to allow it, too.
