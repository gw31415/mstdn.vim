" The popup of a status: the status in full, and its images.
"
" The images are shown the way the editor can:
"   vim    a popup window with an image (Vim with |+image|)
"   nvim   vim.ui.img (Neovim 0.13 and later)
"   kitty  the kitty graphics protocol, written to the terminal by
"          mstdn.vim itself (kitty, Ghostty, WezTerm, Konsole...)
"   none   the descriptions of the images only
" g:mstdn#image_backend chooses one ("auto" by default).

let s:p = {}
let s:token = 0
let s:kitty_id = 7300 + rand() % 1000

function! s:option(name, default) abort
  return get(g:, 'mstdn#' .. a:name, a:default)
endfunction

function! mstdn#preview#backend() abort
  let b = s:option('image_backend', 'auto')
  if b !=# 'auto'
    return b
  endif
  " The way of the editor first: Vim's image popups, Neovim's vim.ui.img.
  if has('nvim')
    if luaeval('vim.ui ~= nil and vim.ui.img ~= nil')
      return 'nvim'
    endif
  elseif (has('image') || has('image_popup'))
        \ && (!exists('v:imagebackend') || v:imagebackend !=# 'none')
        \ && (has('gui_running') || !exists('&imageprotocol') || &imageprotocol !=# 'none')
    return 'vim'
  endif
  " Else the kitty graphics protocol, written to the terminal: not in a
  " GUI, nor in tmux (it does not pass the images through, and they would
  " not follow the panes).
  if has('gui_running') || !empty($TMUX)
    return 'none'
  endif
  if !empty($KITTY_WINDOW_ID) || !empty($GHOSTTY_RESOURCES_DIR) || !empty($WEZTERM_EXECUTABLE)
        \ || $TERM =~# 'kitty\|ghostty' || $TERM_PROGRAM =~? 'wezterm\|ghostty\|^rex$'
        \ || !empty($KONSOLE_VERSION)
    return 'kitty'
  endif
  return 'none'
endfunction

" The size of a cell in pixels: [width, height, measured (not a guess)].
function! s:cell() abort
  let c = s:option('cell_pixels', [])
  if len(c) == 2
    return c + [v:true]
  endif
  if exists('*getcellpixels')
    let c = getcellpixels()
    if len(c) == 2 && c[0] > 0 && c[1] > 0
      return c + [v:true]
    endif
  endif
  if has('nvim')
    let c = luaeval('require("mstdn.cell").pixels()')
    if type(c) == v:t_list && len(c) == 2 && c[0] > 0 && c[1] > 0
      return c + [v:true]
    endif
  endif
  " A guess.  g:mstdn#cell_pixels sets it.
  return [8, 16, v:false]
endfunction

function! mstdn#preview#is_open() abort
  return !empty(s:p)
endfunction

" The id of the status of the line, or '' (an empty timeline).
function! s:id(lnum) abort
  return get(get(b:, 'mstdn_ids', []), a:lnum - 1, '')
endfunction

function! mstdn#preview#toggle(lnum = line('.')) abort
  if !empty(s:p) && s:p.bufnr == bufnr() && s:p.id ==# s:id(a:lnum)
    call mstdn#preview#close()
  else
    call mstdn#preview#open(a:lnum)
  endif
endfunction

" Open the popup of the status of the line {lnum}. {show} says what is
" shown of what is hidden: #{text: what the CW hides, media: the media
" marked sensitive}.
function! mstdn#preview#open(lnum = line('.'), show = {}) abort
  call mstdn#preview#close()
  let id = s:id(a:lnum)
  if empty(id) || id =~# '^loadmore-'
    return
  endif
  let show = extend(#{text: 0, media: 0}, a:show)
  let detail = goda_mstdn#request('detail', bufnr(), id,
        \ show.text ? v:true : v:false, show.media ? v:true : v:false)
  let s:p = #{bufnr: bufnr(), id: id, lnum: a:lnum, winid: win_getid(),
        \ media: detail.media, images: detail.images, cw: detail.cw,
        \ sensitive: detail.sensitive, links: detail.links, show: show, index: 0, room: -1,
        \ backend: mstdn#preview#backend(), text: 0, image: 0, kitty: 0, img: 0,
        \ thumbs: 0, tlnum: 0, timage: 0, tkitty: 0, timg: 0, frame: [], loading: 0}
  let lines = detail.lines
  if detail.images && s:p.backend !=# 'none'
    " The thumbnails, side by side on blank lines under the author and the
    " time (shown even when the text does not fit).
    let s:p.thumbs = s:option('thumbnail_rows', 5)
    let head = index(lines, '')
    let head = head < 0 ? len(lines) : head
    let s:p.tlnum = head + 2
    let lines = lines[: head - 1] + [''] + repeat([''], s:p.thumbs) + lines[head :]
  endif
  let s:p.lines = lines
  let s:p.row = s:cursor_row()
  let s:p.text = s:open_text(lines, s:p.thumbs + 1, s:hints())
  augroup mstdn-preview
    autocmd!
    autocmd CursorMoved,CursorMovedI * call s:moved()
    autocmd InsertEnter,BufLeave,VimResized,WinLeave * call mstdn#preview#close()
    execute 'autocmd WinScrolled' win_getid() 'call s:scrolled()'
  augroup END
  if s:p.thumbs > 0
    call s:show_thumbs()
  endif
endfunction

" The screen line of the cursor (below the window bar).
function! s:cursor_row() abort
  let row = screenpos(0, line('.'), col('.')).row
  if row == 0
    let row = win_screenpos(0)[0] + winline() - 1
          \ + (exists('&winbar') && !empty(&l:winbar ?? &winbar) ? 1 : 0)
  endif
  return row
endfunction

" The keys of the popup, on its border.
function! s:hints() abort
  let ll = get(g:, 'maplocalleader', '\')
  let h = ['<Esc> close']
  if s:p.images && s:p.backend !=# 'none'
    call add(h, ll .. 'e <C-n> <C-p> media')
  endif
  if s:p.cw
    call add(h, ll .. 'x ' .. (s:p.show.text ? 'hide' : 'show') .. ' CW')
  endif
  if s:p.sensitive
    call add(h, ll .. 'h ' .. (s:p.show.media ? 'hide' : 'show') .. ' media')
  endif
  if len(s:p.links) > 1
    call add(h, 'gx links')
  endif
  return ' ' .. join(h, ' · ') .. ' '
endfunction

" Whether the popup is that of the line of the cursor.
function! s:here() abort
  return !empty(s:p) && s:p.bufnr == bufnr() && s:p.lnum == line('.')
endfunction

" <LocalLeader>x, <LocalLeader>h: show, or hide again, what the CW hides
" ({what} "text") or the media marked sensitive ("media"); opening the
" popup.
function! mstdn#preview#toggle_hidden(what) abort
  if s:id(line('.')) =~# '^\%(loadmore-\)\=$'
    return
  endif
  let show = s:here() ? copy(s:p.show) : #{text: 0, media: 0}
  let show[a:what] = s:here() ? !show[a:what] : 1
  call s:reopen(line('.'), show)
endfunction

" <LocalLeader>e: the image {n} (from 1; 0: the first), opening the popup.
function! mstdn#preview#image(n) abort
  if !s:here()
    call mstdn#preview#open()
  endif
  if !empty(s:p) && s:can_show()
    call mstdn#preview#show_image(min([max([a:n, 1]), s:p.media]))
    call s:show_thumbs()
  endif
endfunction

" <C-f> <C-b>: scroll the popup by {n} pages.
function! mstdn#preview#page(n) abort
  if empty(s:p) || s:p.text == 0
    return 0
  endif
  let height = has('nvim') ? nvim_win_get_height(s:p.text) : popup_getpos(s:p.text).core_height
  return mstdn#preview#scroll(a:n * max([1, height - 2]))
endfunction

" Open the popup again at {lnum} (its status moved there), with the image
" that it showed.
function! s:reopen(lnum, show) abort
  let index = s:here() || get(s:p, 'lnum', 0) == a:lnum ? get(s:p, 'index', 0) : 0
  call mstdn#preview#open(a:lnum, a:show)
  if !empty(s:p) && index > 0 && s:p.images && s:p.backend !=# 'none'
    call mstdn#preview#show_image(index)
    call s:show_thumbs()
  endif
endfunction

" Show the next ({delta} 1) or previous (-1) image, opening the
" popup.
function! mstdn#preview#next(delta) abort
  if empty(s:p) || s:p.bufnr != bufnr() || s:p.lnum != line('.')
    call mstdn#preview#open()
    if empty(s:p)
      return
    endif
  endif
  if !s:can_show()
    return
  endif
  if s:p.index == 0
    let n = a:delta > 0 ? 1 : s:p.media
  else
    let n = ((s:p.index - 1 + a:delta) % s:p.media + s:p.media) % s:p.media + 1
  endif
  call mstdn#preview#show_image(n)
  call s:show_thumbs()
endfunction

" Whether the images of the popup can be shown, or a message why not.
function! s:can_show() abort
  if s:p.media == 0
    call mstdn#internal#msg('no images', 'WARN')
  elseif !s:p.images
    call mstdn#internal#msg('the media are marked sensitive: ' .. get(g:, 'maplocalleader', '\') .. 'h shows them', 'WARN')
  elseif s:p.backend ==# 'none'
    call mstdn#internal#msg('the images cannot be shown here (see :help g:mstdn#image_backend)', 'WARN')
  else
    return 1
  endif
  return 0
endfunction

" gx: open the status in the browser, or a link of the popup.
function! mstdn#preview#browse() abort
  if empty(s:p) || len(s:p.links) < 2
    call mstdn#timeline#map('browse')
    return
  endif
  let i = inputlist(['Open:'] + map(copy(s:p.links), {i, l -> printf('%d. %s', i + 1, l)}))
  if i >= 1 && i <= len(s:p.links)
    call mstdn#timeline#open_url(s:p.links[i - 1])
  endif
endfunction

" The lines of the timeline {bufnr} changed: the popup follows its status
" (or closes when the cursor is not on it any more).
function! mstdn#preview#_lines_changed(bufnr) abort
  if empty(s:p) || s:p.bufnr != a:bufnr
    return
  endif
  let lnum = index(getbufvar(a:bufnr, 'mstdn_ids', []), s:p.id) + 1
  if lnum == s:p.lnum
    return
  endif
  if lnum == 0 || !win_id2win(s:p.winid) || line('.', s:p.winid) != lnum
    call mstdn#preview#close()
    return
  endif
  " (Later: not while the lines change.)
  let s:p.lnum = lnum
  let p = s:p
  call timer_start(0, {-> !empty(s:p) && s:p is p && win_getid() == p.winid
        \ ? s:reopen(p.lnum, p.show) : 0})
endfunction

" Close the popup when the cursor moved to another line (not on the events
" that opening a window or scrolling the popup causes, nor h and l).
function! s:moved() abort
  if !empty(s:p) && (win_getid() != s:p.winid || line('.') != s:p.lnum)
    call mstdn#preview#close()
  endif
endfunction

" The timeline scrolled: the popup is where the line of its status was.
function! s:scrolled() abort
  if !empty(s:p)
    call mstdn#preview#close()
  endif
endfunction

" Scroll the text of the popup by {delta} lines. Returns whether it is open.
function! mstdn#preview#scroll(delta) abort
  if empty(s:p) || s:p.text == 0
    return 0
  endif
  if has('nvim')
    let key = a:delta > 0 ? "\<C-e>" : "\<C-y>"
    call win_execute(s:p.text, 'normal! ' .. abs(a:delta) .. key)
  else
    let pos = popup_getpos(s:p.text)
    let last = line('$', s:p.text)
    " (Not last - height: the lines wrap.)
    let first = max([1, min([pos.firstline + a:delta, last])])
    call popup_setoptions(s:p.text, #{firstline: first})
  endif
  if s:p.thumbs > 0
    " (An image of the terminal does not scroll with the text.)
    call s:show_thumbs()
  endif
  return 1
endfunction

function! mstdn#preview#close() abort
  if empty(s:p)
    return
  endif
  let p = s:p
  let s:p = {}
  silent! autocmd! mstdn-preview
  call s:close_image(p)
  call s:close_thumbs(p)
  call s:close_win(p.text)
endfunction

" --- Windows: Vim popups, Neovim floats ---

" (Of ambiguous width: two cells each with 'ambiwidth' double.)
function! s:border() abort
  return &ambiwidth ==# 'double'
        \ ? ['-', '|', '-', '|', '+', '+', '+', '+']
        \ : ['─', '│', '─', '│', '╭', '╮', '╯', '╰']
endfunction

" The border of a float of Neovim.
function! s:nvim_border() abort
  let b = s:border()
  return [b[4], b[0], b[5], b[1], b[6], b[2], b[7], b[3]]
endfunction

function! s:close_win(winid) abort
  if a:winid == 0
    return
  endif
  if has('nvim')
    if nvim_win_is_valid(a:winid)
      call nvim_win_close(a:winid, v:true)
    endif
  else
    call popup_close(a:winid)
  endif
endfunction

" The screen position and size of the window with its border:
" [line, col, height, width], 1-based.
function! s:outer(winid) abort
  if has('nvim')
    let [row, col] = nvim_win_get_position(a:winid)
    return [row + 1, col + 1, nvim_win_get_height(a:winid) + 2, nvim_win_get_width(a:winid) + 2]
  endif
  let pos = popup_getpos(a:winid)
  return [pos.line, pos.col, pos.height, pos.width]
endfunction

" The screen position of the text of the window: [line, col], 1-based.
function! s:inner(winid) abort
  if has('nvim')
    let [row, col] = nvim_win_get_position(a:winid)
    return [row + 2, col + 2]
  endif
  let pos = popup_getpos(a:winid)
  return [pos.core_line, pos.core_col]
endfunction

function! s:text_width(lines) abort
  let w = max(map(copy(a:lines), 'strdisplaywidth(v:val)'))
  return max([30, min([w, s:option('popup_width', 78), &columns - 6])])
endfunction

" The popup of the text: {lines}, at most half the screen high, and {extra}
" lines more, with {title} on its border; below the line of the cursor, or
" above it when there is more room, from the start of the text of the
" window (wherever the cursor is in the line).
function! s:open_text(lines, extra, title) abort
  let width = s:text_width(a:lines)
  let maxheight = max([5, (&lines - &cmdheight) / 2 - 2]) + a:extra
  let height = 0
  for l in a:lines
    let height += max([1, (strdisplaywidth(l) + width - 1) / width])
  endfor
  let height = min([height, maxheight])
  let [wrow, wcol] = win_screenpos(0)
  let row = s:cursor_row()
  let col = wcol + getwininfo(win_getid())[0].textoff
  " (Not over the status line and the command line.)
  let below = &lines - &cmdheight - (&laststatus > 0 ? 1 : 0) - row
  let above = row - 1
  let up = height + 2 > below && above > below
  let height = max([1, min([height, (up ? above : below) - 2])])
  let col = max([1, min([col, &columns - width - 3])])
  if !has('nvim')
    let winid = popup_create(a:lines, #{
          \ line: up ? row - 1 : row + 1, col: col, pos: up ? 'botleft' : 'topleft',
          \ minwidth: width, maxwidth: width, maxheight: height, fixed: 1,
          \ wrap: 1, border: [], borderchars: s:border(), padding: [0, 1, 0, 1],
          \ title: a:title, highlight: 'MstdnPopup', borderhighlight: ['MstdnPopupBorder'],
          \ scrollbar: 1, zindex: 200,
          \ })
    call setbufvar(winbufnr(winid), '&syntax', 'mstdn_detail')
    return winid
  endif
  let buf = nvim_create_buf(v:false, v:true)
  call nvim_buf_set_lines(buf, 0, -1, v:true, a:lines)
  call setbufvar(buf, '&syntax', 'mstdn_detail')
  " (row and col are 0-based, of the border.)
  let winid = nvim_open_win(buf, v:false, #{
        \ relative: 'editor', row: up ? row - height - 3 : row, col: col - 1,
        \ width: width, height: height, style: 'minimal', border: s:nvim_border(),
        \ title: a:title, title_pos: 'right', focusable: v:false, zindex: 200,
        \ })
  call setwinvar(winid, '&wrap', 1)
  call setwinvar(winid, '&linebreak', 1)
  call setwinvar(winid, '&winhighlight', 'Normal:MstdnPopup,FloatBorder:MstdnPopupBorder,FloatTitle:MstdnPopupTitle')
  " Not see-through with a global 'winblend': the text would mix with the timeline.
  call setwinvar(winid, '&winblend', 0)
  return winid
endfunction

" A window of {rows} x {cols} cells (without the border) at {line}, {col}
" (with the border), to put an image on.
function! s:open_blank(line, col, rows, cols, title) abort
  if !has('nvim')
    return popup_create(repeat([''], a:rows), #{
          \ line: a:line, col: a:col, pos: 'topleft', fixed: 1,
          \ minwidth: a:cols, maxwidth: a:cols, minheight: a:rows, maxheight: a:rows,
          \ border: [], borderchars: s:border(), title: a:title,
          \ highlight: 'MstdnPopup', borderhighlight: ['MstdnPopupBorder'], zindex: 201,
          \ })
  endif
  let buf = nvim_create_buf(v:false, v:true)
  let winid = nvim_open_win(buf, v:false, #{
        \ relative: 'editor', row: a:line - 1, col: a:col - 1,
        \ width: a:cols, height: a:rows, style: 'minimal', border: s:nvim_border(),
        \ title: a:title, title_pos: 'center', focusable: v:false, zindex: 201,
        \ })
  call setwinvar(winid, '&winhighlight', 'Normal:MstdnPopup,FloatBorder:MstdnPopupBorder')
  " Not see-through with a global 'winblend': the text would mix with the timeline.
  call setwinvar(winid, '&winblend', 0)
  return winid
