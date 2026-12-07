if exists('b:current_syntax')
  finish
endif
syntax match MstdnDetailName /\%1l.*\ze  @/ nextgroup=MstdnDetailAcct skipwhite
syntax match MstdnDetailAcct /\%1l@\S\+/
syntax match MstdnDetailTime /\%2l.*/
syntax match MstdnMarks /^\%(↻\|↳\) .*/
syntax match MstdnCW /^CW: .*/
syntax match MstdnDetailCounts /^↩ \d\+  ↻ \d\+  ★ \d\+.*/
syntax match MstdnMedia /^\[\d\+\] \w\+:/
syntax match MstdnMention /\%(^\|[^[:alnum:]_/]\)\zs@[[:alnum:]_]\+\%(@[[:alnum:].-]\+\)\?/
syntax match MstdnHashtag /\%(^\|[^[:alnum:]_&/]\)\zs#[^[:space:][:punct:]]\+/
syntax match MstdnDetailHidden /^(hidden by the CW)$\|^\[\d\+\] \w\+: \zs(sensitive)/
syntax match MstdnDetailLink /^→ /
syntax match MstdnURL /https\?:\/\/[^[:space:]<>"]\+/
highlight default link MstdnDetailName Title
highlight default link MstdnDetailAcct Identifier
highlight default link MstdnDetailTime Comment
highlight default link MstdnDetailCounts Comment
highlight default link MstdnMarks Special
highlight default link MstdnDetailHidden Comment
highlight default link MstdnDetailLink Special
highlight default link MstdnCW WarningMsg
highlight default link MstdnMedia Type
highlight default link MstdnMention Constant
highlight default link MstdnHashtag Statement
highlight default link MstdnURL Underlined
let b:current_syntax = 'mstdn_detail'
