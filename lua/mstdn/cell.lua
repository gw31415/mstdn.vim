-- The size of a cell of the terminal in pixels, from the window size of
-- the terminal (TIOCGWINSZ on stderr, the terminal of the Neovim server).
-- Neovim has no getcellpixels(); the jobs (the binary) have no terminal.
local M = {}

local ffi_ok, ffi = pcall(require, 'ffi')
local defined = false

---@return integer[]? { width, height }
function M.pixels()
  if not ffi_ok or jit == nil or vim.uv.guess_handle(2) ~= 'tty' then
    return nil
  end
  local req = ({ OSX = 0x40087468, BSD = 0x40087468, Linux = 0x5413 })[jit.os]
  if not req then
    return nil
  end
  if not defined then
    local ok = pcall(ffi.cdef, [[
      struct mstdn_winsize { unsigned short row, col, xpixel, ypixel; };
      int ioctl(int, unsigned long, ...);
    ]])
    if not ok then
      return nil
    end
    defined = true
  end
  local ws = ffi.new 'struct mstdn_winsize'
  if ffi.C.ioctl(2, req, ws) ~= 0 or ws.col == 0 or ws.row == 0 or ws.xpixel == 0 or ws.ypixel == 0 then
    return nil
  end
  return { math.floor(ws.xpixel / ws.col), math.floor(ws.ypixel / ws.row) }
end

return M
