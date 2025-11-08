package request

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// chunkReader struct definition
type chunkReader struct {
	data            string
	numBytesPerRead int
	pos             int
}

// Read reads up to len(p) or numBytesPerRead bytes from the string per call
// its useful for simulating reading a variable number of bytes per chunk from a network connection
func (cr *chunkReader) Read(p []byte) (n int, err error) {
	if cr.pos >= len(cr.data) {
		return 0, io.EOF
	}

	// Determine how many bytes to read in this chunk (limited by numBytesPerRead, p's size, and remaining data)
	limit := cr.numBytesPerRead
	if len(p) < limit {
		limit = len(p)
	}

	endIndex := cr.pos + limit
	if endIndex > len(cr.data) {
		endIndex = len(cr.data)
	}

	n = copy(p, cr.data[cr.pos:endIndex])
	cr.pos += n

	return n, nil
}

func TestRequestLineParse(t *testing.T) {
	goodGetRequest := "GET / HTTP/1.1\r\nHost: localhost:42069\r\nUser-Agent: curl/7.81.0\r\nAccept: */*\r\n\r\n"
	goodGetPathRequest := "GET /coffee HTTP/1.1\r\nHost: localhost:42069\r\nUser-Agent: curl/7.81.0\r\nAccept: */*\r\n\r\n"
	goodPostRequest := "POST /submit/form HTTP/1.1\r\nHost: localhost\r\nContent-Length: 10\r\n\r\nSome Body"

	// Test: Good GET Request line (Chunk Size: 3)
	t.Run("Good GET - Chunk 3", func(t *testing.T) {
		reader := &chunkReader{
			data:            goodGetRequest,
			numBytesPerRead: 3,
		}
		r, err := RequestFromReader(reader)
		require.NoError(t, err)
		require.NotNil(t, r)
		assert.Equal(t, "GET", r.RequestLine.Method)
		assert.Equal(t, "/", r.RequestLine.RequestTarget)
		assert.Equal(t, "1.1", r.RequestLine.HttpVersion)
	})

	// Test: Good GET Request line with path (Chunk Size: 1)
	t.Run("Good GET Path - Chunk 1", func(t *testing.T) {
		reader := &chunkReader{
			data:            goodGetPathRequest,
			numBytesPerRead: 1, // Minimum chunk size
		}
		r, err := RequestFromReader(reader)
		require.NoError(t, err)
		require.NotNil(t, r)
		assert.Equal(t, "GET", r.RequestLine.Method)
		assert.Equal(t, "/coffee", r.RequestLine.RequestTarget)
		assert.Equal(t, "1.1", r.RequestLine.HttpVersion)
	})

	// Test: Good POST Request with path (Chunk Size: large, simulating one big read)
	t.Run("Good POST Path - Chunk Large", func(t *testing.T) {
		reader := &chunkReader{
			data:            goodPostRequest,
			numBytesPerRead: len(goodPostRequest), // Maximum chunk size (or larger)
		}
		r, err := RequestFromReader(reader)
		require.NoError(t, err)
		require.NotNil(t, r)
		assert.Equal(t, "POST", r.RequestLine.Method)
		assert.Equal(t, "/submit/form", r.RequestLine.RequestTarget)
		assert.Equal(t, "1.1", r.RequestLine.HttpVersion)
	})

	// Test: Invalid number of parts in request line (Chunk Size: 5)
	t.Run("Invalid Parts", func(t *testing.T) {
		reader := &chunkReader{
			data:            "/coffee HTTP/1.1\r\nHost: localhost:42069\r\n\r\n",
			numBytesPerRead: 5,
		}
		_, err := RequestFromReader(reader)
		require.ErrorIs(t, err, ErrInvalidRequestLineFormat)
	})

	// Test: Invalid method (lowercase 'get') (Chunk Size: 2)
	t.Run("Invalid Method", func(t *testing.T) {
		reader := &chunkReader{
			data:            "get / HTTP/1.1\r\nHost: localhost\r\n\r\n",
			numBytesPerRead: 2,
		}
		_, err := RequestFromReader(reader)
		require.ErrorIs(t, err, ErrInvalidMethod)
	})

	// Test: Invalid version (HTTP/1.0) (Chunk Size: 8)
	t.Run("Invalid Version", func(t *testing.T) {
		reader := &chunkReader{
			data:            "GET / HTTP/1.0\r\nHost: localhost\r\n\r\n",
			numBytesPerRead: 8,
		}
		_, err := RequestFromReader(reader)
		require.ErrorIs(t, err, ErrInvalidHttpVersion)
	})
}

