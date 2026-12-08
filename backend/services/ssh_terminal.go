package services

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

type sshSessionType int

const (
	sshTypeTailscale sshSessionType = iota
	sshTypeDirect
)

type sshSession struct {
	ID          string
	PeerName    string
	SessionType sshSessionType
	Cancel      context.CancelFunc

	Cmd        *exec.Cmd
	PtyFile    *os.File
	pipeStdout io.Reader

	SSHClient  *ssh.Client
	SSHSession *ssh.Session

	StdinPipe      io.WriteCloser
	stateMu        sync.Mutex
	started        bool
	bufferedOutput []byte
	closed         bool
	exitErr        error
	firstOutput    chan struct{}
	readerDone     chan struct{}
	done           chan struct{}
	firstOnce      sync.Once
}

func (session *sshSession) recordOutput(data []byte) bool {
	session.firstOnce.Do(func() { close(session.firstOutput) })
	session.stateMu.Lock()
	defer session.stateMu.Unlock()
	if !session.started {
		session.bufferedOutput = append(session.bufferedOutput, data...)
	}
	return session.started
}

func (session *sshSession) finish(err error) bool {
	session.stateMu.Lock()
	defer session.stateMu.Unlock()
	session.closed = true
	session.exitErr = err
	return session.started
}

func (session *sshSession) start() ([]byte, bool, error, bool) {
	session.stateMu.Lock()
	defer session.stateMu.Unlock()
	if session.started {
		return nil, false, nil, false
	}
	session.started = true
	output := session.bufferedOutput
	session.bufferedOutput = nil
	return output, session.closed, session.exitErr, true
}

func (session *sshSession) failureReason() string {
	session.stateMu.Lock()
	defer session.stateMu.Unlock()
	if output := strings.TrimSpace(string(session.bufferedOutput)); output != "" {
		return output
	}
	if session.exitErr != nil {
		return session.exitErr.Error()
	}
	return "connection closed before the SSH session started"
}

func generateSessionID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return fmt.Sprintf("ssh_%x", b)
}

func (tailSvc *tailScaleService) ConnectTailscaleSSH(peerName string) (string, error) {
	sessionID := generateSessionID()
	ctx, cancel := context.WithCancel(tailSvc.ctx)

	cmd := exec.CommandContext(ctx, "tailscale", "ssh", peerName)

	var stdin io.WriteCloser
	var stdout io.Reader

	ptyFile, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 80, Rows: 24})
	if err != nil {
		log.Printf("PTY not available for tailscale ssh, using pipes: %v", err)
		stdin, _ = cmd.StdinPipe()
		stdout, _ = cmd.StdoutPipe()
		cmd.Stderr = cmd.Stdout
		if startErr := cmd.Start(); startErr != nil {
			cancel()
			return "", fmt.Errorf("starting tailscale ssh: %w", startErr)
		}
	} else {
		stdin = ptyFile
		stdout = ptyFile
	}

	session := &sshSession{
		ID:          sessionID,
		PeerName:    peerName,
		SessionType: sshTypeTailscale,
		Cancel:      cancel,
		Cmd:         cmd,
		PtyFile:     ptyFile,
		pipeStdout:  stdout,
		StdinPipe:   stdin,
		firstOutput: make(chan struct{}),
		readerDone:  make(chan struct{}),
		done:        make(chan struct{}),
	}

	go tailSvc.sshOutputReader(session)
	go tailSvc.sshWaiter(session)
	if err := tailSvc.waitForTailscaleSSH(session); err != nil {
		cancel()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		if ptyFile != nil {
			_ = ptyFile.Close()
		}
		return "", err
	}

	tailSvc.sshMu.Lock()
	tailSvc.sshSessions[sessionID] = session
	tailSvc.sshMu.Unlock()

	return sessionID, nil
}

