package selfcheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/oioio-space/inkwell/internal/language"
)

// errUnavailable is the language service giving up: said on the stream, or
// shown by its early return (the cause is then in its log).
var errUnavailable = errors.New("the language server is unavailable")

// conn is the in-process side of the language stream: what the webview is in
// the application. It closes with its context.
type conn struct {
	ctx     context.Context
	in, out chan []byte
	// ended is closed when the server has stopped serving the stream.
	ended chan struct{}
}

func (c *conn) Context() context.Context { return c.ctx }

func (c *conn) Send(b []byte) error {
	select {
	case c.out <- b:
		return nil
	case <-c.ctx.Done():
		return c.ctx.Err()
	}
}

func (c *conn) Receive() ([]byte, error) {
	select {
	case b := <-c.in:
		return b, nil
	case <-c.ctx.Done():
		return nil, c.ctx.Err()
	}
}

// write sends one message to the server; id 0 makes it a notification.
func (c *conn) write(id int, method string, params any) error {
	m := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	if id != 0 {
		m["id"] = id
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	select {
	case c.in <- b:
		return nil
	case <-c.ended: // nobody reads any more
		return errUnavailable
	case <-c.ctx.Done():
		return c.ctx.Err()
	}
}

// reply waits for the answer to request id, passing over notifications.
func (c *conn) reply(id int) (json.RawMessage, error) {
	for {
		var b []byte
		select {
		case b = <-c.out:
		case <-c.ended:
			// What the server sent before it ended still counts.
			select {
			case b = <-c.out:
			default:
				return nil, errUnavailable
			}
		case <-c.ctx.Done():
			return nil, c.ctx.Err()
		}
		var m struct {
			ID     int             `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, err
		}
		switch {
		case m.Method == "inkwell/unavailable":
			return nil, errUnavailable
		case m.ID != id:
		case m.Error != nil:
			return nil, fmt.Errorf("the language server refused the request: %s", m.Error)
		default:
			return m.Result, nil
		}
	}
}

// dial starts tinymist as the application does ([language.Service]). stop ends
// it and returns once it has exited; it may be called again.
func dial(ctx context.Context, project, cache string) (c *conn, stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	c = &conn{ctx: ctx, in: make(chan []byte), out: make(chan []byte, 16), ended: make(chan struct{})}
	service := language.New(project, language.WithCacheDir(cache))
	go func() {
		defer close(c.ended)
		service.Serve(c)
	}()
	return c, func() { cancel(); <-c.ended }
}

// complete asks tinymist one completion, which must offer at least one item.
func complete(ctx context.Context, project, cache string) error {
	c, stop := dial(ctx, project, cache)
	defer stop() // the server has exited before the folder goes
	if err := askCompletion(c); err != nil {
		return fmt.Errorf("selfcheck: completion: %w", err)
	}
	return nil
}

// initialize is the first exchange of the protocol, request 1.
func (c *conn) initialize() error {
	if err := c.write(1, "initialize", map[string]any{"capabilities": map[string]any{}}); err != nil {
		return err
	}
	_, err := c.reply(1)
	return err
}

func askCompletion(c *conn) error {
	const uri = "file:///" + mainFile
	if err := c.initialize(); err != nil {
		return err
	}
	if err := c.write(0, "initialized", map[string]any{}); err != nil {
		return err
	}
	// The buffer being completed: a lone « # » offers the whole standard library.
	err := c.write(0, "textDocument/didOpen", map[string]any{
		"textDocument": map[string]any{"uri": uri, "languageId": "typst", "version": 1, "text": "#"},
	})
	if err != nil {
		return err
	}
	err = c.write(2, "textDocument/completion", map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]int{"line": 0, "character": 1},
	})
	if err != nil {
		return err
	}
	result, err := c.reply(2)
	if err != nil {
		return err
	}
	return hasItems(result)
}

// hasItems checks a completion result, a list of items or an object holding one.
func hasItems(result json.RawMessage) error {
	var list []json.RawMessage
	if json.Unmarshal(result, &list) != nil {
		var object struct {
			Items []json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(result, &object); err != nil {
			return err
		}
		list = object.Items
	}
	if len(list) == 0 {
		return errors.New("no completion was offered")
	}
	return nil
}
