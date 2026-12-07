" Log in to {server} (its domain: "mstdn.jp") with an access token: the
" user is then username@server, of the token.  Without {token} it is asked
" for, not shown nor kept in the history.  The timelines of the user opened
" before are then loaded.
function! mstdn#user#login(server = '', token = '') abort
  let server = a:server
  if empty(server)
    let server = input('Server (its domain, e.g. mstdn.jp): ')
    if empty(server)
      return
    endif
  endif
  let token = a:token
  if empty(token)
    echo printf('The access token: https://%s/settings/applications (read and write)',
          \ substitute(server, '^https\=://\|/$', '', 'g'))
    let token = inputsecret('Access token: ')
    redraw
    if empty(token)
      return
    endif
  endif
  call goda_mstdn#notify('login', server, token)
endfunction

" The users logged in: ["username@server", ...].
function! mstdn#user#login_users() abort
  return goda_mstdn#request('users')
endfunction

" Log {user} ("username@server") out: its token is forgotten.
function! mstdn#user#logout(user) abort
  return goda_mstdn#request('logout', a:user)
endfunction
