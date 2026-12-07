" BufReadCmd of mstdn://*: the buffer is a timeline.
function! mstdn#timeline#_load(bufnr) abort
  call setbufvar(a:bufnr, '&buftype', 'nofile')
  call setbufvar(a:bufnr, '&swapfile', 0)
  call setbufvar(a:bufnr, 'mstdn_empty', 1)
  call setbufvar(a:bufnr, 'mstdn_ids', [])
  call setbufvar(a:bufnr, '&filetype', 'mstdn')
  call setbufvar(a:bufnr, '&modifiable', 0)
  execute 'augroup mstdn-timeline-' .. a:bufnr
    autocmd!
    execute printf('autocmd BufWipeout,BufDelete <buffer=%d> call s:close(%d)', a:bufnr, a:bufnr)
  augroup END
  call goda_mstdn#notify('open', a:bufnr, bufname(a:bufnr))
endfunction

function! s:close(bufnr) abort
  execute 'augroup mstdn-timeline-' .. a:bufnr
    autocmd!
  augroup END
  call goda_mstdn#notify('close', a:bufnr)
endfunction

" The user of the timeline: "username@server".
function! mstdn#timeline#user(bufnr = bufnr()) abort
  return goda_mstdn#request('user', a:bufnr)
endfunction

" The id of the item of the line: of a status, or of a LOAD MORE
" ("loadmore-...").  The line of a status changes as statuses come; its id
" does not.
function! mstdn#timeline#id(lnum = line('.'), bufnr = bufnr()) abort
  let ids = getbufvar(a:bufnr, 'mstdn_ids', [])
  if a:lnum < 1 || a:lnum > len(ids)
    throw 'mstdn.vim: line ' .. a:lnum .. ' is not a status'
  endif
  return ids[a:lnum - 1]
endfunction

" The status of the line (the status boosted, of a boost), as Mastodon
" gives it but the keys of its top level in camelCase.
function! mstdn#timeline#status(lnum = line('.'), bufnr = bufnr()) abort
  return goda_mstdn#request('status', a:bufnr, mstdn#timeline#id(a:lnum, a:bufnr))
endfunction

" The id of the status to act on (the status boosted, of a boost).
function! mstdn#timeline#status_id(lnum = line('.'), bufnr = bufnr()) abort
  return goda_mstdn#request('statusId', a:bufnr, mstdn#timeline#id(a:lnum, a:bufnr))
endfunction

" The parameters a new status of the timeline starts with.
function! mstdn#timeline#status_defaults(bufnr = bufnr()) abort
  return goda_mstdn#request('statusDefaults', a:bufnr)
endfunction

" The buffers of the timelines.
function! mstdn#timeline#buffers() abort
  return goda_mstdn#request('timelines')
endfunction

" {action} ("favourite", ...) the status {st} (mstdn#timeline#status()).
function! s:act(action, st, bufnr) abort
  let user = mstdn#timeline#user(a:bufnr)
  call goda_mstdn#notify('post', user, 'POST', printf('/api/v1/statuses/%s/%s', a:st.id, a:action))
endfunction

function! mstdn#timeline#favourite(lnum = line('.'), bufnr = bufnr()) abort
  call s:act('favourite', mstdn#timeline#status(a:lnum, a:bufnr), a:bufnr)
endfunction

function! mstdn#timeline#unfavourite(lnum = line('.'), bufnr = bufnr()) abort
  call s:act('unfavourite', mstdn#timeline#status(a:lnum, a:bufnr), a:bufnr)
endfunction

" {key} of the status of the line: favourite it or not, ...
function! s:toggle(key, on, off, lnum, bufnr) abort
  let st = mstdn#timeline#status(a:lnum, a:bufnr)
  call s:act(get(st, a:key, v:false) is v:true ? a:off : a:on, st, a:bufnr)
endfunction

function! mstdn#timeline#toggle_favourite(lnum = line('.'), bufnr = bufnr()) abort
  call s:toggle('favourited', 'favourite', 'unfavourite', a:lnum, a:bufnr)
endfunction

function! mstdn#timeline#toggle_boost(lnum = line('.'), bufnr = bufnr()) abort
  call s:toggle('reblogged', 'reblog', 'unreblog', a:lnum, a:bufnr)
endfunction

function! mstdn#timeline#toggle_bookmark(lnum = line('.'), bufnr = bufnr()) abort
  call s:toggle('bookmarked', 'bookmark', 'unbookmark', a:lnum, a:bufnr)
endfunction

" The URL of the status of the line.
function! mstdn#timeline#url(lnum = line('.'), bufnr = bufnr()) abort
  let st = mstdn#timeline#status(a:lnum, a:bufnr)
  return get(st, 'url', v:null) is v:null ? get(st, 'uri', '') : st.url
endfunction

" Open the status of the line in the browser.
function! mstdn#timeline#browse(lnum = line('.'), bufnr = bufnr()) abort
  let url = mstdn#timeline#url(a:lnum, a:bufnr)
  if has('nvim')
    call v:lua.vim.ui.open(url)
  elseif exists('*dist#vim9#Open')
    call dist#vim9#Open(url)
  else
    call netrw#BrowseX(url, 0)
  endif
endfunction

" Fetch the statuses of the LOAD MORE of the line.
function! mstdn#timeline#load_more(lnum = line('.'), bufnr = bufnr()) abort
  call goda_mstdn#notify('loadMore', a:bufnr, mstdn#timeline#id(a:lnum, a:bufnr))
endfunction

function! mstdn#timeline#is_load_more(lnum = line('.'), bufnr = bufnr()) abort
  return getbufvar(a:bufnr, 'mstdn_ids', [])->get(a:lnum - 1, '') =~# '^loadmore-'
endfunction

" Run mstdn#timeline#{name}() from a mapping: on a line that is not a
" status (a LOAD MORE, an empty timeline) or on an error, a message of one
" line instead of an exception.
function! mstdn#timeline#map(name, ...) abort
  if a:name !=# 'enter' && a:name !=# 'load_more'
        \ && get(b:, 'mstdn_ids', [])->get(line('.') - 1, 'loadmore-') =~# '^loadmore-'
    call mstdn#internal#msg('not a status', 'WARN')
    return
  endif
  try
    call call('mstdn#timeline#' .. a:name, a:000)
  catch
    call mstdn#internal#msg(substitute(v:exception, '^\%(Vim\%((\a\+)\)\=:\)\=\%(goda: \)\=', '', ''), 'ERROR')
  endtry
endfunction

" yu: yank the URL of the status of the line.
function! mstdn#timeline#yank_url(reg = v:register) abort
  let url = mstdn#timeline#url()
  call setreg(a:reg, url)
  echo 'Yanked: ' .. url
endfunction

" <CR>: the LOAD MORE, or the popup of the status.
function! mstdn#timeline#enter(lnum = line('.')) abort
  if mstdn#timeline#is_load_more(a:lnum)
    call mstdn#timeline#load_more(a:lnum)
  else
    call mstdn#preview#toggle(a:lnum)
  endif
endfunction

" Connect the account of the timeline again.
function! mstdn#timeline#reconnect(bufnr = bufnr()) abort
  call goda_mstdn#notify('reconnect', a:bufnr)
endfunction

" Connect again the accounts whose connection is lost (they are tried
" again by themselves too).
function! mstdn#timeline#reconnect_all() abort
  call goda_mstdn#notify('reconnect', 0)
endfunction

function! mstdn#timeline#redraw(bufnr = bufnr()) abort
  call goda_mstdn#notify('redraw', a:bufnr)
endfunction
