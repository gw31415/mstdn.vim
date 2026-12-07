// A fake Mastodon server for trying mstdn.vim by hand (with test/goda):
//
//	go run ./test/fakeserver -addr 127.0.0.1:3000 -every 5s
//
// The user is alice, her token "tok". It posts a status every -every.
package main

import (
	"flag"
	"fmt"
	"time"

	"github.com/gw31415/mstdn.vim/internal/fakemastodon"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:3000", "address")
	n := flag.Int("n", 60, "statuses at first")
	every := flag.Duration("every", 0, "post a status every (0: never)")
	slow := flag.Duration("slow", 0, "how long the timelines and the media take to send")
	flag.Parse()
	s := fakemastodon.NewRich(*n, *addr)
	s.Slow = *slow
	fmt.Println(s.Addr())
	for i := 0; ; i++ {
		if *every == 0 {
			select {}
		}
		time.Sleep(*every)
		s.Post(fmt.Sprintf("新しい投稿 %d", i), "")
	}
}
