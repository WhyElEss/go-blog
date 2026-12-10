# go-blog

A small, fast, self-hosted blog: one Go binary, posts written in Markdown,
images resized on upload, an RSS feed and a simple admin panel. Built to
replace Ghost on a Raspberry Pi, where it uses about 12 MB of RAM and
renders a page in a few milliseconds.

## Features

- **Markdown editor** with a live preview rendered by the server, a toolbar
  for everything the dialect has (emphasis, highlight, code, links,
  headings, lists and task lists, quotes, code blocks, tables, dividers,
  footnotes, a table of contents, images, YouTube), ⌘S to save, and a
  warning about unsaved changes.
- **Images**: upload from the toolbar, paste from the clipboard or drop onto
  the text. Every upload is decoded, turned upright from its EXIF
  orientation, scaled to at most 1440 px on the longer side (the text
  column on a 2x screen), saved as JPEG quality 80 with 600 and 1000 px
  wide copies for `srcset`, and stripped of metadata
  (camera, GPS). JPEG, PNG
  (transparency kept), GIF (kept as is, animation included), WebP (saved as
  JPEG) and SVG.
- **Image names** follow the post's URL: the cover is `<url>-cover`, the
  pictures in the text `<url>-01`, `<url>-02` and so on (the title stands in
  while the URL field is empty), e.g. `halloween-candies-cover.jpg`,
  `halloween-candies-01.jpg`. Images uploaded on the library page or in
  Settings keep their own names.
  A picture deleted and uploaded again gets its old name back; pages
  address every upload with its upload time (`…/x.jpg?v=…`), so the new
  picture shows at once although `/img/` is cached for a year. Texts and
  fields keep the plain `/img/` address.
- **Header**: the logo (`static/logo-light.svg`, `logo-dark.svg`, vector,
  drawn by `tools/icons.swift`) and two small buttons: the other language
  (RU on English pages, EN on Russian ones) and the theme, which goes
  auto → light → dark (auto follows the system; a choice is kept in the
  browser), as on vinyl.stanislavski.me. The logos are no longer a setting.
- **Icons** in the style of the owner's other sites: `static/icon.svg`,
  `favicon-32.png`, `/favicon.ico` and a 180×180 `/apple-touch-icon.png`
  for Safari Favorites and the iOS home screen, drawn on a Mac by
  `tools/icons.swift` from the blog's record-and-maple-leaf icon (the
  leaf is traced from it). The site icon is no longer a setting.
- **Site card**: the home page, tag pages and posts without a cover share
  a 1200×630 card (`static/og.png`: "Maple & Vinyl", the tagline, the
  domain and the record-and-maple-leaf icon), drawn on a Mac by
  `tools/icons.swift` with the icons (how to run it is at the top of the
  file).
- **Covers** are 1.91:1 everywhere, the shape of link cards on Bluesky,
  Facebook and elsewhere: on the post page, in the post list and in
  `og:image` and the Bluesky card. A frame over the uploaded cover in the
  editor picks the part (centre by default); on save the blog cuts that
  part (up to 1440×756, with 600 and 1000 px copies). The upload is kept,
  so the frame can be moved later.
- **Image placement** next to the text: left, right or centre, with an
  optional caption. Floats turn into full-width images on phones.
- **Image rows**: several pictures under `[gallery]` are laid out in rows
  of one height, each tile as wide as its picture's proportions ask. The
  editor's Gallery button uploads a batch of files and inserts the block.
- **Gallery**: a click on a post's picture, cover included, opens it full
  screen to page through all of the post's pictures, using
  [PhotoSwipe](https://photoswipe.com) 5.4.4 (MIT, kept in
  `static/photoswipe/` with its licence). Without scripts the click opens
  the image itself.
- **YouTube and Apple Music**: a YouTube link on its own line becomes a
  privacy-enhanced player; an Apple Music album, playlist or song link
  becomes Apple's player.
- **Bluesky**: a box in the editor posts a link card for the post (cover,
  title, excerpt) once it is published, scheduled posts included. Signs in
  with an app password; a post is never sent twice: before posting, the
  blog looks for a post of its own that already carries the card. When
  Bluesky is unreachable or answers with a server error, it tries again by
  itself, seven times over about eight hours, and the editor shows when;
  other failures (a wrong app password) wait for the post to be saved
  again.
- **Comments elsewhere**: under every post, links to the author's Bluesky,
  Mastodon and X profiles (set in the settings; empty ones left out) and to
  the RSS feed, with the real brand marks from Simple Icons, inline.
- **Share box** under each published post: plain links that open a new
  post on Bluesky, X, Facebook or Telegram with the post's title and
  address (in the language being read), plus Copy link. On touch screens
  with a share sheet it is a single Share button that opens the phone's
  own sheet. No scripts or trackers from the networks: nothing is sent
  anywhere until the reader clicks.
- **Posts and pages**: drafts, scheduled publication, tags with their own
  pages, standalone pages (About, Contact) outside the feed. Changing the
  URL of a published post redirects the old one to it.
- **Two languages, one URL**: a post can have both an English and a Russian
  version. Readers get the one their browser asks for, can switch with the
  RU/EN buttons, and see the original when there is no translation.