func TestRequestHeaderParsing(t *testing.T) {

	// The base request string for convenience
	fullRequest := "GET / HTTP/1.1\r\nHost: localhost:42069\r\nUser-Agent: curl/7.81.0\r\nAccept: */*\r\n\r\n"

	// Test: Standard Headers
	t.Run("Standard Headers", func(t *testing.T) {
		reader := &chunkReader{
			data:            fullRequest,
			numBytesPerRead: 3,
		}
		r, err := RequestFromReader(reader)
		require.NoError(t, err)
		require.NotNil(t, r)

		assert.Equal(t, "GET", r.RequestLine.Method)

		assert.Equal(t, "localhost:42069", r.Headers["host"])
		assert.Equal(t, "curl/7.81.0", r.Headers["user-agent"])
		assert.Equal(t, "*/*", r.Headers["accept"])
		assert.Equal(t, 3, len(r.Headers))
	})

	// Test: Empty Headers (CRLF immediately after Request-Line)
	t.Run("Empty Headers", func(t *testing.T) {
		reader := &chunkReader{
			data:            "GET / HTTP/1.1\r\n\r\n",
			numBytesPerRead: 1,
		}
		r, err := RequestFromReader(reader)
		require.NoError(t, err)
		require.NotNil(t, r)
		assert.Equal(t, 0, len(r.Headers))
	})

	// Test: Malformed Header (Missing colon)
	t.Run("Malformed Header", func(t *testing.T) {
		reader := &chunkReader{
			data:            "GET / HTTP/1.1\r\nHost localhost:42069\r\n\r\n", // Missing colon
			numBytesPerRead: 3,
		}
		_, err := RequestFromReader(reader)
		require.Error(t, err)
	})

	// Test: Duplicate Headers
	t.Run("Duplicate Headers", func(t *testing.T) {
		data := "GET / HTTP/1.1\r\nAccept: text/html\r\nAccept: application/xml\r\n\r\n"
		reader := &chunkReader{
			data:            data,
			numBytesPerRead: len(data) - 5,
		}
		r, err := RequestFromReader(reader)
		require.NoError(t, err)

		expected := "text/html,application/xml"
		assert.Equal(t, expected, r.Headers["accept"])
		assert.Equal(t, 1, len(r.Headers))
	})

	// Test: Case Insensitive Headers
	t.Run("Case Insensitive Headers", func(t *testing.T) {
		data := "GET / HTTP/1.1\r\ncoNtent-TyPe: application/json\r\n\r\n"
		reader := &chunkReader{
			data:            data,
			numBytesPerRead: 5,
		}
		r, err := RequestFromReader(reader)
		require.NoError(t, err)

		assert.Equal(t, "application/json", r.Headers["content-type"])
		assert.Equal(t, 1, len(r.Headers))
	})

	// Test: Missing End of Headers (EOF before \r\n\r\n)
	t.Run("Missing End of Headers", func(t *testing.T) {
		reader := &chunkReader{
			data:            "GET / HTTP/1.1\r\nHost: localhost\r\n",
			numBytesPerRead: 100,
		}
		_, err := RequestFromReader(reader)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "incomplete request")
	})
}

func TestRequestBodyParsing(t *testing.T) {

	// Test: Standard Body (valid)
	t.Run("Standard Body", func(t *testing.T) {
		reader := &chunkReader{
			data: "POST /submit HTTP/1.1\r\n" +
				"Host: localhost:42069\r\n" +
				"Content-Length: 13\r\n" +
				"\r\n" +
				"hello world!\n",
			numBytesPerRead: 3,
		}
		r, err := RequestFromReader(reader)
		require.NoError(t, err)
		require.NotNil(t, r)
		assert.Equal(t, "hello world!\n", string(r.Body))
		assert.Equal(t, requestStateDone, r.state)
	})

	// Test: Empty Body, 0 reported content length (valid)
	t.Run("Empty Body, 0 reported content length", func(t *testing.T) {
		reader := &chunkReader{
			data: "POST /submit HTTP/1.1\r\n" +
				"Host: localhost:42069\r\n" +
				"Content-Length: 0\r\n" +
				"\r\n",
			numBytesPerRead: 8,
		}
		r, err := RequestFromReader(reader)
		require.NoError(t, err)
		require.NotNil(t, r)
		assert.Equal(t, 0, len(r.Body))
		assert.Equal(t, requestStateDone, r.state)
	})

	// Test: Empty Body, no reported content length (valid)
	t.Run("Empty Body, no reported content length", func(t *testing.T) {
		reader := &chunkReader{
			data: "GET / HTTP/1.1\r\n" +
				"Host: localhost:42069\r\n" +
				"\r\n",
			numBytesPerRead: 5,
		}
		r, err := RequestFromReader(reader)
		require.NoError(t, err)
		require.NotNil(t, r)
		assert.Equal(t, 0, len(r.Body))
		assert.Equal(t, requestStateDone, r.state)
	})

	// Test: Body shorter than reported content length (should error)
	t.Run("Body shorter than reported content length", func(t *testing.T) {
		reader := &chunkReader{
			data: "POST /submit HTTP/1.1\r\n" +
				"Host: localhost:42069\r\n" +
				"Content-Length: 20\r\n" +
				"\r\n" +
				"partial content",
			numBytesPerRead: 3,
		}
		_, err := RequestFromReader(reader)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "body shorter than reported Content-Length")
	})

	// Test: No Content-Length but Body Exists (valid under assumption)
	t.Run("No Content-Length but Body Exists", func(t *testing.T) {
		reader := &chunkReader{
			data: "POST /submit HTTP/1.1\r\n" +
				"Host: localhost:42069\r\n" +
				"\r\n" +
				"ignored content",
			numBytesPerRead: 3,
		}
		r, err := RequestFromReader(reader)
		require.NoError(t, err)
		assert.Equal(t, 0, len(r.Body))
		assert.Equal(t, requestStateDone, r.state)
	})
}