func (tailSvc *tailScaleService) ConnectDirectSSH(host string, port int,
	username, password, privateKeyPath string, trustUnknownHost bool) (string, error) {

	sessionID := generateSessionID()
	_, cancel := context.WithCancel(tailSvc.ctx)

	addr := fmt.Sprintf("%s:%d", host, port)
	home, err := os.UserHomeDir()
	if err != nil {
		cancel()
		return "", fmt.Errorf("locating known_hosts: %w", err)
	}
	hostKeyCallback, err := knownHostsCallback(filepath.Join(home, ".ssh", "known_hosts"), trustUnknownHost)
	if err != nil {
		cancel()
		return "", fmt.Errorf("loading known_hosts: %w", err)
	}
	config := &ssh.ClientConfig{
		User:            username,
		HostKeyCallback: hostKeyCallback,
		Timeout:         10 * time.Second,
	}

	if password != "" {
		config.Auth = append(config.Auth, ssh.Password(password))
	}
	if privateKeyPath != "" {
		key, err := os.ReadFile(privateKeyPath)
		if err != nil {
			cancel()
			return "", fmt.Errorf("reading private key: %w", err)
		}
		signer, err := ssh.ParsePrivateKey(normalizeOpenSSHPrivateKey(key))
		if err != nil {
			cancel()
			return "", fmt.Errorf("parsing private key: %w", err)
		}
		config.Auth = append(config.Auth, ssh.PublicKeys(signer))
	}

	if len(config.Auth) == 0 {
		cancel()
		return "", fmt.Errorf("no authentication method provided")
	}

	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		cancel()
		return "", fmt.Errorf("dialing ssh: %w", err)
	}

	sshSess, err := client.NewSession()
	if err != nil {
		client.Close()
		cancel()
		return "", fmt.Errorf("creating ssh session: %w", err)
	}

	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := sshSess.RequestPty("xterm-256color", 24, 80, modes); err != nil {
		sshSess.Close()
		client.Close()
		cancel()
		return "", fmt.Errorf("requesting pty: %w", err)
	}

	stdin, _ := sshSess.StdinPipe()
	stdout, _ := sshSess.StdoutPipe()
	sshSess.Stderr = sshSess.Stdout

	if err := sshSess.Shell(); err != nil {
		sshSess.Close()
		client.Close()
		cancel()
		return "", fmt.Errorf("starting shell: %w", err)
	}

	session := &sshSession{
		ID:          sessionID,
		PeerName:    host,
		SessionType: sshTypeDirect,
		Cancel:      cancel,
		SSHClient:   client,
		SSHSession:  sshSess,
		pipeStdout:  stdout,
		StdinPipe:   stdin,
		firstOutput: make(chan struct{}),
		readerDone:  make(chan struct{}),
		done:        make(chan struct{}),
	}

	tailSvc.sshMu.Lock()
	tailSvc.sshSessions[sessionID] = session
	tailSvc.sshMu.Unlock()
	go tailSvc.sshOutputReader(session)
	go tailSvc.sshWaiter(session)

	return sessionID, nil
}

func knownHostsCallback(path string, trustUnknownHost bool) (ssh.HostKeyCallback, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	check, err := knownhosts.New(path)
	if err != nil {
		return nil, err
	}
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		err := check(hostname, remote, key)
		var keyErr *knownhosts.KeyError
		if !errors.As(err, &keyErr) || len(keyErr.Want) != 0 {
			return err
		}
		if !trustUnknownHost {
			return fmt.Errorf("unknown host key %s: %w", ssh.FingerprintSHA256(key), err)
		}
		file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer file.Close()
		_, err = fmt.Fprintln(file, knownhosts.Line([]string{hostname}, key))
		return err
	}, nil
}

func (tailSvc *tailScaleService) StartSSHSession(sessionID string) error {
	tailSvc.sshMu.Lock()
	session, ok := tailSvc.sshSessions[sessionID]
	if !ok {
		tailSvc.sshMu.Unlock()
		return fmt.Errorf("ssh session not found")
	}
	tailSvc.sshMu.Unlock()

	output, closed, exitErr, started := session.start()
	if !started {
		return nil
	}
	if len(output) > 0 {
		tailSvc.app.Event.Emit("ssh:output:"+session.ID, base64.StdEncoding.EncodeToString(output))
	}
	if exitErr != nil {
		tailSvc.app.Event.Emit("ssh:error:"+session.ID, exitErr.Error())
	}
	if closed {
		tailSvc.app.Event.Emit("ssh:closed:" + session.ID)
	}
	return nil
}

func (tailSvc *tailScaleService) WriteSSHInput(sessionID string, data string) error {
	tailSvc.sshMu.Lock()
	session, ok := tailSvc.sshSessions[sessionID]
	tailSvc.sshMu.Unlock()
	if !ok {
		return nil
	}
	_, err := session.StdinPipe.Write([]byte(data))
	return err
}

