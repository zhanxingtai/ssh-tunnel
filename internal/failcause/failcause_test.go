package failcause

import (
	"context"
	"errors"
	"fmt"
	"net"
	"syscall"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"ssh-tunnel/internal/i18n"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want Reason
	}{
		{"nothing", nil, ReasonUnknown},
		{"name", &net.DNSError{Err: "no such host", Name: "example.com"}, ReasonDNS},
		{"refused", fmt.Errorf("dial tcp: %w", syscall.ECONNREFUSED), ReasonRefused},
		{"unreachable", fmt.Errorf("dial tcp: %w", syscall.EHOSTUNREACH), ReasonUnreachable},
		{"network down", fmt.Errorf("dial tcp: %w", syscall.ENETUNREACH), ReasonUnreachable},
		{"port taken", fmt.Errorf("listen tcp: %w", syscall.EADDRINUSE), ReasonPortInUse},
		{"no permission", fmt.Errorf("open key: %w", syscall.EACCES), ReasonPermission},
		{"deadline", fmt.Errorf("dial tcp: %w", context.DeadlineExceeded), ReasonTimeout},
		{
			"authentication",
			errors.New("ssh: handshake failed: ssh: unable to authenticate, attempted methods [none publickey], no supported methods remain"),
			ReasonAuth,
		},
		{
			"host key",
			&knownhosts.KeyError{Want: []knownhosts.KnownKey{{
				Filename: "/home/user/.ssh/known_hosts",
				Line:     1,
			}}},
			ReasonHostKey,
		},
		{
			"revoked host key",
			&knownhosts.RevokedError{Revoked: knownhosts.KnownKey{}},
			ReasonHostKey,
		},
		{
			"remote port",
			errors.New("ssh: tcpip-forward request denied by peer"),
			ReasonRemoteBind,
		},
		{
			"algorithm",
			errors.New("ssh: handshake failed: no common algorithm for host key"),
			ReasonProtocol,
		},
		{
			"destination",
			&ssh.OpenChannelError{Reason: ssh.ConnectionFailed, Message: "connect failed"},
			ReasonTarget,
		},
		{"private key", &KeyError{Message: "the key cannot be read"}, ReasonKeyFile},
		{"settings", &ConfigError{Message: "no agent"}, ReasonConfig},
		{"closed", &ClosedError{Message: "the connection was closed"}, ReasonClosed},
		{"something else", errors.New("the moon is in the wrong phase"), ReasonUnknown},
	}
	for _, c := range cases {
		if got := Classify(c.err); got != c.want {
			t.Errorf("%s: Classify = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestClassifySeesThroughTheWrapping makes sure that the reason survives the
// wrapping done by the SSH layer: every message of that layer wraps the
// error of the library.
func TestClassifySeesThroughTheWrapping(t *testing.T) {
	inner := fmt.Errorf("dial tcp: %w", syscall.ECONNREFUSED)
	wrapped := fmt.Errorf("连接 %s 失败：%w", "10.0.0.1:22", inner)
	if got := Classify(wrapped); got != ReasonRefused {
		t.Errorf("Classify = %q, want %q", got, ReasonRefused)
	}
}

// TestDescribeKeepsTheTextOfAnUnknownError makes sure that an error that
// matches no reason keeps its own words: they say more than a wrong
// explanation would.
func TestDescribeKeepsTheTextOfAnUnknownError(t *testing.T) {
	err := errors.New("the moon is in the wrong phase")
	reason, message := Describe(err)
	if reason != ReasonUnknown {
		t.Errorf("the reason is %q, want %q", reason, ReasonUnknown)
	}
	if message != err.Error() {
		t.Errorf("the message is %q, want %q", message, err.Error())
	}
}

// TestDescribeExplainsTheReason checks that a known reason comes with the
// sentence of the current language.
func TestDescribeExplainsTheReason(t *testing.T) {
	defer i18n.Set(i18n.Get())
	i18n.Set(i18n.ZhCN)

	reason, message := Describe(errors.New("ssh: handshake failed: ssh: unable to authenticate"))
	if reason != ReasonAuth {
		t.Fatalf("the reason is %q, want %q", reason, ReasonAuth)
	}
	if message != i18n.T("cause.auth") {
		t.Errorf("the message is %q, want %q", message, i18n.T("cause.auth"))
	}
	if message == "" {
		t.Error("the message is empty")
	}
}

// TestEveryReasonHasAMessage makes sure that no reason ends up without a
// sentence: the interface would show the key of the message then.
func TestEveryReasonHasAMessage(t *testing.T) {
	reasons := []Reason{
		ReasonAuth, ReasonHostKey, ReasonKeyFile, ReasonConfig, ReasonProtocol,
		ReasonUnreachable, ReasonRefused, ReasonDNS, ReasonTimeout,
		ReasonPortInUse, ReasonRemoteBind, ReasonTarget, ReasonPermission,
		ReasonNetwork, ReasonClosed,
	}
	defer i18n.Set(i18n.Get())
	for _, locale := range i18n.Locales() {
		i18n.Set(locale)
		for _, reason := range reasons {
			msg := Explain(reason)
			if msg == "" || msg == "cause."+string(reason) {
				t.Errorf("the %s catalog has no message for %q", locale, reason)
			}
		}
	}
}

// TestTheErrorsKeepTheirCause makes sure that the typed errors do not hide
// the error they wrap.
func TestTheErrorsKeepTheirCause(t *testing.T) {
	cause := errors.New("the key file is gone")
	err := &KeyError{Message: "the key cannot be read", Cause: cause}
	if !errors.Is(err, cause) {
		t.Errorf("the cause is lost: %v", err)
	}
}
