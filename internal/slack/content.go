package slack

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/abigotado/slack-agent-cli/internal/contract"
)

// maxRichTextDepth bounds rich_text container nesting (lists inside lists).
const maxRichTextDepth = 4

// Attachment is a bounded untrusted projection of a legacy message attachment.
type Attachment struct {
	Title     string  `json:"title,omitempty"`
	TitleLink string  `json:"title_link,omitempty"`
	Pretext   string  `json:"pretext,omitempty"`
	Text      string  `json:"text,omitempty"`
	Fallback  string  `json:"fallback,omitempty"`
	Fields    []Field `json:"fields,omitempty"`
	Blocks    []Block `json:"blocks,omitempty"`
}

// Field is one untrusted attachment title/value pair.
type Field struct {
	Title string `json:"title,omitempty"`
	Value string `json:"value,omitempty"`
}

// Block is an untrusted Block Kit block reduced to its type and readable text.
type Block struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// UnmarshalJSON projects attachments and blocks leniently: a shape that cannot
// be projected marks the message truncated instead of failing the page.
func (m *Message) UnmarshalJSON(data []byte) error {
	type plain Message
	wire := struct {
		*plain
		Attachments json.RawMessage `json:"attachments"`
		Blocks      json.RawMessage `json:"blocks"`
	}{plain: (*plain)(m)}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	p := projector{runes: contract.MaxMessageContentRunes}
	m.Attachments = p.attachments(p.decode(wire.Attachments))
	m.Blocks = p.blocks(p.decode(wire.Blocks))
	m.ContentTruncated = p.truncated
	return nil
}

// projector holds the message-wide bounds shared by attachments and blocks.
type projector struct {
	runes      int
	blockCount int
	fieldCount int
	truncated  bool
}

func (p *projector) decode(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		p.truncated = true
		return nil
	}
	return value
}

// take consumes the rune budget, cutting the value that exceeds it.
func (p *projector) take(value string) string {
	count := utf8.RuneCountInString(value)
	if count <= p.runes {
		p.runes -= count
		return value
	}
	p.truncated = true
	cut := string([]rune(value)[:p.runes])
	p.runes = 0
	return cut
}

// list, object and str treat an absent or null value as empty, not malformed.
func (p *projector) list(value any) []any {
	items, ok := value.([]any)
	if !ok && value != nil {
		p.truncated = true
	}
	return items
}

func (p *projector) object(value any) map[string]any {
	object, ok := value.(map[string]any)
	if !ok {
		p.truncated = true
	}
	return object
}

func (p *projector) str(value any) string {
	text, ok := value.(string)
	if !ok && value != nil {
		p.truncated = true
	}
	return text
}

func (p *projector) attachments(value any) []Attachment {
	var result []Attachment
	for _, item := range p.list(value) {
		source := p.object(item)
		if source == nil {
			continue
		}
		if len(result) == contract.MaxMessageAttachments {
			p.truncated = true
			break
		}
		// Statement order is the documented budget consumption order.
		var attachment Attachment
		attachment.Title = p.take(p.str(source["title"]))
		attachment.TitleLink = p.take(p.str(source["title_link"]))
		attachment.Pretext = p.take(p.str(source["pretext"]))
		attachment.Text = p.take(p.str(source["text"]))
		attachment.Fallback = p.take(p.str(source["fallback"]))
		attachment.Fields = p.fields(source["fields"])
		attachment.Blocks = p.blocks(source["blocks"])
		if attachment.Title != "" || attachment.TitleLink != "" || attachment.Pretext != "" || attachment.Text != "" ||
			attachment.Fallback != "" || len(attachment.Fields) > 0 || len(attachment.Blocks) > 0 {
			result = append(result, attachment)
		}
	}
	return result
}

