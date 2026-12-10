# How sendeplan works

Where the data comes from, what sendeplan makes of it, what it keeps, and
how a stream gets from the Telekom's network to a browser or a player.

## The big picture

The Telekom provides three things: an API with the line-up and the guide
(the one the MagentaTV web app uses), an image server for pictures and
logos, and the TV streams as multicast in its IPTV network. sendeplan sits
in between, as one binary.

```mermaid
flowchart LR
  subgraph telekom["Telekom"]
    api["MagentaTV API<br/>line-up and guide (JSON)"]
    img["Image server<br/>pictures and logos"]
    mc["IPTV network<br/>streams as multicast"]
  end

  subgraph sp["sendeplan"]
    guide["guide<br/>fetches, keeps, builds XMLTV"]
    live["live<br/>ffmpeg, HLS, relay"]
    server["server<br/>API, feeds, web UI"]
    tvlink["tvlink"]
    db[("SQLite<br/>users, settings")]
    cache[("guide.cache")]
  end

  browser["Browser<br/>the web UI"]
  players["Players<br/>Kodi, Jellyfin, VLC"]
  tvh["tvheadend"]

  api -->|every few hours| guide
  guide <--> cache
  guide --> server
  db <--> server
  mc -->|RTP| live
  live --> server
  server -->|API, fMP4, HLS| browser
  server -->|guide.xml, playlist.m3u, MPEG-TS| players
  img -.->|loaded by the browser itself| browser
  mc -.->|rtp:// in the Telekom's network| players
  guide --> tvlink
  tvlink -->|XMLTV socket, JSON API| tvh
```

Nothing goes to the Telekom on behalf of a user: pages are answered from
memory, and only the fetch talks to the API. Pictures and logos are the
exception, the browser loads them from the Telekom's image server
directly; sendeplan only puts their addresses in its answers.

## Fetching the guide

A fetch runs at the start when the cache is old or missing, then every few
hours (6 by default, Admin → Settings), and when an admin asks for one.
The API needs no account: an anonymous session is enough.

```mermaid
sequenceDiagram
  autonumber
  participant G as guide
  participant T as MagentaTV API
  participant M as memory
  participant C as guide.cache
  participant H as tvheadend

  G->>T: Authenticate, anonymous
  T-->>G: session cookies and a CSRF token
  G->>T: AllChannel
  T-->>G: the line-up, about 2.5 MB
  loop each channel switched on, four at a time
    G->>T: PlayBillList, four days per call
    T-->>G: broadcasts with times, texts, genres, cast, pictures
  end
  G->>M: the new guide, and guide.xml built from it
  G->>C: written as gob in gzip, atomically
  opt tvheadend is set up
    G->>H: guide.xml into the grabber's socket, channels paired, logos
  end
```

It covers from six hours ago to as many days ahead as set (14 by default,
21 at most). A channel whose fetch fails keeps what the last one brought,
so one bad answer leaves no hole in the guide.

## What becomes of the data

```mermaid
flowchart TB
  lineup["Line-up<br/>channels, numbers, logos,<br/>physical channels"]
  bills["Broadcasts<br/>per channel and day"]

  lineup --> chans["Channels<br/>id, name, logo, HD and SD streams:<br/>multicast group, source, encrypted or free"]
  bills --> progs["Programmes<br/>start and stop (UTC), title, subtitle, text,<br/>genres, season and episode, cast, picture"]

  chans --> choice{"switched on<br/>(Admin → Channels)"}
  choice --> data["The guide in memory"]
  progs --> data

  data --> api["Pages: now, grid, a channel's day,<br/>search, details, other dates"]
  data --> xmltv["guide.xml<br/>XMLTV, ids id.telekom.de,<br/>plain and gzipped"]
  data --> m3u["playlist.m3u<br/>the best free stream per channel:<br/>rtp:// or through sendeplan"]
```

- **Channels:** each channel of the line-up has physical channels, its
  streams: HD or SD, free or encrypted, with a multicast group and source.
  The playlist takes the best free one (HD before SD); encrypted channels
  stay in the guide but cannot be watched.
- **Ids:** a channel's XMLTV id and `tvg-id` is the Telekom's content id
  with `.telekom.de` appended. It stays when a channel is renamed, so
  players keep their pairing.
- **Programmes:** times are kept in UTC and shown in the browser's time
  zone. Search folds case and umlauts and looks at titles and subtitles,
  and on request at the texts.
- **Pictures:** sendeplan keeps only their addresses. The browser asks
  the Telekom's image server for them, which scales them to the size
  needed.

## What is kept where

```mermaid
flowchart LR
  subgraph disk["On disk, in SENDEPLAN_DATA"]
    db[("sendeplan.db, SQLite<br/>users and password hashes (Argon2id)<br/>sessions, settings, the feed key<br/>channels switched on, the fetches")]
    gc[("guide.cache<br/>the last fetch, gob in gzip")]
  end

  subgraph ram["In memory"]
    guide["the guide<br/>line-up and broadcasts"]
    doc["guide.xml<br/>plain and gzipped"]
    segs["HLS segments<br/>while someone watches"]
  end

  subgraph browser["In the browser"]
    bc["pages already seen<br/>reloaded in the background"]
    ls["local storage: volume,<br/>last channel, theme"]
  end

  gc -->|at the start: served at once| guide
  guide -->|after each fetch| gc
  guide --> doc
```

