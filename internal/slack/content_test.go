package slack

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// historyMessage returns the first message of a page whose first message is the
// given JSON object, followed by a plain one that must survive it.
func historyMessage(t *testing.T, message string) Message {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"messages":[` + message + `,{"type":"message","ts":"2.000001","text":"after"}]}`))
	}))
	t.Cleanup(server.Close)
	page, err := newTestClient(server.URL, server.Client()).History(context.Background(), Token("sentinel"), HistoryOptions{ConversationID: "C1", Limit: 50})
	if err != nil {
		t.Fatalf("history failed: %v", err)
	}
	if len(page.Messages) != 2 || page.Messages[1].Text != "after" || page.Messages[1].ContentTruncated {
		t.Fatalf("neighbouring message was lost or marked: %+v", page.Messages)
	}
	return page.Messages[0]
}

func TestHistoryProjectsBlockKitAsReadableText(t *testing.T) {
	t.Parallel()
	richSection := func(elements string) string {
		return `{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[` + elements + `]}]}`
	}
	// nested wraps one section in the given number of rich_text lists.
	nested := func(lists int) string {
		return `{"type":"rich_text","elements":[` + strings.Repeat(`{"type":"rich_text_list","elements":[`, lists) +
			`{"type":"rich_text_section","elements":[{"type":"text","text":"deep"}]}` + strings.Repeat(`]}`, lists) + `]}`
	}
	for _, test := range []struct {
		name, block, kind, text string
		truncated               bool
	}{
		{name: "section text precedes its fields", kind: "section", text: "*Head*\nleft\nright",
			block: `{"type":"section","text":{"type":"mrkdwn","text":"*Head*"},"fields":[{"type":"mrkdwn","text":"left"},{"type":"plain_text","text":"right"}],"accessory":{"type":"button"}}`},
		{name: "section with fields only", kind: "section", text: "only",
			block: `{"type":"section","fields":[{"type":"mrkdwn","text":"only"}]}`},
		{name: "header", kind: "header", text: "Daily report",
			block: `{"type":"header","text":{"type":"plain_text","text":"Daily report"}}`},
		{name: "markdown", kind: "markdown", text: "**bold**",
			block: `{"type":"markdown","text":"**bold**"}`},
		{name: "context joins text and skips images", kind: "context", text: "by <@U1> today",
			block: `{"type":"context","elements":[{"type":"mrkdwn","text":"by <@U1>"},{"type":"image","image_url":"https://example.test/i.png","alt_text":"avatar"},{"type":"plain_text","text":"today"}]}`},
		{name: "rich text inline elements", kind: "rich_text",
			text: "see <https://example.test/x|label> <https://example.test/y> <@U1> <#C2> <!subteam^S3> <!here> :wave: Dec 14",
			block: richSection(`{"type":"text","text":"see "},{"type":"link","url":"https://example.test/x","text":"label"},{"type":"text","text":" "},{"type":"link","url":"https://example.test/y"},{"type":"text","text":" "},` +
				`{"type":"user","user_id":"U1"},{"type":"text","text":" "},{"type":"channel","channel_id":"C2"},{"type":"text","text":" "},{"type":"usergroup","usergroup_id":"S3"},{"type":"text","text":" "},` +
				`{"type":"broadcast","range":"here"},{"type":"text","text":" "},{"type":"emoji","name":"wave"},{"type":"text","text":" "},{"type":"date","timestamp":1,"format":"{date}","fallback":"Dec 14"}`)},
		{name: "rich text containers render one line each", kind: "rich_text", text: "intro\n- one\n- two\nquoted\ncode()",
			block: `{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"intro"}]},` +
				`{"type":"rich_text_list","style":"bullet","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"one"}]},{"type":"rich_text_section","elements":[{"type":"text","text":"two"}]}]},` +
				`{"type":"rich_text_quote","elements":[{"type":"text","text":"quoted"}]},{"type":"rich_text_preformatted","elements":[{"type":"text","text":"code()"}]}]}`},
		{name: "linked date keeps its url", kind: "rich_text", text: "<https://example.test/d|Dec 14> <https://example.test/e>",
			block: richSection(`{"type":"date","timestamp":1,"format":"{date}","url":"https://example.test/d","fallback":"Dec 14"},{"type":"text","text":" "},{"type":"date","timestamp":1,"format":"{date}","url":"https://example.test/e"}`)},
		{name: "date without url or fallback is flagged", kind: "rich_text", text: "kept", truncated: true,
			block: richSection(`{"type":"date","timestamp":1,"format":"{date}"},{"type":"text","text":"kept"}`)},
		{name: "unprojected block type keeps only its type", kind: "actions",
			block: `{"type":"actions","elements":[{"type":"button","text":{"type":"plain_text","text":"Approve"}}]}`},
		{name: "unknown inline element is flagged and the rest kept", kind: "rich_text", text: "kept", truncated: true,
			block: richSection(`{"type":"hologram"},{"type":"text","text":"kept"}`)},
		{name: "link without url is flagged", kind: "rich_text", text: "kept", truncated: true,
			block: richSection(`{"type":"link","text":"label"},{"type":"text","text":"kept"}`)},
		{name: "mention without id is flagged", kind: "rich_text", text: "kept", truncated: true,
			block: richSection(`{"type":"user"},{"type":"text","text":"kept"}`)},
		{name: "unknown rich text container is flagged", kind: "rich_text", truncated: true,
			block: `{"type":"rich_text","elements":[{"type":"rich_text_table"}]}`},
		{name: "unknown context element is flagged", kind: "context", text: "kept", truncated: true,
			block: `{"type":"context","elements":[{"type":"video"},{"type":"mrkdwn","text":"kept"}]}`},
		{name: "section text of the wrong shape is flagged", kind: "section", truncated: true,
			block: `{"type":"section","text":"bare string"}`},
		{name: "rich text nesting at the depth limit", kind: "rich_text", text: "- - - deep", block: nested(3)},
		{name: "rich text nesting past the depth limit is cut", kind: "rich_text", truncated: true, block: nested(4)},
		{name: "very deep rich text nesting is cut", kind: "rich_text", truncated: true, block: nested(2000)},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			message := historyMessage(t, `{"type":"message","ts":"1.000001","text":"","blocks":[`+test.block+`],"attachments":[{"blocks":[`+test.block+`]}]}`)
			want := []Block{{Type: test.kind, Text: test.text}}
			if !reflect.DeepEqual(message.Blocks, want) {
				t.Errorf("blocks=%q want %q", message.Blocks, want)
			}
			if len(message.Attachments) != 1 || !reflect.DeepEqual(message.Attachments[0].Blocks, want) {
				t.Errorf("attachment blocks=%+v want %q", message.Attachments, want)
			}
			if message.ContentTruncated != test.truncated {
				t.Errorf("content_truncated=%t want %t", message.ContentTruncated, test.truncated)
			}
		})
	}
}

