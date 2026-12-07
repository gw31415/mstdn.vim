" Call {endpoint} of the REST API of Mastodon as {user} with {method} and
" {body} (sent as JSON), and return the answer.  A status in the answer is
" shown in the timelines.
function! mstdn#request#rest(user, endpoint, method = 'GET', body = v:null) abort
  return goda_mstdn#request('request', a:user, a:method, a:endpoint, a:body)
endfunction

" Post a status: {dict} is its parameters (#{status: 'Hello'}).
function! mstdn#request#post(user, dict) abort
  call goda_mstdn#notify('post', a:user, 'POST', '/api/v1/statuses', a:dict)
endfunction

" Edit the status of the line {lnum} of the timeline {bufnr}.
function! mstdn#request#edit(dict, lnum = line('.'), bufnr = bufnr()) abort
  let user = mstdn#timeline#user(a:bufnr)
  let id = mstdn#timeline#status_id(a:lnum, a:bufnr)
  call goda_mstdn#notify('post', user, 'PUT', '/api/v1/statuses/' .. id, a:dict)
endfunction

" Upload an image and return the id of the media, for "media_ids" of a
" status.  {dataOrUrl} is "clipboard", a file, a URL or a List of bytes.
function! mstdn#request#upload_attachment(user, dataOrUrl) abort
  return goda_mstdn#request_wait('upload', a:user, a:dataOrUrl)
endfunction
