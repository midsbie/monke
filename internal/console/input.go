package console

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// PromptYesNo reads a single line from r and returns true only for explicit yes.
// Accepts: "y", "Y", "yes", "YES", "Yes". Anything else => false.
// It writes the prompt to w and does not loop; empty input => false.
func PromptYesNo(r io.Reader, w io.Writer, prompt string) (bool, error) {
	br := PrepareForInput(r)

	if _, err := fmt.Fprint(w, prompt); err != nil {
		return false, err
	}

	line, err := br.ReadString('\n')
	if err != nil {
		switch err {
		// If the user hit EOF (^D) after seeing the prompt, treat as denial.
		case io.EOF:
			if len(line) == 0 {
				return false, nil
			}

		default:
			return false, err
		}
	}

	ans := strings.TrimSpace(line)
	switch strings.ToLower(ans) {
	case "y", "yes":
		return true, nil
	default:
		return false, nil
	}
}

// PrepareForInput ensures r is a bufio.Reader and drains any buffered input.
func PrepareForInput(r io.Reader) *bufio.Reader {
	br := bufio.NewReader(r)

	// Drain any buffered input first
	for br.Buffered() > 0 {
		br.ReadByte()
	}

	return br
}
