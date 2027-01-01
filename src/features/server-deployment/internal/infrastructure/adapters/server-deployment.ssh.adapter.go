/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSH ADAPTER (V.3 role 11)

 1. Role:
    - Host key probe, strict host key connections and quoted remote command execution.
 2. Invariants:
    - The probe aborts during key exchange, so no credential is offered to an untrusted host.
    - Every dial pins the stored host key; every address is screened after name resolution.
*/
package adapters

import (
	"context"
	"encoding/base64"
	"errors"
	"internal-developer-platform/src/infra/clients/resilience"
	"io"
	"net"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var errProbed = errors.New("host key captured")

const sshIntegrationID = "server-deployment-ssh"

type SSHAdapter struct {
	dialTimeout   time.Duration
	allowLoopback bool
}

func NewSSHAdapter(cfg contracts.Config) *SSHAdapter {
	return &SSHAdapter{dialTimeout: time.Duration(cfg.SSHDialTimeoutSeconds) * time.Second, allowLoopback: cfg.AllowLoopbackHosts}
}

func (a *SSHAdapter) ValidateKey(privateKey []byte) error {
	if _, err := ssh.ParsePrivateKey(privateKey); err != nil {
		return sharedErrors.NewValidationError("privateKey must be an unencrypted PEM or OpenSSH private key").At("privateKey")
	}
	return nil
}

func (a *SSHAdapter) connect(ctx context.Context, s contracts.Server, cfg *ssh.ClientConfig) (*ssh.Client, error) {
	if resilience.IsIntegrationDisabled(sshIntegrationID, "") {
		return nil, sharedErrors.NewDownstreamUnavailableError("server access over SSH is disabled by its kill switch")
	}
	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	dialer := net.Dialer{Timeout: a.dialTimeout, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil || !rules.DialAllowed(net.ParseIP(host), a.allowLoopback) {
			return errors.New("address is not allowed")
		}
		return nil
	}}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(a.dialTimeout))
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return ssh.NewClient(c, chans, reqs), nil
}

func (a *SSHAdapter) HostKey(ctx context.Context, s contracts.Server) (string, string, error) {
	var seen ssh.PublicKey
	_, err := a.connect(ctx, s, &ssh.ClientConfig{User: s.User, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		seen = key
		return errProbed
	}})
	if seen == nil {
		return "", "", sharedErrors.NewDownstreamUnavailableError("could not reach an SSH server at that host and port: " + errorText(err))
	}
	return base64.StdEncoding.EncodeToString(seen.Marshal()), ssh.FingerprintSHA256(seen), nil
}

func (a *SSHAdapter) Dial(ctx context.Context, s contracts.Server, privateKey []byte) (ports.Remote, error) {
	signer, err := ssh.ParsePrivateKey(privateKey)
	if err != nil {
		return nil, errors.New("stored private key cannot be read")
	}
	raw, err := base64.StdEncoding.DecodeString(s.HostKey)
	if err != nil {
		return nil, errors.New("stored host key is corrupt")
	}
	pinned, err := ssh.ParsePublicKey(raw)
	if err != nil {
		return nil, errors.New("stored host key is corrupt")
	}
	algorithms := []string{pinned.Type()}
	if pinned.Type() == ssh.KeyAlgoRSA {
		algorithms = []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	}
	client, err := a.connect(ctx, s, &ssh.ClientConfig{
		User: s.User, Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.FixedHostKey(pinned), HostKeyAlgorithms: algorithms,
	})
	if err != nil {
		return nil, sharedErrors.NewDownstreamUnavailableError("SSH connection failed (check the user, the key and that the host key has not changed): " + errorText(err))
	}
	return &remote{client: client}, nil
}

// Resolve looks a name up on the platform host; an IP address resolves to itself.
func (a *SSHAdapter) Resolve(ctx context.Context, host string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, a.dialTimeout)
	defer cancel()
	return net.DefaultResolver.LookupHost(ctx, host)
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

type remote struct{ client *ssh.Client }

func (r *remote) Run(ctx context.Context, argv []string, stdin io.Reader, out io.Writer) error {
	session, err := r.client.NewSession()
	if err != nil {
		return err
	}
	defer func() { _ = session.Close() }()
	session.Stdin, session.Stdout, session.Stderr = stdin, out, out
	stop := context.AfterFunc(ctx, func() { _ = r.client.Close() })
	defer stop()
	err = session.Run(rules.Quote(argv))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (r *remote) Close() error { return r.client.Close() }
