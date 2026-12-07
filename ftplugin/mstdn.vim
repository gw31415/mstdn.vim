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
nnoremap <buffer><silent> <Plug>(mstdn-conceal) <Cmd>call mstdn#preview#conceal()<CR>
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

" The keys that mean in Vim what they do here (|mstdn-keys|): <CR> opens
" the item of the line (quickfix, netrw), K looks it up, gx opens its URL,
" zo/zc open and close what is hidden (folds), ]/[ the next/previous,
" <F1> help, y yanks. The actions that have no such key are under
" <LocalLeader>, the key of Vim for the mappings of a filetype.
let s:maps = [
      \ ['<CR>', 'enter'], ['K', 'popup'], ['gx', 'browse'],
      \ ['zo', 'reveal'], ['zc', 'conceal'],
      \ [']i', 'image-next'], ['[i', 'image-prev'],
      \ ['yu', 'yank-url'], ['<F1>', 'help'],
      \ ['<LocalLeader>f', 'favourite'], ['<LocalLeader>b', 'boost'],
      \ ['<LocalLeader>m', 'bookmark'], ['<LocalLeader>r', 'reply'],
      \ ['<LocalLeader>n', 'compose'],
      \ ]
for [s:key, s:name] in s:maps
  execute 'nmap <buffer><nowait>' s:key '<Plug>(mstdn-' .. s:name .. ')'
  let b:undo_ftplugin ..= ' | silent! nunmap <buffer> ' .. s:key
endfor
unlet s:maps s:key s:name
" While the popup is open: <Esc> closes it, <C-d> and <C-u> scroll it.
nnoremap <buffer><silent><expr> <Esc> mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#close()<CR>' : '<Esc>'
nnoremap <buffer><silent><expr> <C-d> mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#scroll(5)<CR>' : '<C-d>'
nnoremap <buffer><silent><expr> <C-u> mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#scroll(-5)<CR>' : '<C-u>'
let b:undo_ftplugin ..= ' | silent! nunmap <buffer> <Esc>'
      \ .. ' | silent! nunmap <buffer> <C-d> | silent! nunmap <buffer> <C-u>'