A restart serves the guide from the cache at once and fetches anew only
when it is due. Deleting `guide.cache` costs one fetch, nothing else.

## Watching

The streams are multicast in the Telekom's network: whoever wants one
joins its group, as a MagentaTV receiver does. sendeplan joins for its
clients and hands the stream on in the form each one plays.

```mermaid
flowchart LR
  mc["Multicast group<br/>RTP with MPEG-TS"]

  subgraph live["live"]
    hold["hold<br/>keeps the group joined<br/>a while after the last viewer"]
    ff["ffmpeg per viewer<br/>video: HD copied, SD to H.264<br/>audio: AAC"]
    hls["ffmpeg per channel<br/>2-second segments in memory"]
    relay["relay<br/>RTP header off,<br/>one socket per channel"]
  end

  mc --- hold
  mc --> ff -->|"fragmented MP4, /live/{id}"| b["Browsers"]
  mc --> hls -->|"HLS, /hls/{id}/index.m3u8"| s["Safari, iPhone, iPad"]
  mc --> relay -->|"MPEG-TS, /stream/{id}"| p["Kodi, Jellyfin, VLC,<br/>tvheadend"]
```

- **Browsers** get fragmented MP4, which a `<video>` element plays as it
  arrives. HD video passes through untouched; SD is often interlaced and
  is made progressive H.264, which costs about a third of a CPU core.
  Audio becomes AAC, because browsers play no MP2, AC-3 or E-AC-3.
- **Safari** plays no endless MP4 and gets HLS: one ffmpeg per channel
  writes short segments into memory, shared by everyone watching it.
- **Players** get the stream as it is, MPEG-TS over HTTP, without ffmpeg:
  the relay takes the RTP header off each packet. In the Telekom's network
  they can also join the multicast themselves (`rtp://` in the playlist).
- **Hold:** a join right after a leave brings no picture for about six
  seconds. sendeplan therefore stays in the group a little after the last
  viewer left, so reloading or zapping back is quick.
- **Limits:** Admin → Settings sets how many streams may run at once. A
  browser tab has one stream at a time: a new one ends its last one, so
  zapping never fills the limit.

In the browser the player lives outside the pages. It goes on small in
the corner when you leave the watch page, and when the connection breaks
off it connects anew by itself (after 1, 2, 4 … at most 15 seconds, at
once when the network is back), for up to two minutes.

## The browser side

The web UI is a SvelteKit app, built to static files and embedded in the
binary. It talks to sendeplan through a typed API (ConnectRPC, the
definitions are in `proto/`).

```mermaid
sequenceDiagram
  participant U as Web UI
  participant S as sendeplan
  participant I as Image server

  U->>S: Now, Grid, Search, Programme (Connect, JSON)
  S-->>U: answered from memory
  U->>I: pictures and logos
  loop every minute, and when the tab comes back
    U->>S: ListChannels, with the time of the last fetch
    S-->>U: the channels and when the guide was fetched
    Note over U: a newer fetch: the pages seen are reloaded in the background
  end
```

Pages already seen show at once from the browser's cache and are reloaded
in the background when they are older than a few minutes or the guide was
fetched anew.

## tvheadend

tvheadend is optional. With it, sendeplan hands over the guide, pairs the
channels and schedules recordings; tvheadend records, does timeshift and
serves its own clients.

```mermaid
flowchart LR
  fetch["A fetch is done"] --> sock["guide.xml into the socket<br/>of the External: XMLTV grabber"]
  fetch --> pair["pair channels<br/>by stream address, else by name"]
  pair --> link["link tvheadend's channels<br/>to the guide, logos if chosen"]
  rec["Record, by an admin"] --> dvr["an entry in tvheadend's DVR<br/>through its JSON API"]
  tvh["tvheadend's recordings"] -.->|read in the background| marks["recording and scheduled<br/>marks in the guide"]
```

sendeplan never waits for tvheadend: the recording marks are read in the
background and a page shows the last known state, so a hung tvheadend
does not hold up the guide.

## Who may do what

```mermaid
flowchart TB
  req["A request"] --> session{"signed in?"}
  session -->|viewer| view["guide, search, watching, feeds"]
  session -->|admin| admin["all of it, plus channels,<br/>users, settings, recordings"]
  session -->|no| what{"what is asked?"}
  what -->|a feed or stream| feed{"feed key in the address,<br/>or a network from Settings?"}
  feed -->|yes| ok["served"]
  feed -->|no| no["refused"]
  what -->|a page| guest{"guest access<br/>for this address?"}
  guest -->|yes| view
  guest -->|no| login["sign in"]
```

Passwords are stored as Argon2id hashes, sessions in an HttpOnly cookie.
Every API procedure names the role it needs, and the server refuses a
procedure it does not know. Behind a reverse proxy, sendeplan takes the
client's address from `X-Forwarded-For` only when the proxy is in the list
of trusted proxies.
