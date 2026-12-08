package ets2

import (
	"bufio"
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// Definition is one indexed ETS2 input configuration directive. Expression
// retains the game's syntax, including backticks and logical operators.
type Definition struct {
	Index      int    `json:"index"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Expression string `json:"expression"`
}

// ParseControls extracts indexed definitions from a text controls.sii file.
func ParseControls(content []byte) ([]Definition, error) {
	scanner := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(content, []byte{0xef, 0xbb, 0xbf})))
	header := false
	count := -1
	records := make(map[int]Definition)
	for line := 1; scanner.Scan(); line++ {
		text := strings.TrimSpace(scanner.Text())
		if !header {
			if text == "" {
				continue
			}
			if text != "SiiNunit" {
				return nil, fmt.Errorf("line %d: expected a text SiiNunit header", line)
			}
			header = true
			continue
		}

		field, value, ok := strings.Cut(text, ":")
		if !ok {
			continue
		}
		field, value = strings.TrimSpace(field), strings.TrimSpace(value)
		if field == "config_lines" {
			declared, err := strconv.Atoi(value)
			if err != nil || declared < 0 || count >= 0 {
				return nil, fmt.Errorf("line %d: invalid or repeated config_lines count", line)
			}
			count = declared
			continue
		}
		rawIndex, ok := strings.CutPrefix(field, "config_lines[")
		if !ok {
			continue
		}
		rawIndex, ok = strings.CutSuffix(rawIndex, "]")
		index, err := strconv.Atoi(rawIndex)
		if !ok || err != nil || index < 0 {
			return nil, fmt.Errorf("line %d: invalid config_lines index", line)
		}
		if _, exists := records[index]; exists {
			return nil, fmt.Errorf("line %d: repeated config_lines index %d", line, index)
		}
		definition, err := strconv.Unquote(value)
		if err != nil {
			return nil, fmt.Errorf("line %d: invalid quoted configuration definition: %w", line, err)
		}
		kind, remaining := splitWord(definition)
		name, expression := splitWord(remaining)
		records[index] = Definition{Index: index, Kind: kind, Name: name, Expression: expression}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if !header || count < 0 || count != len(records) {
		return nil, fmt.Errorf("incomplete controls.sii: declared %d definitions, found %d", count, len(records))
	}

	result := make([]Definition, count)
	for index := range result {
		if record, ok := records[index]; ok {
			result[index] = record
		} else {
			return nil, fmt.Errorf("missing config_lines index %d", index)
		}
	}
	return result, nil
}

func splitWord(text string) (word, rest string) {
	text = strings.TrimSpace(text)
	if index := strings.IndexAny(text, " \t"); index >= 0 {
		return text[:index], strings.TrimSpace(text[index:])
	}
	return text, ""
}
