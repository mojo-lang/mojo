package core

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFormatJson(t *testing.T) {
	const input = `{"key": "test123", "value": {"foo": 1, "bar": "baz"}}`

	output, err := FormatJson([]byte(input))
	assert.NoError(t, err)

	// Formatting preserves the values and indents each level by four spaces.
	// Both the outer and inner objects may be emitted in either key order.
	formatted := string(output)
	assert.JSONEq(t, input, formatted)
	assert.Contains(t, formatted, "\n    \"key\": \"test123\"")
	assert.Contains(t, formatted, "\n    \"value\": {\n")
	assert.Contains(t, formatted, "\n        \"foo\": 1")
	assert.Contains(t, formatted, "\n        \"bar\": \"baz\"")
}
