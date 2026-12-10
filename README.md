# sendeplan

A TV guide for the Telekom's IPTV (MagentaTV) in Germany, with live TV in
the browser and feeds for the players you already have. One binary (or one
container), no account, no cloud.

![What runs now on every channel](docs/screenshots/now.webp)

- **Guide:** now on, 20:15 and 22:00 for every channel; a schedule grid;
  search with genres; each broadcast with picture, cast and other dates.
  Up to 21 days ahead, refreshed every few hours.
- **Watch in the browser:** the free channels, on the desktop and on the
  iPhone (HLS), in a player of its own that goes on small in the corner
  while you browse the guide and takes up a broken stream by itself. Needs
  ffmpeg; it only remuxes HD, SD costs a third of a core.
- **Feeds for players:** `guide.xml` (XMLTV) and `playlist.m3u` for Kodi
  (IPTV Simple), Jellyfin, Plex, VLC or tvheadend, either with the
  multicast addresses (players in the Telekom's network) or through
  sendeplan over HTTP (players anywhere).
- **tvheadend (optional):** hands the guide to its XMLTV grabber, pairs its
  channels, sets the logos, and shows and schedules its recordings.
- **Users:** viewers watch and search, admins also choose the channels,
  manage users and settings and schedule recordings. English and German.

> sendeplan is not made by, nor connected to, Deutsche Telekom. It reads the
> line-up and guide from the API the MagentaTV web app uses, which may change
> at any time. It decrypts nothing: encrypted channels stay in the guide but
> cannot be watched.

## Screenshots

The schedule, a broadcast, the player and the small player that goes on
while you browse; the [tour](docs/tour.md) shows every page. The UI speaks
English and German (here: German). How it works inside, with diagrams:
[architecture](docs/architecture.md).

<table>
  <tr>
    <td><img src="docs/screenshots/grid.webp" alt="The schedule"></td>
    <td><img src="docs/screenshots/details.webp" alt="A broadcast's details"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/watch.webp" alt="Watching in the browser"></td>
    <td><img src="docs/screenshots/mini-player.webp" alt="The small player over the schedule"></td>
  </tr>
</table>

<p>
  <img src="docs/screenshots/phone-now.webp" width="32%" alt="Now on a phone">
  <img src="docs/screenshots/phone-grid.webp" width="32%" alt="The schedule on a phone">
  <img src="docs/screenshots/phone-details.webp" width="32%" alt="A broadcast on a phone">
</p>

## Requirements

- A Telekom MagentaTV (IPTV) line. The streams are multicast from the
  Telekom's network: the machine running sendeplan must be able to join the
  groups, as a MagentaTV receiver does (usually: it sits in the LAN behind
  the Telekom's router). The guide works anywhere.
- For watching in the browser: ffmpeg (in the image).

## Run it

With Docker (see [compose.example.yml](compose.example.yml)); the image is
for amd64, arm64 and armv7:

```sh
docker run -d --name sendeplan --network host \
  -e SENDEPLAN_ADMIN_PASSWORD=change-me-please \
  -v sendeplan:/data ghcr.io/avrilogic/sendeplan:latest
```

Host networking is needed for the multicast; a bridged container gets none.
Open `http://<host>:8080` and sign in as `admin`. Without
`SENDEPLAN_ADMIN_PASSWORD` the first start makes a random password and logs
it.

Without Docker: a binary for Linux (amd64, arm64, armv7) from the
[releases](https://github.com/avrilogic/sendeplan/releases), with the UI
inside; ffmpeg from the system for watching in the browser. Or build it:
`make build` (needs Go and Node), then `bin/sendeplan`.

| Variable | Default | |
| --- | --- | --- |
| `SENDEPLAN_LISTEN` | `:8080` | address to listen on |
| `SENDEPLAN_DATA` | `data` (`/data` in the image) | database and guide cache |
| `SENDEPLAN_ADMIN_PASSWORD` | random, logged | password of `admin`, first start only |
| `SENDEPLAN_FFMPEG` | `ffmpeg` | ffmpeg to use for watching in the browser |

Everything else is set in the UI (Admin → Settings). A forgotten password:
`sendeplan passwd NAME` (reads it from stdin or `SENDEPLAN_PASSWORD`).

## Feeds

Admin → Status lists the addresses to copy:

- `/guide.xml` — the guide of the channels switched on, XMLTV, gzipped when
  the client takes it. Channel ids are `<id>.telekom.de`.
- `/playlist.m3u` — the channels with `rtp://` multicast addresses, the
  best free stream each (`?all=1`: every free stream).
- `/playlist.m3u?streams=http` — the same through sendeplan
  (`/stream/<id>`, MPEG-TS), for players outside the Telekom's network or
  without multicast.

The feeds open without a key to the networks in Settings (by default only
this machine) and to everyone with `?key=<feed key>`. Behind a reverse proxy
every client has the proxy's address: use the key.

## tvheadend

sendeplan does not need tvheadend. With it, tvheadend records, does
timeshift, and serves its own clients; sendeplan gives it the guide.

1. In tvheadend: Configuration → Channel/EPG → EPG Grabber Modules: enable
   **External: XMLTV**. Its socket is `epggrab/xmltv.sock` in tvheadend's
   config directory.
2. In sendeplan: Settings → tvheadend: its URL, a user with admin rights,
   and the socket path as sendeplan sees it (mount the config directory into
   the container). **Test** shows how many channels paired.

Channels pair by their stream URL (the IPTV mux), else by name. After every
fetch sendeplan pushes the guide, links tvheadend's channels to it and, if
chosen, sets their logos.

## Develop

```sh
make dev                 # API on 127.0.0.1:8080, admin / dev-password
cd web && npm run dev    # the UI with hot reload, proxying to it
make check               # gofmt, vet, tests, buf lint, svelte-check, prettier
make gen                 # after changing proto/
```

Go, ConnectRPC (`proto/`), SQLite; the UI is SvelteKit 3 with Svelte 5 and
shadcn-svelte, built static and embedded in the binary. How the parts fit
together: [docs/architecture.md](docs/architecture.md).

CI runs `make check` on every push and pull request. A tag `v*` makes a
release: `make dist` builds the archives, and the image goes to
`ghcr.io/avrilogic/sendeplan` (tags `1.2.3`, `1.2`, `latest`).

## License

MIT, see [LICENSE](LICENSE).
