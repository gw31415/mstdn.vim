" The e2e test of mstdn.vim (see e2e_test.go): writes the failures and "OK"
" to $MSTDN_TEST_RESULT, and quits.
let s:errors = []
function! s:check(cond, msg) abort
  if !a:cond
    call add(s:errors, a:msg)
  endif
endfunction
function! s:wait(expr, msg) abort
  for _ in range(200)
    if eval(a:expr)
      return 1
    endif
    sleep 20m
  endfor
  call add(s:errors, 'timed out: ' .. a:msg)
  return 0
endfunction

try
  execute 'set runtimepath^=' .. $MSTDN_TEST_GODA .. ',' .. $MSTDN_TEST_ROOT
  filetype plugin on
  syntax on
  runtime plugin/mstdn.vim
  let g:goda_mstdn#binary = $MSTDN_TEST_BIN
  let g:mstdn#image_backend = 'kitty'
  let s:user = 'alice@' .. $MSTDN_TEST_SERVER

  call s:check(mstdn#user#login_users() == [s:user], 'login_users')

  " The timeline.
  execute 'edit mstdn://' .. s:user .. '/home'
  call s:check(&filetype ==# 'mstdn', 'filetype')
  call s:wait('line("$") == 21', 'the timeline')
  call s:check(getline(1) =~# '^\%(\d\d/\d\d\|     \) \d\d:\d\d @bob_b \+status 30', 'line 1: ' .. getline(1))
  call s:check(getline('$') =~# 'LOAD MORE', 'LOAD MORE')
  call s:check(!&modifiable, 'modifiable')

  " The loading bar: gone once the statuses came; the cache.
  call s:wait('empty(get(b:, "mstdn_progress", {}))', 'the end of the loading bar')
  call s:check(mstdn#timeline#title() !~# '⟳', 'title: ' .. mstdn#timeline#title())
  call mstdn#internal#progress(bufnr(), 'latest', 1536, 4096)
  call s:check(mstdn#timeline#title() =~# '⟳ loading ▰▰▰▱▱▱▱▱▱▱ 37% 2 KB/4 KB$', 'bar: ' .. mstdn#timeline#title())
  call mstdn#internal#progress(bufnr(), 'latest', -1, -1)
  call s:check(mstdn#internal#bar(300, -1) ==# '300 B', 'bar without the total')
  call s:check(mstdn#cache#size().dir ==# $MSTDN_VIM_CACHE, 'cache dir: ' .. string(mstdn#cache#size()))

  " A status that comes keeps the cursor on its status.
  call cursor(5, 1)
  let s:line = getline('.')
  call mstdn#request#post(s:user, #{status: 'from vim'})
  call s:wait('getline(1) =~# "from vim"', 'the status posted')
  call s:check(getline('.') ==# s:line && line('.') == 6, 'the cursor moved: ' .. line('.'))

  " Favourite.
  call mstdn#timeline#toggle_favourite()
  call s:wait('!empty(sign_getplaced(bufnr(), #{group: "mstdn"})[0].signs)', 'the sign')
  call s:check(get(get(sign_getplaced(bufnr(), #{group: 'mstdn'})[0].signs, 0, {}), 'lnum', 0) == 6, 'the sign line')
  call s:check(mstdn#timeline#status().favourited, 'favourited')

  " The popup, with an image (none: the statuses have no media).
  call mstdn#preview#open()
  call s:check(mstdn#preview#is_open(), 'the popup')
  " Opening it moves nothing: it stays open; and it scrolls.
  doautocmd CursorMoved
  call s:check(mstdn#preview#is_open(), 'the popup closed by itself')
  call s:check(mstdn#preview#scroll(1), 'scroll')
  call mstdn#preview#toggle()
  call s:check(!mstdn#preview#is_open(), 'toggle')
  call mstdn#preview#toggle()
  call s:check(mstdn#preview#is_open(), 'toggle again')
  normal! j
  doautocmd CursorMoved
  call s:check(!mstdn#preview#is_open(), 'the popup closed')

  " The keys on a line that is not a status: a message, not an error.
  let s:n = line('$')
  normal G
  call s:check(getline('.') =~# 'LOAD MORE: older', 'the last LOAD MORE: ' .. getline('.'))
  execute "normal \\f"
  sleep 100m
  call s:check(line('$') == s:n, 'G or \\f loads')
  " LOAD MORE at the end, with <CR>.
  execute "normal \<CR>"
  call s:wait('line("$") == s:n + 10', 'LOAD MORE')

  " The buffer deleted.
  let s:bufnr = bufnr()
  bwipeout!
  call s:wait('index(mstdn#timeline#buffers(), s:bufnr) < 0', 'the timeline closed')

  let s:log = filter(goda#log('mstdn'), 'v:val =~# "notify\\]"')
  call s:check(empty(s:log), 'errors: ' .. string(s:log))
catch
  call add(s:errors, v:exception .. ' at ' .. v:throwpoint)
endtry
call writefile(s:errors + ['OK'], $MSTDN_TEST_RESULT)
qall!
