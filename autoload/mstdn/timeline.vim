" BufReadCmd of mstdn://*: the buffer is a timeline.
function! mstdn#timeline#_load(bufnr) abort
  call setbufvar(a:bufnr, '&buftype', 'nofile')
  call setbufvar(a:bufnr, '&swapfile', 0)
  call setbufvar(a:bufnr, 'mstdn_empty', 1)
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

" The status of the line (the status boosted, of a boost), as Mastodon
" gives it but the keys of its top level in camelCase.
function! mstdn#timeline#status(lnum = line('.'), bufnr = bufnr()) abort
  return goda_mstdn#request('status', a:bufnr, a:lnum)
endfunction

function! mstdn#timeline#status_id(lnum = line('.'), bufnr = bufnr()) abort
  return goda_mstdn#request('statusId', a:bufnr, a:lnum)
endfunction

" The parameters a new status of the timeline starts with.
function! mstdn#timeline#status_defaults(bufnr = bufnr()) abort
  return goda_mstdn#request('statusDefaults', a:bufnr)
endfunction

" The buffers of the timelines.
function! mstdn#timeline#buffers() abort
  return goda_mstdn#request('timelines')
endfunction

function! s:act(action, lnum, bufnr) abort
  let user = mstdn#timeline#user(a:bufnr)
  let id = mstdn#timeline#status_id(a:lnum, a:bufnr)
  call goda_mstdn#notify('post', user, 'POST', printf('/api/v1/statuses/%s/%s', id, a:action))
endfunction

function! mstdn#timeline#favourite(lnum = line('.'), bufnr = bufnr()) abort
  call s:act('favourite', a:lnum, a:bufnr)
endfunction

function! mstdn#timeline#unfavourite(lnum = line('.'), bufnr = bufnr()) abort
  call s:act('unfavourite', a:lnum, a:bufnr)
endfunction

function! mstdn#timeline#toggle_favourite(lnum = line('.'), bufnr = bufnr()) abort
  let st = mstdn#timeline#status(a:lnum, a:bufnr)
  call s:act(get(st, 'favourited', v:false) ? 'unfavourite' : 'favourite', a:lnum, a:bufnr)
endfunction

function! mstdn#timeline#toggle_boost(lnum = line('.'), bufnr = bufnr()) abort
  let st = mstdn#timeline#status(a:lnum, a:bufnr)
  call s:act(get(st, 'reblogged', v:false) ? 'unreblog' : 'reblog', a:lnum, a:bufnr)
endfunction

function! mstdn#timeline#toggle_bookmark(lnum = line('.'), bufnr = bufnr()) abort
  let st = mstdn#timeline#status(a:lnum, a:bufnr)
  call s:act(get(st, 'bookmarked', v:false) ? 'unbookmark' : 'bookmark', a:lnum, a:bufnr)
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
  call goda_mstdn#notify('loadMore', a:bufnr, a:lnum)
endfunction

function! mstdn#timeline#is_load_more(lnum = line('.'), bufnr = bufnr()) abort
  return getbufline(a:bufnr, a:lnum)->get(0, '') =~# 'LOAD MORE'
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
