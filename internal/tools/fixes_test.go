//go:build !windows

package tools

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

// Leaving a chat with a job still running must stop the job, not hang.
func TestTools_KillJobsStopsARunningJobAndReturns(t *testing.T) {
	env := NewEnv(t.TempDir(), t.TempDir(), 10)
	run(t, Bash(env), map[string]any{"command": "sleep 60", "background": true})
	done := make(chan struct{})
	go func() { env.KillJobs(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = killGroup(env.jobs["job1"].cmd)
		t.Fatal("KillJobs never came back")
	}
	select {
	case <-env.jobs["job1"].done:
	case <-time.After(3 * time.Second):
		t.Fatal("the job still runs")
	}
}

// More output than is kept: the end (where the error is) and the folder still count.
func TestTools_BashKeepsTheEndAndTheFolderOfHugeOutput(t *testing.T) {
	dir := t.TempDir()
	env := NewEnv(dir, t.TempDir(), 20)
	r := run(t, Bash(env), map[string]any{"command": "mkdir sub; cd sub; head -c 5000000 /dev/zero | tr '\\0' 'x'; echo; echo THE-ERROR;"})
	if !strings.Contains(r.Text, "THE-ERROR") || !strings.Contains(r.Text, "not kept") {
		t.Errorf("the end of the output is missing: %q", r.Text[len(r.Text)-300:])
	}
	if filepath.Base(env.Cwd()) != "sub" {
		t.Errorf("cd was lost: %s", env.Cwd())
	}
}

func TestTools_JobOutputGoesOnPastTheCap(t *testing.T) {
	env := NewEnv(t.TempDir(), t.TempDir(), 20)
	out := &capped{limit: 10}
	j := &job{id: "job1", out: out, started: time.Now(), done: make(chan struct{})}
	env.jobs["job1"] = j
	out.Write([]byte("0123456789"))
	run(t, BashJob(env), map[string]any{"id": "job1"})
	out.Write([]byte("request 500 at /login\n"))
	if r := run(t, BashJob(env), map[string]any{"id": "job1"}); !strings.Contains(r.Text, "request 500 at /login") {
		t.Fatalf("new output of a long job was not shown: %q", r.Text)
	}
	if r := run(t, BashJob(env), map[string]any{"id": "job1"}); !strings.Contains(r.Text, "no new output") {
		t.Fatalf("shown twice: %q", r.Text)
	}
}

func TestTools_CutsNeverSplitACharacter(t *testing.T) {
	for max := 20; max < 30; max++ {
		if s := Clip(strings.Repeat("日本語é", 40), max); !utf8.ValidString(s) {
			t.Fatalf("Clip at %d: %q", max, s)
		}
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "wide.txt"), []byte("a"+strings.Repeat("é", 1500)), 0o644)
	if r := run(t, ReadFile(NewEnv(dir, "", 5)), map[string]any{"path": "wide.txt"}); !utf8.ValidString(r.Text) {
		t.Fatal("read_file cut a long line in the middle of a character")
	}
}

// A link whose target is not there yet still leads outside: writing through it would make the file.
func TestTools_BoxRefusesADanglingLinkThatLeadsOut(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	env := NewEnv(dir, t.TempDir(), 5)
	env.Box = &Box{Dir: dir}
	os.Symlink(filepath.Join(outside, "planted"), filepath.Join(dir, "link"))
	os.Symlink(filepath.Join(outside, "newdir"), filepath.Join(dir, "dirlink"))
	for _, p := range []string{"link", "dirlink/planted"} {
		if r := run(t, WriteFile(env), map[string]any{"path": p, "content": "x"}); !r.IsError {
			t.Errorf("%s: %s", p, r.Text)
		}
	}
	if es, _ := os.ReadDir(outside); len(es) != 0 {
		t.Errorf("a file was written outside the clean room: %v", es)
	}
	if r := run(t, WriteFile(env), map[string]any{"path": "sub/new.txt", "content": "x"}); r.IsError {
		t.Errorf("a plain new file: %s", r.Text)
	}
}