func (p *projector) fields(value any) []Field {
	var result []Field
	for _, item := range p.list(value) {
		source := p.object(item)
		if source == nil {
			continue
		}
		if p.fieldCount == contract.MaxMessageFields {
			p.truncated = true
			break
		}
		var field Field
		field.Title = p.take(p.str(source["title"]))
		field.Value = p.take(p.str(source["value"]))
		if field != (Field{}) {
			p.fieldCount++
			result = append(result, field)
		}
	}
	return result
}

func (p *projector) blocks(value any) []Block {
	var result []Block
	for _, item := range p.list(value) {
		source := p.object(item)
		if source == nil {
			continue
		}
		kind := p.str(source["type"])
		if kind == "" {
			p.truncated = true
			continue
		}
		if p.blockCount == contract.MaxMessageBlocks {
			p.truncated = true
			break
		}
		block := Block{Type: p.take(kind)}
		if block.Type == "" {
			continue
		}
		block.Text = p.take(p.blockText(kind, source))
		p.blockCount++
		result = append(result, block)
	}
	return result
}

func (p *projector) blockText(kind string, block map[string]any) string {
	var parts []string
	separator := "\n"
	switch kind {
	case "section":
		if text := block["text"]; text != nil {
			parts = append(parts, p.textObject(text))
		}
		for _, field := range p.list(block["fields"]) {
			parts = append(parts, p.textObject(field))
		}
	case "header":
		if text := block["text"]; text != nil {
			parts = append(parts, p.textObject(text))
		}
	case "markdown":
		parts = append(parts, p.str(block["text"]))
	case "context":
		separator = " "
		for _, item := range p.list(block["elements"]) {
			element := p.object(item)
			switch element["type"] {
			case "plain_text", "mrkdwn":
				parts = append(parts, p.str(element["text"]))
			case "image":
			default:
				p.truncated = true
			}
		}
	case "rich_text":
		for _, element := range p.list(block["elements"]) {
			parts = append(parts, p.richText(element, 1))
		}
	}
	return joinNonEmpty(parts, separator)
}

func (p *projector) textObject(value any) string {
	return p.str(p.object(value)["text"])
}

// richText renders one rich_text container.
func (p *projector) richText(value any, depth int) string {
	element := p.object(value)
	if depth > maxRichTextDepth {
		p.truncated = true
		return ""
	}
	switch element["type"] {
	case "rich_text_section", "rich_text_preformatted", "rich_text_quote":
		var text strings.Builder
		for _, inline := range p.list(element["elements"]) {
			text.WriteString(p.inline(inline))
		}
		return text.String()
	case "rich_text_list":
		var lines []string
		for _, item := range p.list(element["elements"]) {
			if line := p.richText(item, depth+1); line != "" {
				lines = append(lines, "- "+line)
			}
		}
		return strings.Join(lines, "\n")
	default:
		p.truncated = true
		return ""
	}
}

func (p *projector) inline(value any) string {
	element := p.object(value)
	// required returns a wrapped identifier, or nothing when Slack omitted it.
	required := func(key, prefix, suffix string) string {
		id := p.str(element[key])
		if id == "" {
			p.truncated = true
			return ""
		}
		return prefix + id + suffix
	}
	switch element["type"] {
	case "text":
		return p.str(element["text"])
	case "link":
		if label := p.str(element["text"]); label != "" {
			return required("url", "<", "|"+label+">")
		}
		return required("url", "<", ">")
	case "user":
		return required("user_id", "<@", ">")
	case "channel":
		return required("channel_id", "<#", ">")
	case "usergroup":
		return required("usergroup_id", "<!subteam^", ">")
	case "broadcast":
		return required("range", "<!", ">")
	case "emoji":
		return required("name", ":", ":")
	case "date":
		if p.str(element["url"]) == "" {
			return required("fallback", "", "")
		}
		if label := p.str(element["fallback"]); label != "" {
			return required("url", "<", "|"+label+">")
		}
		return required("url", "<", ">")
	default:
		p.truncated = true
		return ""
	}
}

func joinNonEmpty(parts []string, separator string) string {
	kept := parts[:0]
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, separator)
}
