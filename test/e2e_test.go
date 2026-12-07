// Package test runs test/run.vim in Vim and Neovim (those installed), each
// in a pseudo terminal, with the binary of test/goda and a fake server:
//
//	go test ./test
package test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"

	"github.com/gw31415/mstdn.vim/internal/api"
	"github.com/gw31415/mstdn.vim/internal/fakemastodon"
)

func goOutput(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("go", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("go %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	godaDir := goOutput(t, "list", "-m", "-f", "{{.Dir}}", "github.com/Shougo/goda.vim")
	bin := filepath.Join(t.TempDir(), "mstdn-test")
	goOutput(t, "build", "-o", bin, "./goda")
	root, _ := filepath.Abs("..")

	for _, editor := range []string{"vim", "nvim"} {
		t.Run(editor, func(t *testing.T) {
			path, err := exec.LookPath(editor)
			if err != nil {
				t.Skipf("%s is not installed", editor)
			}
			srv := fakemastodon.New(30)
			defer srv.Close()
			store := filepath.Join(t.TempDir(), "users.json")
			api.NewStore(store).Put(api.Account{Username: "alice", Server: srv.Addr(), Token: fakemastodon.Token})
			run(t, path, editor == "nvim", []string{
				"MSTDN_TEST_GODA=" + godaDir, "MSTDN_TEST_ROOT=" + root, "MSTDN_TEST_BIN=" + bin,
				"MSTDN_VIM_STORE=" + store, "MSTDN_TEST_SERVER=" + srv.Addr(),
				"MSTDN_VIM_CACHE=" + t.TempDir(),
			})
		})
	}
}

func run(t *testing.T, editor string, nvim bool, env []string) {
	script, _ := filepath.Abs("run.vim")
	result := filepath.Join(t.TempDir(), "result.txt")
	args := []string{"-N", "-u", "NONE", "-i", "NONE", "-S", script}
	if nvim {
		args = []string{"--clean", "-S", script}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, editor, args...)
	cmd.Env = append(append(os.Environ(), "TERM=xterm-256color", "MSTDN_TEST_RESULT="+result), env...)
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 40, Cols: 120})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var screen bytes.Buffer
	go io.Copy(&screen, f)
	err = cmd.Wait()
	if ctx.Err() != nil {
		t.Fatal("timed out")
	}
	data, rerr := os.ReadFile(result)
	if rerr != nil {
		t.Fatalf("no result: %v", errors.Join(err, rerr))
	}
	out := strings.TrimSpace(string(data))
	if out != "OK" {
		t.Fatalf("%s", out)
	}
	t.Log(out)
}