func TestHistoryMarksMalformedContentInsteadOfFailingThePage(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, content string
		attachments   []Attachment
		blocks        []Block
		truncated     bool
	}{
		{name: "absent", content: `"subtype":"bot_message"`},
		{name: "null and empty values are not damage", content: `"attachments":[{"title":null,"text":"ok","fields":null,"blocks":[]}],"blocks":null`,
			attachments: []Attachment{{Text: "ok"}}},
		{name: "attachments is not a list", content: `"attachments":"oops"`, truncated: true},
		{name: "blocks is not a list", content: `"blocks":{"type":"section"}`, truncated: true},
		{name: "number too large to decode", content: `"attachments":[1e400]`, truncated: true},
		{name: "attachment is not an object", content: `"attachments":[7,null,{"text":"ok"}]`, attachments: []Attachment{{Text: "ok"}}, truncated: true},
		{name: "attachment string is a number", content: `"attachments":[{"title":5,"text":"ok"}]`, attachments: []Attachment{{Text: "ok"}}, truncated: true},
		{name: "fields hold wrong shapes", content: `"attachments":[{"fields":["x",{"title":"t","value":3}]}]`,
			attachments: []Attachment{{Fields: []Field{{Title: "t"}}}}, truncated: true},
		{name: "block is not an object or has no type", content: `"blocks":[null,{"text":"x"},{"type":4},{"type":"divider"}]`,
			blocks: []Block{{Type: "divider"}}, truncated: true},
		{name: "rich text elements is not a list", content: `"blocks":[{"type":"rich_text","elements":"x"}]`,
			blocks: []Block{{Type: "rich_text"}}, truncated: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			message := historyMessage(t, `{"type":"message","ts":"1.000001","text":"main",`+test.content+`}`)
			if message.Text != "main" || message.TS != "1.000001" {
				t.Errorf("base fields lost: %+v", message)
			}
			if !reflect.DeepEqual(message.Attachments, test.attachments) || !reflect.DeepEqual(message.Blocks, test.blocks) {
				t.Errorf("attachments=%+v blocks=%+v", message.Attachments, message.Blocks)
			}
			if message.ContentTruncated != test.truncated {
				t.Errorf("content_truncated=%t want %t", message.ContentTruncated, test.truncated)
			}
		})
	}
}

