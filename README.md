# mstdn.vim

Mastodon client for Vim/Neovim, on [goda.vim](https://github.com/Shougo/goda.vim).

![out](https://github.com/gw31415/mstdn.vim/assets/24710985/fd1b5df0-44cb-4b32-b83a-f756d493d7f7)

- A timeline is a buffer: `:edit mstdn://alice@mstdn.jp/home`.
- Statuses come in real time, and only the lines that change are redrawn:
  the cursor stays on its status.
- `K` shows a status in full in a popup, with the thumbnails of its images;
  `]i`/`[i` show one in full in the free space of the screen (Vim's image
  popups, Neovim's `vim.ui.img`, or the kitty graphics protocol).
- The keys of Vim to move, search and yank work as ever: the actions take the
  keys that would edit (`s` favourite, `R` boost, `r` reply, `i` post). `g?`
  lists them.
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

### Keys

The keys of Vim to move, search, yank, select and mark are kept. The actions
take the keys that edit, which a timeline (not modifiable) has no use for,
and the keys of Vim for the same thing (`K`, `gx`, `:edit`).

| Key              | Action                                                 |
| ---------------- | ------------------------------------------------------ |
| `<CR>`           | the popup of the status / load the LOAD MORE           |
| `K`              | the popup of the status (open / close)                 |
| `]i` `[i`        | the next / previous image, in full                     |
| `x`              | show what the content warning or "sensitive" hides     |
| `q` `<Esc>`      | close the popup (while it is open)                     |
| `<C-d>` `<C-u>`  | scroll the popup (while it is open)                    |
| `s`              | favourite ("star") / unfavourite                       |
| `R`              | boost ("reblog") / unboost, after asking               |
| `r`              | reply                                                  |
| `i`              | write a new status                                     |
| `gx`             | open the status in the browser (popup open: a link)    |
| `yu`             | yank the URL of the status                             |
| `g?`             | the keys                                               |
| `:e`             | connect again and load the timeline again              |

They are `<Plug>(mstdn-...)` mappings (`:help mstdn-keys`); map other keys to
them in `after/ftplugin/mstdn.vim`, or `let g:mstdn_no_default_mappings = 1`:

```vim
nmap <buffer> f <Plug>(mstdn-favourite)
```

### Post

`i` in a timeline opens a window to write a status in (`r`: a reply); `:w`
posts it. Or with [mstdn-editor.vim](https://github.com/gw31415/mstdn-editor.vim),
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
