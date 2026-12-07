# mstdn.vim

Mastodon client for Vim/Neovim, on [goda.vim](https://github.com/Shougo/goda.vim).

![out](https://github.com/gw31415/mstdn.vim/assets/24710985/fd1b5df0-44cb-4b32-b83a-f756d493d7f7)

- A timeline is a buffer: `:edit mstdn://alice@mstdn.jp/home`.
- Statuses come in real time, and only the lines that change are redrawn:
  the cursor stays on its status.
- `K` shows a status in full in a popup, with the thumbnails of its images;
  `<C-j>`/`<C-k>` show one in full in the free space of the screen (Vim's
  image popups, Neovim's `vim.ui.img`, or the kitty graphics protocol).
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

Get an access token in the settings of your server ("Development"), then:

```vim
:call mstdn#user#login('mstdn.jp', 'uve5PPpXih64o_hdOvFOEWqTP90m4QY0QokrHt3L9uar0_Ww')
```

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
12:34 @gw31415         ↻ ↳ Hello #vim [2 img] (edited) (↻ @shougo)
```

`↻` is a boost (by `@shougo`), `↳` a reply. A status with a content
warning shows only `CW: ...`; `K` shows the rest. The sign column shows
your favourites (`▸`) and boosts (`↻`).

### Mappings

| Key              | Action                                            |
| ---------------- | ------------------------------------------------- |
| `<CR>`           | LOAD MORE, or the popup of the status             |
| `K`              | the popup of the status (open / close)            |
| `<C-j>` `<C-k>`  | show the next / previous image in full            |
| `<C-d>` `<C-u>`  | scroll the popup (while it is open)               |
| `f`              | favourite / unfavourite                           |
| `B`              | boost / unboost                                   |
| `gx`             | open the status in the browser                    |
| `yu`             | yank the URL of the status                        |
| `<C-r>`          | reconnect                                         |
| `G`              | the end, and the statuses older than it           |

`let g:mstdn_no_default_mappings = 1` to map them yourself, e.g.:

```vim
autocmd FileType mstdn nnoremap <buffer> i <Plug>(mstdn-editor-open)
```

### Post

With [mstdn-editor.vim](https://github.com/gw31415/mstdn-editor.vim), or:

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