endfunction

" --- Images ---

" The free areas of the screen around the text, for the image: below and
" above it (the width of the screen), at its right and left (the height of
" the screen), but not on the line of the cursor.  Each is #{kind, line,
" col, height, width} (with the border, 1-based).
function! s:rooms() abort
  let [tl, tc, th, tw] = s:outer(s:p.text)
  let top = &showtabline == 2 || (&showtabline == 1 && tabpagenr('$') > 1) ? 2 : 1
  " (Above the status line and the command line.)
  let bottom = &lines - &cmdheight - (&laststatus > 0 ? 1 : 0)
  let cur = s:p.row
  let rooms = []
  " Below and above the text.
  let first = tl + th
  if cur >= first
    let first = cur + 1
  endif
  call add(rooms, #{kind: 'below', line: first, col: 1, height: bottom - first + 1, width: &columns})
  let last = tl - 1
  if cur <= last
    let last = cur - 1
  endif
  call add(rooms, #{kind: 'above', line: top, col: 1, height: last - top + 1, width: &columns})
  " At the right and the left of the text: on its side of the cursor line.
  let [first, last] = tl > cur ? [cur + 1, bottom] : [top, cur - 1]
  call add(rooms, #{kind: 'right', line: first, col: tc + tw, height: last - first + 1, width: &columns - (tc + tw) + 1})
  call add(rooms, #{kind: 'left', line: first, col: 1, height: last - first + 1, width: tc - 1})
  return rooms
endfunction

" The position (with the border) of an image of {rows} x {cols} cells in
" the room {r}: next to the text.
function! s:place(r, rows, cols) abort
  let [tl, tc, _, _] = s:outer(s:p.text)
  let [h, w] = [a:rows + 2, a:cols + 2]
  if a:r.kind ==# 'below' || a:r.kind ==# 'above'
    let line = a:r.kind ==# 'below' ? a:r.line : a:r.line + a:r.height - h
    return [line, max([1, min([tc, &columns - w + 1])])]
  endif
  let col = a:r.kind ==# 'right' ? a:r.col : a:r.col + a:r.width - w
  return [max([a:r.line, min([tl, a:r.line + a:r.height - h])]), col]
endfunction

" --- Thumbnails ---

" The screen position of the thumbnails ([row, col]), or [] when their lines
" are not all shown (the popup scrolled, or cut).
function! s:thumbs_pos() abort
  redraw
  let first = screenpos(s:p.text, s:p.tlnum, 1)
  let last = screenpos(s:p.text, s:p.tlnum + s:p.thumbs - 1, 1)
  if first.row == 0 || last.row != first.row + s:p.thumbs - 1
    return []
  endif
  if !has('nvim')
    " screenpos() of a popup leaves out its border and padding.
    let pos = popup_getpos(s:p.text)
    return [first.row + pos.core_line - pos.line, pos.core_col]
  endif
  return [first.row, first.col]
endfunction

" (Re)draw the thumbnails, the one of the image shown framed.
function! s:show_thumbs() abort
  call s:close_thumbs(s:p)
  if empty(s:thumbs_pos())
    return
  endif
  let cell = s:cell()
  let s:token += 1
  let s:p.ttoken = s:token
  let s:kitty_id += 1
  let req = #{backend: s:p.backend, cols: s:text_width(s:p.lines), rows: s:p.thumbs,
        \ cellWidth: cell[0], cellHeight: cell[1], exact: cell[2],
        \ kittyId: s:kitty_id, selected: s:p.index}
  call goda_mstdn#notify('thumbnails', s:p.bufnr, s:p.id, req, s:token)
endfunction

" The thumbnails prepared by the binary: #{file, width, height, cols, rows}.
function! mstdn#preview#_thumbs(token, res) abort
  if empty(s:p) || get(s:p, 'ttoken', -1) != a:token
    call delete(a:res.file)
    return
  endif
  try
    call s:thumbs_text([])
    call s:close_thumbs(s:p)
    let pos = s:thumbs_pos()
    if empty(pos)
      return
    endif
    let [row, col] = pos
    if s:p.backend ==# 'vim'
      let s:p.timage = popup_create('', #{
            \ line: row, col: col, pos: 'topleft', fixed: 1,
            \ image: #{data: readblob(a:res.file), width: a:res.width, height: a:res.height},
            \ zindex: 202,
            \ })
    elseif s:p.backend ==# 'nvim'
      let s:p.timg = luaeval('vim.ui.img.set(vim.fn.readblob(_A[1]), {row = _A[2], col = _A[3], width = _A[4], height = _A[5], zindex = 250})',
            \ [a:res.file, row, col, a:res.cols, a:res.rows])
    elseif s:p.backend ==# 'kitty'
      let seq = join(readfile(a:res.file, 'b'), "\n")
      let s:p.tkitty = matchstr(seq, 'i=\zs\d\+')
      call s:write_term("\e7" .. printf("\e[%d;%dH", row, col) .. seq .. "\e8")
    endif
  catch
    call mstdn#internal#msg('thumbnails: ' .. v:exception, 'ERROR')
  finally
    call delete(a:res.file)
  endtry
endfunction

function! s:close_thumbs(p) abort
  if !empty(a:p.tkitty)
    call s:write_term(printf("\e_Ga=d,d=I,i=%s,q=2\e\\", a:p.tkitty))
    let a:p.tkitty = 0
  endif
  if !empty(a:p.timg)
    call luaeval('vim.ui.img.del(_A)', a:p.timg)
    let a:p.timg = 0
  endif
  if a:p.timage != 0
    call popup_close(a:p.timage)
    let a:p.timage = 0
  endif
endfunction

" --- The image selected ---

function! mstdn#preview#show_image(n) abort
  let s:p.index = a:n
  let maxcols = s:option('image_max_cols', 0)
  let maxrows = s:option('image_max_rows', 0)
  let s:p.rooms = s:rooms()
  let rooms = []
  for i in range(len(s:p.rooms))
    let r = s:p.rooms[i]
    if s:p.room >= 0 && i != s:p.room
      " (The room of the first image: the frame does not jump around.)
      call add(rooms, #{rows: 0, cols: 0})
      continue
    endif
    let rows = r.height - 2
    let cols = r.width - 2
    if maxrows > 0
      let rows = min([rows, maxrows])
    endif
    if maxcols > 0
      let cols = min([cols, maxcols])
    endif
    " (Too small to see anything: none.)
    call add(rooms, rows >= 3 && cols >= 6 ? #{rows: rows, cols: cols} : #{rows: 0, cols: 0})
  endfor
  let s:token += 1
  let s:p.token = s:token
  let cell = s:cell()
  let s:kitty_id += 1
  let req = #{backend: s:p.backend, rooms: rooms,
        \ cellWidth: cell[0], cellHeight: cell[1], exact: cell[2], kittyId: s:kitty_id}
  call goda_mstdn#notify('image', s:p.bufnr, s:p.id, a:n, req, s:token)
endfunction

" How much of the media came, from the binary: {done} of {total} bytes
" ({total} < 0: not known); {done} < 0: it is over.  That of the thumbnails
" is on their lines, that of the image selected on the border of the popup.
function! mstdn#preview#_progress(token, done, total) abort
  if empty(s:p)
    return
  endif
  if get(s:p, 'ttoken', -1) == a:token
    call s:thumbs_text(a:done < 0 ? [] : ['⟳ loading', mstdn#internal#bar(a:done, a:total)])
  elseif get(s:p, 'token', -1) == a:token && s:p.loading && a:done >= 0
    let [_, _, rows, cols] = s:p.frame
    call s:center(s:p.image, rows, cols, ['⟳ loading', mstdn#internal#bar(a:done, a:total)])
  endif
endfunction

" The frame of the image selected, where it will be (#{room, rows, cols}),
" drawn while it comes, with what came at its center.
function! mstdn#preview#_frame(token, res) abort
  if empty(s:p) || get(s:p, 'token', -1) != a:token
    return
  endif
  try
    call s:close_image(s:p)
    let s:p.room = a:res.room
    let [line, col] = s:place(s:p.rooms[a:res.room], a:res.rows, a:res.cols)
    let s:p.image = s:open_blank(line, col, a:res.rows, a:res.cols, s:image_title())
    let s:p.frame = [line, col, a:res.rows, a:res.cols]
    let s:p.loading = 1
    call s:center(s:p.image, a:res.rows, a:res.cols, ['⟳ loading'])
  catch
    call mstdn#internal#msg('image: ' .. v:exception, 'ERROR')
  endtry
endfunction

function! s:image_title() abort
  return s:p.media > 1 ? printf(' %d/%d ', s:p.index, s:p.media) : ''
endfunction

" {lines} at the center of the window {winid} of {rows} x {cols} cells.
function! s:center(winid, rows, cols, lines) abort
  let text = repeat([''], a:rows)
  let top = max([0, (a:rows - len(a:lines)) / 2])
  for i in range(min([len(a:lines), a:rows]))
    let l = a:lines[i]
    while strdisplaywidth(l) > a:cols
      let l = substitute(l, '.$', '', '')
    endwhile
    let text[top + i] = repeat(' ', (a:cols - strdisplaywidth(l)) / 2) .. l
  endfor
  if has('nvim')
    if nvim_win_is_valid(a:winid)
      call nvim_buf_set_lines(nvim_win_get_buf(a:winid), 0, -1, v:true, text)
    endif
  else
    call popup_settext(a:winid, text)
  endif
  if mode() !~# '^c'
    redraw
  endif
endfunction

" {lines} at the center of the lines of the thumbnails (under them: they
" show while the thumbnails come).
function! s:thumbs_text(lines) abort
  if s:p.tlnum == 0 || s:p.text == 0
    return
  endif
  let width = s:text_width(s:p.lines)
  let text = repeat([''], s:p.thumbs)
  let top = max([0, (s:p.thumbs - len(a:lines)) / 2])
  for i in range(min([len(a:lines), s:p.thumbs]))
    " (One line each: a line wrapped would move the thumbnails.)
    let l = a:lines[i]
    while strdisplaywidth(l) > width
      let l = substitute(l, '.$', '', '')
    endwhile
    let text[top + i] = repeat(' ', (width - strdisplaywidth(l)) / 2) .. l
  endfor
  let buf = winbufnr(s:p.text)
  let [first, last] = [s:p.tlnum, s:p.tlnum + s:p.thumbs - 1]
  if buf < 0 || getbufline(buf, first, last) ==# text
    return
  endif
  if has('nvim')
    call nvim_buf_set_lines(buf, first - 1, last, v:true, text)
  else
    call setbufline(buf, first, text)
  endif
  if mode() !~# '^c'
    redraw
  endif
endfunction


function! mstdn#preview#_error(token, msg) abort
  if !empty(s:p) && get(s:p, 'token', -1) == a:token && s:p.loading
    let [_, _, rows, cols] = s:p.frame
    call s:center(s:p.image, rows, cols, ['(could not load it)'])
  endif
  if !empty(s:p) && (get(s:p, 'token', -1) == a:token || get(s:p, 'ttoken', -1) == a:token)
    call mstdn#internal#msg(a:msg, 'ERROR')
  endif
endfunction

" The image prepared by the binary: #{file, width, height, cols, rows}.
function! mstdn#preview#_image(token, res) abort
  if empty(s:p) || get(s:p, 'token', -1) != a:token
    call delete(a:res.file)
    return
  endif
  try
    let s:p.room = a:res.room
    let [line, col] = s:place(s:p.rooms[a:res.room], a:res.rows, a:res.cols)
    let frame = [line, col, a:res.rows, a:res.cols]
    let title = s:image_title()
    let s:p.loading = 0
    if s:p.backend !=# 'vim' && s:p.image != 0 && get(s:p, 'frame', []) == frame
      " The frame drawn while it came: the image goes in it.
      call s:center(s:p.image, a:res.rows, a:res.cols, [])
    else
      call s:close_image(s:p)
    endif
    if s:p.backend ==# 'vim'
      let s:p.image = popup_create('', #{
            \ line: line, col: col, pos: 'topleft', fixed: 1,
            \ image: #{data: readblob(a:res.file), width: a:res.width, height: a:res.height},
            \ border: [], borderchars: s:border(), title: title,
            \ borderhighlight: ['MstdnPopupBorder'], zindex: 201,
            \ })
    else
      if s:p.image == 0
        let s:p.image = s:open_blank(line, col, a:res.rows, a:res.cols, title)
        let s:p.frame = frame
      endif
      redraw
      let [row, c] = s:inner(s:p.image)
      if s:p.backend ==# 'nvim'
        let s:p.img = luaeval('vim.ui.img.set(vim.fn.readblob(_A[1]), {row = _A[2], col = _A[3], width = _A[4], height = _A[5], zindex = 250})',
              \ [a:res.file, row, c, a:res.cols, a:res.rows])
      elseif s:p.backend ==# 'kitty'
        let seq = join(readfile(a:res.file, 'b'), "\n")
        let s:p.kitty = matchstr(seq, 'i=\zs\d\+')
        call s:write_term("\e7" .. printf("\e[%d;%dH", row, c) .. seq .. "\e8")
      endif
    endif
  catch
    call mstdn#internal#msg('image: ' .. v:exception, 'ERROR')
  finally
    call delete(a:res.file)
  endtry
endfunction

function! s:write_term(s) abort
  if exists('*nvim_ui_send')
    " Neovim 0.12+: written by the UI, in order with the redraws (the
    " float is drawn first; and a sequence cut by the redraw of the UI
    " would not show).
    call nvim_ui_send(a:s)
  elseif has('nvim')
    call chansend(v:stderr, a:s)
  else
    call echoraw(a:s)
  endif
endfunction

function! s:close_image(p) abort
  let a:p.frame = []
  let a:p.loading = 0
  if !empty(a:p.kitty)
    call s:write_term(printf("\e_Ga=d,d=I,i=%s,q=2\e\\", a:p.kitty))
    let a:p.kitty = 0
  endif
  if !empty(a:p.img)
    call luaeval('vim.ui.img.del(_A)', a:p.img)
    let a:p.img = 0
  endif
  call s:close_win(a:p.image)
  let a:p.image = 0
endfunction
