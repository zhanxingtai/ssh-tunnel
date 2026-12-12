// Package failcause turns the errors of a tunnel into a short reason that
// the interface can show.
//
// The errors of the SSH layer are written for a machine: they carry the
// address of the host and the raw message of the library. A user needs a
// sentence that tells what to do, so the errors are classified once and
// every reason has a fixed wording. The raw error stays in the log, the
// reason is what the interface shows.
package failcause

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"syscall"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"ssh-tunnel/internal/i18n"
)

// Reason tells why a tunnel failed.
type Reason string

// The reasons a tunnel can fail for.
const (
	// ReasonUnknown is used when the error does not match any other reason.
	ReasonUnknown Reason = ""
	// ReasonAuth is an authentication that the server refused.
	ReasonAuth Reason = "auth"
	// ReasonHostKey is a host whose key is not the one that was recorded.
	ReasonHostKey Reason = "host_key"
	// ReasonKeyFile is a private key that cannot be read or parsed.
	ReasonKeyFile Reason = "key_file"
	// ReasonConfig is a local setting that is wrong: retrying does not
	// help, the user has to fix the host.
	ReasonConfig Reason = "config"
	// ReasonProtocol is a client and a server without a common algorithm.
	ReasonProtocol Reason = "protocol"
	// ReasonUnreachable is a host that cannot be reached.
	ReasonUnreachable Reason = "unreachable"
	// ReasonRefused is a host that refused the connection.
	ReasonRefused Reason = "refused"
	// ReasonDNS is a name that cannot be resolved.
	ReasonDNS Reason = "dns"
	// ReasonTimeout is a handshake that took too long.
	ReasonTimeout Reason = "timeout"
	// ReasonPortInUse is a local address that is already taken.
	ReasonPortInUse Reason = "port_in_use"
	// ReasonRemoteBind is a remote port that the server refused to open.
	ReasonRemoteBind Reason = "remote_bind"
	// ReasonTarget is a destination that the server cannot reach.
	ReasonTarget Reason = "target"
	// ReasonPermission is a request that the machine or the server refused.
	ReasonPermission Reason = "permission"
	// ReasonNetwork is a connection that broke.
	ReasonNetwork Reason = "network"
	// ReasonClosed is a connection that the server closed.
	ReasonClosed Reason = "closed"
)

// ClosedError marks a connection that the SSH server closed. The message is
// localized, the type is not: the reason of the failure is derived from it.
type ClosedError struct {
	// Message describes the failure in the current language.
	Message string
}

func (e *ClosedError) Error() string { return e.Message }

// KeyError marks a private key that cannot be read or parsed.
type KeyError struct {
	// Message describes the failure in the current language.
	Message string
	// Cause is the error that made the key unusable.
	Cause error
}

func (e *KeyError) Error() string { return e.Message }

func (e *KeyError) Unwrap() error { return e.Cause }

// ConfigError marks a local setting that is wrong. Retrying does not help
// here, so the reason tells the user to fix the host instead.
type ConfigError struct {
	// Message describes the failure in the current language.
	Message string
	// Cause is the error behind the setting.
	Cause error
}

func (e *ConfigError) Error() string { return e.Message }

func (e *ConfigError) Unwrap() error { return e.Cause }

// Classify returns the reason of an error.
//
// The whole chain of wrapped errors is looked at, so that the reason
// survives the wrapping done by the SSH layer. An error that matches no
// reason keeps ReasonUnknown: the caller shows its own text then.
func Classify(err error) Reason {
	if err == nil {
		return ReasonUnknown
	}

	// The typed errors come first: they are precise.
	var closed *ClosedError
	if errors.As(err, &closed) {
		return ReasonClosed
	}
	var keyFile *KeyError
	if errors.As(err, &keyFile) {
		return ReasonKeyFile
	}
	var cfg *ConfigError
	if errors.As(err, &cfg) {
		return ReasonConfig
	}
	var keyErr *knownhosts.KeyError
	if errors.As(err, &keyErr) {
		return ReasonHostKey
	}
	var revokedErr *knownhosts.RevokedError
	if errors.As(err, &revokedErr) {
		return ReasonHostKey
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return ReasonDNS
	}
	var exitErr *ssh.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitStatus() == 255 {
		// The server closes the connection with the status 255 when the
		// authentication fails.
		return ReasonAuth
	}
	var chanErr *ssh.OpenChannelError
	if errors.As(err, &chanErr) {
		switch chanErr.Reason {
		case ssh.Prohibited:
			// The server refuses to open the channel.
			return ReasonRemoteBind
		case ssh.ConnectionFailed:
			// The server cannot reach the destination of the tunnel.
			return ReasonTarget
		}
	}

	switch {
	case errors.Is(err, syscall.EADDRINUSE):
		return ReasonPortInUse
	case errors.Is(err, syscall.ECONNREFUSED):
		return ReasonRefused
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return ReasonUnreachable
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return ReasonPermission
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded):
		return ReasonTimeout
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return ReasonTimeout
	}

	// The library reports the failures of the handshake as plain text.
	text := err.Error()
	switch {
	case contains(text, "unable to authenticate", "no supported methods remain",
		"authentication failed", "permission denied"):
		return ReasonAuth
	case contains(text, "tcpip-forward request denied"):
		// The server refuses to open the remote port.
		return ReasonRemoteBind
	case contains(text, "knownhosts:", "host key mismatch", "key mismatch"):
		return ReasonHostKey
	case contains(text, "no common algorithm", "unsupported key exchange",
		"no common KEX"):
		return ReasonProtocol
	case contains(text, "connection reset", "connection refused", "broken pipe",
		"unexpected eof", "eof"):
		return ReasonNetwork
	}
	return ReasonUnknown
}

// Describe classifies an error and returns the reason together with the
// sentence that the interface shows.
//
// An error that matches no reason keeps its own text: it says more than a
// wrong explanation would.
func Describe(err error) (Reason, string) {
	reason := Classify(err)
	if reason == ReasonUnknown {
		if err == nil {
			return reason, ""
		}
		return reason, err.Error()
	}
	return reason, Explain(reason)
}

// Explain returns the sentence of a reason in the current language.
func Explain(reason Reason) string {
	if reason == ReasonUnknown {
		return ""
	}
	return i18n.T("cause." + string(reason))
}

// contains reports whether the text holds one of the markers.
func contains(text string, markers ...string) bool {
	lower := strings.ToLower(text)
	for _, m := range markers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	return false
}