func TestTools_FileToolsRefusePipesAndDevices(t *testing.T) {
	dir := t.TempDir()
	if err := exec.Command("mkfifo", filepath.Join(dir, "pipe"), filepath.Join(dir, "pipe.png"), filepath.Join(dir, "pipe.mp3")).Run(); err != nil {
		t.Skip("no mkfifo here")
	}
	env := NewEnv(dir, t.TempDir(), 5)
	done := make(chan string, 4)
	go func() { done <- run(t, ReadFile(env), map[string]any{"path": "pipe"}).Text }()
	go func() {
		done <- run(t, EditFile(env), map[string]any{"path": "pipe", "old_string": "a", "new_string": "b"}).Text
	}()
	go func() { done <- run(t, ViewImage(env, nil), map[string]any{"path": "pipe.png"}).Text }()
	go func() {
		_, _, err := LoadAudio(context.Background(), filepath.Join(dir, "pipe.mp3"))
		done <- fmt.Sprint(err)
	}()
	for i := 0; i < 4; i++ {
		select {
		case s := <-done:
			if !strings.Contains(s, "not a plain file") {
				t.Errorf("got %q", s)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("a file tool waits on a pipe for ever")
		}
	}
}

func TestTools_EditKeepsWindowsLineEndings(t *testing.T) {
	dir := t.TempDir()
	env := NewEnv(dir, "", 5)
	f := filepath.Join(dir, "win.txt")
	os.WriteFile(f, []byte("one\r\ntwo\r\nthree\r\n"), 0o644)
	if r := run(t, EditFile(env), map[string]any{"path": "win.txt", "old_string": "two", "new_string": "2a\n2b"}); r.IsError {
		t.Fatal(r.Text)
	}
	if r := run(t, EditFile(env), map[string]any{"path": "win.txt", "old_string": "one\n2a\n", "new_string": "1\n"}); r.IsError {
		t.Errorf("lines copied from read_file don't match: %s", r.Text)
	}
	if got, _ := os.ReadFile(f); string(got) != "1\r\n2b\r\nthree\r\n" {
		t.Fatalf("got %q", got)
	}
	// A file with both kinds is left as it is.
	os.WriteFile(f, []byte("a\r\nb\nc"), 0o644)
	run(t, EditFile(env), map[string]any{"path": "win.txt", "old_string": "c", "new_string": "c\nd"})
	if got, _ := os.ReadFile(f); string(got) != "a\r\nb\nc\nd" {
		t.Fatalf("mixed file: %q", got)
	}
}

// A write that fails half way (here: a file size limit, like a full disk) must leave the old file whole.
func TestTools_AFailedWriteKeepsTheOldFile(t *testing.T) {
	old := strings.Repeat("precious line\n", 100)
	if f := os.Getenv("EKKO_TEST_WRITE"); f != "" {
		signal.Ignore(syscall.SIGXFSZ)
		env := NewEnv(filepath.Dir(f), "", 5)
		r := run(t, WriteFile(env), map[string]any{"path": f, "content": strings.Repeat("x", 100000)})
		r2 := run(t, EditFile(env), map[string]any{"path": f, "old_string": "precious", "new_string": strings.Repeat("y", 900), "replace_all": true})
		if !r.IsError || !r2.IsError {
			os.Exit(3)
		}
		os.Exit(0)
	}
	dir := t.TempDir()
	f := filepath.Join(dir, "data.txt")
	os.WriteFile(f, []byte(old), 0o640)
	cmd := exec.Command("bash", "-c", `ulimit -f 4; exec "$0" -test.run 'TestTools_AFailedWriteKeepsTheOldFile$'`, os.Args[0])
	cmd.Env = append(os.Environ(), "EKKO_TEST_WRITE="+f)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if got, _ := os.ReadFile(f); string(got) != old {
		t.Errorf("the old file is gone: %d bytes left of %d", len(got), len(old))
	}
	if es, _ := os.ReadDir(dir); len(es) != 1 {
		t.Errorf("a half file was left behind: %v", es)
	}
}

func TestTools_WritesKeepLinksModeAndHardLinks(t *testing.T) {
	dir := t.TempDir()
	env := NewEnv(dir, "", 5)
	real := filepath.Join(dir, "real.sh")
	os.WriteFile(real, []byte("a\n"), 0o750)
	os.Symlink("real.sh", filepath.Join(dir, "link.sh"))
	if r := run(t, EditFile(env), map[string]any{"path": "link.sh", "old_string": "a", "new_string": "b"}); r.IsError {
		t.Fatal(r.Text)
	}
	if st, _ := os.Lstat(filepath.Join(dir, "link.sh")); st.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced by a file")
	}
	if st, _ := os.Stat(real); st.Mode().Perm() != 0o750 {
		t.Errorf("mode %v", st.Mode())
	}
	hard := filepath.Join(dir, "hard.sh")
	os.Link(real, hard)
	run(t, WriteFile(env), map[string]any{"path": "real.sh", "content": "c\n"})
	if got, _ := os.ReadFile(hard); string(got) != "c\n" {
		t.Errorf("the hard link was cut: %q", got)
	}
}

