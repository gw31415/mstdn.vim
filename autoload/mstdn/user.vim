" Log in to {server} with an access token: the user is then
" username@server, of the token.
function! mstdn#user#login(server, token) abort
  call goda_mstdn#notify('login', a:server, a:token)
endfunction

" The users logged in: ["username@server", ...].
function! mstdn#user#login_users() abort
  return goda_mstdn#request('users')
endfunction

" Log {user} ("username@server") out: its token is forgotten.
function! mstdn#user#logout(user) abort
  return goda_mstdn#request('logout', a:user)
endfunction
