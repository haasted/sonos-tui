# Cloud notes

Findings about the Sonos cloud, as the Sonos web app (play.sonos.com) uses
it. `SONOS-NOTES.md` holds the findings about the speakers on the local
network; this file holds what needs the internet and a Sonos account.

Everything here was measured in November 2026, first with an experiment that
has since been removed, then with `internal/sonoscloud` and its live tests. These are unofficial, undocumented endpoints of Sonos's web
app. They can change or stop at any time, and to use them from a program is
probably outside Sonos's terms. By the README's principles, a feature built on
them must be optional: the program must work fully without them.

## Signing in

The web app is a Next.js app that uses NextAuth. NextAuth has one provider,
`okta`, and the Okta organisation is Sonos's own, at `login.sonos.com`.

The sign-in needs no JavaScript and no browser. A program with a cookie jar
does it in five steps:

1. `GET https://play.sonos.com/` redirects (307) through `/api/auth/signin`
   and `/login` to `/en-us/login`. That page has no form: in the browser, a
   script starts the sign-in.
2. `GET /api/auth/csrf` gives a `csrfToken` and sets the
   `__Host-next-auth.csrf-token` cookie.
3. `POST /api/auth/signin/okta`, form encoded, with `csrfToken`,
   `callbackUrl` and `json=true`, answers with JSON: `{"url": ...}`, the Okta
   authorize address. It also sets the PKCE and state cookies that NextAuth
   checks on the way back.
4. `GET` that address. Okta answers with its classic sign-in widget page. The
   page's script holds `oktaData.signIn.stateToken`, written with `\xNN`
   escapes. The page has `authn: true` and `isBotProtectionEnabled: false`,
   and no captcha.
5. `POST https://login.sonos.com/api/v1/authn`, JSON, with `username`,
   `password` and `stateToken`. A good sign-in answers `status: SUCCESS` with
   `_links.next.href`. A `GET` of that address redirects through Okta to
   `play.sonos.com/api/auth/callback/okta` with the code, and NextAuth sets
   the session cookie there.

The account used had no second factor. With one, step 5 answers a status
that starts with `MFA_` and lists the factors; the experiment stops there.

The authorize request, for reference:

| Field | Value |
|---|---|
| Address | `https://login.sonos.com/oauth2/aus91jbc1Ay0rx8hv4x6/v1/authorize` |
| `client_id` | `6dd0737e-2268-4263-bfb7-328ac7c726a2` |
| Flow | authorization code with PKCE (`S256`) |
| Scopes | `openid playback-control-all identity-read-basic offline_access content-directory-all muse-events authz-internal-all hh-config hh-config-admin` |

## The session

The session is one cookie, `__Secure-next-auth.session-token`. NextAuth
splits a large session into numbered parts (`.0`, `.1`); this one was not
split. It is a JWE that only the web app's server can decrypt, so a program
cannot read the Sonos tokens inside it. It sends the cookie and lets the web
app's backend call the Sonos cloud.

`GET /api/auth/session` says what the session holds:

- `expires` and `sessionExp`: when the session ends.
- `user`: the fields `sonosId`, `account` and `ip`.
- `accessTokenStatus`: `{"status": "present", "expiration": <ms>}`, the
  Sonos access token inside the session.
- `version`: 3.

**Of the requests the client sends, only `GET /api/auth/session` renews the session.** It answers with a new session cookie whose expiry is 10 days later. Measured on 2026-11-24 with a session 3 minutes old: `/api/auth/session` moved the expiry 2 m 39 s forward; `/api/mfe` and a content search set no cookie and moved nothing. So a client that only searches and browses loses its session 10 days after the sign-in. How the web app itself renews is not known: opening it from scratch, moving around and searching sent no request to `/api/auth/session` at all (seen 2026-11-24). (An earlier note said any use renews it; those runs called `/api/auth/session`.)

**The access token inside lasts 24 hours, and renews itself.** Its
`expiration` was 24 hours after the sign-in, and it did not move while the
token was still valid. Measured: the token ran out at 16:32; a search at 21:02
the same day worked, with no password, and `expiration` moved to 24 hours
after that search. The web app's backend renews it, probably with the refresh
token that `offline_access` gives. So only the 10-day session counts: a
session used at least once in 10 days never needs the password again.