func (tailSvc *tailScaleService) ResizeSSHTerminal(sessionID string, cols, rows int) error {
	tailSvc.sshMu.Lock()
	session, ok := tailSvc.sshSessions[sessionID]
	tailSvc.sshMu.Unlock()
	if !ok {
		return nil
	}

	switch session.SessionType {
	case sshTypeTailscale:
		if session.PtyFile != nil {
			return pty.Setsize(session.PtyFile, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
		}
	case sshTypeDirect:
		if session.SSHSession != nil {
			return session.SSHSession.WindowChange(rows, cols)
		}
	}
	return nil
}

func (tailSvc *tailScaleService) CloseSSHSession(sessionID string) error {
	tailSvc.sshMu.Lock()
	session, ok := tailSvc.sshSessions[sessionID]
	if !ok {
		tailSvc.sshMu.Unlock()
		return nil
	}
	delete(tailSvc.sshSessions, sessionID)
	tailSvc.sshMu.Unlock()

	session.Cancel()

	switch session.SessionType {
	case sshTypeTailscale:
		if session.Cmd != nil && session.Cmd.Process != nil {
			session.Cmd.Process.Kill()
		}
		if session.PtyFile != nil {
			session.PtyFile.Close()
		}
	case sshTypeDirect:
		if session.SSHSession != nil {
			session.SSHSession.Close()
		}
		if session.SSHClient != nil {
			session.SSHClient.Close()
		}
	}

	tailSvc.app.Event.Emit("ssh:closed:" + sessionID)
	return nil
}

func (tailSvc *tailScaleService) BrowsePrivateKey() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locating SSH keys: %w", err)
	}
	path, err := tailSvc.app.Dialog.OpenFile().SetTitle("Select SSH Private Key").SetDirectory(sshKeyDirectory(home)).ShowHiddenFiles(true).AttachToWindow(tailSvc.window).PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	return path, nil
}

func sshKeyDirectory(home string) string {
	dir := filepath.Join(home, ".ssh")
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir
	}
	return home
}

func normalizeOpenSSHPrivateKey(key []byte) []byte {
	const begin = "-----BEGIN OPENSSH PRIVATE KEY-----"
	const end = "-----END OPENSSH PRIVATE KEY-----"
	text := strings.TrimSpace(string(key))
	if strings.Contains(text, "\n") || !strings.HasPrefix(text, begin) || !strings.HasSuffix(text, end) {
		return key
	}
	body := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, begin), end))
	return []byte(begin + "\n" + strings.Join(strings.Fields(body), "") + "\n" + end + "\n")
}

func (tailSvc *tailScaleService) sshOutputReader(session *sshSession) {
	defer close(session.readerDone)
	var source io.Reader
	if session.PtyFile != nil {
		source = session.PtyFile
	} else {
		source = session.pipeStdout
	}

	if source == nil {
		return
	}

	buf := make([]byte, 4096)
	for {
		n, err := source.Read(buf)
		if n > 0 {
			data := append([]byte(nil), buf[:n]...)
			if session.recordOutput(data) {
				tailSvc.app.Event.Emit("ssh:output:"+session.ID, base64.StdEncoding.EncodeToString(data))
			}
		}
		if err != nil {
			return
		}
	}
}

func (tailSvc *tailScaleService) sshWaiter(session *sshSession) {
	var exitErr error

	switch session.SessionType {
	case sshTypeTailscale:
		exitErr = session.Cmd.Wait()
	case sshTypeDirect:
		exitErr = session.SSHSession.Wait()
	}

	if session.finish(exitErr) {
		if exitErr != nil {
			tailSvc.app.Event.Emit("ssh:error:"+session.ID, exitErr.Error())
		}
		tailSvc.app.Event.Emit("ssh:closed:" + session.ID)
	}
	close(session.done)
}

func (tailSvc *tailScaleService) waitForTailscaleSSH(session *sshSession) error {
	timeout := time.NewTimer(15 * time.Second)
	defer timeout.Stop()

	select {
	case <-session.firstOutput:
		settle := time.NewTimer(500 * time.Millisecond)
		defer settle.Stop()
		select {
		case <-session.done:
			select {
			case <-session.readerDone:
			case <-time.After(200 * time.Millisecond):
			}
			return fmt.Errorf("tailscale ssh: %s", session.failureReason())
		case <-settle.C:
			return nil
		case <-timeout.C:
			return fmt.Errorf("tailscale ssh connection timed out")
		}
	case <-session.done:
		select {
		case <-session.readerDone:
		case <-time.After(200 * time.Millisecond):
		}
		return fmt.Errorf("tailscale ssh: %s", session.failureReason())
	case <-timeout.C:
		return fmt.Errorf("tailscale ssh connection timed out")
	}
}
