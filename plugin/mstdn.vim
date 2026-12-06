if exists('g:loaded_mstdn')
  finish
endif
let g:loaded_mstdn = 1

function! s:highlight() abort
  highlight default MstdnFavourited ctermfg=217 guifg=#e86671 cterm=bold gui=bold
  highlight default MstdnBoosted ctermfg=114 guifg=#98c379 cterm=bold gui=bold
  highlight default link MstdnPopup Normal
  highlight default link MstdnPopupBorder Comment
endfunction
call s:highlight()

augroup mstdn
  autocmd!
  autocmd ColorScheme * call s:highlight()
  " A timeline: :edit mstdn://username@server/home
  autocmd BufReadCmd mstdn://* call mstdn#timeline#_load(str2nr(expand('<abuf>')))
augroup END
