if exists('g:loaded_mstdn')
  finish
endif
let g:loaded_mstdn = 1

function! s:highlight() abort
  " (Links: the colors follow the colorscheme, light or dark.)
  execute 'highlight default link MstdnFavourited' (hlexists('DiagnosticWarn') ? 'DiagnosticWarn' : 'WarningMsg')
  execute 'highlight default link MstdnBoosted' (hlexists('DiagnosticOk') ? 'DiagnosticOk' : 'MoreMsg')
  " A LOAD MORE is like a closed fold: statuses not shown there.
  highlight default link MstdnLoadMoreLine Folded
  " The colors of the floating windows of the user.
  execute 'highlight default link MstdnPopup' (hlexists('NormalFloat') ? 'NormalFloat' : 'Pmenu')
  execute 'highlight default link MstdnPopupBorder' (hlexists('FloatBorder') ? 'FloatBorder' : 'Pmenu')
  execute 'highlight default link MstdnPopupTitle' (hlexists('FloatTitle') ? 'FloatTitle' : 'Title')
endfunction
call s:highlight()

augroup mstdn
  autocmd!
  autocmd ColorScheme * call s:highlight()
  " A timeline: :edit mstdn://username@server/home
  autocmd BufReadCmd mstdn://* call mstdn#timeline#_load(str2nr(expand('<abuf>')))
augroup END
