package rpc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

type Handler func(args map[string]any) (any, error)

// Host is the session facade the RPC transport drives. Handlers map command
// names to implementations; Subscribe streams session events; BeginShutdown/Dispose
// tear down the session on connection close.
type Host interface {
	SessionID() string
	Handlers() map[string]Handler
	Subscribe(listener func(event any)) func()
	BeginShutdown()
	Dispose() error
}

type interaction struct {
	sessionID string
	validate  func(any) (any, error)
	result    chan interactionResult
}

type interactionResult struct {
	value any
	err   error
}

type Server struct {
	host         Host
	ready        chan struct{}
	initialID    string
	cwd          string
	writer       *JsonlWriter
	mu           sync.Mutex
	seen         map[string]bool
	interactions map[string]*interaction
	pendingCount atomic.Int64
	pendingWG    sync.WaitGroup
	events       sync.Mutex
	sequence     int
	stopped      atomic.Bool
	unsubscribe  func()
	stopOnce     sync.Once
	stopErr      error
	input        io.Reader
}

func NewServer(host Host, output io.Writer) *Server {
	s := NewPendingServer(host.SessionID(), "", output)
	s.attach(host)
	return s
}

// NewPendingServer allows trust interactions before an SDK host is available.
func NewPendingServer(id, cwd string, output io.Writer) *Server {
	return &Server{
		ready:        make(chan struct{}),
		initialID:    id,
		cwd:          cwd,
		writer:       NewJsonlWriter(output),
		seen:         map[string]bool{},
		interactions: map[string]*interaction{},
	}
}

// Attach releases waiting commands after initialization. A closed connection
// leaves ownership of the host with the caller.
func (s *Server) Attach(host Host) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped.Load() || s.host != nil || host.SessionID() != s.initialID {
		return errors.New("cannot attach RPC host")
	}
	s.attach(host)
	return nil
}
func (s *Server) attach(host Host) {
	s.host = host
	s.unsubscribe = host.Subscribe(func(event any) {
		if s.stopped.Load() {
			return
		}
		if err := s.Emit(event, ""); err != nil {
			go s.Stop()
		}
	})
	close(s.ready)
}

func (s *Server) sessionID() string {
	select {
	case <-s.ready:
		if s.host != nil {
			return s.host.SessionID()
		}
	default:
	}
	return s.initialID
}

func (s *Server) Run(input io.Reader) error {
	s.mu.Lock()
	s.input = input
	s.mu.Unlock()
	decoder := &JsonlDecoder{}
	reader := bufio.NewReaderSize(input, 64*1024)
	buf := make([]byte, 32*1024)
	for !s.stopped.Load() {
		n, err := reader.Read(buf)
		if n > 0 {
			lines := decoder.Push(buf[:n])
			for i := 0; i < decoder.TakeErrors(); i++ {
				_ = s.reject("", "invalid_request", "RPC line size limit exceeded")
			}
			for _, line := range lines {
				s.receive(line)
			}
		}
		if err != nil {
			if err == io.EOF {
				if !s.stopped.Load() {
					for _, line := range decoder.Finish() {
						s.receive(line)
					}
					for i := 0; i < decoder.TakeErrors(); i++ {
						_ = s.reject("", "invalid_request", "RPC line size limit exceeded")
					}
				}
				break
			}
			if !s.stopped.Load() {
				_ = s.Stop()
				return err
			}
			break
		}
	}
	return s.Stop()
}

func (s *Server) receive(line string) {
	if s.stopped.Load() {
		return
	}
	req, err := ParseRequest([]byte(line))
	if err != nil {
		_ = s.reject("", "invalid_request", "Invalid RPC request")
		return
	}
	s.mu.Lock()
	if s.stopped.Load() {
		s.mu.Unlock()
		return
	}
	if s.seen[req.CommandID] {
		s.mu.Unlock()
		_ = s.reject(req.CommandID, "invalid_request", "Duplicate commandId")
		return
	}
	pendingLimit := MaxPendingRequests
	if !ControlCommands[req.Command] {
		pendingLimit -= ControlRequestReserve
	}
	if int(s.pendingCount.Load()) >= pendingLimit {
		s.mu.Unlock()
		_ = s.reject(req.CommandID, "busy", "Too many pending requests")
		return
	}
	if len(s.seen) >= MaxCommandIDs {
		s.mu.Unlock()
		_ = s.reject(req.CommandID, "busy", "Connection command limit reached; reconnect to continue")
		return
	}
	s.seen[req.CommandID] = true
	s.pendingCount.Add(1)
	s.pendingWG.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.pendingWG.Done()
		defer s.pendingCount.Add(-1)
		s.execute(req)
	}()
}

