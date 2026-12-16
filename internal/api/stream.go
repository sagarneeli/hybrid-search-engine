package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const (
	// heartbeat keeps proxies from closing a quiet stream.
	heartbeat = 15 * time.Second
	// slowest is how long one message may take to send before the visitor counts as gone.
	slowest = 20 * time.Second
)

// stream sends server-sent events.
type stream struct {
	w       http.ResponseWriter
	control *http.ResponseController
}

func openStream(w http.ResponseWriter) *stream {
	s := &stream{w, http.NewResponseController(w)}
	// The server's limit for reading a request would otherwise end the stream.
	s.control.SetReadDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	s.control.Flush()
	return s
}

// send writes one event. An id of 0 is left out.
func (s *stream) send(id int, event string, data any) error {
	text, err := json.Marshal(data)
	if err != nil {
		return err
	}
	message := fmt.Sprintf("event: %s\ndata: %s\n\n", event, text)
	if id > 0 {
		message = fmt.Sprintf("id: %d\n%s", id, message)
	}
	return s.write(message)
}

func (s *stream) ping() error { return s.write(": still here\n\n") }

func (s *stream) write(message string) error {
	s.control.SetWriteDeadline(time.Now().Add(slowest))
	if _, err := s.w.Write([]byte(message)); err != nil {
		return err
	}
	return s.control.Flush()
}
