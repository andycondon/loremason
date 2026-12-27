package check

// Helpers for writing messages in plain words.

// typeNames are JSON's type names in plain words.
var typeNames = map[string]string{
	"array": "a list", "object": "a map", "string": "text", "integer": "a whole number",
	"number": "a number", "boolean": "true or false", "null": "empty",
}
