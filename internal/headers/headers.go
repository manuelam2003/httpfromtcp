package headers

import (
	"errors"
	"strings"
	"unicode"
)

type Headers map[string]string

var ErrInvalidHeaderFormat = errors.New("invalid header format: expected 'Key: Value'")
var ErrInvalidHeaderKey = errors.New("invalid character found in header key")

func NewHeaders() Headers {
	return make(Headers)
}

func isTokenChar(r rune) bool {
	return r > 32 && r < 127 && r != '(' && r != ')' && r != '<' && r != '>' && r != '@' &&
		r != ',' && r != ';' && r != ':' && r != '\\' && r != '"' && r != '/' && r != '[' &&
		r != ']' && r != '?' && r != '=' && r != '{' && r != '}' && r != ' ' && r != '\t'
}

func (h Headers) Parse(data []byte) (n int, done bool, err error) {
	dataStr := string(data)

	crlfIndex := strings.Index(dataStr, "\r\n")

	if crlfIndex == -1 {
		return 0, false, nil
	}

	consumed := crlfIndex + 2

	if crlfIndex == 0 {
		return 2, true, nil
	}

	headerLine := dataStr[:crlfIndex]

	parts := strings.SplitN(headerLine, ":", 2)

	if len(parts) != 2 {
		return consumed, false, ErrInvalidHeaderFormat
	}

	key := parts[0]
	value := parts[1]

	trimmedKey := strings.TrimSpace(key)
	trimmedValue := strings.TrimSpace(value)

	for _, r := range trimmedKey {
		if unicode.IsSpace(r) || !isTokenChar(r) {
			return consumed, false, ErrInvalidHeaderKey
		}
	}
	finalKey := strings.ToLower(trimmedKey)

	if existingValue, ok := h[finalKey]; ok {
		h[finalKey] = existingValue + "," + trimmedValue
	} else {
		h[finalKey] = trimmedValue
	}

	return consumed, false, nil
}

func (h Headers) Get(key string) (string, bool) {
	value, ok := h[strings.ToLower(key)]
	return value, ok
}

func (h Headers) Set(key, value string) {
	h[strings.ToLower(key)] = value
}
