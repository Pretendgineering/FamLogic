package backupdest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"strconv"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// sftpTarget keeps archives in one folder on an SFTP server. The server's host
// key is pinned: the first connection (when the destination is added) records
// its fingerprint, and every later connection must present the same key, so a
// look-alike server on the network cannot receive the backups.
type sftpTarget struct {
	cfg    sftpConfig
	secret secretData
	client *sftp.Client
	conn   *ssh.Client
}

type sftpConfig struct {
	Host     string
	Port     int
	Username string
	HostKey  string // SHA256:... fingerprint; empty means "learn it" (add time only)
	Dir      string
}

// LearnedKey is set by dial when it accepted an unpinned key.
type hostKeyError struct{ got string }

func (e hostKeyError) Error() string {
	return "the server's host key is " + e.got + ", which is not the one recorded when this destination was added. If you did not change or rebuild that server, someone else may be answering at its address."
}

func dialSFTP(ctx context.Context, c sftpConfig, sec secretData) (*sftpTarget, string, error) {
	var auth []ssh.AuthMethod
	if sec.PrivateKey != "" {
		signer, err := ssh.ParsePrivateKey([]byte(sec.PrivateKey))
		if err != nil {
			return nil, "", errors.New("the private key could not be read (it must be unencrypted OpenSSH or PEM)")
		}
		auth = append(auth, ssh.PublicKeys(signer))
	}
	if sec.Password != "" {
		auth = append(auth, ssh.Password(sec.Password))
	}
	if len(auth) == 0 {
		return nil, "", errors.New("no password or private key is stored for this destination")
	}
	var seen string
	conf := &ssh.ClientConfig{
		User: c.Username,
		Auth: auth,
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			seen = ssh.FingerprintSHA256(key)
			if c.HostKey != "" && seen != c.HostKey {
				return hostKeyError{got: seen}
			}
			return nil
		},
		Timeout: 15 * time.Second,
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	d := net.Dialer{Timeout: 15 * time.Second}
	nc, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, seen, fmt.Errorf("cannot reach %s: %w", addr, unwrapNet(err))
	}
	cc, chans, reqs, err := ssh.NewClientConn(nc, addr, conf)
	if err != nil {
		nc.Close()
		var hk hostKeyError
		if errors.As(err, &hk) {
			return nil, seen, hk
		}
		return nil, seen, fmt.Errorf("the server refused the sign-in or the connection: %w", err)
	}
	conn := ssh.NewClient(cc, chans, reqs)
	cl, err := sftp.NewClient(conn)
	if err != nil {
		conn.Close()
		return nil, seen, fmt.Errorf("the server does not offer SFTP: %w", err)
	}
	return &sftpTarget{cfg: c, secret: sec, client: cl, conn: conn}, seen, nil
}

func unwrapNet(err error) error {
	var oe *net.OpError
	if errors.As(err, &oe) && oe.Err != nil {
		return oe.Err
	}
	return err
}

func (t *sftpTarget) full(name string) string { return path.Join(t.cfg.Dir, name) }

func (t *sftpTarget) Available(context.Context) (bool, string) {
	if st, err := t.client.Stat(t.cfg.Dir); err != nil || !st.IsDir() {
		return false, "the folder " + t.cfg.Dir + " does not exist on the server. Create it there first."
	}
	return true, ""
}

func (t *sftpTarget) Put(_ context.Context, name, local string) error {
	in, err := openLocal(local)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := t.full(name + ".partial")
	out, err := t.client.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		t.client.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		t.client.Remove(tmp)
		return err
	}
	// PosixRename replaces an existing name atomically; plain Rename is the fallback.
	if err := t.client.PosixRename(tmp, t.full(name)); err != nil {
		t.client.Remove(t.full(name))
		if err := t.client.Rename(tmp, t.full(name)); err != nil {
			t.client.Remove(tmp)
			return err
		}
	}
	return nil
}

func (t *sftpTarget) Open(_ context.Context, name string) (io.ReadCloser, error) {
	return t.client.Open(t.full(name))
}

func (t *sftpTarget) Names(context.Context) ([]string, error) {
	infos, err := t.client.ReadDir(t.cfg.Dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, i := range infos {
		if !i.IsDir() {
			out = append(out, i.Name())
		}
	}
	return out, nil
}

func (t *sftpTarget) Remove(_ context.Context, name string) error {
	return t.client.Remove(t.full(name))
}

func (t *sftpTarget) Close() error {
	t.client.Close()
	return t.conn.Close()
}
