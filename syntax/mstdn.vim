if exists('b:current_syntax')
  finish
endif

" A line:  [01/02] 15:04 @alice           ↻@bob ↳ [2 img] (edited) text
syntax match MstdnLoadMore /^\s*⋯ \%(LOAD MORE\|loading\).*⋯$/
syntax match MstdnPlaceholder /^  (.*)$/
syntax match MstdnTime /^\%(\d\d\/\d\d\|     \) \d\d:\d\d\ze / nextgroup=MstdnAuthor skipwhite
syntax match MstdnAuthor /@\S\+/ contained nextgroup=MstdnBoostedBy,MstdnReply,MstdnMedia,MstdnEdited,MstdnCW skipwhite
syntax match MstdnBoostedBy /↻@\S\+/ contained nextgroup=MstdnReply,MstdnMedia,MstdnEdited,MstdnCW skipwhite
syntax match MstdnReply /↳/ contained nextgroup=MstdnMedia,MstdnEdited,MstdnCW skipwhite
syntax match MstdnMedia /\[\d\+ \%(img\|media\)\]/ contained nextgroup=MstdnEdited,MstdnCW skipwhite
syntax match MstdnEdited /(edited)/ contained nextgroup=MstdnCW skipwhite
syntax match MstdnCW /CW: .*/ contained
syntax match MstdnMention /\%(^.\{11} @\S\+\s.*\)\@<=\%(^\|[^[:alnum:]_/↻]\)\zs@[[:alnum:]_]\+\%(@[[:alnum:].-]\+\)\?/
syntax match MstdnHashtag /\%(^\|[^[:alnum:]_&/]\)\zs#[^[:space:][:punct:]]\+\%([_][^[:space:][:punct:]]\+\)*/
syntax match MstdnURL /https\?:\/\/[^[:space:]<>"]\+/

highlight default link MstdnLoadMore PmenuSel
highlight default link MstdnPlaceholder Comment
highlight default link MstdnTime Comment
highlight default link MstdnAuthor Identifier
highlight default link MstdnBoostedBy Special
highlight default link MstdnReply Special
highlight default link MstdnCW WarningMsg
highlight default link MstdnMention Constant
highlight default link MstdnHashtag Statement
highlight default link MstdnURL Underlined
highlight default link MstdnMedia Type
highlight default link MstdnEdited Comment

let b:current_syntax = 'mstdn'
