# Macchina Zero

Use the Go version in `go.mod` (currently 1.27.5). `make check-go` refuses
other local compilers. Run `make test` with Redis and Node on PATH. From a
clean checkout use `make release` to build a Linux amd64 executable and
the isolated server test binary under `dist/`. The target prints the exact
commit and application SHA256. Use `make release OUT=/absolute/path` for
a different destination. Generated binaries and private site configuration
stay outside version control.


A small English-language link and discussion site for Italy’s hacker community.
Go serves HTML and embeds all assets, templates and Redis scripts in one binary.
Redis is the only database. Redigo is the only non-standard Go runtime dependency.

## Try it locally

Install Go and Redis 6.2 or newer. Use a currently patched Go toolchain for
deployment. The source also builds with Go 1.20.

    make demo

Open http://127.0.0.1:8080 and use the temporary operator key printed in your
terminal. The demo uses a private Unix socket and discards its Redis data on
exit. Set PORT to choose another port or REDIS_SERVER to select a Redis binary.
Create a second account in a separate browser profile to try moderation.
The operator is a site founder. Founders of individual communities have no
site-wide privileges.

## Run a persistent instance

    export REDIS_URL=redis://127.0.0.1:6379/0
    make build
    ./macchinazero -founder alice
    ./macchinazero

The founder command creates a new account once. Store its printed access key in
a password manager. There is no email recovery. The server never prints login
keys. A signed-in user can replace a key using the current key. This revokes all
previous sessions. Log in at /login and check reported comments at /review.

For a public instance behind a local TLS proxy, preserve Host, overwrite
X-Real-IP with the actual client address and keep the Go listener private.

    ./macchinazero -origin https://macchinazero.com -proxy -backers 2

For systemd socket activation, add `-listen systemd` and pass a single Unix
stream socket. Restrict its permissions to the reverse proxy. The proxy must
replace X-Real-IP on every request, including requests over this socket.

The www alias redirects to the canonical main site with the path and query
intact. Route wildcard DNS and TLS to the same proxy to enable community shortcuts.
For example, apple.macchinazero.com redirects to /s/apple on the canonical
origin. Only the canonical host gets a session cookie. Do not log request
bodies, cookies, pass submissions or sensitive query parameters at the proxy.

Set persistence, backups, ACLs, memory headroom and noeviction on every Redis
instance. Use a private socket, private network or rediss:// with authentication.
Never expose Redis publicly. Keep clocks synchronized. Set a connection limit,
timeouts and traffic filtering at the proxy. The in-process limiter, short
guest cache and bounded request sizes cannot absorb an upstream bandwidth flood.

## Registration

After the browser solves the signup puzzle, the site displays the access key
on its own page. The reader has 15 minutes to save it and confirm. Only then
does Redis claim the name, consume the proof and issue any welcome gift.
Closing the page before confirmation leaves the name available. The signed
confirmation binds the guest browser, username, key digest and proof digest.
The form sends no plaintext key back to the server. Reposting the same
valid proof in the same browser for the same name reproduces the displayed
key, so a page reload cannot invalidate a saved copy.

## Telegram recovery

Set MZ_TELEGRAM_TOKEN_FILE to a private file containing the BotFather token.
For example, use systemd LoadCredential and set MZ_TELEGRAM_TOKEN_FILE to
`%d/telegram-token`. Alternatively, set MZ_TELEGRAM_TOKEN directly. Use only
one source. Keep the token out of the command line and version control. The app
uses getMe to discover the bot name and getUpdates for long polling. Use
a dedicated bot without a webhook, with one polling process per token.
The disposable demo never connects to Telegram. No token means the feature
stays off. Normal access keys work during Telegram outages.

1. In Account, choose Set up Telegram recovery. Follow the ten-minute link
   and press Start in a private chat.
2. Enter the eight-digit code and current access key in the original browser
   session. Each private chat can be linked to one account.
3. For a lost key, send /recover to that bot, then open /recover on the site.
   Enter your site username and the code. Save the replacement key. All
   earlier sessions and the old key stop working.
