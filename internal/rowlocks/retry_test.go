package rowlocks

import (
	"bytes"
	"crypto/x509"
	"errors"
	"fmt"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

func TestRetrySequence(t *testing.T) {
	var buf bytes.Buffer
	logger := log.New(&buf, "", 0)
	var r retryState
	now := time.Now()
	run := func(err error) time.Duration { return r.finish(logger, "db:3306", "global_status", now, err) }
	if run(nil) != 0 || buf.Len() != 0 {
		t.Fatal("unexpected initial recovery")
	}
	temporary := errors.New("private-password")
	for _, seconds := range []int{5, 10, 30, 60, 300, 300} {
		got := run(temporary)
		if got != time.Duration(seconds)*time.Second {
			t.Fatalf("delay %v", got)
		}
		now = now.Add(got)
	}
	if run(nil) != 0 || run(nil) != 0 || strings.Count(buf.String(), "recovered") != 1 || !strings.Contains(buf.String(), "failures=6 downtime=11m45s") {
		t.Fatal(buf.String())
	}
	if run(temporary) != 5*time.Second || strings.Contains(buf.String(), "private-password") {
		t.Fatal(buf.String())
	}
}

func TestConfigurationBackoff(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&mysql.MySQLError{Number: 1045, Message: "secret"}, "1045"},
		{&mysql.MySQLError{Number: 1142, Message: "secret"}, "privileges"},
		{x509.HostnameError{Host: "secret"}, "mismatch"},
		{x509.UnknownAuthorityError{}, "untrusted CA"},
		{mysql.ErrNoTLS, "support TLS"},
	} {
		var r retryState
		var buf bytes.Buffer
		err := fmt.Errorf("secret: %w", tc.err)
		delay := r.finish(log.New(&buf, "", 0), "db", "statement_digests", time.Now(), err)
		if delay != 5*time.Minute || strings.Contains(buf.String(), "secret") || !strings.Contains(buf.String(), tc.want) {
			t.Fatal(buf.String())
		}
	}
}
