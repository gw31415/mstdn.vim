" Internal: the functions the binary of mstdn.vim calls.

" Show a message. {level} is "INFO", "WARN" or "ERROR".
function! mstdn#internal#msg(msg, level) abort
  if has('nvim')
    call luaeval('vim.notify(_A[1], vim.log.levels[_A[2]], {title = "mstdn.vim"})',
          \ ['mstdn.vim: ' .. a:msg, a:level ==# 'INFO' || a:level ==# 'WARN' ? a:level : 'ERROR'])
  elseif a:level ==# 'INFO'
    " (One line: a longer one would wait for Enter.)
    let msg = 'mstdn.vim: ' .. a:msg
    if strdisplaywidth(msg) > v:echospace
      while strdisplaywidth(msg) > v:echospace - 1
        let msg = strcharpart(msg, 0, strcharlen(msg) - 1)
      endwhile
      let msg ..= '…'
    endif
    echo msg
  else
    execute 'echohl' a:level ==# 'WARN' ? 'WarningMsg' : 'ErrorMsg'
    echomsg 'mstdn.vim: ' .. a:msg
    echohl None
  endif
endfunction

" The state of the timeline {bufnr} changed: "live", "connecting"...
function! mstdn#internal#state(bufnr, state) abort
  if !bufloaded(a:bufnr)
    return
  endif
  call setbufvar(a:bufnr, 'mstdn_state', a:state)
  call s:placeholder(a:bufnr)
  if !empty(win_findbuf(a:bufnr)) && mode() !~# '^c'
    redrawstatus!
  endif
endfunction

" The line of an empty timeline: what it waits for.
function! s:placeholder(bufnr) abort
  if !getbufvar(a:bufnr, 'mstdn_empty', 1)
    return
  endif
  let state = getbufvar(a:bufnr, 'mstdn_state', '')
  let text = state ==# 'live' ? '  (no statuses yet)'
        \ : state ==# '' || state ==# 'connecting' ? '  (connecting…)'
        \ : '  (' .. state .. ')'
  if getbufline(a:bufnr, 1, '$') != [text]
    call setbufvar(a:bufnr, '&modifiable', 1)
    silent call deletebufline(a:bufnr, 1, '$')
    call setbufline(a:bufnr, 1, text)
    call setbufvar(a:bufnr, '&modifiable', 0)
    call setbufvar(a:bufnr, '&modified', 0)
  endif
endfunction

" {user} logged in: its timelines (empty when they were opened before) are
" opened again.
function! mstdn#internal#logged_in(user) abort
  for info in getbufinfo(#{bufloaded: 1})
    if stridx(info.name, 'mstdn://' .. a:user .. '/') == 0
      call mstdn#timeline#_load(info.bufnr)
    endif
  endfor
endfunction

function! s:define_signs() abort
  " (Signs of ambiguous width take two cells each with 'ambiwidth' double.)
  let double = &ambiwidth ==# 'double'
  if get(s:, 'signs_double', -1) == double
    return
  endif
  " A LOAD MORE: a band across the window, as a closed fold (the statuses
  " there are not shown).
  call sign_define('mstdn_loadmore', #{linehl: 'MstdnLoadMoreLine'})
  for [name, wide, ascii, hl] in [
        \ ['mstdn_fav', '★', '*', 'MstdnFavourited'],
        \ ['mstdn_boost', '↻', 'R', 'MstdnBoosted'],
        \ ['mstdn_favboost', '★↻', '*R', 'MstdnFavourited']]
    try
      call sign_define(name, #{text: double ? ascii : wide, texthl: hl})
    catch /^Vim\%((\a\+)\)\=:E239:/
      " The text is too wide here (as with 'encoding' not UTF-8).
      call sign_define(name, #{text: ascii, texthl: hl})
    endtry
  endfor
  let s:signs_double = double
endfunction

" Change the lines of the timeline {bufnr} as {ops} say (see
" timeline.Op of the Go side), and place {signs} (#{lnum, name}).
" Lines appended or deleted above the cursor move it with its status; a
" window at the top stays at the top, where the new statuses come.
function! mstdn#internal#apply(bufnr, ops, signs) abort
  if !bufloaded(a:bufnr)
    return
  endif
  try
    call s:apply(a:bufnr, a:ops, a:signs)
  catch
    call mstdn#internal#msg('cannot update the timeline (:call mstdn#timeline#redraw()): '
          \ .. v:exception, 'ERROR')
  endtry
endfunction

function! s:apply(bufnr, ops, signs) abort
  let tops = {}
  for winid in win_findbuf(a:bufnr)
    let info = getwininfo(winid)[0]
    if info.topline == 1
      let tops[winid] = line('.', winid) == 1
    endif
  endfor
  let empty = getbufvar(a:bufnr, 'mstdn_empty', 1)
  " The ids of the items of the lines.
  let ids = getbufvar(a:bufnr, 'mstdn_ids', [])
  " The windows whose cursor is on a LOAD MORE: once its statuses come, the
  " cursor goes to the first of them.
  let old = {}
  for id in ids
    let old[id] = 1
  endfor
  let on_lm = {}
  for winid in win_findbuf(a:bufnr)
    let id = get(ids, line('.', winid) - 1, '')
    if id =~# '^loadmore-'
      let on_lm[winid] = id
    endif
  endfor
  call setbufvar(a:bufnr, '&modifiable', 1)
  try
    for op in a:ops
      if op.op ==# 'reset'
        silent call deletebufline(a:bufnr, 1, '$')
        let lines = op.lines is v:null ? [] : op.lines
        call setbufline(a:bufnr, 1, empty(lines) ? [''] : lines)
        let empty = empty(lines)
        let ids = op.ids is v:null ? [] : copy(op.ids)
      elseif op.op ==# 'delete'
        silent call deletebufline(a:bufnr, op.lnum, op.lnum + op.count - 1)
        call remove(ids, op.lnum - 1, op.lnum + op.count - 2)
        let empty = empty(ids)
      elseif op.op ==# 'insert'
        call appendbufline(a:bufnr, op.lnum, op.lines)
        call extend(ids, op.ids, op.lnum)
        if empty
          " (The empty line of an empty buffer is not a status.)
          silent call deletebufline(a:bufnr, '$')
          let empty = 0
        endif
      elseif op.op ==# 'set'
        call setbufline(a:bufnr, op.lnum, op.lines)
        let ids[op.lnum - 1 : op.lnum + len(op.ids) - 2] = op.ids
      endif
    endfor
  finally
    call setbufvar(a:bufnr, 'mstdn_empty', empty)
    call setbufvar(a:bufnr, 'mstdn_ids', ids)
    call setbufvar(a:bufnr, '&modifiable', 0)
    call setbufvar(a:bufnr, '&modified', 0)
  endtry
  for [winid, at_first] in items(tops)
    let winid = str2nr(winid)
    if at_first
      call win_execute(winid, 'call cursor(1, 1)')
    endif
    call win_execute(winid, 'call winrestview(#{topline: 1})')
  endfor
  for [winid, id] in items(on_lm)
    let pos = index(ids, id)
    let first = pos
    while first > 0 && !has_key(old, ids[first - 1])
      let first -= 1
    endwhile
    if pos >= 0 && first < pos
      call win_execute(str2nr(winid), printf('call cursor(%d, 1)', first + 1))
    endif
  endfor
  call s:placeholder(a:bufnr)
  call s:center_alone(a:bufnr)
  call mstdn#preview#_lines_changed(a:bufnr)
  call s:define_signs()
  call sign_unplace('mstdn', #{buffer: a:bufnr})
  call sign_placelist(map(copy(a:signs),
        \ {_, s -> #{buffer: a:bufnr, group: 'mstdn', name: s.name, lnum: s.lnum}}))
  if !empty(win_findbuf(a:bufnr)) && mode() !~# '^c'
    redraw
  endif
endfunction

" A timeline whose only line is a LOAD MORE (it is being loaded, and the
" statuses will be there) shows it at the center of its window: virtual
" lines above it, and spaces before it.
function! mstdn#internal#center_alone(bufnr) abort
  call s:center_alone(a:bufnr)
endfunction

let s:ns = has('nvim') ? nvim_create_namespace('mstdn_center') : 0

function! s:center_alone(bufnr) abort
  let ids = getbufvar(a:bufnr, 'mstdn_ids', [])
  let alone = len(ids) == 1 && ids[0] =~# '^loadmore-'
  let winid = get(win_findbuf(a:bufnr), 0, 0)
  if has('nvim')
    call nvim_buf_clear_namespace(a:bufnr, s:ns, 0, -1)
  elseif has('textprop')
    if empty(prop_type_get('mstdn_center', #{bufnr: a:bufnr}))
      call prop_type_add('mstdn_center', #{bufnr: a:bufnr})
    endif
    call prop_remove(#{type: 'mstdn_center', bufnr: a:bufnr, all: 1})
  else
    return
  endif
  if !alone || winid == 0
    return
  endif
  let line = get(getbufline(a:bufnr, 1), 0, '')
  let text = trim(line)
  let above = max([0, (winheight(winid) - 1) / 2])
  let width = winwidth(winid) - getwininfo(winid)[0].textoff
  let pad = max([0, (width - strdisplaywidth(text)) / 2 - (strdisplaywidth(line) - strdisplaywidth(text))])
  if has('nvim')
    call nvim_buf_set_extmark(a:bufnr, s:ns, 0, 0, #{
          \ virt_lines: repeat([[['', '']]], above), virt_lines_above: v:true,
          \ virt_text: [[repeat(' ', pad), '']], virt_text_pos: 'inline'})
    " (The lines above the first show only when the window is scrolled up
    " to them.)
    call win_execute(winid, 'call winrestview(#{topline: 1, topfill: ' .. above .. '})')
  else
    for _ in range(above)
      call prop_add(1, 0, #{type: 'mstdn_center', bufnr: a:bufnr, text: ' ', text_align: 'above'})
    endfor
    if pad > 0
      call prop_add(1, 1, #{type: 'mstdn_center', bufnr: a:bufnr, text: repeat(' ', pad)})
    endif
  endif
endfunction

" How much of what is fetched came: "120 KB", "1.5 MB".
function! mstdn#internal#size(bytes) abort
  if a:bytes < 1024
    return a:bytes .. ' B'
  elseif a:bytes < 1024 * 1024
    return (a:bytes + 512) / 1024 .. ' KB'
  endif
  return printf('%.1f MB', a:bytes / 1048576.0)
endfunction

" The bar of what is fetched: {done} of {total} bytes ({total} < 0: not
" known), {width} cells of the bar.
function! mstdn#internal#bar(done, total, width = 10) abort
  if a:total <= 0
    return mstdn#internal#size(a:done)
  endif
  let pct = min([100, a:done * 100 / a:total])
  let n = a:width * pct / 100
  return printf('%s%s %d%% %s/%s', repeat('▰', n), repeat('▱', a:width - n), pct,
        \ mstdn#internal#size(a:done), mstdn#internal#size(a:total))
endfunction
