" The cache of mstdn.vim: the latest statuses of each timeline, shown when
" it is opened again before the server answers, and the media of the
" statuses, up to a size.  In $XDG_CACHE_HOME/mstdn.vim/cache.

" Remove the statuses and the media kept.
function! mstdn#cache#clear() abort
  call goda_mstdn#request('clearCache')
endfunction

" #{dir, media, timelines}: where the cache is, the bytes of the media and
" how many timelines are kept.
function! mstdn#cache#size() abort
  return goda_mstdn#request('cacheSize')
endfunction
