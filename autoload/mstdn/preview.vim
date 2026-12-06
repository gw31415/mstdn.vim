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
  if has('nvim')
    if luaeval('vim.ui.img ~= nil')
      return 'nvim'
    endif
  elseif has('image') && (has('gui_running') || !exists('&imageprotocol') || &imageprotocol !=# 'none')
    return 'vim'
  endif
  if has('gui_running') || !empty($TMUX)
    return 'none'
  endif
  if !empty($KITTY_WINDOW_ID) || !empty($GHOSTTY_RESOURCES_DIR) || !empty($WEZTERM_EXECUTABLE)
        \ || $TERM =~# 'kitty\|ghostty' || $TERM_PROGRAM =~? 'wezterm\|ghostty'
        \ || !empty($KONSOLE_VERSION)
    return 'kitty'
  endif
  return 'none'
endfunction

" The size of a cell in pixels.
function! s:cell() abort
  let c = s:option('cell_pixels', [])
  if len(c) == 2
    return c
  endif
  if exists('*getcellpixels')
    let c = getcellpixels()
    if len(c) == 2 && c[0] > 0 && c[1] > 0
      return c
    endif
  endif
  return [8, 16]
endfunction

function! mstdn#preview#is_open() abort
  return !empty(s:p)
endfunction

function! mstdn#preview#toggle(lnum = line('.')) abort
  if !empty(s:p) && s:p.bufnr == bufnr() && s:p.lnum == a:lnum
    call mstdn#preview#close()
  else
    call mstdn#preview#open(a:lnum)
  endif
endfunction

" Open the popup of the status of the line {lnum}.
function! mstdn#preview#open(lnum = line('.')) abort
  call mstdn#preview#close()
  let detail = goda_mstdn#request('detail', bufnr(), a:lnum)
  let s:p = #{bufnr: bufnr(), lnum: a:lnum, media: detail.media, index: 0,
        \ backend: mstdn#preview#backend(), text: 0, image: 0, kitty: 0, img: 0}
  let s:p.text = s:open_text(detail.lines)
  augroup mstdn-preview
    autocmd!
    autocmd CursorMoved,CursorMovedI,InsertEnter,BufLeave,VimResized,WinLeave * call mstdn#preview#close()
    execute 'autocmd WinScrolled' win_getid() 'call mstdn#preview#close()'
  augroup END
  if detail.media > 0 && s:p.backend !=# 'none'
    call mstdn#preview#show_image(1)
  endif
endfunction

" Show the next ({delta} 1) or previous (-1) image.
function! mstdn#preview#next(delta) abort
  if empty(s:p)
    call mstdn#preview#open()
    return
  endif
  if s:p.media == 0 || s:p.backend ==# 'none'
    return
  endif
  call mstdn#preview#show_image((s:p.index - 1 + a:delta + s:p.media) % s:p.media + 1)
endfunction

function! mstdn#preview#close() abort
  if empty(s:p)
    return
  endif
  let p = s:p
  let s:p = {}
  silent! autocmd! mstdn-preview
  call s:close_image(p)
  call s:close_win(p.text)
endfunction

" --- Windows: Vim popups, Neovim floats ---

function! s:border() abort
  return ['─', '│', '─', '│', '╭', '╮', '╯', '╰']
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

function! s:open_text(lines) abort
  let width = s:text_width(a:lines)
  let maxheight = max([5, (&lines - &cmdheight) / 2 - 2])
  if !has('nvim')
    let winid = popup_create(a:lines, #{
          \ line: 'cursor+1', col: 'cursor', pos: 'topleft',
          \ minwidth: width, maxwidth: width, maxheight: maxheight,
          \ wrap: 1, border: [], borderchars: s:border(), padding: [0, 1, 0, 1],
          \ highlight: 'MstdnPopup', borderhighlight: ['MstdnPopupBorder'],
          \ scrollbar: 1, zindex: 200,
          \ })
    call setbufvar(winbufnr(winid), '&syntax', 'mstdn_detail')
    return winid
  endif
  let buf = nvim_create_buf(v:false, v:true)
  call nvim_buf_set_lines(buf, 0, -1, v:true, a:lines)
  call setbufvar(buf, '&syntax', 'mstdn_detail')
  let height = 0
  for l in a:lines
    let height += max([1, (strdisplaywidth(l) + width - 1) / width])
  endfor
  let height = min([height, maxheight])
  let below = &lines - &cmdheight - screenrow() - 1
  let above = screenrow() - 1
  let up = height + 2 > below && above > below
  if up
    let height = min([height, above - 2])
  else
    let height = min([height, below - 2])
  endif
  let winid = nvim_open_win(buf, v:false, #{
        \ relative: 'cursor', row: up ? 0 : 1, col: 0, anchor: up ? 'SW' : 'NW',
        \ width: width, height: max([1, height]), style: 'minimal', border: 'rounded',
        \ focusable: v:false, zindex: 200,
        \ })
  call setwinvar(winid, '&wrap', 1)
  call setwinvar(winid, '&linebreak', 1)
  call setwinvar(winid, '&winhighlight', 'Normal:MstdnPopup,FloatBorder:MstdnPopupBorder')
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
        \ width: a:cols, height: a:rows, style: 'minimal', border: 'rounded',
        \ title: a:title, title_pos: 'center', focusable: v:false, zindex: 201,
        \ })
  call setwinvar(winid, '&winhighlight', 'Normal:MstdnPopup,FloatBorder:MstdnPopupBorder')
  return winid