func (s *Server) execute(req *Request) {
	commandID, command, args := req.CommandID, req.Command, req.Args
	if command == "interaction_response" {
		if s.respondInteraction(args) {
			_ = s.respond(commandID, map[string]any{"accepted": true})
		} else {
			_ = s.reject(commandID, "stale_interaction", "Interaction is stale or the response is invalid")
		}
		return
	}

	select {
	case <-s.ready:
	default:
		switch command {
		case "get_state":
			_ = s.respond(commandID, map[string]any{"initialized": false, "sessionId": s.initialID, "cwd": s.cwd, "busy": false, "status": nil})
			return
		case "get_commands":
			names := slices.Clone(Commands)
			slices.Sort(names)
			_ = s.respond(commandID, names)
			return
		default:
			<-s.ready
		}
	}
	if s.host == nil {
		return
	}
	if command == "get_commands" {
		set := map[string]bool{"get_commands": true, "interaction_response": true}
		for name := range s.host.Handlers() {
			set[name] = true
		}
		names := make([]string, 0, len(set))
		for name := range set {
			names = append(names, name)
		}
		slices.Sort(names)
		_ = s.respond(commandID, names)
		return
	}
	handler := s.host.Handlers()[command]
	if handler == nil {
		_ = s.reject(commandID, "unsupported_command", "Command is not available in this host")
		return
	}
	if command == "prompt" || command == "bash" {
		_ = s.respond(commandID, map[string]any{"accepted": true, "sessionId": s.host.SessionID()})
		result, err := handler(args)
		s.emitCommandResult(commandID, command, result, err)
		return
	}
	result, err := handler(args)
	if err != nil {
		message := "Command failed"
		if command == "export_session" {
			message = "Export failed; exports above 1MiB require export_session_begin"
		}
		_ = s.reject(commandID, "execution_failed", message)
		return
	}
	_ = s.respond(commandID, result)
}

func (s *Server) emitCommandResult(commandID, command string, result any, err error) {
	var event any
	if err != nil {
		event = map[string]any{"type": "command_failed", "command": command, "error": Error{Code: "execution_failed", Message: "Command failed"}}
	} else {
		event = map[string]any{"type": "command_completed", "command": command, "result": result}
	}
	_ = s.Emit(event, commandID)
}

func (s *Server) Emit(event any, commandID string) error {
	s.events.Lock()
	defer s.events.Unlock()
	s.sequence++
	return s.writer.Write(EventMessage(s.sequence, s.sessionID(), event, commandID))
}

// RequestInteraction pushes a server→client interaction and waits for the
// matching interaction_response, validated by validate, bounded by TTL/ctx.
func (s *Server) RequestInteraction(ctx context.Context, kind string, payload any, validate func(any) (any, error)) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	interactionID := uuid.NewString()
	sessionID := s.sessionID()
	it := &interaction{sessionID: sessionID, validate: validate, result: make(chan interactionResult, 1)}
	s.mu.Lock()
	if s.stopped.Load() {
		s.mu.Unlock()
		return nil, errors.New("RPC server closed")
	}
	if len(s.interactions) >= InteractionLimit {
		s.mu.Unlock()
		return nil, errors.New("RPC interaction limit exceeded")
	}
	s.interactions[interactionID] = it
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.interactions, interactionID); s.mu.Unlock() }()
	deadline := time.Now().Add(InteractionTimeoutMS * time.Millisecond)
	if err := s.writer.Write(InteractionMessage(interactionID, sessionID, kind, deadline.UnixMilli(), payload)); err != nil {
		return nil, errors.New("RPC output unavailable")
	}
	select {
	case res := <-it.result:
		return res.value, res.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(time.Until(deadline)):
		return nil, errors.New("RPC interaction expired")
	}
}

func (s *Server) respondInteraction(args map[string]any) bool {
	key, _ := args["interactionId"].(string)
	s.mu.Lock()
	it := s.interactions[key]
	s.mu.Unlock()
	if it == nil || args["sessionId"] != it.sessionID || s.sessionID() != it.sessionID {
		return false
	}
	value, err := it.validate(args["response"])
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.interactions[key] != it {
		return false
	}
	delete(s.interactions, key)
	it.result <- interactionResult{value: value}
	return true
}

func (s *Server) respond(commandID string, result any) error {
	message := ResponseSuccess(commandID, result)
	raw, err := json.Marshal(message)
	if err != nil {
		return s.reject(commandID, "execution_failed", "Command failed")
	}
	if len(raw)+1 > MaxLineBytes {
		return s.reject(commandID, "result_too_large", "Result exceeds 1MiB; use bounded transfer commands")
	}
	return s.writer.writeRaw(raw)
}

func (s *Server) reject(commandID, code, message string) error {
	return s.writer.Write(ResponseError(commandID, code, message))
}

func (s *Server) Stop() error {
	s.stopOnce.Do(func() {
		s.stopped.Store(true)
		s.mu.Lock()
		if s.host == nil {
			close(s.ready)
		}
		closer, ok := s.input.(io.Closer)
		s.mu.Unlock()
		if ok {
			_ = closer.Close()
		}
		if s.unsubscribe != nil {
			s.unsubscribe()
		}
		s.mu.Lock()
		interactions := make([]*interaction, 0, len(s.interactions))
		for _, it := range s.interactions {
			interactions = append(interactions, it)
		}
		s.interactions = map[string]*interaction{}
		s.mu.Unlock()
		for _, it := range interactions {
			it.result <- interactionResult{err: errors.New("RPC server closed")}
		}
		var errs []error
		if s.host != nil {
			s.host.BeginShutdown()
		}
		s.pendingWG.Wait()
		if s.host != nil {
			if err := s.host.Dispose(); err != nil {
				errs = append(errs, err)
			}
		}
		if err := s.writer.Flush(); err != nil {
			errs = append(errs, err)
		}
		s.stopErr = errors.Join(errs...)
	})
	return s.stopErr
}
