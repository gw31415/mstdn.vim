if exists('b:did_ftplugin')
  finish
endif
let b:did_ftplugin = 1

setlocal nowrap nolist nospell nonumber norelativenumber
setlocal signcolumn=yes scrolloff=0 cursorline
let b:undo_ftplugin = 'setlocal wrap< list< spell< number< relativenumber< signcolumn< scrolloff< cursorline<'

" The URL and the state of the timeline: in the window bar of Neovim, or the
" status line of Vim (when the user has none of the window).
if get(g:, 'mstdn#title', 1)
  if exists('&winbar')
    if empty(&l:winbar)
      setlocal winbar=%{mstdn#timeline#title()}
      let b:undo_ftplugin ..= ' | setlocal winbar<'
    endif
  elseif empty(&l:statusline)
    setlocal statusline=%{mstdn#timeline#title()}%=%l/%L\ 
    let b:undo_ftplugin ..= ' | setlocal statusline<'
  endif
endif

" The mappings: <Plug>(mstdn-...), to map other keys to.
nnoremap <buffer><silent> <Plug>(mstdn-enter) <Cmd>call mstdn#timeline#map('enter')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-popup) <Cmd>call mstdn#preview#toggle()<CR>
nnoremap <buffer><silent> <Plug>(mstdn-image-next) <Cmd>call mstdn#preview#next(v:count1)<CR>
nnoremap <buffer><silent> <Plug>(mstdn-image-prev) <Cmd>call mstdn#preview#next(-v:count1)<CR>
nnoremap <buffer><silent> <Plug>(mstdn-reveal) <Cmd>call mstdn#preview#reveal()<CR>
nnoremap <buffer><silent> <Plug>(mstdn-close) <Cmd>call mstdn#preview#close()<CR>
nnoremap <buffer><silent> <Plug>(mstdn-favourite) <Cmd>call mstdn#timeline#map('toggle_favourite')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-boost) <Cmd>call mstdn#timeline#map('toggle_boost')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-bookmark) <Cmd>call mstdn#timeline#map('toggle_bookmark')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-reply) <Cmd>call mstdn#timeline#map('reply')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-compose) <Cmd>call mstdn#timeline#map('compose')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-browse) <Cmd>call mstdn#preview#browse()<CR>
nnoremap <buffer><silent> <Plug>(mstdn-yank-url) <Cmd>call mstdn#timeline#map('yank_url', v:register)<CR>
nnoremap <buffer><silent> <Plug>(mstdn-help) <Cmd>call mstdn#timeline#help()<CR>

if get(g:, 'mstdn_no_default_mappings', 0)
  finish
endif

" The keys of Vim to move, search, yank, select and mark are kept. The
" actions take the keys that edit, which a timeline (not modifiable) has
" no use for, and those of Vim for the same thing (K, gx).
let s:maps = [
      \ ['<CR>', 'enter'], ['K', 'popup'],
      \ [']i', 'image-next'], ['[i', 'image-prev'], ['x', 'reveal'],
      \ ['s', 'favourite'], ['R', 'boost'], ['r', 'reply'], ['i', 'compose'],
      \ ['gx', 'browse'], ['yu', 'yank-url'], ['g?', 'help'],
      \ ]
for [s:key, s:name] in s:maps
  execute 'nmap <buffer><nowait>' s:key '<Plug>(mstdn-' .. s:name .. ')'
  let b:undo_ftplugin ..= ' | silent! nunmap <buffer> ' .. s:key
endfor
unlet s:maps s:key s:name
" With the popup open: q and <Esc> close it, <C-d> and <C-u> scroll it.
nnoremap <buffer><silent><expr> q mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#close()<CR>' : 'q'
nnoremap <buffer><silent><expr> <Esc> mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#close()<CR>' : '<Esc>'
nnoremap <buffer><silent><expr> <C-d> mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#scroll(5)<CR>' : '<C-d>'
nnoremap <buffer><silent><expr> <C-u> mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#scroll(-5)<CR>' : '<C-u>'
let b:undo_ftplugin ..= ' | silent! nunmap <buffer> q | silent! nunmap <buffer> <Esc>'
      \ .. ' | silent! nunmap <buffer> <C-d> | silent! nunmap <buffer> <C-u>'
