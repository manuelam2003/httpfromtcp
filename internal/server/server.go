package server

import (
	"io"
	"log"
	"net"
	"strconv"
	"sync/atomic"

	"github.com/manuelam2003/httpfromtcp/internal/request"
	"github.com/manuelam2003/httpfromtcp/internal/response"
)

type HandlerError struct {
	StatusCode response.StatusCode
	Message    string
}

func (e *HandlerError) Error() string {
	return e.Message
}

type Handler func(req *request.Request, w *response.Writer)

type Server struct {
	listener net.Listener
	isClosed atomic.Bool
	handler  Handler
}

func Serve(port int, handler Handler) (*Server, error) {
	addr := net.JoinHostPort("", strconv.Itoa(port))

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}

	s := &Server{
		listener: listener,
		handler:  handler,
	}
	go s.listen()
	return s, nil
}

func (s *Server) Close() error {
	s.isClosed.Store(true)
	return s.listener.Close()
}

func (s *Server) listen() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			if s.isClosed.Load() {
				return
			}
			log.Printf("Error accepting connection: %v", err)
			continue
		}
		go s.handle(conn)
	}
}

func WriteHandlerError(w io.Writer, handlerErr *HandlerError) error {
	body := handlerErr.Message

	defaultHeaders := response.GetDefaultHeaders(0)

	tempWriter := response.NewWriter(w, defaultHeaders)

	tempWriter.Write([]byte(body))

	tempWriter.Headers.Set("Content-Type", "text/html")

	if err := tempWriter.WriteStatusLine(handlerErr.StatusCode); err != nil {
		log.Printf("Error writing status line during error: %v", err)
		return err
	}

	if err := tempWriter.WriteHeaders(tempWriter.Headers); err != nil {
		log.Printf("Error writing headers during error: %v", err)
		return err
	}

	if _, err := tempWriter.WriteBody(); err != nil {
		log.Printf("Error writing body during error: %v", err)
		return err
	}

	return nil
}

func (s *Server) handle(conn net.Conn) {
	defer conn.Close()

	req, parseErr := request.RequestFromReader(conn)
	if parseErr != nil {
		log.Printf("Request parse error: %v", parseErr)
		WriteHandlerError(conn, &HandlerError{
			StatusCode: response.StatusBadRequest,
			Message:    "<html><head><title>400 Bad Request</title></head><body><h1>Bad Request</h1><p>Your request honestly kinda sucked.</p></body></html>",
		})
		return
	}

	defaultHeaders := response.GetDefaultHeaders(0)
	writer := response.NewWriter(conn, defaultHeaders)
	writer.StatusCode = response.StatusOK

	s.handler(req, writer)

	if _, ok := writer.Headers.Get("Transfer-Encoding"); ok {
		return
	}

	if err := writer.WriteStatusLine(writer.StatusCode); err != nil {
		log.Printf("Error writing status line: %v", err)
		return
	}

	if err := writer.WriteHeaders(writer.Headers); err != nil {
		log.Printf("Error writing headers: %v", err)
		return
	}

	if _, err := writer.WriteBody(); err != nil {
		log.Printf("Error writing body: %v", err)
	}
}
