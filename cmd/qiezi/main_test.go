package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"qiezi/internal/database"
	"qiezi/internal/testdb"
)

func eventually(t *testing.T, condition func() bool) {
	t.Helper()
	for deadline := time.Now().Add(6 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if condition() {
			return
		}
	}
	t.Fatal("timed out")
}

func TestProcessLifecycle(t *testing.T) {
	db := testdb.Open(t)
	ctx := t.Context()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	execute := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	execute("INSERT INTO sites(key,secret,name,host) VALUES ('abc','secret','blog','example.org')")
	cfg := db.Config()
	dsn := cfg.ConnString() + "&search_path=" + cfg.ConnConfig.RuntimeParams["search_path"]
	bin := filepath.Join(t.TempDir(), "qiezi")
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %s %v", out, err)
	}

	var addr string
	var logs func() string
	start := func() *exec.Cmd {
		t.Helper()
		timeout, cancel := context.WithTimeout(ctx, 50*time.Second)
		t.Cleanup(cancel)
		cmd := exec.CommandContext(timeout, bin)
		cmd.Env = append(os.Environ(), "DATABASE_URL="+dsn, "LISTEN_ADDR=127.0.0.1:0", "REGISTRATION_ENABLED=false",
			"SITE_KEY=abc", "BEHIND_PROXY=", "STATISTICS_TIMEZONE=")
		output, err := os.CreateTemp(t.TempDir(), "server")
		if err != nil {
			t.Fatal(err)
		}
		defer output.Close()
		cmd.Stderr = output
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		readLog := func() string { b, _ := os.ReadFile(output.Name()); return string(b) }
		logs = readLog
		t.Cleanup(func() {
			if cmd.ProcessState == nil {
				cmd.Process.Kill()
				cmd.Wait()
			}
			if t.Failed() {
				t.Log(readLog())
			}
		})
		eventually(t, func() bool {
			_, line, ok := strings.Cut(readLog(), "listening on ")
			addr, _, _ = strings.Cut(line, "\n")
			return ok && addr != ""
		})
		return cmd
	}

	const visit = "/qiezi/api/application/visit?callBack=cb&key=abc&path=/a"
	client := &http.Client{Timeout: 2 * time.Second}
	get := func(path, ip string, status int) string {
		t.Helper()
		req, err := http.NewRequest("GET", "http://"+addr+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Forwarded-For", ip)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status {
			t.Fatalf("get %s: %d %q %v", path, res.StatusCode, body, err)
		}
		return string(body)
	}
	ready := func() {
		eventually(t, func() bool {
			res, err := client.Get("http://" + addr + "/health")
			if err != nil {
				return false
			}
			defer res.Body.Close()
			body, _ := io.ReadAll(res.Body)
			return res.StatusCode == 200 && string(body) == "ready\n"
		})
		if got := get("/qiezi/api/config", "", 200); strings.TrimSpace(got) != `{"registrationEnabled":false,"siteKey":"abc"}` {
			t.Fatal("unexpected public configuration")
		}
	}
	persisted := func(pv, uv int) bool {
		var ok bool
		err := db.QueryRow(ctx, `SELECT s.pv=$1 AND s.uv=$2 AND p.pv=$1 AND p.uv=$2 AND
            (SELECT count(*) FROM page_visitors)=$2 FROM sites s JOIN pages p ON s.id=p.site_id`, pv, uv).Scan(&ok)
		return err == nil && ok
	}
	lock := func(table string) func() {
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		unlock := func() { tx.Rollback(context.Background()) }
		t.Cleanup(unlock)
		if _, err := tx.Exec(ctx, "LOCK TABLE "+table+" IN ACCESS EXCLUSIVE MODE"); err != nil {
			t.Fatal(err)
		}
		return unlock
	}
	checkVisit := func(ip string, pv, uv int) {
		t.Helper()
		got := get(visit, ip, 200)
		if !strings.Contains(got, fmt.Sprintf(`cb({"totalPv":%d,"totalUv":%d,"pagePv":%d,"pageUv":%d})`, pv, uv, pv, uv)) {
			t.Fatal(got)
		}
	}

	// Block just this schema's recovery and prove the listener is gated.
	release := lock("page_visitors")
	first := start()
	get("/health", "", 503)
	if err := healthcheck(addr); err == nil {
		t.Fatal("container probe succeeded during recovery")
	}
	get(visit, "192.0.2.1", 503)
	release()
	ready()
	if err := healthcheck(addr); err != nil {
		t.Fatal(err)
	}
	checkVisit("192.0.2.1", 1, 1)
	// Exercise the production 30-second flush interval.
	for deadline := time.Now().Add(40 * time.Second); !persisted(1, 1); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for periodic flush")
		}
	}
	release = lock("statistics_checkpoint")
	checkVisit("192.0.2.2", 2, 2)
	if err := first.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	first.Wait()
	release()

	second := start()
	ready()
	checkVisit("192.0.2.1", 2, 1)

	// Leave one request body unfinished so net/http cannot finish its response.
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: localhost\r\nX-Forwarded-For: 192.0.2.2\r\nContent-Length: 1\r\n\r\n", visit)
	eventually(t, func() bool { return strings.Contains(get(visit+"&notAdd=true", "", 200), `"totalPv":3,"totalUv":2`) })
	execute("ALTER TABLE sites ADD CONSTRAINT pause_writes CHECK (pv < 2)")
	if err := second.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err != nil {
			return true
		}
		c.Close()
		return false
	})
	if !persisted(1, 1) || strings.Contains(logs(), "save on shutdown") {
		t.Fatal("flushed before draining")
	}
	fmt.Fprint(conn, "x")
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || !strings.Contains(string(body), `"pagePv":3,"pageUv":2`) {
		t.Fatalf("in flight: %s, %v", body, err)
	}
	eventually(t, func() bool { return strings.Contains(logs(), "save on shutdown") })
	execute("ALTER TABLE sites DROP CONSTRAINT pause_writes")
	if err := second.Wait(); err != nil || !persisted(3, 2) {
		t.Fatalf("shutdown save: %v", err)
	}

	third := start()
	ready()
	checkVisit("192.0.2.2", 4, 2)
	// Export before the next periodic flush, then compare after a full restart.
	report := func() [][][]string {
		t.Helper()
		body := get("/qiezi/api/application/download?key=abc&secret=secret", "", 200)
		book, err := excelize.OpenReader(strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer book.Close()
		var sheets [][][]string
		for _, name := range []string{"站点数据", "站点日数据", "页面数据"} {
			rows, err := book.GetRows(name)
			if err != nil {
				t.Fatal(err)
			}
			sheets = append(sheets, rows)
		}
		return sheets
	}
	before := report()
	if !persisted(4, 2) || !reflect.DeepEqual(before[0], [][]string{{"站点名称", "站点地址", "PV", "UV"}, {"blog", "example.org", "4", "2"}}) {
		t.Fatalf("before restart: %v", before)
	}
	if err := third.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := third.Wait(); err != nil || !persisted(4, 2) {
		t.Fatalf("restart: %v", err)
	}
	fourth := start()
	ready()
	if after := report(); !reflect.DeepEqual(before, after) {
		t.Fatalf("report changed after restart: %v -> %v", before, after)
	}
	// Keep a pending visit for the SIGINT shutdown path.
	checkVisit("192.0.2.2", 5, 2)
	if err := fourth.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := fourth.Wait(); err != nil || !persisted(5, 2) {
		t.Fatalf("save on interrupt: %v", err)
	}
}