4. To change chats, disconnect the current chat in Account using the current
   access key. Then link the new one.

Codes expire in five minutes, allow five guesses and are consumed atomically
with the change. A linked chat can request a recovery code once a minute.
The web form cannot trigger a message. The bot never asks for an access key.
Anyone with control of the linked Telegram account can reset the site key.
Enable two-step verification on Telegram. Redis stores a keyed digest of the
private numeric chat ID, not a username or phone number. The signing secret
also lives in Redis, so protect backups as sensitive data.

## Data layout

The primary holds account hashes, hashed session tokens, metadata, counters,
moderation queues, sorted indexes and all streetcred mutations. Lua scripts
validate before debiting. A vote settles after a 60-second undo window. Every
process may run settlement, since removing a due payment and awarding it happen
in the same script. Redis scripts are atomic with respect to other clients.
Redis does not roll back a script that fails partway through.

Bodies are immutable JSON records in 4,096-slot buckets. The store selects
Redis Arrays if ARSET is available on first use and otherwise uses hashes. It
pins that choice per namespace and instance. COMMAND INFO must be permitted for
Array detection. Search indexes up to 16 title words and keeps 500 recent
matches per word. The search form accepts one keyword.

By default everything lives in the primary. To preassign future ranges, set
MZ_RANGES to increasing first story IDs and Redis endpoints. For example,

    export MZ_RANGES='1000001=redis://127.0.0.1:6380;2000001=redis://127.0.0.1:6381'

All replies route by root story ID. Leave existing mappings unchanged. Stop
writers before moving any range, verify and back up the data, and update
every app process together. A range change does not migrate existing bodies.
Body storage precedes publication. An ambiguous timeout can leave an orphan.
Never retry an uncertain payment blindly. Use separate standalone Redis
instances, since the multi-key scripts are not Redis Cluster scripts.

## Author controls

Authors can edit the title of a story or the text of a comment for 24 hours
from publication. Story deletion has the same deadline and requires an empty
thread, including hidden or deleted comments. Comment deletion has no deadline.
Replies keep their positions under `[deleted by user]`. Anonymous stories
have no account owner and therefore no author controls.

The primary keeps only the latest replacement field and a version number
alongside the metadata. The immutable original stays on its shard. Redis
checks the author, publication time and version in the same script that
changes search results and invalidates caches. Deletion drops the replacement
and queues removal of the original body. The site removes the public byline
and profile entry. Private author metadata remains for inbox cleanup and
pending votes. A deployment that reads originals without applying replacements
would display obsolete content. Keep readers and writers on compatible builds.

## Moderation

All submissions publish immediately, including anonymous stories. A named
story costs 4 streetcred and a comment costs 1. Posting limits, cooldowns,
duplicate checks and the 14-day discussion window still apply. The always-open
comment box and nested replies lock at a zero balance.

Members can react to other people's comments even at zero streetcred.
Choose Love, Fun, Insightful or WTF, or repeat the same choice to clear it.
Redis updates the reader's choice and totals together. Reactions have no
effect on balances, votes, ranking or moderation.

Upvotes and comment downvotes cost 2 streetcred. A story downvote costs 3.
The downvote confirmation shows the fee before submitting. Redis checks it
against the item type and records the amount paid for the 60-second refund.
Older votes without a recorded price are refunded at their original cost of 2.

The envelope turns orange for unread replies to your comments. Responses
to a story still appear in Replies. Redis holds a set of unread comment IDs
for each recipient. The browser acknowledges only visible replies after
scrolling settles, and refreshes the count on returning to a tab and once
a minute while visible. Without JavaScript, the Replies page has a button
to mark that page as read.

Report opens a reason picker. Only an explicit confirmation for the displayed
comment version counts. Cancel sends nothing. Moderators see reason totals
without reporter names. Reporting costs nothing. Three distinct members
reporting a comment put it in **To check** at /review. Set `-reports N` to
choose a different threshold. Authors cannot report their own comments. A
member can file 30 distinct reports per UTC day. Keeping a comment clears its
count. The same reporters can report a new version after an edit. Editing
never clears a pending report or lets one person count twice.

