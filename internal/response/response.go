package response

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/manuelam2003/httpfromtcp/internal/headers"
)

type StatusCode int

const (
	StatusOK                  StatusCode = 200
	StatusBadRequest          StatusCode = 400
	StatusInternalServerError StatusCode = 500
)

type writerState int

const (
	stateUninitialized writerState = iota
	stateStatusLineWritten
	stateHeadersWritten
	stateBodyWritten
)

type Writer struct {
	writer     io.Writer
	state      writerState
	Headers    headers.Headers
	bodyBuffer bytes.Buffer
	StatusCode StatusCode
}

func NewWriter(w io.Writer, defaultHeaders headers.Headers) *Writer {
	h := headers.NewHeaders()
	for k, v := range defaultHeaders {
		h[k] = v
	}

	return &Writer{
		writer:  w,
		state:   stateUninitialized,
		Headers: h,
	}
}

func (w *Writer) WriteStatusLine(statusCode StatusCode) error {
	if w.state != stateUninitialized {
		return errors.New("WriteStatusLine called out of order: must be first")
	}
	reasonPhrase := ""
	switch statusCode {
	case StatusOK:
		reasonPhrase = "OK"
	case StatusBadRequest:
		reasonPhrase = "Bad Request"
	case StatusInternalServerError:
		reasonPhrase = "Internal Server Error"
	}

	w.StatusCode = statusCode
	statusLine := fmt.Sprintf("HTTP/1.1 %d %s\r\n", statusCode, reasonPhrase)
	if _, err := w.writer.Write([]byte(statusLine)); err != nil {
		return err
	}

	w.state = stateStatusLineWritten
	return nil
}

func GetDefaultHeaders(contentLen int) headers.Headers {
	h := headers.NewHeaders()

	h["Connection"] = "close"
	h["Content-Type"] = "text/html"

	return h
}

func (w *Writer) WriteHeaders(customHeaders headers.Headers) error {
	if w.state != stateStatusLineWritten {
		return errors.New("WriteHeaders called out of order")
	}

	for key, value := range customHeaders {
		w.Headers.Set(key, value)
	}

	if _, ok := w.Headers.Get("Transfer-Encoding"); ok {
		w.Headers.Set("Content-Length", "")
		delete(w.Headers, "content-length")
	} else {
		w.Headers.Set("Content-Length", fmt.Sprintf("%d", w.bodyBuffer.Len()))
	}

	keys := make([]string, 0, len(w.Headers))
	for k := range w.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, key := range keys {
		headerLine := fmt.Sprintf("%s: %s\r\n", strings.Title(key), w.Headers[key])
		if _, err := w.writer.Write([]byte(headerLine)); err != nil {
			return err
		}
	}

	if _, err := w.writer.Write([]byte("\r\n")); err != nil {
		return err
	}
	w.state = stateHeadersWritten
	return nil
}

func (w *Writer) WriteBody() (int, error) {
	if w.state != stateHeadersWritten {
		return 0, errors.New("WriteBody called out of order: must follow WriteHeaders")
	}

	n, err := w.bodyBuffer.WriteTo(w.writer)
	w.state = stateBodyWritten
	return int(n), err
}

func (w *Writer) Write(p []byte) (int, error) {
	return w.bodyBuffer.Write(p)
}

func GetStatusLineReason(statusCode StatusCode) string {
	switch statusCode {
	case StatusOK:
		return "OK"
	case StatusBadRequest:
		return "Bad Request"
	case StatusInternalServerError:
		return "Internal Server Error"
	default:
		return ""
	}
}

func (w *Writer) WriteChunkedBody(p []byte) (int, error) {
	if w.state != stateHeadersWritten {
		return 0, errors.New("WriteChunkedBody called out of order: must follow WriteHeaders")
	}

	n := len(p)
	if n == 0 {
		return 0, nil
	}

	sizeLine := fmt.Sprintf("%x\r\n", n)
	if _, err := w.writer.Write([]byte(sizeLine)); err != nil {
		return 0, err
	}

	if _, err := w.writer.Write(p); err != nil {
		return 0, err
	}

	if _, err := w.writer.Write([]byte("\r\n")); err != nil {
		return 0, err
	}

	return n, nil
}

func (w *Writer) WriteChunkedBodyDone() (int, error) {
	if w.state != stateHeadersWritten {
		return 0, errors.New("WriteChunkedBodyDone called out of order or too early")
	}

	terminator := []byte("0\r\n\r\n")
	n, err := w.writer.Write(terminator)

	if err == nil {
		w.state = stateBodyWritten
	}

	return n, err
}
