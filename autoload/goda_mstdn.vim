" The goda.vim side of mstdn.vim: the plugin "mstdn" of goda.vim, whose
" binary goda.vim builds from the directory of mstdn.vim itself (it needs Go)
" with the first call, and again when mstdn.vim is updated.

" Bump with mstdn.ScriptVersion (Go) when the requests change.
let s:version = 2

let s:goda = goda#configured#new('mstdn', #{
      \ version: s:version,
      \ module: 'github.com/gw31415/mstdn.vim',
      \ dir: expand('<sfile>:p:h:h'),
      \ status: v:false,
      \ })
call s:goda.register()

" Build the binary again (the errors of goda.vim say to call it).
function! goda_mstdn#build() abort
  call s:goda.build()
  call s:goda.register()
endfunction

function! goda_mstdn#request(method, ...) abort
  return call('goda#request', ['mstdn', a:method] + a:000)
endfunction

" Without a timeout: for what may take long (an upload).
function! goda_mstdn#request_wait(method, ...) abort
  return call('goda#request_wait', ['mstdn', a:method] + a:000)
endfunction

function! goda_mstdn#notify(method, ...) abort
  call call('goda#notify', ['mstdn', a:method] + a:000)
endfunction
