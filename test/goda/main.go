// A binary of mstdn.vim for the tests: its servers are over plain HTTP, and
// its accounts in $MSTDN_VIM_STORE.
package main

import (
	"net/http"
	"os"

	"github.com/Shougo/goda.vim/host"

	"github.com/gw31415/mstdn.vim/internal/api"
	"github.com/gw31415/mstdn.vim/mstdn"
)

func main() {
	host.Main(mstdn.New(mstdn.Options{
		StorePath: os.Getenv("MSTDN_VIM_STORE"),
		Client:    &api.Client{HTTP: &http.Client{}, Scheme: "http"},
	}))
}
