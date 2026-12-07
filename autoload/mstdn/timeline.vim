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

" {action} ("favourite", ...) the status {st} (mstdn#timeline#status()),
" and show {done} once it is done.
function! s:act(action, st, bufnr, done = '') abort
  let user = mstdn#timeline#user(a:bufnr)
  call goda_mstdn#notify('post', user, 'POST',
        \ printf('/api/v1/statuses/%s/%s', a:st.id, a:action), v:null, a:done)
endfunction

" "@alice: Hello, world..." of the status {st}, for the messages.
function! s:about(st) abort
  let text = substitute(get(a:st, 'content', ''), '<[^>]*>', ' ', 'g')
  let text = substitute(text, '&amp;', '\&', 'g')->substitute('&lt;', '<', 'g')
        \ ->substitute('&gt;', '>', 'g')->substitute('&quot;', '"', 'g')
        \ ->substitute('&#39;', "'", 'g')->substitute('\s\+', ' ', 'g')->trim()
  if !empty(get(a:st, 'spoilerText', ''))
    let text = 'CW: ' .. a:st.spoilerText
  endif
  if strdisplaywidth(text) > 40
    while strdisplaywidth(text) > 39
      let text = strcharpart(text, 0, strcharlen(text) - 1)
    endwhile
    let text ..= '…'
  endif
  return '@' .. get(get(a:st, 'account', {}), 'acct', '?') .. ': ' .. text
endfunction

function! mstdn#timeline#favourite(lnum = line('.'), bufnr = bufnr()) abort
  let st = mstdn#timeline#status(a:lnum, a:bufnr)
  call s:act('favourite', st, a:bufnr, '★ Favourited ' .. s:about(st))
endfunction

function! mstdn#timeline#unfavourite(lnum = line('.'), bufnr = bufnr()) abort
  let st = mstdn#timeline#status(a:lnum, a:bufnr)
  call s:act('unfavourite', st, a:bufnr, 'Unfavourited ' .. s:about(st))
endfunction

" {key} of the status of the line: favourite it or not, ...  {words} are
" those of the messages: [[on, done], [off, done]].  With {confirm} it asks first.
function! s:toggle(key, on, off, words, lnum, bufnr, confirm = 0) abort
  let st = mstdn#timeline#status(a:lnum, a:bufnr)
  let undo = get(st, a:key, v:false) is v:true
  let [word, done] = a:words[undo ? 1 : 0]
  if a:confirm && confirm(word .. ' ' .. s:about(st) .. '?', "&Yes\n&No", 2) != 1
    echo ''
    return
  endif
  call s:act(undo ? a:off : a:on, st, a:bufnr, done .. ' ' .. s:about(st))
endfunction

function! mstdn#timeline#toggle_favourite(lnum = line('.'), bufnr = bufnr()) abort
  call s:toggle('favourited', 'favourite', 'unfavourite', [['Favourite', '★ Favourited'], ['Unfavourite', 'Unfavourited']], a:lnum, a:bufnr)
endfunction

" Boost the status of the line, or not: after asking (but with
" g:mstdn#confirm_boost 0), since the followers see it.
function! mstdn#timeline#toggle_boost(lnum = line('.'), bufnr = bufnr()) abort
  call s:toggle('reblogged', 'reblog', 'unreblog', [['Boost', '↻ Boosted'], ['Unboost', 'Unboosted']], a:lnum, a:bufnr,
        \ get(g:, 'mstdn#confirm_boost', 1))
endfunction

function! mstdn#timeline#toggle_bookmark(lnum = line('.'), bufnr = bufnr()) abort
  call s:toggle('bookmarked', 'bookmark', 'unbookmark', [['Bookmark', 'Bookmarked'], ['Unbookmark', 'Unbookmarked']], a:lnum, a:bufnr)
endfunction

" Write a reply to the status of the line (mstdn#compose#open()).
function! mstdn#timeline#reply(lnum = line('.'), bufnr = bufnr()) abort
  let st = mstdn#timeline#status(a:lnum, a:bufnr)
  let user = mstdn#timeline#user(a:bufnr)
  let me = split(user, '@')[0]
  let accts = [st.account.acct] + map(copy(get(st, 'mentions', [])), 'v:val.acct')
  let accts = filter(uniq(accts), 'v:val !=# me && v:val !=# user')
  call mstdn#compose#open(user, #{
        \ status: join(map(accts, '"@" .. v:val'), ' ') .. (empty(accts) ? '' : ' '),
        \ in_reply_to_id: st.id, visibility: get(st, 'visibility', 'public'),
        \ spoiler_text: get(st, 'spoilerText', ''),
        \ }, 'Reply to ' .. s:about(st))
