package tui

import (
	"fmt"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/lipgloss"
)

type markdownRenderer struct {
	renderer *glamour.TermRenderer
}

// colorToHex converts a lipgloss.Color to a hex string for Chroma.
// Chroma requires hex colors, but our theme uses xterm-256 codes.
func colorToHex(c lipgloss.Color) string {
	r, g, b, _ := c.RGBA()
	// RGBA returns uint32 values in range [0, 0xffff], convert to [0, 0xff]
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// buildMarkdownStyleConfig creates a StyleConfig with the given base color.
// All derivative styles (headings, emphasis, etc.) use the base color or
// theme-appropriate accents.
func buildMarkdownStyleConfig(baseColor lipgloss.Color) ansi.StyleConfig {
	return ansi.StyleConfig{
		Document: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Color: stringPtr(string(baseColor)),
			},
		},
		Heading: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Bold:  boolPtr(true),
				Color: stringPtr(string(baseColor)),
			},
		},
		H1: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Bold:   boolPtr(true),
				Color:  stringPtr(string(baseColor)),
				Prefix: "",
				Suffix: "",
			},
		},
		H2: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Bold:   boolPtr(true),
				Color:  stringPtr(string(baseColor)),
				Prefix: "",
				Suffix: "",
			},
		},
		H3: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Bold:   boolPtr(true),
				Color:  stringPtr(string(baseColor)),
				Prefix: "",
				Suffix: "",
			},
		},
		H4: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Bold:   boolPtr(true),
				Color:  stringPtr(string(baseColor)),
				Prefix: "",
				Suffix: "",
			},
		},
		H5: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Bold:   boolPtr(true),
				Color:  stringPtr(string(baseColor)),
				Prefix: "",
				Suffix: "",
			},
		},
		H6: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Bold:   boolPtr(true),
				Color:  stringPtr(string(baseColor)),
				Prefix: "",
				Suffix: "",
			},
		},
		Code: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Color:  stringPtr(string(cCodeFg)),
				Prefix: "`",
				Suffix: "`",
			},
		},
		CodeBlock: ansi.StyleCodeBlock{
			StyleBlock: ansi.StyleBlock{
				StylePrimitive: ansi.StylePrimitive{
					Color: stringPtr(string(cCodeFg)),
				},
				Margin: uintPtr(0),
			},
			Chroma: &ansi.Chroma{
				Text: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeFg)),
				},
				Error: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeError)),
				},
				Comment: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeComment)),
				},
				CommentPreproc: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeComment)),
				},
				Keyword: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeKeyword)),
				},
				KeywordReserved: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeKeyword)),
				},
				KeywordType: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeType)),
				},
				Name: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeFg)),
				},
				NameBuiltin: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeNameBuiltin)),
				},
				NameFunction: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeFunction)),
				},
				NameClass: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeType)),
				},
				NameConstant: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeConstant)),
				},
				NameException: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeError)),
				},
				NameOther: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeNameVariable)),
				},
				Literal: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeFg)),
				},
				LiteralString: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeString)),
				},
				LiteralStringEscape: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeConstant)),
				},
				LiteralNumber: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeNumber)),
				},
				Operator: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodeOperator)),
				},
				Punctuation: ansi.StylePrimitive{
					Color: stringPtr(colorToHex(cCodePunctuation)),
				},
			},
		},
		Emph: ansi.StylePrimitive{
			Italic: boolPtr(true),
		},
		Strong: ansi.StylePrimitive{
			Bold: boolPtr(true),
		},
		Strikethrough: ansi.StylePrimitive{
			CrossedOut: boolPtr(true),
		},
		Link: ansi.StylePrimitive{
			Color:     stringPtr(string(cAccent)),
			Underline: boolPtr(true),
		},
		LinkText: ansi.StylePrimitive{
			Color: stringPtr(string(cAccent)),
		},
		List: ansi.StyleList{
			StyleBlock: ansi.StyleBlock{
				StylePrimitive: ansi.StylePrimitive{
					Color: stringPtr(string(baseColor)),
				},
			},
			LevelIndent: 3,
		},
		Enumeration: ansi.StylePrimitive{
			Color:       stringPtr(string(baseColor)),
			BlockPrefix: ". ",
		},
		Item: ansi.StylePrimitive{
			Color:       stringPtr(string(baseColor)),
			BlockPrefix: "- ",
		},
		Paragraph: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Color: stringPtr(string(baseColor)),
			},
		},
	}
}

func newMarkdownRenderer() (*markdownRenderer, error) {
	styleConfig := buildMarkdownStyleConfig(cAgent)

	r, err := glamour.NewTermRenderer(
		glamour.WithStyles(styleConfig),
		glamour.WithWordWrap(0), // Disable word wrap, let terminal handle it
	)
	if err != nil {
		return nil, err
	}

	return &markdownRenderer{renderer: r}, nil
}

func newUserMarkdownRenderer() (*markdownRenderer, error) {
	styleConfig := buildMarkdownStyleConfig(cUser)

	r, err := glamour.NewTermRenderer(
		glamour.WithStyles(styleConfig),
		glamour.WithWordWrap(0), // Disable word wrap, let terminal handle it
	)
	if err != nil {
		return nil, err
	}

	return &markdownRenderer{renderer: r}, nil
}

func (m *markdownRenderer) Render(markdown string) (string, error) {
	rendered, err := m.renderer.Render(markdown)
	if err != nil {
		return "", err
	}

	// Return the rendered markdown directly - Glamour already applied all formatting
	// Wrapping with styleAssistant would strip the ANSI codes for bold/italic/etc
	return rendered, nil
}

// Helper functions to create pointers for glamour config
func stringPtr(s string) *string {
	return &s
}

func boolPtr(b bool) *bool {
	return &b
}

func uintPtr(u uint) *uint {
	return &u
}