- **RSS** with the full text and absolute links: `/rss/` in the default
  language, `/rss/en/` and `/rss/ru/`.
- **Light and dark** themes following the reader's system, with an optional
  separate logo for dark mode.
- **Admin panel** in English or Russian: posts, image library with usage
  counts, settings (title, description, menus, logo, icon) and a tag list
  with post counts, where a tag can be renamed or removed across all posts.
- **Sign-in** with a user name, a password and, optionally, a code from an
  authenticator app (TOTP, RFC 6238). Each code works once; changing any of
  it signs every other browser out.
- **Ghost migration**: a converter for Ghost's JSON export and an importer
  that runs the images through the same pipeline. Old `/content/images/…`
  URLs redirect to the new copies.

## Markdown

CommonMark with GitHub tables, strikethrough, task lists and bare-URL links,
plus:

```markdown
![Alt text](/img/2026/10/turntable.jpg#right "Caption under the image")

This paragraph flows around the image on the right.

![](/img/2026/10/band.jpg#left)

This one flows around the image on the left. Without a fragment, or with
#center, an image spans the text column.

[gallery]
![](/img/2026/10/lake.jpg)
![](/img/2026/10/lion.jpg)
![](/img/2026/10/stairs.jpg)

[TOC]

==Highlighted== text, ~~struck~~ text and a footnote.[^1]

[^1]: Footnotes are numbered and listed at the end of the post.

https://www.youtube.com/watch?v=gYc5zrXC52k

## A heading with its own anchor {#anchor}
```

`[TOC]` alone on its line lists the H2–H4 headings after it, nested and
linked to their anchors. `[gallery]` on its own line, with only images on
the lines right under it, makes those images a gallery; a blank line ends
it. An image becomes a figure only when it is alone in its paragraph. Raw HTML
passes through: only the admin writes posts.

## English and Russian

Every post is written in its original language and may have a translation
into the other one; the editor has a tab for each. Cover, tags, date and URL
are shared. A page is shown in:

1. the language in `?lang=en` or `?lang=ru`, which links to one version;
2. else the reader's choice from the RU/EN switch (a cookie);
3. else the first of Russian and English in the browser's `Accept-Language`;
4. else the default language from the settings.

A post without that version is shown in its original language with a note
saying so. The blog's own texts (menus, dates, buttons) follow the same
choice; menu labels and the description take a translation in the settings
(`Label | Translated label | /url/`). Pages are sent with `Cache-Control:
no-store` and `Vary: Accept-Language, Cookie`, so no cache serves one
reader's language to another.

Search engines crawl without `Accept-Language`, so every page that exists in
both languages (the post list, tag pages, translated posts) names its
`?lang=en` and `?lang=ru` addresses in `hreflang` links, with the bare URL as
`x-default`, and carries a canonical link. `/sitemap.xml`, linked from
`robots.txt`, lists the live posts and pages the same way.

Two existing posts that are translations of each other can be joined, with
the blog stopped. The second one's URL then redirects to the first one's
with `?lang=`:

```bash
docker compose stop go-blog
docker compose run --rm go-blog merge <slug> <translation-slug>
docker compose up -d
```

Pictures uploaded before they were named after their post can be renamed
the same way, with the blog stopped: each post's cover becomes
`<url>-cover`, its pictures `<url>-01`, `-02`… in the order they appear
(the original text, then the translation), and every reference to them
follows. The old URLs redirect to the new ones. `-n` only prints the
plan.

```bash
docker compose stop go-blog
docker compose run --rm go-blog rename-images -n
docker compose run --rm go-blog rename-images
docker compose up -d
```

Pictures uploaded with earlier settings (2000 px, quality 84, a 1400 px
copy) are brought to the current ones the same way. The new copies are
made from the stored full copy, since the upload itself is not kept;
names stay, and a copy that is no longer made redirects to the next larger
one, or to the full copy. GIF and SVG are left as they are. `-n` prints
every image with its old and new size and changes nothing.

```bash
docker compose stop go-blog
docker compose run --rm go-blog recompress-images -n
docker compose run --rm go-blog recompress-images
docker compose up -d
```

Cut covers are made when a post is saved. For covers saved before that,
or after restoring images, make them in one go (each cut around the
centre until its frame is moved in the editor); this writes only image
files, so the blog may keep running. Copies no post needs any more are
removed.

```bash
docker compose run --rm go-blog make-cards
```

## Running it

The host needs only Docker. CI publishes every commit on `main` as
`ghcr.io/whyeless/go-blog:<7-char commit>` (and `:latest`) for linux/arm64
and linux/amd64; `BLOG_TAG` in `.env` picks the version.

```bash
mkdir ~/go-blog && cd ~/go-blog
curl -O https://raw.githubusercontent.com/WhyElEss/go-blog/main/docker-compose.yml
curl -o .env https://raw.githubusercontent.com/WhyElEss/go-blog/main/.env.example
docker compose pull
docker compose run --rm -it go-blog hashpw   # paste the line into .env
docker compose up -d
```