The experiment and the client keep the cookie in the application database
(`sonos.db`, mode 0600, in a folder of mode 0700), outside the repository. The cookie is a sign-in to the Sonos
account: do not print it, log it or commit it.

## Signing out

The web app signs out in two requests, traced in Chrome on 2026-11-22:

1. `GET /api/auth/logout?_rsc={random}` with the session cookie, sent as a
   fetch by the Next.js router. It answers 307 to the OAuth server's
   sign-out.
2. `GET https://oauth.ws.sonos.com/oauth/v4/meridian/logout?id_token_hint={token}&post_logout_redirect_uri=https%3A%2F%2Fplay.sonos.com%2Flogout`.
   This is OpenID Connect's sign-out. It ends the session on the OAuth
   server, so a copy of the cookie stops working.

- **The token comes from the server.** The web app's server takes the ID
  token out of the session and puts it in the redirect. The client keeps no
  token and no cookie of `oauth.ws.sonos.com`: `id_token_hint` names the
  session without them.
- **The token is a secret.** It is a signed ID token, valid for 2 hours,
  with the account's ids and an `srt` claim. Never log the address of the
  second request.
- **DevTools shows no status for step 2.** The router's fetch follows the 307
  to another origin, and CORS blocks the answer. The request still arrives.
  The router then loads the target as a page.

What each step answers, measured from the client on 2026-11-22:

- **Step 1** answers 307 from Vercel, with an empty body. `X-Matched-Path`
  is `/api/auth/logout.rsc`. It clears the cookies `__Secure-next-auth.session-token`
  and `callbackUrl` (`Max-Age=0`). `Vary` names `rsc`, `next-router-state-tree`,
  `next-router-prefetch` and `next-router-segment-prefetch`. The client sends
  only `RSC: 1` of these, and still gets the 307.
- **Step 2** answers 302 from CloudFront to Okta's sign-out:
  `https://login.sonos.com/oauth2/{authServer}/v1/logout?id_token_hint={token}&post_logout_redirect_uri=…&state=…`.
  Its `Access-Control-Allow-Origin` is empty, which is why the browser's
  fetch shows no status.
- **Step 3**, Okta, answers 200 with an HTML page, not a redirect back to
  the web app. It clears Okta's cookies (`sid`, `xids`, `JSESSIONID`, `t` and
  others) and sets `DT`, Okta's device token, for 2 years.

Not measured: whether the server refuses a copy of the cookie after the
sign-out, and the browser's other headers on step 1.

The client sends step 1 as a fetch with `RSC: 1` and a new random `_rsc`,
without following the redirect. It follows the redirects only to
`*.sonos.com` hosts over HTTPS, as page loads, and then drops every cookie.

## The household id

A search address holds the household id. The sign-in pages, the session
(`/api/auth/session`) and the signed-in page (`/en-us/web-app`) do not have
it. The web app gets it from Sonos's Control API, over a websocket:

```
wss://api.ws.sonos.com/websocket?ticket=<uuid>
```

The ticket comes from the web app's backend, with only the session cookie:

```
GET https://play.sonos.com/api/mfe
{"ticket": "<uuid>", "fingerprint": "<uuid>"}
```

Each request gives a new ticket. The websocket needs the subprotocol
`v1.api.smartspeaker.audio`, as the speakers' own Control API does: without
it, the server answers 200 and does not open the websocket. The experiment
also sends `Origin: https://play.sonos.com`; if that is necessary is not
tested. The `fingerprint` is not used.

Each message is a JSON array of two objects: a header and a body. The web
app's first message:

```json
[{"command": "getHouseholds", "namespace": "households", "corrId": "<uuid>"},
 {"connectedOnly": "true"}]
```

The answer has the same `corrId`:

```json
[{"apiVersion": 1, "corrId": "<uuid>", "response": "getHouseholds", "success": true,
  "namespace": "households", "execTimeMs": 80, "type": "households", "receivedAt": 1794256158270},
 {"households": [{"id": "Sonos_…", "swVersion": "97.2-81220", "ownerLuid": "…"}]}]
```

The id has the form `Sonos_`, 26 letters and digits, a dot and 20 letters and
digits (53 characters; measured on one household).

**The speakers give only the part before the dot.** DeviceProperties
`GetHouseholdID` on the local network answers `Sonos_` and the same 26
characters (measured 2026-11-15). So the cloud household that is this one is
the one whose id, up to the dot, equals the speakers'. The part after the dot
cannot be worked out locally: `getHouseholds` is still needed for the full id.