endfunction

" Write a status that mentions the author of the status of the line.
function! mstdn#timeline#mention(lnum = line('.'), bufnr = bufnr()) abort
  let st = mstdn#timeline#status(a:lnum, a:bufnr)
  call mstdn#compose#open(mstdn#timeline#user(a:bufnr),
        \ #{status: '@' .. st.account.acct .. ' '}, 'Mention @' .. st.account.acct)
endfunction

" Write a new status of the timeline (mstdn#compose#open()).
function! mstdn#timeline#compose(bufnr = bufnr()) abort
  call mstdn#compose#open(mstdn#timeline#user(a:bufnr), mstdn#timeline#status_defaults(a:bufnr))
endfunction

" The URL of the status of the line.
function! mstdn#timeline#url(lnum = line('.'), bufnr = bufnr()) abort
  let st = mstdn#timeline#status(a:lnum, a:bufnr)
  return get(st, 'url', v:null) is v:null ? get(st, 'uri', '') : st.url
endfunction

" Open the status of the line in the browser.
function! mstdn#timeline#browse(lnum = line('.'), bufnr = bufnr()) abort
  call mstdn#timeline#open_url(mstdn#timeline#url(a:lnum, a:bufnr))
endfunction

" Open {url} in the browser.
function! mstdn#timeline#open_url(url) abort
  let url = a:url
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
  if index(['enter', 'compose'], a:name) < 0
        \ && get(b:, 'mstdn_ids', [])->get(line('.') - 1, 'loadmore-') =~# '^loadmore-'
    call mstdn#internal#msg('not a status', 'WARN')
    return
  endif
  try
    call call('mstdn#timeline#' .. a:name, a:000)
  catch
    call mstdn#internal#msg(substitute(v:exception, '^\%(Vim\%((\a\+)\)\=:\)\=\%(goda: \)\=\%(mstdn.vim: \)\=', '', ''), 'ERROR')
  endtry
endfunction

" yu: yank the URL of the status of the line.
function! mstdn#timeline#yank_url(reg = v:register) abort
  let url = mstdn#timeline#url()
  call setreg(a:reg, url)
  echo 'Yanked: ' .. url
endfunction

" The state of the timeline: "live", "connecting", "disconnected,
" reconnecting", "not logged in: ...", for a status line.
function! mstdn#timeline#state(bufnr = bufnr()) abort
  return getbufvar(a:bufnr, 'mstdn_state', '')
endfunction

" The title of the window of a timeline: its URL and its state.
function! mstdn#timeline#title() abort
  let state = mstdn#timeline#state()
  let mark = state ==# 'live' ? '●' : state ==# 'connecting' ? '◌' : '○'
  let progress = get(b:, 'mstdn_progress', {})
  let name = substitute(bufname(), '^mstdn://', '', '')
  if empty(progress)
    return printf(' %s %s  %s   (<F1>: keys)', mark, state, name)
  endif
  " (Short: the window bar of a narrow window cuts it.)
  return printf(' %s %s  %s   ⟳ loading%s %s', mark, state, name,
        \ progress.label ==# 'older' ? ' older' : '', mstdn#internal#bar(progress.done, progress.total))
endfunction

" g?: the keys.
function! mstdn#timeline#help() abort
  let ll = get(g:, 'maplocalleader', '\')
  let keys = [
        \ ['<CR>', 'the status in full (a popup) / LOAD MORE'],
        \ ['K', 'the popup (open / close)'],
        \ ['gx', 'open the status in the browser (the popup open: a link of it)'],
        \ ['<Esc>', 'close the popup'],
        \ ['<C-f> <C-b>', 'scroll the popup'],
        \ ['<C-n> <C-p>', 'the next / previous media of the popup'],
        \ ['<F1>', 'these keys'],
        \ [':e', 'connect and load the timeline again'],
        \ [ll .. 'r', 'reply'],
        \ [ll .. 'm', 'mention the author'],
        \ [ll .. 'f', 'favourite / not'],
        \ [ll .. 'b', 'boost / not, after asking'],
        \ [ll .. 'e', 'the media in full ({count}: the media {count})'],
        \ [ll .. 'x', 'show / hide the text behind the CW'],
        \ [ll .. 'h', 'show / hide the media marked sensitive'],
        \ [ll .. 'n', 'write a new status'],
        \ [ll .. '?', 'these keys'],
        \ ]
  echohl Title
  echo 'mstdn.vim (:help mstdn-keys)'
  echohl None
  for [k, what] in keys
    echohl Special
    echo printf('  %-12s', k)
    echohl None
    echon what
  endfor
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
