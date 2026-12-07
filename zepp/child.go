package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

// maxLine is the longest line the child may answer with: a page of a
// workout's samples is well under it.
const maxLine = 16 << 20

// Child is the zeppbridge-mcp the plugin reads the library through: one
// process over stdio, started when first needed, one request at a time.
// It gets the library's folder and the time zone, never the App Token: it
// reads, and the tools that would reach the network are not offered.
type Child struct {
	bin string
	env []string
	log *slog.Logger

	mu    sync.Mutex
	cmd   *exec.Cmd
	stdin io.WriteCloser
	pipe  *pipe
	info  json.RawMessage
}

// NewChild is the child of the plugin's settings, not started yet.
func NewChild(set Settings, log *slog.Logger) *Child {
	env := []string{"ZEPPBRIDGE_DATA_DIR=" + set.DataDir, "HOME=" + os.TempDir(), "PATH=/usr/local/bin:/usr/bin:/bin"}
	if set.TZ != "" {
		env = append(env, "TZ="+set.TZ)
	}
	return &Child{bin: filepath.Join(set.BinDir, "zeppbridge-mcp"), env: env, log: log}
}

// rpcError is a JSON-RPC error of the child (an unknown tool, bad
// arguments), after which it goes on.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("zeppbridge-mcp: %s (%d)", e.Message, e.Code) }

type rpcResponse struct {
	ID     *int            `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

// pipe is a running process's stdin and stdout, with the id of the last
// request: a call holds its own copy, which stop cannot take from under it.
type pipe struct {
	in     io.Writer
	out    *bufio.Reader
	nextID int
}

func (p *pipe) write(msg any) error {
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = p.in.Write(append(b, '\n'))
	return err
}

// roundTrip sends a request and reads lines until its answer.
func (p *pipe) roundTrip(method string, params any) (json.RawMessage, error) {
	p.nextID++
	id := p.nextID
	if err := p.write(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return nil, err
	}
	for {
		line, err := readLine(p.out)
		if err != nil {
			return nil, err
		}
		var r rpcResponse
		if json.Unmarshal(line, &r) != nil || r.ID == nil || *r.ID != id {
			continue // a notification, or an answer to nothing we asked
		}
		if r.Error != nil {
			return nil, r.Error
		}
		return r.Result, nil
	}
}

func readLine(r *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		part, isPrefix, err := r.ReadLine()
		if err != nil {
			return nil, err
		}
		line = append(line, part...)
		if len(line) > maxLine {
			return nil, fmt.Errorf("zeppbridge-mcp answered a line of more than %d bytes", maxLine)
		}
		if !isPrefix {
			return line, nil
		}
	}
}

// start runs the process and makes the MCP handshake; mu is held.
func (c *Child) start(ctx context.Context) error {
	cmd := exec.Command(c.bin)
	cmd.Env = c.env
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("zeppbridge-mcp: %w", err)
	}
	c.cmd, c.stdin, c.pipe = cmd, stdin, &pipe{in: stdin, out: bufio.NewReaderSize(stdout, 64<<10)}
	res, err := c.timed(ctx, "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "gosidian-zepp", "version": version}})
	if err != nil {
		c.stop()
		return fmt.Errorf("zeppbridge-mcp: the handshake: %w", err)
	}
	c.info = res
	if err := c.pipe.write(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
		c.stop()
		return err
	}
	return nil
}

// stop ends the process; mu is held.
func (c *Child) stop() {
	if c.cmd == nil {
		return
	}
	_ = c.stdin.Close()
	_ = c.cmd.Process.Kill()
	_ = c.cmd.Wait()
	c.cmd, c.stdin, c.pipe = nil, nil, nil
}

// timed makes a round trip within ctx; past its deadline it kills the
// process, which the next call starts again: a request cannot be taken
// back from it otherwise. mu is held.
func (c *Child) timed(ctx context.Context, method string, params any) (json.RawMessage, error) {
	type answer struct {
		res json.RawMessage
		err error
	}
	p := c.pipe
	done := make(chan answer, 1)
	go func() {
		res, err := p.roundTrip(method, params)
		done <- answer{res, err}
	}()
	select {
	case a := <-done:
		var rpcErr *rpcError
		if a.err != nil && !errors.As(a.err, &rpcErr) {
			c.log.Warn("zeppbridge-mcp", "method", method, "err", a.err)
			c.stop()
		}
		return a.res, a.err
	case <-ctx.Done():
		c.stop()
		<-done
		return nil, fmt.Errorf("the library did not answer in time: %w", ctx.Err())
	}
}

// Call sends a request to the child, started if it is not, and gives its
// result.
func (c *Child) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cmd == nil {
		if err := c.start(ctx); err != nil {
			return nil, err
		}
	}
	return c.timed(ctx, method, params)
}

// Restart ends the process, so that the next call reads the library as a
// sync left it.
func (c *Child) Restart() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stop()
}

// Close ends the process.
func (c *Child) Close() { c.Restart() }
