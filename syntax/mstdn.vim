if exists('b:current_syntax')
  finish
endif

syntax match MstdnLoadMore /^\s*⋯ LOAD MORE ⋯$/
syntax match MstdnTime /^\d\d[:/]\d\d\ze / nextgroup=MstdnAuthor skipwhite
syntax match MstdnAuthor /@\S\+/ contained nextgroup=MstdnMarks skipwhite
syntax match MstdnMarks /\%(↻ \|↳ \)\+/ contained
syntax match MstdnCW /\%(\%(↻ \|↳ \)\s*\|\s\)\@<=CW: .*\ze\%( \[\d\+ \%(img\|media\)\]\)\?\%( (edited)\)\?\%( (↻ @\S\+)\)\?$/
syntax match MstdnMention /\%(^\d\d[:/]\d\d @\S\+\s\+.*\)\@<=\%(^\|[^[:alnum:]_/]\)\zs@[[:alnum:]_]\+\%(@[[:alnum:].-]\+\)\?/
syntax match MstdnHashtag /\%(^\|[^[:alnum:]_&/]\)\zs#[^[:space:][:punct:]]\+\%([_][^[:space:][:punct:]]\+\)*/
syntax match MstdnURL /https\?:\/\/[^[:space:]<>"]\+/
syntax match MstdnMedia / \zs\[\d\+ \%(img\|media\)\]\ze\%( (edited)\)\?\%( (↻ @\S\+)\)\?$/
syntax match MstdnEdited / \zs(edited)\ze\%( (↻ @\S\+)\)\?$/
syntax match MstdnBoostedBy / \zs(↻ @\S\+)$/

highlight default link MstdnLoadMore PmenuSel
highlight default link MstdnTime Comment
highlight default link MstdnAuthor Identifier
highlight default link MstdnMarks Special
highlight default link MstdnCW WarningMsg
highlight default link MstdnMention Constant
highlight default link MstdnHashtag Statement
highlight default link MstdnURL Underlined
highlight default link MstdnMedia Type
highlight default link MstdnEdited Comment
highlight default link MstdnBoostedBy Special

let b:current_syntax = 'mstdn'
