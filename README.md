# mstdn.vim

Mastodon client for Vim/Neovim, on [goda.vim](https://github.com/Shougo/goda.vim).

![out](https://github.com/gw31415/mstdn.vim/assets/24710985/fd1b5df0-44cb-4b32-b83a-f756d493d7f7)

- A timeline is a buffer: `:edit mstdn://alice@mstdn.jp/home`.
- Statuses come in real time, and only the lines that change are redrawn:
  the cursor stays on its status.
- `K` shows a status in full in a popup, with the thumbnails of its images;
  `<LocalLeader>e` shows one in full in the free space of the screen (Vim's image
  popups, Neovim's `vim.ui.img`, or the kitty graphics protocol).
- A key of Vim is taken only for what it means in Vim (`<CR>` opens, `K`
  looks up, `gx` opens the URL); the other actions are under `<LocalLeader>`
  with the keys of the web UI of Mastodon (`\r` reply, `\f` favourite, `\b`
  boost, `\e` media, `\x` CW, `\n` post). `<F1>` lists them.
- The connection is kept alive and comes back by itself.

## Requirements

- Vim 9.1+ or Neovim 0.11+ (as goda.vim)
- [goda.vim](https://github.com/Shougo/goda.vim)
- Go 1.26+ (goda.vim builds the binary of mstdn.vim the first time; run
  `:call goda_mstdn#build()` to build it again)

Images need one of:

- Vim with `+image` (its image popups)
- Neovim with `vim.ui.img` (0.13+)
- A terminal with the kitty graphics protocol: kitty, Ghostty, WezTerm,
  Konsole... (not in tmux)

## Installation

```vim
call dein#add('Shougo/goda.vim')
call dein#add('gw31415/mstdn.vim')

" Optional: a window to write a status in
call dein#add('gw31415/mstdn-editor.vim')
```

[mstdn-imgview.vim](https://github.com/gw31415/mstdn-imgview.vim) is not
needed any more: mstdn.vim shows the images itself.

## Usage

### Login

Get an access token in the settings of your server ("Development", with the
scopes read and write), then:

```vim
:call mstdn#user#login('mstdn.jp')
```

It asks for the token (not shown, nor kept in the history). The timelines
opened before then load.

The tokens are kept in plain text in
`$XDG_CACHE_HOME/mstdn.vim/users.json` (`~/.cache/mstdn.vim/users.json`),
readable only by you. (The users of the versions on denops log in again.)

### Timeline

`:edit` one of these URLs:

| URL                                         | Timeline                |
| ------------------------------------------- | ----------------------- |
| `mstdn://[username]@[server]/home`          | home timeline           |
| `mstdn://[username]@[server]/public`        | global timeline         |
| `mstdn://[username]@[server]/public/media`  | global media timeline   |
| `mstdn://[username]@[server]/public/tag/:tag` | global hashtag timeline |
| `mstdn://[username]@[server]/local`         | local timeline          |
| `mstdn://[username]@[server]/local/media`   | local media timeline    |
| `mstdn://[username]@[server]/local/tag/:tag`  | local hashtag timeline  |
| `mstdn://[username]@[server]/remote`        | remote timeline         |
| `mstdn://[username]@[server]/remote/media`  | remote media timeline   |

A line is a status:

```
      12:34 @gw31415         ↻@shougo ↳ [2 img] (edited) Hello #vim
12/06 09:15 @shougo          CW: spoiler
```

The date (not today's) and the time, the author, then `↻@shougo` (a boost,
by `@shougo`), `↳` (a reply), the media and "(edited)", before the text
(which may not fit in the window). A status with a content warning shows
only `CW: ...`. The sign column shows your favourites (`★`) and boosts
(`↻`). The window bar (Neovim) or the status line (Vim) shows the timeline
and its state: `● live`, `◌ connecting`, `○ disconnected, reconnecting`.
The first statuses are as many as the window has lines (40 at most). While
they are loaded, the line where they will be shows how much came
(`⋯ loading ▰▰▰▱▱▱▱▱▱▱ 37% 2 KB/4 KB ⋯`); so do the place of the
thumbnails, and the frame of the image, drawn where the image will be.

### Keys

A key of Vim is taken only for what it means in Vim; the other keys of Vim (to
move, search, yank, select, mark, fold...) stay as they are.

| Key             | Action                                          | In Vim                    |
| --------------- | ----------------------------------------------- | ------------------------- |
| `<CR>`          | the popup of the status / load the LOAD MORE    | open the item (quickfix)  |
| `K`             | the popup of the status (open / close)          | look up                   |
| `gx`            | open the status in the browser (popup: a link)  | open the URL              |
| `<Esc>`         | close the popup (while it is open)              | cancel                    |
| `<C-f>` `<C-b>` | scroll the popup by a page (while it is open)   | scroll by a page          |
| `<C-n>` `<C-p>` | the next / previous media (while it is open)    | completion menu           |
| `<F1>`          | the keys                                        | help                      |
| `:e`            | connect again and load the timeline again       | read again                |

The actions that no key of Vim means are under `<LocalLeader>` (`\` by
default), the key of Vim for the mappings of a filetype, with the keys of the
web UI of Mastodon for them:

| Key              | Action                                              |
| ---------------- | --------------------------------------------------- |
| `<LocalLeader>r` | reply                                               |
| `<LocalLeader>m` | mention the author                                  |
| `<LocalLeader>f` | favourite / unfavourite                             |
| `<LocalLeader>b` | boost / unboost, after asking                       |
| `<LocalLeader>e` | the media in full (`3<LocalLeader>e`: the 3rd)      |
| `<LocalLeader>x` | show / hide the text behind the CW                  |
| `<LocalLeader>h` | show / hide the media marked sensitive              |
| `<LocalLeader>n` | write a new status                                  |
| `<LocalLeader>?` | the keys                                            |

They are `<Plug>(mstdn-...)` mappings (`:help mstdn-keys`); map other keys to
them in `after/ftplugin/mstdn.vim`, or `let g:mstdn_no_default_mappings = 1`:

```vim
nmap <buffer> yu <Plug>(mstdn-yank-url)
```

### Post

`<LocalLeader>n` in a timeline opens a window to write a status in
(`<LocalLeader>r`: a reply); `:w` posts it. Or with [mstdn-editor.vim](https://github.com/gw31415/mstdn-editor.vim),
or:

```vim
:call mstdn#request#post('alice@mstdn.jp', #{status: 'Hello, world!'})
```

The dictionary is the
[parameters of a status](https://docs.joinmastodon.org/methods/statuses/#form-data-parameters).
To attach an image:

```vim
let id = mstdn#request#upload_attachment('alice@mstdn.jp', 'clipboard')
call mstdn#request#post('alice@mstdn.jp', #{status: 'look', media_ids: [id]})
```

### Cache

A timeline opened again shows its last statuses at once, before the
server answers, and the media downloaded are not downloaded again: they are
kept in `~/.cache/mstdn.vim/cache` (`$XDG_CACHE_HOME`), readable only by
you, the media up to 256 MB (the least recently used go first).
`:call mstdn#cache#clear()` removes them; `mstdn#cache#size()` says how
much there is.

## Options

| Variable                  | Default  | Meaning                                          |
| ------------------------- | -------- | ------------------------------------------------ |
| `g:mstdn#image_backend`   | `'auto'` | `'vim'`, `'nvim'`, `'kitty'` or `'none'`          |
| `g:mstdn#cell_pixels`     | auto     | the size of a cell in pixels, `[width, height]` (from the terminal) |
| `g:mstdn#image_max_cols`  | `0`      | the most columns an image takes (0: no limit)    |
| `g:mstdn#image_max_rows`  | `0`      | the most lines an image takes (0: no limit)      |
| `g:mstdn#popup_width`     | `78`     | the width of the popup                           |
| `g:mstdn#thumbnail_rows`  | `5`      | the lines of the thumbnails in the popup         |
| `g:mstdn_no_default_mappings` | `0`  | no default mappings                              |

The colors: `MstdnFavourited`, `MstdnBoosted`, `MstdnPopup`,
`MstdnPopupBorder`, and the groups of `syntax/mstdn.vim`.

## API

See [`:help mstdn.vim`](./doc/mstdn.txt).