func TestHistoryCutsContentAtTheSharedRuneBudgetOnRuneBoundaries(t *testing.T) {
	t.Parallel()
	// "ё" is two bytes and the emoji four, so byte-based counting cannot pass.
	wide := func(count int) string { return strings.Repeat("ё", count) }
	attachment := func(text string) string { return `"attachments":[{"text":"` + text + `"}]` }
	const section = `"blocks":[{"type":"section","text":{"type":"mrkdwn","text":"😀😀😀😀"}}]`
	for _, test := range []struct {
		name, content, attachmentText string
		blocks                        []Block
		truncated                     bool
	}{
		{name: "exactly at the limit", content: attachment(wide(8000)), attachmentText: wide(8000)},
		{name: "one rune over", content: attachment(wide(7999) + "😀😀"), attachmentText: wide(7999) + "😀", truncated: true},
		// 7990 attachment runes and 7 for "section" leave 3 for the block text.
		{name: "attachments consume before blocks", content: section + "," + attachment(wide(7990)), attachmentText: wide(7990),
			blocks: []Block{{Type: "section", Text: "😀😀😀"}}, truncated: true},
		{name: "nothing left for a block", content: section + "," + attachment(wide(8000)), attachmentText: wide(8000), truncated: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			long := wide(9000)
			message := historyMessage(t, `{"type":"message","ts":"1.000001","text":"`+long+`",`+test.content+`}`)
			if message.Text != long {
				t.Errorf("message text was counted or cut: %d runes", utf8.RuneCountInString(message.Text))
			}
			if len(message.Attachments) != 1 || message.Attachments[0].Text != test.attachmentText {
				t.Fatalf("attachment runes want %d, got %+.40v", utf8.RuneCountInString(test.attachmentText), message.Attachments)
			}
			if !reflect.DeepEqual(message.Blocks, test.blocks) {
				t.Errorf("blocks=%q want %q", message.Blocks, test.blocks)
			}
			if message.ContentTruncated != test.truncated {
				t.Errorf("content_truncated=%t want %t", message.ContentTruncated, test.truncated)
			}
		})
	}
}

func TestHistoryBoundsAttachmentBlockAndFieldCountsPerMessage(t *testing.T) {
	t.Parallel()
	list := func(item string, count int) string {
		return "[" + strings.TrimSuffix(strings.Repeat(item+",", count), ",") + "]"
	}
	const block, field, attachment = `{"type":"divider"}`, `{"value":"v"}`, `{"text":"a"}`
	for _, test := range []struct {
		name, content               string
		attachments, blocks, fields int
		truncated                   bool
	}{
		{name: "attachments at limit", content: `"attachments":` + list(attachment, 20), attachments: 20},
		{name: "attachments over limit", content: `"attachments":` + list(attachment, 21), attachments: 20, truncated: true},
		{name: "blocks at limit across attachment and message", content: `"attachments":[{"blocks":` + list(block, 30) + `}],"blocks":` + list(block, 20), attachments: 1, blocks: 50},
		{name: "blocks over limit across attachment and message", content: `"attachments":[{"blocks":` + list(block, 30) + `}],"blocks":` + list(block, 21), attachments: 1, blocks: 50, truncated: true},
		{name: "fields at limit across attachments", content: `"attachments":[{"fields":` + list(field, 30) + `},{"fields":` + list(field, 20) + `}]`, attachments: 2, fields: 50},
		{name: "fields over limit across attachments", content: `"attachments":[{"fields":` + list(field, 30) + `},{"fields":` + list(field, 21) + `}]`, attachments: 2, fields: 50, truncated: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			message := historyMessage(t, `{"type":"message","ts":"1.000001","text":"",`+test.content+`}`)
			blocks, fields := len(message.Blocks), 0
			for _, item := range message.Attachments {
				blocks += len(item.Blocks)
				fields += len(item.Fields)
			}
			got := strconv.Itoa(len(message.Attachments)) + "/" + strconv.Itoa(blocks) + "/" + strconv.Itoa(fields)
			want := strconv.Itoa(test.attachments) + "/" + strconv.Itoa(test.blocks) + "/" + strconv.Itoa(test.fields)
			if got != want || message.ContentTruncated != test.truncated {
				t.Fatalf("attachments/blocks/fields=%s truncated=%t want %s %t", got, message.ContentTruncated, want, test.truncated)
			}
		})
	}
}
