if exists('b:did_ftplugin')
  finish
endif
let b:did_ftplugin = 1

setlocal nowrap nolist nospell nonumber norelativenumber
setlocal signcolumn=yes scrolloff=0 cursorline
let b:undo_ftplugin = 'setlocal wrap< list< spell< number< relativenumber< signcolumn< scrolloff< cursorline<'

if get(g:, 'mstdn_no_default_mappings', 0)
  finish
endif

nnoremap <buffer><silent> <CR> <Cmd>call mstdn#timeline#map('enter')<CR>
nnoremap <buffer><silent> K <Cmd>call mstdn#preview#toggle()<CR>
nnoremap <buffer><silent> <C-j> <Cmd>call mstdn#preview#next(1)<CR>
nnoremap <buffer><silent> <C-k> <Cmd>call mstdn#preview#next(-1)<CR>
nnoremap <buffer><silent><nowait> f <Cmd>call mstdn#timeline#map('toggle_favourite')<CR>
nnoremap <buffer><silent><nowait> B <Cmd>call mstdn#timeline#map('toggle_boost')<CR>
nnoremap <buffer><silent> gx <Cmd>call mstdn#timeline#map('browse')<CR>
nnoremap <buffer><silent> yu <Cmd>call mstdn#timeline#map('yank_url', v:register)<CR>
nnoremap <buffer><silent> <C-r> <Cmd>call mstdn#timeline#reconnect()<CR>
" The popup scrolls while it is open.
nnoremap <buffer><silent><expr> <C-d> mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#scroll(5)<CR>' : '<C-d>'
nnoremap <buffer><silent><expr> <C-u> mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#scroll(-5)<CR>' : '<C-u>'
" G: the end, and the statuses older than it.
nnoremap <buffer><silent><expr> G v:count == 0 && mstdn#timeline#is_load_more(line('$'))
      \ ? 'G<Cmd>call mstdn#timeline#load_more(line("$"))<CR>' : 'G'
let b:undo_ftplugin ..= ' | silent! nunmap <buffer> <CR> | silent! nunmap <buffer> K'
      \ .. ' | silent! nunmap <buffer> <C-j> | silent! nunmap <buffer> <C-k>'
      \ .. ' | silent! nunmap <buffer> f | silent! nunmap <buffer> B | silent! nunmap <buffer> gx'
      \ .. ' | silent! nunmap <buffer> yu | silent! nunmap <buffer> <C-r> | silent! nunmap <buffer> G'
      \ .. ' | silent! nunmap <buffer> <C-d> | silent! nunmap <buffer> <C-u>'
