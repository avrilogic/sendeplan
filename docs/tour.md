# A tour of sendeplan

The pages one by one. The UI speaks English and German; the pictures show
it in German, with the dark theme (the light one follows below).

## Now

What runs on every channel: picture, title, time, how far it is, and what
follows. The round button plays the channel in the browser; admins with
tvheadend get a record button on the picture as well. The filter finds a
channel, **20:15** and **22:00** show the evening of any day.

![Now](screenshots/now.webp)

## The schedule

Hours across, channels down, the red line is now. The buttons jump to a
time of day, the menu to another day. Resting on a broadcast shows its
picture and text; a click opens it, a right click (a long press on a touch
screen) offers to watch it, record it, or open the channel's day.

![The schedule](screenshots/grid.webp)

![A broadcast on hover](screenshots/grid-hover.webp)

![The menu of a broadcast](screenshots/grid-menu.webp)

## A broadcast

The details open over the page (from below on a phone): picture, text,
genres, season and episode, cast and crew, and the other dates of the same
broadcast. Every broadcast has its own address, `/p/<channel>/<id>`, which
opens it on a page of its own.

![A broadcast's details](screenshots/details.webp)

## A channel's day

One channel from morning to night; what runs now is marked.

![A channel's day](screenshots/channel.webp)

## Search

Titles, and with one switch the descriptions too, across all channels and
days in the guide; a genre narrows it down.

![Search](screenshots/search.webp)

## Watching

The free channels play in the browser (HLS on Safari and the iPhone). The
player has controls of its own: play and pause, volume, back to live, the
broadcast's progress, channel up and down, picture in picture and full
screen. Keys: <kbd>Space</kbd> or <kbd>K</kbd>, <kbd>M</kbd>, <kbd>F</kbd>,
<kbd>↑</kbd> / <kbd>↓</kbd>. The list beside it switches channels.

![Watching](screenshots/watch.webp)

Leaving the page, the player goes on small in the corner, on every page,
without a break in the stream. A click takes it back, the × closes it.
When the connection breaks off (a phone between Wi-Fi and mobile data, a
tab back from the background), it connects anew by itself and goes on live.

![The small player over the schedule](screenshots/mini-player.webp)

## On a phone

The same pages, laid out for a narrow screen; the menu sits behind the
button at the top left.

<p>
  <img src="screenshots/phone-now.webp" width="32%" alt="Now on a phone">
  <img src="screenshots/phone-grid.webp" width="32%" alt="The schedule on a phone">
  <img src="screenshots/phone-details.webp" width="32%" alt="A broadcast on a phone">
</p>

## Light

The theme follows the system, or what each user picks in the user menu.

![Now, light](screenshots/now-light.webp)

![The schedule, light](screenshots/grid-light.webp)

## Administration

**Status:** the guide (channels, broadcasts, the days it covers), the last
and next fetch, ffmpeg and tvheadend, the feed addresses for players, and
the streams open right now.

![Status](screenshots/admin-status.webp)

**Channels:** the Telekom's line-up; the channels switched on are in the
guide, the channel list and `guide.xml`. Each shows whether its HD and SD
streams are free or encrypted.

![Channels](screenshots/admin-channels.webp)

**Settings:** how many days ahead and how often to fetch, how many streams
may run at once, who may look in without signing in, the reverse proxies to
trust, and tvheadend.

![Settings](screenshots/admin-settings.webp)

**Users:** viewers watch and search; admins also do all of the above.

![Users](screenshots/admin-users.webp)