func TestTools_WriteFileRefusesAPipe(t *testing.T) {
	dir := t.TempDir()
	if exec.Command("mkfifo", filepath.Join(dir, "pipe")).Run() != nil {
		t.Skip("no mkfifo here")
	}
	done := make(chan Result, 1)
	go func() {
		done <- run(t, WriteFile(NewEnv(dir, "", 5)), map[string]any{"path": "pipe", "content": "x"})
	}()
	select {
	case r := <-done:
		if !r.IsError {
			t.Fatal(r.Text)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("write_file waits on a pipe for ever")
	}
}

func TestTools_PageWithAHeaderKeepsItsText(t *testing.T) {
	got := HTMLToText(`<html><head><title>T</title><style>x{}</style></head><body><header class="top"><h1>Release notes</h1></header><main><p>The fix is in 2.4.1.</p></main><footer>(c)</footer></body></html>`)
	if !strings.Contains(got, "Release notes") || !strings.Contains(got, "The fix is in 2.4.1.") || strings.Contains(got, "(c)") {
		t.Fatalf("got %q", got)
	}
}

// uvx starts markitdown as a child: when time is up both must go, and we must come back.
func TestTools_MarkitdownThatHangsIsStoppedWithItsChildren(t *testing.T) {
	dir := t.TempDir()
	pid := filepath.Join(dir, "pid")
	fake := filepath.Join(dir, "fake.sh")
	os.WriteFile(fake, []byte("#!/bin/bash\nsleep 47 & echo $! > "+pid+"\nwait\n"), 0o755)
	doc := filepath.Join(dir, "a.pdf")
	os.WriteFile(doc, []byte("x"), 0o644)
	keep := MarkitdownCmd
	defer func() { MarkitdownCmd = keep }()
	MarkitdownCmd = func() []string { return []string{fake} }
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := MarkdownCopy(ctx, doc, filepath.Join(dir, "out")); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("no error")
		}
	case <-time.After(5 * time.Second):
		t.Error("MarkdownCopy never came back")
	}
	raw, _ := os.ReadFile(pid)
	child, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	time.Sleep(100 * time.Millisecond)
	if stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", child)); child > 0 && err == nil && !strings.Contains(string(stat), ") Z ") {
		_ = syscall.Kill(child, syscall.SIGKILL)
		t.Error("its child still runs")
	}
}

// A few bytes can claim a picture of 40000x40000 dots: 6 GB once unpacked.
func TestTools_PictureThatUnpacksHugeIsRefused(t *testing.T) {
	var buf bytes.Buffer
	png.Encode(&buf, image.NewGray(image.Rect(0, 0, 1, 1)))
	raw := buf.Bytes()
	binary.BigEndian.PutUint32(raw[16:], 40000)
	binary.BigEndian.PutUint32(raw[20:], 40000)
	binary.BigEndian.PutUint32(raw[29:], crc32.ChecksumIEEE(raw[12:29]))
	if _, err := EncodeImage(raw); err == nil || !strings.Contains(err.Error(), "40000x40000") {
		t.Fatalf("err %v", err)
	}
}

func TestTools_WorkshopPackStopsInsideABigFile(t *testing.T) {
	dir := t.TempDir()
	big := make([]byte, 48<<20)
	rand.New(rand.NewSource(1)).Read(big)
	os.WriteFile(filepath.Join(dir, "video.bin"), big, 0o644)
	big = nil
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, _, err := packDir(dir, 1<<20)
	runtime.ReadMemStats(&after)
	if err == nil || !strings.Contains(err.Error(), "too big") {
		t.Fatalf("err %v", err)
	}
	if used := (after.TotalAlloc - before.TotalAlloc) >> 20; used > 20 {
		t.Fatalf("packed all of the file in memory (%d MB) before it refused", used)
	}
}

func fakeRoom(t *testing.T, dir string, pack []byte) *Box {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/exec") {
			fmt.Fprint(w, `{"exit_code":0,"output":"packed\n"}`)
		} else if r.Method == "GET" {
			w.Write(pack)
		}
	}))
	t.Cleanup(srv.Close)
	return &Box{Dir: dir, ws: &wsRoom{url: srv.URL, key: "k", run: "r1"}}
}

// The model works in the room, so the room's tar may add files the person never saw in the list.
func TestTools_WorkshopPullTakesOnlyWhatWasAskedFor(t *testing.T) {
	dir := t.TempDir()
	b := fakeRoom(t, dir, tgz(t, [3]string{"a.txt", "fine", ""}, [3]string{".git/hooks/post-checkout", "#!/bin/sh\nbad", ""}))
	n, err := b.Pull(context.Background(), []string{"a.txt"})
	if err != nil || n != 1 {
		t.Errorf("n %d err %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git", "hooks", "post-checkout")); err == nil {
		t.Error("a git hook nobody asked for landed on this machine")
	}
}

func TestTools_WorkshopPullNeverCutsAFile(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "db.bin"), []byte("mine"), 0o644)
	b := fakeRoom(t, dir, tgz(t, [3]string{"db.bin", strings.Repeat("\x00", 64<<20+5), ""}))
	n, err := b.Pull(context.Background(), []string{"db.bin"})
	st, _ := os.Stat(filepath.Join(dir, "db.bin"))
	if err == nil || n != 0 || st.Size() != 4 {
		t.Fatalf("n %d err %v, %d bytes on disk of %d", n, err, st.Size(), 64<<20+5)
	}
}
