// The binary of mstdn.vim: goda.vim builds it from this directory (see
// autoload/goda_mstdn.vim) and serves the plugin "mstdn" to the editor.
package main

import (
	"github.com/Shougo/goda.vim/host"

	"github.com/gw31415/mstdn.vim/mstdn"
)

func main() { host.Main(mstdn.New(mstdn.Options{})) }
