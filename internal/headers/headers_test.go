package headers

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHeadersParse(t *testing.T) {

	// Test: Valid single header (with mixed case key)
	t.Run("Valid single header (Mixed Case)", func(t *testing.T) {
		headers := NewHeaders()
		data := []byte("HoSt: localhost:42069\r\n\r\n")

		n, done, err := headers.Parse(data)

		require.NoError(t, err)
		require.NotNil(t, headers)
		assert.Equal(t, "localhost:42069", headers["host"])
		assert.Equal(t, 23, n)
		assert.False(t, done)

		data = data[n:]
		n, done, err = headers.Parse(data)

		require.NoError(t, err)
		assert.Equal(t, 2, n)
		assert.True(t, done)
	})

	// Test: Valid single header with extra whitespace (Mixed Case)
	t.Run("Valid single header with extra whitespace (Mixed Case)", func(t *testing.T) {
		headers := NewHeaders()
		data := []byte("   Content-Type  :   application/json  \r\n\r\n")

		n, done, err := headers.Parse(data)

		require.NoError(t, err)
		assert.Equal(t, "application/json", headers["content-type"])
		assert.Equal(t, 41, n) // Fixed byte count from previous step
		assert.False(t, done)
	})

	// Test: Valid 2 headers with existing headers (Mixed Case)
	t.Run("Valid 2 headers with existing headers (Mixed Case)", func(t *testing.T) {
		headers := NewHeaders()
		headers["accept"] = "*/*"

		data := []byte("HoSt: localhost\r\nUser-Agent: my-client\r\n\r\n")

		n1, done1, err1 := headers.Parse(data)
		require.NoError(t, err1)
		assert.Equal(t, "localhost", headers["host"])
		assert.Equal(t, 17, n1)
		assert.False(t, done1)

		data = data[n1:]
		n2, done2, err2 := headers.Parse(data)
		require.NoError(t, err2)
		assert.Equal(t, "my-client", headers["user-agent"])
		assert.Equal(t, 23, n2)
		assert.False(t, done2)

		assert.Equal(t, 3, len(headers))
		assert.Equal(t, "*/*", headers["accept"])
	})

	// Test: Valid done (data starts with CRLF)
	t.Run("Valid done", func(t *testing.T) {
		headers := NewHeaders()
		data := []byte("\r\nHost: localhost:42069\r\n")

		n, done, err := headers.Parse(data)

		require.NoError(t, err)
		assert.Equal(t, 2, n)
		assert.True(t, done)
		assert.Equal(t, 0, len(headers))
	})

	// Test: Not enough data (no CRLF found)
	t.Run("Not enough data", func(t *testing.T) {
		headers := NewHeaders()
		data := []byte("Host: localhost:42069")

		n, done, err := headers.Parse(data)

		require.NoError(t, err)
		assert.Equal(t, 0, n)
		assert.False(t, done)
		assert.Equal(t, 0, len(headers))
	})

	// Test: Invalid spacing header (no colon or invalid format)
	t.Run("Invalid spacing header (Format Error)", func(t *testing.T) {
		headers := NewHeaders()
		data := []byte("Invalid Header Line\r\n\r\n")
		n, done, err := headers.Parse(data)

		require.ErrorIs(t, err, ErrInvalidHeaderFormat)
		assert.Equal(t, 21, n)
		assert.False(t, done)
		assert.Equal(t, 0, len(headers))
	})

	// Test: Invalid character in header key (new requirement)
	t.Run("Invalid character in header key", func(t *testing.T) {
		headers := NewHeaders()
		data := []byte("H©st: localhost:42069\r\n\r\n")

		n, done, err := headers.Parse(data)

		require.ErrorIs(t, err, ErrInvalidHeaderKey)
		assert.Equal(t, 24, n)
		assert.False(t, done)
		assert.Equal(t, 0, len(headers))
	})

	// --- Test for Duplicate Keys ---
	t.Run("Duplicate header keys", func(t *testing.T) {
		headers := NewHeaders()

		headers["accept"] = "application/json"

		data := []byte("Accept: text/html\r\nAccept: application/xml\r\n\r\n")

		n1, done1, err1 := headers.Parse(data)
		require.NoError(t, err1)

		expected1 := "application/json,text/html"
		assert.Equal(t, expected1, headers["accept"])
		assert.Equal(t, 20, n1)
		assert.False(t, done1)

		data = data[n1:]
		n2, done2, err2 := headers.Parse(data)
		require.NoError(t, err2)

		expected2 := "application/json,text/html,application/xml"
		assert.Equal(t, expected2, headers["accept"])
		assert.Equal(t, 27, n2)
		assert.False(t, done2)

		assert.Equal(t, 1, len(headers))
	})
}
