package courier

import (
	"bufio"
	"context"
	"encoding/base64"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/artificial-polyglot/arti/db"
)

// fakeSMTP is a mail server that, like Cloudflare on the free plan, refuses any recipient whose
// address starts with "unverified".
type fakeSMTP struct {
	mu       sync.Mutex
	auth     []string          // the decoded AUTH PLAIN logins
	messages map[string]string // recipient -> message
}

func (f *fakeSMTP) serve(conn net.Conn) {
	defer conn.Close()
	in := bufio.NewReader(conn)
	reply := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
	reply("220 fake")
	var rcpt string
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "EHLO"):
			reply("250-fake\r\n250 AUTH PLAIN LOGIN")
		case strings.HasPrefix(line, "AUTH PLAIN "):
			login, _ := base64.StdEncoding.DecodeString(line[len("AUTH PLAIN "):])
			f.mu.Lock()
			f.auth = append(f.auth, string(login))
			f.mu.Unlock()
			reply("235 ok")
		case strings.HasPrefix(line, "RCPT TO:<unverified"):
			reply("550 5.7.1 not a verified destination address")
		case strings.HasPrefix(line, "RCPT TO:"):
			rcpt = strings.Trim(line[len("RCPT TO:"):], "<>")
			reply("250 ok")
		case line == "DATA":
			reply("354 go")
			var body strings.Builder
			for {
				l, err := in.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				body.WriteString(l)
			}
			f.mu.Lock()
			f.messages[rcpt] = body.String()
			f.mu.Unlock()
			reply("250 ok")
		case line == "QUIT":
			reply("221 bye")
			return
		default:
			reply("250 ok")
		}
	}
}

func startFakeSMTP(t *testing.T) *fakeSMTP {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	f := &fakeSMTP{messages: map[string]string{}}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go f.serve(conn)
		}
	}()
	t.Setenv("SMTP_HOST_NAME", "127.0.0.1")
	t.Setenv("SMTP_HOST_PORT", strconv.Itoa(listener.Addr().(*net.TCPAddr).Port))
	t.Setenv("SMTP_SENDER_EMAIL", "arti@example.com")
	t.Setenv("SMTP_USERNAME", "api_token")
	t.Setenv("SMTP_PASSWORD", "test")
	return f
}

// TestSendMailRecipients checks the login, and that a refused recipient does not stop the others'
// email.
func TestSendMailRecipients(t *testing.T) {
	f := startFakeSMTP(t)
	status := goMailSendMail(context.Background(),
		[]string{"a@example.com", "unverified@example.com", "b@example.com"}, "subject", "message")
	if status == nil {
		t.Error("the refused recipient was not reported")
	}
	if len(f.messages) != 2 || f.messages["a@example.com"] == "" || f.messages["b@example.com"] == "" {
		t.Fatalf("emails sent: %v", f.messages)
	}
	if f.auth[0] != "\x00api_token\x00test" {
		t.Errorf("login was %q", f.auth[0])
	}
}

// TestEmailLinks checks the links to the compare report and the run's page.
func TestEmailLinks(t *testing.T) {
	b := Courier{username: "test_user", dataset: "N2ABC", Component: "arti", run: 12}
	b.outputs = []db.Output{
		{Component: "compare_rpt", Report: "validation_report", FilePath: "/tmp/N2ABC_Filters.html"},
		{Component: "compare_rpt", Report: "proofing_report", FilePath: "/tmp/audio_file_urls.json"},
		{Component: "compare_rpt", Report: "proofing_report", FilePath: "/tmp/N2ABC_compare.html"},
	}
	for _, out := range b.outputs {
		b.outputKeys = append(b.outputKeys, b.createKey(b.run, out.Report, out.FilePath))
	}
	t.Setenv("ARTI_VIEW_URL", "")
	if got := b.emailLinks(); got != "" {
		t.Errorf("without a view address: %q", got)
	}
	t.Setenv("ARTI_VIEW_URL", "https://view.example.org")
	want := "Compare report:\nhttps://view.example.org/file?bucket=output&mode=open&key=" +
		"test_user%2FN2ABC%2Farti%2F00012%2Fproofing_report%2FN2ABC_compare.html\n\n" +
		"All files of this run:\nhttps://view.example.org/?output=test_user%2FN2ABC%2Farti%2F12"
	if got := b.emailLinks(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	b.run = 0
	if got := b.emailLinks(); got != "" {
		t.Errorf("for a run that was not saved: %q", got)
	}
}
