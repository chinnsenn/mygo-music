# Versebay

Versebay is chinnsenn's independent fork of MyGo Music, a native desktop music player written in Go with MyGo and built without a WebView. It plays local files out of the box. Plugins add streaming services and other music sources. [Upstream MyGo Music](https://github.com/egoist/mygo-music) · [MyGo framework](https://github.com/egoist/mygo)

## What's different in this fork

- Enable **Cross-Source Lyrics** in Now Playing when a song has no synced lyrics, or go to **Settings › Experiments**. Versebay sends song details to the configured lyrics services to look for a match. Choose the order in which it tries NetEase Cloud Music, QQ Music and Kugou, or use **Search Lyrics…** to preview and save a match.
- With [Adjust Lyric Timing…](#lyric-timing), drag the lyrics or tap a line to adjust their timing without moving playback. Adjustments are saved for each song and lyric version.
- On macOS, turn on **Settings › Notch Player › Show Scrolling Lyrics** to see the current and next lyric lines. The lyrics move with the cover and spectrum meter as the player opens and closes.
- Plugins can add an **All** tab for mixed search results and a **Videos** tab for results that play as audio. YTM Go (`ytm-go`), the YouTube Music plugin, supports both. [YTM Go repository](https://github.com/chinnsenn/mygo-music-youtube-music)

## Features

- Local files (MP3, FLAC, Ogg Vorbis, WAV, and ALAC, FLAC or AAC in .m4a and .aac) with tags, covers and `.lrc` lyrics
- Playlists, liked songs, search, albums and artists
- Now Playing with lyric stage styles, cover wall, queue, shuffle and repeat
- Notch player on macOS, tray, media keys
- Audio cache, fades on pause and seek, loudness normalization
- Session restore
- Podcast captions, written down on the device as episodes play
- English and Simplified Chinese
- Plugins can add accounts, catalogs, podcasts, stations, comments and pages of their own
- Coding agents, as Claude Code, Codex and Cursor, can put music on, queue it, read lyrics, like songs and make playlists, over MCP

## Build

```bash
go tool mygo dev     # run in development
go tool mygo build   # package into build/
go test ./internal/...
```

macOS builds use ad hoc signing and skip notarization. Versebay releases are installed manually. See the release packaging instructions for `chinnsenn/mygo-music`. [Releasing](RELEASING.md)

## Moving from MyGo Music

On first launch, Versebay copies settings, the local library, playback position and queue, and saved lyric choices and offsets from MyGo Music when that data is available. Versebay and Versebay Dev import from their corresponding MyGo Music editions and store their data separately.

Plugin binaries, sign-ins and permission grants stay with MyGo Music. Reinstall plugins, sign in again and approve their permissions in Versebay. The original data stays in place. If a file operation prevents the import, startup reports the error and retries on the next launch.

On macOS, `scripts/reset.sh` clears Versebay Dev data and prevents another import. Use `scripts/reset.sh --release` for Versebay. Add `--songs` to remove cached songs as well.

## Coding agents

Ask Claude Code, Codex, Cursor or any MCP agent to put something on while you work, play a song next, tell you about the song playing, or make a playlist. **Settings › Coding Agents** adds Versebay to Claude Code, Codex, Cursor and VS Code with a click, and shows which agents are connected and what they did lately. Turn off access in the same settings page. [Model Context Protocol](https://modelcontextprotocol.io)

To add the `versebay` server by hand, run the app's executable with `mcp`.

```bash
claude mcp add --scope user versebay -- "/Applications/Versebay.app/Contents/MacOS/Versebay" mcp
codex mcp add versebay -- "/Applications/Versebay.app/Contents/MacOS/Versebay" mcp
```

```json
{
  "mcpServers": {
    "versebay": { "command": "/Applications/Versebay.app/Contents/MacOS/Versebay", "args": ["mcp"] }
  }
}
```

For Claude Code to use it without asking each time, allow `mcp__versebay` in `/permissions`. On Windows and Linux, use the path to the app's executable. The command speaks MCP on stdio. Its first call opens the app in the background if needed and connects to it over a local socket.

| Tool | |
| --- | --- |
| `get_now_playing` | the song, playing or paused, how far in, the line being sung, volume, shuffle, repeat and what's next |
| `control_playback` | play, pause, next, previous, seek, volume, shuffle, repeat |
| `search` | songs, albums, artists, playlists or podcasts, in every source or one |
| `play` | songs, an album, a playlist, an artist, a podcast or a station by ref, or the best match for a query: now, next, or at the end of the queue |
| `get_queue`, `edit_queue` | the queue around the song playing; jump, remove or clear |
| `get_lyrics` | the song's lyrics with their times, the line being sung marked |
| `like` | likes or unlikes the song playing, or one by ref |
| `get_library` | your playlists, liked songs, saved albums, stations, podcasts or recent songs |
| `get_details` | an album's, playlist's, artist's or podcast's songs |
| `create_playlist`, `edit_playlist` | makes a playlist of songs, adds, removes and renames |
| `list_sources` | the sources, who's signed in, what each can do |
| `show_app` | brings the window up, on Now Playing, its lyrics or the queue |

What they find comes with refs, as `track:local:42` or `playlist:netease:123`, which the others take. There are prompts too, which agents that show them offer as slash commands, as `/mcp__versebay__vibe` in Claude Code: `vibe` puts on music that suits the work at hand, `make_playlist` builds a playlist around a theme, and `whats_playing` tells you about the song playing.

## Lyric timing

If a song's timed lyrics run ahead of or behind the singing, open the current song's **More > Adjust Lyric Timing…**. In Lyrics, drag the words up to make them appear earlier or down to make them appear later. The guide uses the playback time when you press, so the music can keep playing while you adjust. Release to save and resume following the song. Click a line to align its start to the playback time when you pressed it.

In Stage, use the slider or the earlier and later buttons. In either view, the arrow keys adjust timing by 0.1 seconds, or by 1 second with Shift. You can shift the lyrics up to 10 seconds in either direction. **Reset** restores the original timing for this lyric version. **Undo** or **⌘Z** reverses the last change in the current timing session. Choose **Done** or press Escape to return to the tabs.

You can also right-click a lyric and choose **Align This Line to Now** (此刻唱到这一句). The line aligns to the playback position at the instant you right-click, to the millisecond. Now Playing briefly shows the resulting adjustment. Adjustments are saved locally for each song and lyric version, survive restarts, and return when you switch back to that version. They work for source lyrics even with Cross-Source Lyrics off, and do not change audio playback. Podcast captions are not adjusted.

## Podcast captions

Episodes are written down on the device as they play. Versebay downloads the sherpa-onnx libraries and Qwen3-ASR when the listener asks for captions. The libraries come from the upstream MyGo Music `sherpa-onnx-2.0.1` prerelease. [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) · [Upstream runtime assets](https://github.com/egoist/mygo-music/releases/tag/sherpa-onnx-2.0.1)

## Plugins

If an update changes a plugin's ID, Versebay asks before installing it as a new plugin. The previous plugin stays installed with its own sign-in and permissions.

A plugin is a folder in the app's `plugins` directory (Plugins in the sidebar > + > Show Plugins Folder) with a `plugin.json` and one JavaScript or TypeScript file. Plugins in the sidebar lists those others published on GitHub, the repositories with the `mygo-music-plugin` topic, to install with a click; or install one with its + from GitHub, by its repository or its address, or from its folder or a zip of it on this computer, or drop the folder in by hand. Remove one from its ⋯ menu there. Plugins written entirely in JavaScript or TypeScript run on every supported platform without a build step. Plugins that use platform helpers need the corresponding packages. [`examples/demo-plugin`](examples/demo-plugin) does everything a plugin can with made-up data: copy it to start.

```json
{
  "id": "example",
  "name": "Example",
  "version": "1.0.0",
  "minAppVersion": "0.1.8",
  "main": "index.js",
  "icon": "icon.png",
  "playback": "stream",
  "permissions": { "network": ["api.example.com"] },
  "settings": [{ "key": "apiKey", "label": "API Key", "help": "From your account page", "link": "https://example.com/keys" }],
  "navigation": [
    { "builtin": "home" },
    { "title": "Charts", "page": "charts", "icon": "chart" },
    { "title": "Stations", "builtin": "stations" }
  ]
}
```

```js
export async function search({ query, kind, offset }) {
  const res = await fetch(`https://api.example.com/search?q=${encodeURIComponent(query)}&type=${kind}&offset=${offset}`, {
    headers: { authorization: `Bearer ${host.setting("apiKey")}` },
  });
  return { tracks: (await res.json()).items.map(toTrack), more: false };
}

export function stream({ id, quality }) {
  return { url: `https://api.example.com/audio/${id}.mp3`, type: "mp3" };
}
```

Export a function for each thing the plugin does. Each takes one object of parameters and returns a value or a promise. What it doesn't export, the app leaves out of its pages.

| Export | Parameters | Returns |
| --- | --- | --- |
| `signIn`, `signOut`, `account` | | `{id, name, imageUrl, page}`; `account` returns `null` when signed out. `page` is a `browse` page of the listener's own, which the account menu opens as My Page |
| `setSetting` | `{key, value}` | |
| `home` | | `Browse` |
| `browse` | `{page}` | `Browse` |
| `search` | `{query, kind, offset}`, where `kind` is `tracks`, `albums`, `artists`, `playlists` or `shows` | `{tracks or albums or ..., more}` |
| `searchAll` | `{query, offset}` | `{sections: [Section], more}` |
| `searchVideos` | `{query, offset}` | `{tracks: [Track], more}` |
| `suggest` | `{query}` | `[string]` |
| `recent` | | `[Track]` |
| `played` | `{id}` | |
| `liked` | `{offset}` | `{tracks, more}` |
| `isLiked` | `{ids}` | `{id: bool}` |
| `like`, `likeEpisode` | `{id, on}` | `like` likes a song, and `likeEpisode` an episode: without it, episodes show no heart |
| `album` | `{id}` | `{album, tracks}` |
| `artist` | `{id}` | `{artist, tracks, albums}` |
| `saveAlbum`, `followArtist`, `savePlaylist`, `subscribeShow` | `{id, on}` | |
| `savedAlbums` | `{offset}` | `{albums, more}` |
| `playlists` | | `[Playlist]` |
| `playlist` | `{id}` | `Playlist` with `tracks` |
| `createPlaylist` | `{name}` | `Playlist` |
| `renamePlaylist` | `{id, name}` | |
| `deletePlaylist` | `{id}` | |
| `addToPlaylist`, `removeFromPlaylist` | `{id, trackIds}` | |
| `movePlaylistTrack` | `{id, from, to}` | |
| `shows` | | `[Show]` |
| `show` | `{id, offset}` | `{show, episodes, more}` |
| `stations` | | `[Station]` |
| `stationNext` | `{id}` | `[Track]` |
| `comments` | `{trackId, offset}` | `{comments, total, more}` |
| `likeComment` | `{trackId, commentId, on}` | |
| `postComment` | `{trackId, text}` | `Comment` |
| `lyrics` | `{id}` | `{lrc, translation}`, or `{lines}` with timed `words` |
| `stream` | `{id, quality}` | `{url, type, headers, size, gain, peak}`, where `type` is `mp3`, `flac`, `ogg`, `wav`, `m4a` (ALAC, FLAC or AAC-LC, whole or in fragments as a DASH stream serves it) or `aac` (AAC-LC in ADTS) |
| `remotePlay` | `{ids, start, position}` | |
| `remotePause`, `remoteResume` | | |
| `remoteSeek` | `{position}` | |
| `remoteVolume` | `{percent}` | |
| `remoteState` | | `{playing, trackId, position, duration, volume, device}` or `null` |
| `remoteDevices` | | `[{id, name, active}]` |
| `remoteUse` | `{deviceId}` | |

The shapes are in [`internal/music/music.go`](internal/music/music.go) by their JSON names. Times are in milliseconds. A `Browse` is `{title, subtitle, imageUrl, description, sections}`: with an `imageUrl`, such as a listener's avatar, it's headed round, as an artist's page is, and `description` goes under the title a line to each line. A section can hold `tracks`, `albums`, `artists`, `playlists`, `shows`, `stations`, `links` (`{title, subtitle, imageUrl, page}`), a `morePage`, and `empty`, what it says while it holds nothing. A source's first section of `tracks` leads its Home as a card of the day's songs, which opens a page of all of them, headed by the section's `pageTitle` if it has one, else its `title`, and its `subtitle` after the count of songs. A show's `publisherPage` is a `browse` page of who publishes it, which their name on the show's page opens.

Plugins can add `searchAll` and `searchVideos` alongside `search`. All opens for each new query when available and shows sections in the order returned. A section can mix result types, and Videos uses ordinary playable tracks. Both exports start at offset `0`. The next offset counts the individual results already returned, including each item in a mixed section. A playlist counts as one result. Return `more: true` when a nonempty page has a continuation.

An `imageUrl` can say where its size goes, with `{size}`, for an image server that makes pictures the size asked: `https://img.example.com/cover.jpg?param={size}y{size}` or `https://img.example.com/{size}/cover.jpg`. The app fills in how many pixels across it shows the picture at, 40 in a row and 600 in Now Playing, or 600 where nothing asks for a size. `%7Bsize%7D`, as JavaScript's `URL` writes it in a query, counts too. An app older than 0.1.20 fetches `{size}` as it is, so a plugin that gives it wants a `minAppVersion` of 0.1.20. Without it, give pictures at about 800 pixels if the service can, rather than as large as they were made: the app fetches and decodes the whole of each, a few megabytes for one thousands of pixels across, to show it in a row.

Of the `playlists`, those with `mine` are the listener's own, listed under My Playlists, and the rest are ones they saved. One that is `mine` and also `fixed`, such as the songs they liked, is kept by the source itself: the app doesn't offer to rename it, delete it, add songs to it, take them out or move them.

`navigation` is the plugin's sidebar, in its order. An entry opens a `browse` page of its own by `page`, or one of the app's by `builtin`: `home`, `liked`, `savedAlbums`, `stations` or `shows`, which can be given a `title`. Without `navigation`, the sidebar has an entry for each of the app's pages the plugin can do. Up to four stations show as a switch over one card, and more as a grid.

`icon` is a picture of the plugin in its folder, a square PNG, JPEG or WebP at least 120 pixels across, which the Plugins page shows on its card. Without one, a plugin installed from GitHub shows its owner's picture there, and one from this computer the first letter of its name.

`minAppVersion` is the oldest compatible app version. If Versebay is older, it shows the required version and stops the installation. MyGo Music versions before 0.1.8 don't read this field.

### Setting controls

Settings can declare an optional `type` to use a native control. Existing settings with only `key`, `label`, `help` and `link` keep their text fields and save on Enter or when focus leaves the field.

```json
{
  "settings": [
    { "key": "password", "label": "Password", "type": "password" },
    { "key": "history", "label": "Save listening history", "type": "boolean" },
    {
      "key": "authMode", "label": "Sign-in method", "type": "select",
      "options": [
        { "value": "", "label": "Automatic (token)" },
        { "value": "token", "label": "Token" },
        { "value": "legacy", "label": "Legacy password" }
      ]
    }
  ]
}
```

- Missing `type`, `text`, unknown types and invalid select options use the existing text editor.
- `password` masks the input and its accessibility value. It requires **Save changes**; Enter or blur does not save partial credentials. Storage remains plaintext JSON.
- `boolean` uses a switch and saves the strings `"true"` or `"false"`. An unset value appears off without writing a default. Other existing string values retain a text editor.
- `select` displays option labels but saves only their string values. Blank values are allowed. Unlisted saved values stay visible and unchanged until a declared choice is selected. Empty labels, duplicate labels or duplicate values fall back to text.
- Switch/select changes save automatically; pending writes disable the control. Failed saves offer retry or restoration of the previous value. UI saves for each source run in initiation order.

`host.setting(key)` and `setSetting({key, value})` still use strings; opening settings does not migrate or write values. Older hosts ignore `type` and `options` and render all fields as text, so plugin help must still explain text entry.

### Translating a plugin

Put the translations in `locales/<language>.json` next to `plugin.json`: `locales/zh-CN.json` for Simplified Chinese, the language the app speaks besides English. Each one maps the English text to the translation:

```json
{ "Example": "示例", "API Key": "API 密钥", "From your account page": "在你的账号页面获取", "Charts": "排行榜" }
```

The app translates the plugin's `name`, its settings' `label` and `help`, select option labels and its `navigation` titles with them. Option values are never translated. For what the plugin says itself, such as a page's titles or an error's message, `host.t(text)` answers the translation, or `text` when there's none, and `host.language()` the listener's language, `en` or `zh-CN`. Both follow the listener as they change it, and the page they're on loads again.

With `"playback": "stream"`, the app plays what `stream` answers. With `"playback": "remote"`, the plugin makes the sound itself, or has another program do so, and the app calls the `remote` functions and polls `remoteState`.

Throw an error with a `code` to say what's wrong: `signIn` prompts the listener to sign in, `setup` sends them to the plugin's settings, `unavailable` means this can't be played, and `unsupported` means the plugin doesn't do this. Any other error shows its message.

### Publishing a plugin

Put it in a public GitHub repository, with `plugin.json` at the top. The app takes the latest release: a `.zip` asset named for the platform, such as `plugin-darwin-arm64.zip`, or one named for none, or else the source. Without a release it takes the latest commit of the default branch. A new tag or commit is a new version, which shows as an update in the settings. An update asking for more permissions asks the listener again.

Add the topic `mygo-music-plugin` to the repository to list it on the Plugins page.

An install link opens Versebay, downloads the plugin and asks the listener before installing it. For YTM Go, use `versebay://install-plugin?repo=chinnsenn/mygo-music-youtube-music`. Versebay Dev uses `versebay-dev://install-plugin` with the same query.

### What a plugin can reach

A plugin has the JavaScript standard library, timers, `fetch` and its relatives, `URL`, `console` and `host`:

| | |
| --- | --- |
| `host.platform`, `host.arch` | such as `darwin`, `arm64` |
| `host.dir`, `host.dataDir` | the plugin's folder, and one for its data |
| `host.storage.get(key)`, `.set(key, value)`, `.remove(key)` | JSON values that outlive the app |
| `host.setting(key)` | what the listener filled in |
| `host.t(text)`, `host.language()` | the text in the listener's language, from the plugin's `locales`, and that language: `en` or `zh-CN` |
| `host.removeDataDir(name)` | removes a folder inside `host.dataDir` |
| `host.crypto.md5(text)` | its hash, in hex |
| `host.crypto.aesEcbEncrypt(key, text)` | AES-ECB with PKCS#7 padding, in hex, for services whose requests are made that way |
| `host.openURL(url)` | opens a web page in the listener's browser |
| `host.signInPrompt({qr, text})` | what the sign-in window shows while `signIn` goes on: a QR code to scan, and what to do |
| `host.waitForRedirect({port, path, timeout, page})` | the end of a browser sign-in: listens on `127.0.0.1` and answers the query it's redirected back with. Needs the network permission |
| `host.webSignIn({url, cookiesOf, until, userAgent})` | a sign-in on the service's own page, for one that has no other way in: the app shows `url` in a window of its own, apart from every other page and forgotten after, and once the cookies named in `until` are all there, closes it and answers `{cookie}`, the Cookie header a request to `cookiesOf` would send. `cookiesOf` has to be a host the network permission reaches. `userAgent` is what the page is told it's shown in |
| `host.spawn(command, args)` | starts a program, by a path from the plugin's folder or absolute, or a name on `PATH`. Needs the process permission to name it. Returns `{pid, write(text), closeStdin(), readLine(), wait(), kill(), errorOutput()}` |

Everything else takes a permission in `plugin.json`:

- `"network": ["api.example.com", "*.example.com"]` lists the hosts `fetch` can reach, or `["*"]` for any. Without it, `fetch` reaches nothing.
- `"requestHeaders"` are headers the app sends with what it fetches itself for the plugin, its pictures (`image`) and its songs' audio (`audio`), for a service that keeps those behind its session as well as its API:

  ```json
  "requestHeaders": [
    { "hosts": ["{setting:server}"], "kinds": ["image", "audio"], "headers": { "cookie": "music-token={storage:token}" } },
    { "hosts": ["img.example.com"], "kinds": ["image"], "headers": { "referer": "https://example.com/" } }
  ]
  ```

  `hosts` are hosts or `*.domain`, which the network permission has to reach, or `{setting:key}`, the host of the server a setting names, such as `https://nas.local:5666`, while the network permission reaches it. `*` isn't one. Without `kinds`, they go with both. In `headers`, `{setting:key}` is what the listener filled in and `{storage:key}` what the plugin keeps with `host.storage`, as each is when the request goes out: a token the plugin stores anew goes with the next one, and none is kept in a URL. A header whose value isn't there yet, as before signing in, is left out. The headers a `stream` answers come first. Neither goes on to another host a request is redirected to.
- `"process": ["bin/helper-*", "ffmpeg"]` lists the programs `host.spawn` can start, for what JavaScript can't do: a path from the plugin's folder or absolute, or a name looked up on `PATH`. A path only matches a path and a name only a name, and `*` matches within one folder, as in a glob. `["*"]`, or `true`, asks for any program, which the listener is warned about. The listener has to allow it on the Plugins page first, as a program can do anything they can. Programs end when the plugin does, and once allowed, `fetch` can reach this machine too, to talk to them. Ship one binary per platform and pick it with `host.platform` and `host.arch`.

## Credits

- [folia-major](https://github.com/chthollyphile/folia-major): the lyric stage animations

## License

AGPL-3.0. See [LICENSE](LICENSE).
