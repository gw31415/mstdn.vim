" Internal: the functions the binary of mstdn.vim calls.

" Show a message. {level} is "INFO" or "ERROR".
function! mstdn#internal#msg(msg, level) abort
  if has('nvim')
    call v:lua.vim.notify('mstdn.vim: ' .. a:msg,
          \ a:level ==# 'INFO' ? v:lua.vim.log.levels.INFO : v:lua.vim.log.levels.ERROR,
          \ #{title: 'mstdn.vim'})
  elseif a:level ==# 'INFO'
    echo 'mstdn.vim: ' .. a:msg
  else
    echohl ErrorMsg
    echomsg 'mstdn.vim: ' .. a:msg
    echohl None
  endif
endfunction

function! s:define_signs() abort
  if !empty(sign_getdefined('mstdn_fav'))
    return
  endif
  call sign_define('mstdn_fav', #{text: '▸', texthl: 'MstdnFavourited'})
  call sign_define('mstdn_boost', #{text: '↻', texthl: 'MstdnBoosted'})
  call sign_define('mstdn_favboost', #{text: '▸↻', texthl: 'MstdnFavourited'})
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
  call s:define_signs()
  call sign_unplace('mstdn', #{buffer: a:bufnr})
  call sign_placelist(map(copy(a:signs),
        \ {_, s -> #{buffer: a:bufnr, group: 'mstdn', name: s.name, lnum: s.lnum}}))
  if !empty(win_findbuf(a:bufnr)) && mode() !~# '^c'
    redraw
  endif
endfunction