## The household's services

Measured on 2026-11-29.

```
GET /api/content/v1/households/{household}/integrations/registrations
```

**The household's linked services, with their account numbers.** The answer is a list, one entry for each linked account:

- `service-id`: the service type the content API's paths take, such as `52231`.
- `account-id`: the household's account on it, as the paths and `sn=` take it.
- `name` (`Apple Music`, `DR LYD`, `myTuner Radio`, `Sonos Radio`) and `integration-id` (`com.apple.sonos-music`, `dk.dr.api.sonos`, `mobi.mytuner.sonos`, `radio.sonos.sali`).
- `nickname`, `username` and `config-id`: `nickname` can hold the account owner's name, and is null for some services. `username` is a token name such as `X_#Svc52231-0-Token`, also null for some.
- `service-description`: the service's own text.

In the reader's household it held 5 entries: Apple Music twice (accounts 2 and 4, with different nicknames), myTuner Radio (5), DR LYD (3) and Sonos Radio (1). **One service can be linked more than once**, so the account number, not the service, names an entry. Search and browse answers so far have named account 2 for Apple Music.

```
GET /api/content/v1/households/{household}/integrations
```

**The catalogue of services the household could link**, not the linked ones: 93 entries, with no account numbers. Each has `service-id`, `name`, `authentication` (`OAUTH`, `ANONYMOUS`, `OAUTH_WEB_ONLY` and more), `search-capabilities` (null, or the categories the service can be searched by) and much more (brand assets, string resources: about 740 KB).

## Search

Every search request needs only the session cookie and the household id. The service id is the one in the `SA_RINCON{id}_` desc of a DIDL:
Apple Music is 52231 (204 × 256 + 7). The account is the `sn=` of a service
URI.

### Search across services

```
GET /api/content/v1/households/{household}/search?query=tom+waits&services=52231,68615
```

`services` takes several ids. The answer has one entry for each service in
`services[]`, each with `serviceId`, `accountId`, `info` (`count`,
`offset`, `pageSize`), `errors` and `resources[]`. All types are mixed in one
list: a search for "tom waits" gave 15 artists, most of them not related
(Sia, John Lennon), and 5 tracks. It gave no albums or playlists.

### Search one service

```
GET /api/content/v1/households/{household}/services/52231/accounts/2/search?query=david+bowie&count=50
```

This is the better search. The answer groups the results by type, in the
top-level keys `ARTISTS`, `TRACKS`, `ALBUMS`, `PLAYLISTS` and `PROGRAMS`.
Each has `info` (`count`, `offset`, `pageSize`) and `resources[]`.
`resourceOrder` gives the order the web app shows them in. A search for
"david bowie" gave 2 artists, 15 tracks, 14 albums, 2 playlists and 15
programs, all related.

Measured 2026-11-15:

- **`count` is for the whole answer**, shared among the types: count=2
  gave one artist and one track, count=50 gave 48 results in five groups.
  Each group's `info.pageSize` echoes the count.
- **The account in the address is not checked.** Account 99 answers
  exactly as account 2, and each result's `id.accountId` still says `2`.
  So the answer tells which account the household has on the service.
- **A household the cloud does not know answers 410 Gone.**
- `/api/content/v1/households/{household}/services` and `…/accounts`
  answer 404: there is no list of the household's accounts there.

Measured 2026-11-29 on the other services, with the queries "p1" and
"nyheder": the same search works for each, and each answer groups its
results by type, as Apple Music's does. The types differ:

- **DR LYD (74247):** `ALBUMS` (podcast series, `urn:dr:radio:series:…`),
  `STREAMS` (live channels, `urn:dr:radio:channel:…`) and `CONTAINERS` (a
  genre folder, `ondemand:genre:…`, not playable). Which types come back
  depends on the query.
- **Sonos Radio (77575):** `STREAMS` only, with TuneIn ids (`tunein:…`).
- **myTuner Radio (68615):** `STREAMS` (`r:…`) and `PODCASTS` (`p:…`, not
  playable).

### Results

Each resource has:

- `id`: `objectId` (the service's id, such as `album:1676286487`),
  `serviceId`, `accountId`, `serviceName` and `serviceNameId`
  (`apple-music`).
- `name`, `type`, `playable`, `explicit`, `images[]` (`url`) and `actions`
  (`ACTION_PLAY`, `ACTION_FAVORITES`).
- `defaults`: base64 of a small JSON summary with `name`, `artist`,
  `artistId`, `summary`, `imageUrl` and more, by type.

By type:

| Type | `objectId` | What else it has |
|---|---|---|
| `ARTIST` | `artist:551695` | not playable |
| `ALBUM` | `album:1676286487` | `artists[]` with name and id; `summary` (`Rock - 2016`); `enumerable` |
| `TRACK` | `song:1347894092` | `artists[]`; `container` (its album, with its own `artists[]`); `ordinal`; `durationMs` |
| `PLAYLIST` | `playlist:pl.606df…` | `owner`; `readOnly`; `renameable`; `userContent`; `summary` |
| `PROGRAM` | `radio:ra.551695` | an Apple Music station, such as "David Bowie & Similar Artists" |

### What `defaults` holds

`defaults` is base64 (standard alphabet, without padding) of a small JSON
object. The web app passes it along unchanged when a result is opened, to draw
the page's header before the page's own data arrives. It is the same on a
search result and on an entry of a page, such as an album on an artist's page.

| Type | Fields in `defaults` |
|---|---|
| `ARTIST` | `name`, `imageUrl`, `explicit`, `playable` |
| `ALBUM` | `name`, `artist`, `artistId`, `summary`, `imageUrl`, `explicit`, `playable` |
| `TRACK` | `name`, `artist`, `artistId`, `summary`, `imageUrl`, `explicit`, `playable`, `mimeType` (`audio/aac`), `durationMs`, `containerId`, `containerName`, `containerType` (`ALBUM`) |
| `PLAYLIST` | `name`, `summary`, `imageUrl`, `explicit`, `playable` |

An album's `summary` is its genre and release year, as `Genre - Year`
(`Alternative - 2017`). It is the only place the year is: the results and the
pages have no release date. A playlist's `summary` is its description, or
`Apple Music Playlist` for one in the reader's library.

For this program, two findings are important:

- **An album's artist is in the result.** That is the field the speakers do
  not give when the Sonos app starts an album.
- **A track's album is in the result**: `container`, and `containerId`,
  `containerName` and `containerType` in its `defaults`.

The ids look like the ones in the speakers' URIs: `album:1440750286` is in
`x-rincon-cpcontainer:00040000album%3a1440750286?sid=204…`. That a search
result can be played through the speakers is not tested yet.

### What the household id is for

The household id only tells the cloud which household's linked accounts to
search with. The ids in the results are not specific to a household:

- **Catalogue ids are the same everywhere.** `album:…`, `song:…`, `artist:…`
  and `playlist:pl.…` are Apple Music's own catalogue ids. They name the same
  item in every household.
- **Library ids are personal.** Ids from a person's own library, such as
  `libraryplaylist:p.…`, and user playlists (`userContent: true`) belong to
  one Apple Music account. Another account cannot play them.
- **The account number is the household's.** `accountId` in a search address
  and `sn=` in a playable URI say which of the household's linked accounts
  to use. The same Apple Music account can have another number in another
  household. To play a result, use the local household's `sn`, not a fixed
  number. Measured on 2026-11-21: a result's own `accountId` is that `sn`.
  An album queued from the Sonos app gave queue rows with `sn=2`, and the
  content API gave the same album, and each of its tracks, `accountId` "2"
  and the same song ids. A catalogue song's URI is
  `x-sonos-http:song%3a{id}.mp4?sid=204&flags=8232&sn={account}`; a track
  from the reader's own library carries other flags (73768 seen).
- **Results follow the account's country.** The search uses the linked
  account's Apple Music storefront. Catalogue ids are mostly the same across
  countries, but what is available, and what the search returns, can differ.

## Opening a result

The web app opens a result on a page of its own,
`/en-us/browse/services/{service}/album/{objectId}?defaults=…&account=2`.
That page's own data (its `_rsc` request) is only the frame. The items come
from the content API, version 2:

```
GET /api/content/v2/households/{household}/services/52231/accounts/2/albums/album%253A1195104858/browse?muse2=true&defaults=…&count=50
```

- The `objectId` goes into the path escaped twice: `album:1195104858` becomes
  `album%3A1195104858`, then `album%253A1195104858`.
- `defaults` is the search result's own `defaults`, sent back unchanged.
- `muse2=true` and `count` are what the web app sends.

The answer is a page template. For an album, `type` is
`TEMPLATE_ALBUM_PAGE`, with `title` (the album), `subtitle` (the artist),
`images`, `actions`, `resource` (the album's id and `defaults`), `sections`
(empty for the album measured) and `tracks`: `items[]` and `total`.

Each track has `ordinal`, `title`, `subtitle`, `artists[]` (`name`, and an
`id` such as `srn:content:audio:artist:artist%3A551695#52231:2`),
`duration` in seconds as text, `isExplicit`, `actions` and `resource` with
the track's `objectId`. The ids in a page are escaped once (`song%3A1195105201`),
where a search result's are not.

An artist opens the same way, under `artists`:

```
GET /api/content/v2/households/{household}/services/52231/accounts/2/artists/artist%253A83964/browse
```

The answer's `type` is `TEMPLATE_PERSON_PAGE`: `title` (the artist),
`images`, `actions`, `customActions` and `sections`. `customActions` holds a
"Start Station" action (`ACTION_PLAY_STATION`) with the artist's station as
its resource (`radio%3Ara.83964`). For Tom Waits, `sections.items` held one
section of all his 48 albums (`total` 48), each with `title`, `subtitle`,
`images`, `actions`, `resource` (an `ALBUM` with its id and `defaults`) and
`href`. Albums by others that he appears on are in the list too.

**An album's `subtitle` is its official artist line**, even on another
artist's page: "Massive Attack & Tom Waits" for a joint single, "Gavin Bryars"
for an album he guests on.

The `href` of a section and of an item points to Sonos's own content API,
`https://api.ws.sonos.com/content/api/v2/households/{household}/…/browse`,
with `filterExplicit=false&muse2=true&defaults=…`: the web app's backend
passes its requests on to it. A section also has a `fastScrollUri`.

A playlist opens the same way, under `playlists`, with the id escaped twice:

```
GET /api/content/v2/households/{household}/services/52231/accounts/2/playlists/libraryplaylist%253Ap.…/browse?muse2=true&defaults=…
```

Measured 2026-11-18:

- **`muse2=true` changed nothing** on the album measured: the answers with
  and without it were the same, byte for byte. The client sends it, as the
  web app does.
- **An artist page holds the first page of its albums** (97 of Bowie's 187),
  the same entries as `containers/…/resources` at offset 0. The rest comes
  from the container from offset 100 on.
- **`defaults` is not always written the same way**: a station's says
  `"playable": "true"`, as text, where an album's says `true`.
- **A page entry's year is only in its `defaults`**: entries have no
  `summary` field of their own, unlike search results.

This was a playlist in the reader's own library (`libraryplaylist:p.…`),
found through the Sonos favourites. Search never returns library content, but
the content API opens a library playlist once its id is known. The answer's
template is not measured yet.

## Browsing a service

Every service has a browse tree in the content API, version 2. Measured on 2026-11-25 for Apple Music (service 52231, account 2) and DR (service 74247, account 3), three levels deep for DR and two for Apple Music. The answers are in `experiments/browse-captures/`, which git ignores: they hold the household id and the reader's own library.

```
GET /api/content/v2/households/{household}/services/{service}/accounts/{account}/containers/root/browse?muse2=true&defaults=undefined
```

**The root** is a `TEMPLATE_PROVIDER_HOME_PAGE`, with `title` (the service: "Apple Music", "DR LYD"), `providerInfo` (`id`, `name`, `slug`), `resource` (`CONTAINER`, object id `root`) and `sections.items[]`. Each section has a `type` (`SECTION_STACK` or `SECTION_RAIL`), a `title` and `items[]`. `shortcuts` was empty for both.

**An entry** has:

- `type`: `ITEM_AUDIO` (a folder), `ITEM_PLAYLIST`, `ITEM_ALBUM`, `ITEM_STATION` or `ITEM_PERSON` (an artist).
- `resource`: `type` (`CONTAINER`, `PLAYLIST`, `ALBUM`, `STREAM`, `PROGRAM`, `ARTIST`), `id` (`serviceId`, `accountId`, `objectId`, escaped once) and `defaults`.
- `actions`: `ACTION_PLAY` when it can be played, and `ACTION_FAVORITES`. A folder has only `ACTION_FAVORITES`.
- `title`, `subtitle`, `images` and `href`.

**Opening an entry: follow its `href`.** It is a full address on `api.ws.sonos.com/content/api/v2/…`; the same path under `play.sonos.com/api/content/v2/…`, with its query (`filterExplicit=false&muse2=true&defaults=…`), gives the entry's page. The path names the kind, then the object id and `/browse`:

| Kind in the path | Entry | Page |
|---|---|---|
| `containers/{id}` | a folder | `TEMPLATE_LIST_PAGE` |
| `playlists/{id}` | a playlist | `TEMPLATE_PLAYLIST_PAGE` |
| `albums/{id}` | an album, or a DR podcast series | `TEMPLATE_ALBUM_PAGE` |
| `streams/{id}` | live radio | `TEMPLATE_STATION_PAGE` |
| `programs/{id}` | a station of tracks | `TEMPLATE_STATION_PAGE` |

**The pages:**

- **A list page** has one `section` (not `sections`) with `items[]`, `total`, and `nextUri` when there are more: 100 entries come at a time, as in "Paging a list". A library folder of 918 artists gave 100 and a `nextUri`. The next page is under `/resources`, not `/browse`: `…/containers/{id}/resources?count=100&offset=100&filterExplicit=false&muse2=true`. `fastScrollUri` is the same address with `count=<COUNT>&offset=<OFFSET>` to fill in.
- **A playlist or album page** has `tracks` (`items[]`, `total`, `nextUri`), as an album does in "Opening a result". The library's "Songs" is a playlist page of all the reader's songs (100 of about 9,000 at a time).
- **A station page** describes the station and has `ACTION_PLAY`, but its `stream` list was empty: it does not say how to play the station.

**Apple Music's root** had 9 sections. The first, "Library", holds folders for the reader's Artists, Albums, Playlists and Recently Added, and "Songs" as a playlist. The library's Playlists folder holds the reader's own playlists (`libraryplaylist:…` ids) and two more folders. The other sections are editorial rails: playlists, albums in spatial audio, curators (folders of playlists), daily charts, live radio (`streams/hls:ra.…`) and genre stations (`programs/radio:ra.…`). There was no "Recently Played".

**The reader's library uses library ids only.** Its entries, and the ids inside their `defaults`, are `libraryalbum:l.…`, `librarytrack:i.…`, `libraryartist:r.…` and `libraryplaylist:p.…`: in the library albums, the library songs and the recently added, every artist id is a `libraryartist` and every song's album a `libraryalbum`. Nothing seen there names the catalogue item. Library albums have `ACTION_PLAY`, but whether the play code can play them, which builds queue addresses from catalogue ids, is not measured. The library's Albums folder is in title order, a leading "The" left out; "Recently Added" is a folder of its own.

**DR's root** had one section with two folders, Live and Podcasts. Live holds three folders (national, P4 districts, P5 districts) of live channels: `ITEM_STATION`, resource `STREAM`, object ids `urn:dr:radio:channel:…`, with `ACTION_PLAY`. Podcasts holds A–Å (692 series, 100 at a time), genres and themes; a series is an album (`urn:dr:radio:series:…`) with `ACTION_PLAY`.

**Sonos Radio's root** (measured 2026-11-29) had 27 sections, all `SECTION_RAIL` with size `REGULAR` and subtype `SUBTYPE_CARD`: "Favorites", "Trending Now", then themes and genres. Every entry was an `ITEM_STATION` with `ACTION_PLAY`, and every section had an `href`.

**myTuner Radio's root** (measured 2026-11-29) had one section of folders: Stations, Podcasts, Recommended, Near Me and more.

**Cost:** 0.4 to 2.7 s a page. A library page of 100 entries is up to about 240 KB.

## Paging a list

A section that holds only its first page is fetched in full from its
container:

```
GET /api/content/v2/households/{household}/services/52231/accounts/2/containers/artist%253A312095/resources?count=100&offset=0&filterExplicit=false&muse2=true
```

**The API pages in steps of 100, and rounds `offset` up to the next
multiple of 100.** offset=50 asks for the page from 100, and the v1 catalog
endpoint answers `info.offset: 100` for it. `count` is capped at 100:
count=1000 still answers at most 100 items.

So page with `count=100` and `offset=0, 100, 200, …`, and stop at an empty
page or one with no `nextUri`. A page can hold fewer than 100 items (67, 98
and 99 were seen) and still not be the last. Measured for Apple Music
(service 52231), on artists, albums and playlists; other services may have
another page size.

- **An offset past the end** answers "No content items available." on an
  artist, and a 500 from Apple's `getMetadata` on an album.
- **`nextUri` carries the web app's own `count` and `offset`**, such as
  `offset=50&count=50`, which the rounding turns into an empty page. The web
  app's scrolling sends it as it is, so it very likely shows only the first 50
  of a longer list.
- **`total` is more than the items that come back.** Bob Dylan says 142, but
  only 107 albums arrive. `total` counts every album in the account's Apple
  storefront (Apple's public lookup also gives 142 for `country=dk`),
  including albums sold only as downloads. The list leaves out every album
  with no streamable track, after each page is cut: 33 of the first 100 and 2
  of the next 42. Treat `total` as an upper bound, not as a count.
- **A left-out album still opens** through `albums/…/browse`, but each of its
  tracks has only `ACTION_FAVORITES` and `playable:false` in its `defaults`.
  A streamable track has `ACTION_PLAY` and `playable:true`. This is per
  track: an album can stream some of its tracks.
- **The web app shows only the first page of an artist.** Its artist page
  asks with no `count`, gets 67 of Dylan's albums and no `nextUri`, and so
  never scrolls for more. Inferred from its code and a replay of its request,
  not seen on screen.
- Whether play.sonos.com or the content API behind it rounds the offset is
  not known. Search takes an offset too, and is not measured.

### An album's tracks

Measured on 2026-11-21 on "J.S. Bach: Complete Edition, Vol. 1/10"
(album:922870318, 294 tracks):

- **The album page gives at most 100 tracks.** `albums/{id}/browse` with
  `count=50` (the web app's) gives tracks 1–50; `count=100` or more gives
  1–100. `tracks.total` is the whole album (294).
- **The rest comes from the album's own track list**, which the page's
  `nextUri` names:

  ```
  GET /api/content/v2/households/{household}/services/52231/accounts/2/albums/album%253A922870318/tracks?count=100&offset=100&filterExplicit=false&muse2=true
  ```

  The id may be escaped once or twice; both answer. Each entry has the
  album page's fields, and its `ordinal` is its place on the whole album
  (101–200 on the second page), not a number within a disc.
- **The same rounding:** the offset goes up to the next multiple of 100,
  whatever the `count`. offset=50&count=50 gives tracks 101–150, and
  offset=60&count=20 gives 101–120. So tracks 51–100 come only from offset 0
  with a count of 100.
- **The page's `nextUri` skips tracks.** After the page's 50 it says
  offset=100, which gives 101–200: tracks 51–100 are never asked for. After
  an offset that is not a multiple of 100 it gives the requested offset plus
  the items seen (offset=150 gave 94 items and then offset=244). Do not
  follow it; compute the offsets.
- **An offset at or past the end answers 500**, not an empty page (offset
  250 and 294 here, both rounded to 300). So ask only while the offset is
  below `total`.
- **The container list works for an album too** (`containers/{id}/resources`,
  the same 100 rule), but its entries have `ordinal` 0. The album's own track
  list is the better source.
- So to read a whole album: `tracks` with `count=100` at offset 0, 100, 200…
  while the offset is below `total`; a 431-track box set is 5 requests.

## Versions

Content answers carry a response header **`x-sonos-api-version`**, `0.91.3`
when measured. It is the only explicit version of the content API, and a 0.x
version fits an API that is not public. A change in it is the likely moment
for these findings to stop being true, so it is worth recording and watching.

Other markers:

| Where | Value |
|---|---|
| Path | `/api/content/v1/…` for search and favourites, `/api/content/v2/…` for opening |
| Sonos's own address in `href` | `api.ws.sonos.com/content/api/v2/…` |
| Parameter | `muse2=true` ("Muse" is Sonos's name for its cloud API) |
| Websocket subprotocol | `v1.api.smartspeaker.audio` |
| Websocket answers | `"apiVersion": 1` |
| Session | `"version": 3` |

Other headers show the hosting: Vercel serves the web app, behind CloudFront,
and answers are cached privately for 60 seconds (`cache-control: max-age=60,
must-revalidate, private`).