Then open `http://<host>:8096/admin/`. Data lives in the `go-blog_data` volume:
`blog.json` (posts, settings, image records), `session.key` and `images/`.

To update: set `BLOG_TAG` in `.env` to the new commit, then
`docker compose pull && docker compose up -d`. A local build still works:
`docker build -t go-blog:local .`.

### Moving from the `blog` names

Until December 2026 the compose project, container, volume and network were all called `blog`. They are `go-blog` now, and the data volume is `go-blog_data`. An install made with the old file keeps its posts in `blog_data`, which the new file does not use. Copy it once, with the old files still in place:

```bash
docker compose down                       # the old project, still named blog
docker volume create go-blog_data
docker run --rm -v blog_data:/from:ro -v go-blog_data:/to alpine cp -a /from/. /to/
curl -O https://raw.githubusercontent.com/WhyElEss/go-blog/main/docker-compose.yml
docker compose up -d
```

Keep `blog_data` until the blog is checked; `docker volume rm blog_data` afterwards.

### Configuration (`.env`)

| Variable | Meaning |
|---|---|
| `ADMIN_PASSWORD_HASH` | Required: the first password. Made by `blog hashpw`. |
| `ADMIN_USER` | The first user name, `admin` by default. |
| `ADMIN_UI` | `off` leaves out `/admin/` (404) and the password, for a standby copy of another install. |
| `BASE_URL` | Public origin, e.g. `https://blog.example.com`: absolute links in RSS, link previews, the canonical links, robots.txt and the sitemap. Set it on any public install; without it the request's host name stands in. With it, a request under any other host name (a standby copy's own hostname, the LAN address) gets `X-Robots-Tag: noindex`. |
| `HOST_PORT` | Host port, 8096 by default. |
| `TZ` | Time zone for publication dates, e.g. `America/Toronto`. |
| `TRUST_PROXY_HEADERS` | `true` behind Cloudflare: the login rate limit reads `CF-Connecting-IP`. |
| `BLUESKY_HANDLE` | Optional. The Bluesky account that announces new posts. |
| `BLUESKY_APP_PASSWORD` | Its app password (Settings → App passwords in Bluesky), never the account password. |
| `BLUESKY_SERVICE` | The account's server, `https://bsky.social` by default. |

### Backups

[`tools/backup.sh`](tools/backup.sh) archives the data volume together with
`docker-compose.yml` and `.env`, while the blog keeps running, and keeps the
ten newest archives. Run it from cron:

```
30 3 * * * /bin/bash /home/you/cron-tasks/backup.sh
```

Restore with the blog stopped:

```bash
docker compose stop go-blog
docker run --rm --user 0 -v go-blog_data:/data -v ~/go-blog-backups:/b:ro \
  --entrypoint sh go-blog:local -c 'cd /data && tar -xzf /b/<archive> --strip-components=1 data/'
docker compose up -d
```

### A standby copy

A second install can serve the same blog from another machine, ready to take
over. Give it `ADMIN_UI=off` and no `BLUESKY_*`: an admin panel there would
edit a copy that the next refresh overwrites, and two senders would announce
every post twice. Keep its data volume an exact copy of the primary's, for
instance by mirroring it with `rsync -a --delete` into a folder on the
standby and copying that into the standby's volume with its blog stopped
(the blog reads `blog.json` only at start); the volume is safe to read
while the primary runs, as for backups. Switching is
then a matter of where the hostname points. On the day it takes over for
good, set `ADMIN_UI` back and add the Bluesky lines: the user name, password
and 2FA came over in `auth.json`.

### Signing in

`ADMIN_USER` and `ADMIN_PASSWORD_HASH` are the first account. The admin's
Security page then changes the user name and password and turns on
two-factor sign-in; that is kept in `auth.json` in the data volume and wins
over `.env`. Locked out, for instance with the phone lost:

```bash
docker exec go-blog rm /data/auth.json /data/session.key && docker restart go-blog
```

brings back the `.env` account without the second factor and signs every
browser out.

## Moving from Ghost

1. In Ghost, Settings → Labs → Export your content (JSON).
2. Convert it: `python3 tools/ghost2md.py ghost-export.json > import.json`.
3. Copy Ghost's `content/images` folder next to it and import into the
   blog's data volume, with the blog stopped:

```bash
docker compose stop go-blog
docker compose run --rm -v "$PWD/import.json:/import.json:ro" \
  -v "$PWD/ghost-images:/ghost-images:ro" blog import /import.json /ghost-images
docker compose up -d
```

Posts keep their slugs, so `/{slug}/` links keep working. Posts whose slug
already exists are skipped, so the import can be run again.

## Development

Go 1.27. `go test ./...` covers the Markdown dialect, the image pipeline
(resizing, EXIF orientation, SVG), the admin flow and the feed. CI runs
gofmt, vet, the tests with the race detector, an arm64 build and
`govulncheck`. The image is Alpine 3.24 with the binary, which carries its
own time zones (`TZ=` needs no tzdata); it is cross-compiled for arm64
and amd64, nothing in it runs under emulation.

On `docker stop` the blog finishes the requests in progress and any
Bluesky announcement under way before it exits.
