package voice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

// whisperProc is one whisper-server, started on the first phrase and stopped after IdleAfter
// without one: the ears run one for the speech model and, with Typhoon Whisper on, one for Thai.
type whisperProc struct {
	mu       sync.Mutex
	lastErr  string
	cmd      *exec.Cmd
	base     string // http://127.0.0.1:port/secret: every path the server answers is under it
	exited   chan struct{}
	idle     *time.Timer
	starting chan struct{}
}

// launch is what start needs to bring a server up: its binary and model, and the language it
// listens for by default ("auto" for any). An error says what's missing.
type launch func() (server, model, lang string, err error)

// start brings the server up (once), and waits until it has loaded the model.
func (p *whisperProc) start(ctx context.Context, client *http.Client, what launch) (string, error) {
	p.mu.Lock()
	if p.cmd != nil && p.starting == nil {
		base := p.base
		p.touch()
		p.mu.Unlock()
		return base, nil
	}
	if wait := p.starting; wait != nil {
		p.mu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		return p.start(ctx, client, what)
	}
	server, model, lang, err := what()
	if err != nil {
		p.mu.Unlock()
		return "", err
	}
	port, err := freePort()
	if err != nil {
		p.mu.Unlock()
		return "", err
	}
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	path := "/" + hex.EncodeToString(secret)
	cmd := exec.Command(server, "-m", model, "--host", "127.0.0.1", "--port", strconv.Itoa(port), "-l", lang, "--request-path", path, "-nt")
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		p.mu.Unlock()
		return "", fmt.Errorf("couldn't start whisper-server: %w", err)
	}
	exited := make(chan struct{})
	ready := make(chan struct{})
	root := "http://127.0.0.1:" + strconv.Itoa(port) + path
	p.cmd, p.base, p.exited, p.starting = cmd, root, exited, ready
	p.mu.Unlock()
	go func() {
		_ = cmd.Wait()
		close(exited)
		p.mu.Lock()
		if p.cmd == cmd {
			p.cmd = nil
		}
		p.mu.Unlock()
	}()

	err = waitUp(ctx, client, root, exited)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.starting = nil
	close(ready)
	if err != nil {
		p.lastErr = err.Error()
		p.stopLocked()
		return "", err
	}
	p.lastErr = ""
	p.touch()
	return p.base, nil
}

// waitUp waits for the server to answer, which it does once the model is loaded.
func waitUp(ctx context.Context, client *http.Client, root string, exited <-chan struct{}) error {
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-exited:
			return errors.New("whisper-server stopped as it started: check the model file")
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
		req, _ := http.NewRequestWithContext(ctx, "GET", root+"/health", nil)
		if resp, err := client.Do(req); err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return nil
			}
		}
	}
	return errors.New("whisper-server took too long to load the model")
}

// touch puts off the idle stop; p.mu is held.
func (p *whisperProc) touch() {
	if p.idle != nil {
		p.idle.Stop()
	}
	p.idle = time.AfterFunc(IdleAfter, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.stopLocked()
	})
}

func (p *whisperProc) stopLocked() {
	if p.idle != nil {
		p.idle.Stop()
		p.idle = nil
	}
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
	p.cmd = nil
}

func (p *whisperProc) stop() {
	p.mu.Lock()
	p.stopLocked()
	p.mu.Unlock()
}

// state is whether it's up now, and what went wrong last.
func (p *whisperProc) state() (running bool, lastErr string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cmd != nil, p.lastErr
}
