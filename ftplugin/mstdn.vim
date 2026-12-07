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
nnoremap <buffer><silent> <Plug>(mstdn-close) <Cmd>call mstdn#preview#close()<CR>
nnoremap <buffer><silent> <Plug>(mstdn-browse) <Cmd>call mstdn#preview#browse()<CR>
nnoremap <buffer><silent> <Plug>(mstdn-help) <Cmd>call mstdn#timeline#help()<CR>
nnoremap <buffer><silent> <Plug>(mstdn-favourite) <Cmd>call mstdn#timeline#map('toggle_favourite')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-boost) <Cmd>call mstdn#timeline#map('toggle_boost')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-bookmark) <Cmd>call mstdn#timeline#map('toggle_bookmark')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-reply) <Cmd>call mstdn#timeline#map('reply')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-mention) <Cmd>call mstdn#timeline#map('mention')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-compose) <Cmd>call mstdn#timeline#map('compose')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-toggle-cw) <Cmd>call mstdn#preview#toggle_hidden('text')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-toggle-media) <Cmd>call mstdn#preview#toggle_hidden('media')<CR>
nnoremap <buffer><silent> <Plug>(mstdn-media) <Cmd>call mstdn#preview#image(v:count)<CR>
nnoremap <buffer><silent> <Plug>(mstdn-media-next) <Cmd>call mstdn#preview#next(v:count1)<CR>
nnoremap <buffer><silent> <Plug>(mstdn-media-prev) <Cmd>call mstdn#preview#next(-v:count1)<CR>
nnoremap <buffer><silent> <Plug>(mstdn-yank-url) <Cmd>call mstdn#timeline#map('yank_url', v:register)<CR>

if get(g:, 'mstdn_no_default_mappings', 0)
  finish
endif

" A key of Vim only for what it means in Vim (|mstdn-keys|): <CR> opens the
" item of the line (quickfix, netrw), K looks it up, gx opens its URL, <F1>
" help. The actions that no key of Vim means are under <LocalLeader>, the
" key of Vim for the mappings of a filetype, with the keys of the web UI of
" Mastodon for them.
let s:maps = [
      \ ['<CR>', 'enter'], ['K', 'popup'], ['gx', 'browse'], ['<F1>', 'help'],
      \ ['<LocalLeader>r', 'reply'], ['<LocalLeader>m', 'mention'],
      \ ['<LocalLeader>f', 'favourite'], ['<LocalLeader>b', 'boost'],
      \ ['<LocalLeader>e', 'media'], ['<LocalLeader>x', 'toggle-cw'],
      \ ['<LocalLeader>h', 'toggle-media'], ['<LocalLeader>n', 'compose'],
      \ ['<LocalLeader>?', 'help'],
      \ ]
for [s:key, s:name] in s:maps
  execute 'nmap <buffer><nowait>' s:key '<Plug>(mstdn-' .. s:name .. ')'
  let b:undo_ftplugin ..= ' | silent! nunmap <buffer> ' .. s:key
endfor
unlet s:maps s:key s:name
" While the popup is open: <Esc> closes it, <C-f> and <C-b> scroll it,
" <C-n> and <C-p> select the next and previous media (like a completion
" menu).
nnoremap <buffer><silent><expr> <Esc> mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#close()<CR>' : '<Esc>'
nnoremap <buffer><silent><expr> <C-f> mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#page(v:count1)<CR>' : '<C-f>'
nnoremap <buffer><silent><expr> <C-b> mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#page(-v:count1)<CR>' : '<C-b>'
nnoremap <buffer><silent><expr> <C-n> mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#next(v:count1)<CR>' : '<C-n>'
nnoremap <buffer><silent><expr> <C-p> mstdn#preview#is_open() ? '<Cmd>call mstdn#preview#next(-v:count1)<CR>' : '<C-p>'
let b:undo_ftplugin ..= ' | silent! nunmap <buffer> <Esc>'
      \ .. ' | silent! nunmap <buffer> <C-f> | silent! nunmap <buffer> <C-b>'
      \ .. ' | silent! nunmap <buffer> <C-n> | silent! nunmap <buffer> <C-p>'