Moderators can also act directly from any discussion. Hiding a comment
preserves the branch and hides its text, including parent previews. Removing
a story unlists the thread and permanently deletes its story body from live
storage. Hidden comments, administrative metadata and historical backups
remain private. A merge moves comments to the destination with their original
IDs, order, nesting and votes. The destination keeps its story and score.
Source permalinks redirect. Body deletion and merges resume after interruption.
The Redis revision invalidates guest caches across workers.

To label reported comments, set MZ_MOD_URL to the full chat-completions
endpoint, MZ_MOD_MODEL to the model name and optionally MZ_MOD_KEY to a
bearer token. Use HTTPS or loopback. The endpoint receives reported comment
text. Check the provider’s retention policy before enabling it. Model labels
are advisory. Only a moderator can hide content or dismiss a report.

An anonymous pass costs 12 streetcred. Issuance and redemption are separate,
and redemption does not look up the session. A random alias replaces the
author. No account link is saved on the story. Network records, operator
access, timing and the writing itself can still identify a person. A pass is a
bearer secret and can be used once within 30 calendar days (UTC).

## Product defaults

The first 1,000 registrations receive a one-time welcome gift of 42
streetcred. Later registrations start at zero. Redis claims the gift in
the signup script after the proof and registration limits pass. Posting,
voting, anonymous passes and founding a community have no account-age or
posting-history requirements. Costs and rate limits still apply.

To mine a credit, a signed-in reader needs ten minutes of
active reading and a separate proof of work bound to their account.
Mining pauses at a balance of 100 streetcred and resumes below 100.

An operator can grant a balance above the regular earning limit of 255
without changing roles. Such a balance is spendable and vote refunds still
work. Earning resumes once the balance falls below the limit.

The site explains prices and limits at /about. Everyone sees the same Top
ranking. Each community has its own Top and New. Following merges the latest
stories of up to 32 subscriptions at read time.

A valid /s/name shows the community, its pending proposal or an invitation.
The creator and each backer reserve 8 streetcred. The required number of
additional votes is fixed when proposed (default two). The creator can cancel
and refund everyone. Backers can withdraw their own vote. If the threshold is
reached before 48 hours, the community opens, the payments become final and
the ordered list of founders stays public.

Pending funds count toward earning and transfer limits. The deadline runs
from creation, even when votes are withdrawn. Redis stores the membership
without a TTL so a restart cannot lose a refund. The maintenance loop refunds
expired proposals in batches. The same deadline check also runs on writes.
At startup, older proposals retain their original times and past payments
become holds once. Older binaries cannot settle holds or safely process
cancellations. Keep all writers on this version or newer.

Newest puts deep replies first by publication order and links to their context.
Since last visit uses a browser-local publication sequence, without a server
read-history table. Thread pages contain at most 100 comments. The text format
escapes HTML, supports quotes and indented code, and links HTTP(S) addresses.

The browser solves a small SHA-256 generalized birthday puzzle in a worker.
Registration uses six chained 16-bit collision rounds. Reading uses one 12-bit
round. Each proof tree has eight leaves. The server verifies the structure and
hashes, authenticates the challenge and enforces issuance and replay limits.
This is a custom cost mechanism. It does not prove a human is present. Benchmark
the worker on low-end phones and review the economics before public rollout. In addition to per-process request limits, Redis caps
successful registrations at eight per IPv4 /24 or IPv6 /56 per UTC hour and
256 per hour overall. Network counters use rotating keyed digests. Tune these
launch defaults to real traffic, especially on shared networks.

## Tests

    make test
    REDIS_SERVER=/path/to/another/redis-server make test

Tests launch isolated Redis processes and never use REDIS_URL. Node is optional
for the test that runs the browser worker against the Go verifier. Production
does not require Node. No frontend installation or bundle step is needed.