endfunction

" --- Images ---

" The room for an image: [line, col, rows, cols] (line and col of the
" border; rows and cols inside it), below the text or at its right.
function! s:room() abort
  let [line, col, height, width] = s:outer(s:p.text)
  " (Above the status line.)
  let bottom = &lines - &cmdheight - 1
  let maxcols = s:option('image_max_cols', 60)
  let maxrows = s:option('image_max_rows', 20)
  " Below the text.
  let r = [line + height, col, min([maxrows, bottom - (line + height) + 1 - 2]),
        \ min([maxcols, &columns - col + 1 - 2])]
  if r[2] >= 6 && r[3] >= 10
    return r
  endif
  " At the right of the text.
  let r = [line, col + width, min([maxrows, bottom - line + 1 - 2]),
        \ min([maxcols, &columns - (col + width) + 1 - 2])]
  if r[2] >= 4 && r[3] >= 10
    return r
  endif
  " Above the text.
  let r = [1, col, min([maxrows, line - 1 - 2]), min([maxcols, &columns - col + 1 - 2])]
  return r[2] >= 4 && r[3] >= 10 ? r : []
endfunction

function! mstdn#preview#show_image(n) abort
  let s:p.index = a:n
  let room = s:room()
  if empty(room)
    return
  endif
  let s:p.room = room
  let s:token += 1
  let s:p.token = s:token
  let cell = s:cell()
  let s:kitty_id += 1
  let req = #{backend: s:p.backend, maxCols: room[3], maxRows: room[2],
        \ cellWidth: cell[0], cellHeight: cell[1], kittyId: s:kitty_id}
  call goda_mstdn#notify('image', s:p.bufnr, s:p.lnum, a:n, req, s:token)
endfunction

function! mstdn#preview#_error(token, msg) abort
  if !empty(s:p) && get(s:p, 'token', -1) == a:token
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
    call s:close_image(s:p)
    let [line, col, _, _] = s:p.room
    let title = s:p.media > 1 ? printf(' %d/%d ', s:p.index, s:p.media) : ''
    if s:p.backend ==# 'vim'
      let s:p.image = popup_create('', #{
            \ line: line, col: col, pos: 'topleft', fixed: 1,
            \ image: #{data: readblob(a:res.file), width: a:res.width, height: a:res.height},
            \ border: [], borderchars: s:border(), title: title,
            \ borderhighlight: ['MstdnPopupBorder'], zindex: 201,
            \ })
      return
    endif
    let s:p.image = s:open_blank(line, col, a:res.rows, a:res.cols, title)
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
  finally
    call delete(a:res.file)
  endtry
endfunction

function! s:write_term(s) abort
  if has('nvim')
    call chansend(v:stderr, a:s)
  else
    call echoraw(a:s)
  endif
endfunction

function! s:close_image(p) abort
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
