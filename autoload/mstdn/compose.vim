" A buffer to write a status in: :write posts it, and the buffer goes.
" (mstdn-editor.vim is a richer one.)

" Open a window to write a status as {user} ("username@server"). {params}
" are those of the status to start with (#{status: '@bob ', in_reply_to_id:
" ...}); {title} says what it is.
function! mstdn#compose#open(user, params = {}, title = '') abort
  let name = 'mstdn-post://' .. a:user
  if bufexists(name)
    " (One at a time: a status not posted yet is not lost.)
    let win = bufwinid(name)
    if win > 0
      call win_gotoid(win)
    else
      execute 'belowright sbuffer' bufnr(name)
    endif
    call mstdn#internal#msg('a status is being written: :write posts it, :bwipeout! drops it', 'WARN')
    return
  endif
  execute 'belowright' get(g:, 'mstdn#compose_height', 8) .. 'new' fnameescape(name)
  setlocal buftype=acwrite bufhidden=wipe noswapfile nobuflisted
  setlocal filetype=mstdn_post
  let b:mstdn_post = #{user: a:user, params: copy(a:params)}
  let text = get(a:params, 'status', '')
  call setline(1, split(text, "\n", 1))
  setlocal nomodified
  let &l:statusline = ' ' .. (empty(a:title) ? 'New status' : a:title)
        \ .. ' as ' .. a:user .. '   %=:w posts, :q! drops '
  augroup mstdn-compose
    autocmd! * <buffer>
    autocmd BufWriteCmd <buffer> call s:post()
  augroup END
  " At the end of the text (after the mentions of a reply), or before the
  " hashtag of a hashtag timeline.
  if text =~# '^ #'
    call cursor(1, 1)
    startinsert
  else
    call cursor(line('$'), 1)
    startinsert!
  endif
endfunction

function! s:post() abort
  let text = trim(join(getline(1, '$'), "\n"))
  if empty(text)
    call mstdn#internal#msg('nothing to post', 'WARN')
    return
  endif
  let params = extend(copy(b:mstdn_post.params), #{status: text})
  call filter(params, '!(type(v:val) == v:t_string && empty(v:val))')
  try
    call mstdn#request#rest(b:mstdn_post.user, '/api/v1/statuses', 'POST', params)
  catch
    " (The text stays: :write again.)
    call mstdn#internal#msg('not posted: ' .. substitute(v:exception, '^\%(Vim\%((\a\+)\)\=:\)\=\%(goda: \)\=', '', ''), 'ERROR')
    return
  endtry
  setlocal nomodified
  let buf = bufnr()
  if winnr('$') > 1
    close
  endif
  if bufexists(buf)
    execute 'bwipeout' buf
  endif
  call mstdn#internal#msg('Posted.', 'INFO')
endfunction
