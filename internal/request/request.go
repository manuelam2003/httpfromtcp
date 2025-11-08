package request

import (
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/manuelam2003/httpfromtcp/internal/headers"
)

type parserState int

const (
	stateInitialized parserState = iota
	requestStateParsingHeaders
	requestStateParsingBody
	requestStateDone
)

type RequestLine struct {
	HttpVersion   string
	RequestTarget string
	Method        string
}

type Request struct {
	RequestLine RequestLine
	Headers     headers.Headers
	Body        []byte
	state       parserState
	rawBuffer   []byte
}

var methodRegexp = regexp.MustCompile("^[A-Z]+$")

var ErrInvalidHttpVersion = errors.New("unsupported HTTP version: only HTTP/1.1 is supported")
var ErrInvalidRequestLineFormat = errors.New("request line must contain exactly 3 parts: Method, Request-Target, HTTP-Version")
var ErrInvalidMethod = errors.New("invalid method format: must contain only capital alphabetic characters")

func NewRequest() *Request {
	return &Request{
		Headers:   headers.NewHeaders(),
		state:     stateInitialized,
		rawBuffer: make([]byte, 0, 8),
	}
}

func (r *Request) parseSingle(data []byte) (n int, err error) {
	switch r.state {
	case stateInitialized:
		reqLine, consumed, err := parseRequestLine(data)
		if err != nil {
			return consumed, err
		}
		if consumed > 0 {
			r.RequestLine = reqLine
			r.state = requestStateParsingHeaders
			return consumed, nil
		}
		return 0, nil
	case requestStateParsingHeaders:
		consumed, done, err := r.Headers.Parse(data)
		if err != nil {
			return consumed, err
		}
		if done {
			r.state = requestStateParsingBody
			return consumed, nil
		}

		if consumed > 0 {
			return consumed, nil
		}
		return 0, nil
	case requestStateParsingBody:
		clValue, ok := r.Headers.Get("Content-Length")
		if !ok {
			r.state = requestStateDone
			return 0, nil
		}

		contentLength, err := strconv.Atoi(clValue)
		if err != nil {
			return 0, errors.New("invalid Content-Length header value")
		}
		needed := contentLength - len(r.Body)
		if needed <= 0 {
			r.state = requestStateDone
			return 0, nil
		}
		available := len(data)
		toConsume := available
		if toConsume > needed {
			toConsume = needed
		}
		r.Body = append(r.Body, data[:toConsume]...)

		if len(r.Body) > contentLength {
			return toConsume, errors.New("body length exceeds Content-Length")
		}
		if len(r.Body) == contentLength {
			r.state = requestStateDone
		}
		return toConsume, nil
	case requestStateDone:
		return 0, nil
	default:
		return 0, errors.New("parser in unknown state")
	}
}

func parseRequestLine(data []byte) (RequestLine, int, error) {
	dataStr := string(data)

	requestLineEnd := strings.Index(dataStr, "\r\n")
	if requestLineEnd == -1 {
		return RequestLine{}, 0, nil
	}
	consumedBytes := requestLineEnd + 2
	requestLineStr := dataStr[:requestLineEnd]

	parts := strings.Split(requestLineStr, " ")

	if len(parts) != 3 {
		return RequestLine{}, consumedBytes, ErrInvalidRequestLineFormat
	}

	method := parts[0]
	requestTarget := parts[1]
	httpVersionRaw := parts[2]

	if !methodRegexp.MatchString(method) {
		return RequestLine{}, consumedBytes, ErrInvalidMethod
	}

	if httpVersionRaw != "HTTP/1.1" {
		return RequestLine{}, consumedBytes, ErrInvalidHttpVersion
	}

	httpVersion := strings.TrimPrefix(httpVersionRaw, "HTTP/")
	return RequestLine{
		Method:        method,
		RequestTarget: requestTarget,
		HttpVersion:   httpVersion,
	}, consumedBytes, nil
}

func (r *Request) parse(data []byte) (int, error) {
	totalBytesParsed := 0

	for r.state != requestStateDone {
		n, err := r.parseSingle(data[totalBytesParsed:])
		if err != nil {
			return totalBytesParsed + n, err
		}
		if n == 0 {
			break
		}
		totalBytesParsed += n
	}
	return totalBytesParsed, nil
}

func RequestFromReader(reader io.Reader) (*Request, error) {
	r := NewRequest()

	readBuf := make([]byte, 8)

	for r.state != requestStateDone {
		n, err := reader.Read(readBuf)
		if err != nil {
			if err == io.EOF {
				if r.state != requestStateDone {
					if r.state == requestStateParsingBody {
						clValue, ok := r.Headers.Get("Content-Length")
						if ok {
							contentLength, _ := strconv.Atoi(clValue)
							if len(r.Body) < contentLength {
								return nil, errors.New("body shorter than reported Content-Length: EOF reached")
							}
						}
					}
				}
				break
			}
			return nil, err
		}
		r.rawBuffer = append(r.rawBuffer, readBuf[:n]...)

		consumed, parseErrr := r.parse(r.rawBuffer)
		if parseErrr != nil {
			return nil, parseErrr
		}
		if consumed > 0 {
			r.rawBuffer = r.rawBuffer[consumed:]
		}
	}
	return r, nil
}
