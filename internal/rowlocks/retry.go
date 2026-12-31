package rowlocks

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"syscall"
	"time"

	"github.com/go-sql-driver/mysql"
)

const maxRetry = 5 * time.Minute

type retryState struct {
	failures int
	since    time.Time
}

func (r *retryState) finish(logger *log.Logger, instance, stage string, now time.Time, err error) time.Duration {
	if err == nil {
		if r.failures > 0 {
			logger.Printf("row lock sampling recovered for %q: MySQL connection and sampling OK, failures=%d downtime=%s", instance, r.failures, now.Sub(r.since).Round(time.Second))
			*r = retryState{}
		}
		return 0
	}
	if r.failures == 0 {
		r.since = now
	}
	r.failures++
	reason, config := failureReason(err)
	delay := maxRetry
	steps := [...]time.Duration{5 * time.Second, 10 * time.Second, 30 * time.Second, time.Minute}
	if !config && r.failures <= len(steps) {
		delay = steps[r.failures-1]
	}
	logger.Printf("row lock sampling failed for %q: stage=%s reason=%s failures=%d retry_in=%s", instance, stage, reason, r.failures, delay)
	return delay
}

// Only log predefined descriptions and numeric error codes. Error strings can
// include SQL, account names, addresses, certificate contents or credentials.
func failureReason(err error) (string, bool) {
	var server *mysql.MySQLError
	var unknown x509.UnknownAuthorityError
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	var cert *tls.CertificateVerificationError
	var dns *net.DNSError
	var network net.Error
	switch {
	case errors.As(err, &server):
		prefix := fmt.Sprintf("MySQL %d: ", server.Number)
		switch server.Number {
		case 1045, 1698:
			return prefix + "access denied; check credentials, host grants and account TLS requirements", true
		case 1130:
			return prefix + "client host not allowed", true
		case 1044, 1142, 1143, 1227:
			return prefix + "insufficient database privileges", true
		case 1049, 1054, 1146:
			return prefix + "unknown database, column or table", true
		case 3118:
			return prefix + "account locked", true
		case 1820, 1862:
			return prefix + "password expired", true
		case 3159:
			return prefix + "secure transport required", true
		case 1040, 1203:
			return prefix + "connection limit reached", false
		case 1129:
			return prefix + "client host blocked after connection errors", true
		default:
			return prefix + "server rejected operation", false
		}
	case errors.As(err, &unknown):
		return "TLS certificate signed by untrusted CA", true
	case errors.As(err, &host):
		return "TLS certificate hostname or IP mismatch", true
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return "TLS certificate expired or not yet valid", true
	case errors.As(err, &cert) || errors.As(err, &invalid):
		return "TLS certificate verification failed", true
	case errors.Is(err, mysql.ErrNoTLS):
		return "server does not support TLS", true
	case errors.Is(err, mysql.ErrUnknownPlugin), errors.Is(err, mysql.ErrNativePassword), errors.Is(err, mysql.ErrCleartextPassword), errors.Is(err, mysql.ErrOldPassword):
		return "unsupported authentication method", true
	case errors.As(err, &dns):
		return "DNS lookup failed", false
	case errors.Is(err, syscall.ECONNREFUSED):
		return "TCP connection refused", false
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &network) && network.Timeout():
		return "connection or query timed out", false
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, driver.ErrBadConn), errors.Is(err, mysql.ErrInvalidConn):
		return "connection interrupted", false
	default:
		return fmt.Sprintf("operation failed (%T)", err), false
	}
}
