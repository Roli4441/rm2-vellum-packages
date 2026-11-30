// Claude on the reMarkable 2: an AppLoad backend that talks to claude.ai with
// the owner's session key and hands the QML frontend ready-made JSON.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
)

const usage = `usage:
  entry <appload-socket>         run as the AppLoad backend
  entry set-key                  read the claude.ai sessionKey from stdin
  entry dev-fake <url>|off       point at a fake claude.ai, or back
  entry selftest [send]          read from claude.ai; with send, also write
                                 in a conversation of its own, deleted after
  entry reply-pdf <in.md> <out>  lay out a reply as the app would
  entry inspect <conversation>   print a conversation's shape, not its text`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	st := store{dir: defaultDataDir()}
	var err error
	switch os.Args[1] {
	case "set-key":
		err = setKey(st, os.Stdin)
	case "dev-fake":
		if len(os.Args) != 3 {
			err = errors.New(usage)
		} else if os.Args[2] == "off" {
			err = st.setBaseURL("")
		} else {
			err = st.setBaseURL(strings.TrimRight(os.Args[2], "/"))
		}
	case "selftest":
		err = selftest(st, len(os.Args) > 2 && os.Args[2] == "send")
	case "inspect":
		if len(os.Args) != 3 {
			err = errors.New(usage)
		} else {
			err = inspect(st, os.Args[2])
		}
	case "reply-pdf":
		if len(os.Args) != 4 {
			err = errors.New(usage)
		} else {
			err = replyPDFFile(os.Args[2], os.Args[3])
		}
	default:
		err = serve(st, os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-remarkable:", err)
		os.Exit(1)
	}
}

func serve(st store, socketPath string) error {
	frontend, err := dialFrontend(socketPath)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &app{store: st, library: library{dir: xochitlDir}, sink: frontend.send, now: time.Now, restartUI: restartXochitl}
	for {
		msg, err := frontend.read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if msg.Type == msgSystemTerminate {
			// AppLoad closes its end right after sending this, but its
			// listening thread also cleans up the moment we exit, with no
			// lock between the two. Leaving first can make both free the
			// same socket and crash xochitl ("double free or corruption",
			// seen 2026-11-24 and 11-25). So leave only once it has closed.
			frontend.waitClosed(5 * time.Second)
			return nil
		}
		a.handle(ctx, msg)
	}
}

// setKey takes the key on stdin, so it never shows in a process list or the
// shell's history.
func setKey(st store, in io.Reader) error {
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && err != io.EOF {
		return err
	}
	key := strings.TrimPrefix(strings.TrimSpace(line), "sessionKey=")
	if !strings.HasPrefix(key, "sk-ant-") {
		return errors.New("this doesn't look like a claude.ai sessionKey (sk-ant-…)")
	}
	return st.setSessionKey(key)
}

// selftest checks every call the app makes against claude.ai, in a
// conversation of its own that it deletes at the end.
func selftest(st store, send bool) error {
	key, err := st.sessionKey()
	if err != nil || key == "" {
		return errors.New("no session key: run set-key first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	c := newClaudeClient(st.baseURL(), key, st.deviceID())
	step := func(name string, err error) error {
		if err != nil {
			fmt.Printf("[HIBA] %s: %v\n", name, err)
			return err
		}
		fmt.Printf("[OK]   %s\n", name)
		return nil
	}
	list, err := c.listConversations(ctx, 3)
	if step("beszélgetések listája", err) != nil {
		return err
	}
	fmt.Printf("       %d beszélgetés\n", len(list))
	if len(list) > 0 {
		raw, err := c.conversation(ctx, list[0].UUID)
		if step("egy beszélgetés", err) != nil {
			return err
		}
		fmt.Printf("       %d üzenet az aktuális ágon\n", len(buildConversation(raw).Messages))
	}
	models, err := c.models(ctx)
	if step("modellek", err) != nil {
		return err
	}
	for _, m := range models {
		fmt.Printf("       %s (%s)\n", m.Name, m.ID)
	}
	projects, err := c.projects(ctx)
	if step("projektek", err) != nil {
		return err
	}
	fmt.Printf("       %d projekt\n", len(projects))
	usage, err := c.usage(ctx)
	if step("használat", err) != nil {
		return err
	}
	fmt.Printf("       %s\n", usageText(usage))
	sessions, err := c.codeSessions(ctx)
	if step("Claude Code munkamenetek", err) != nil {
		return err
	}
	items := buildCodeList(sessions)
	fmt.Printf("       %d aktív\n", len(items))
	if len(items) > 0 {
		s, err := c.codeSession(ctx, items[0].UUID)
		if step("egy munkamenet", err) != nil {
			return err
		}
		events, err := c.codeEvents(ctx, items[0].UUID)
		if step("munkamenet eseményei", err) != nil {
			return err
		}
		fmt.Printf("       %s: %d esemény, %d üzenet\n", buildCodeSession(s, events, models).Model, len(events), len(buildCodeSession(s, events, models).Messages))
	}
	if !send {
		return nil
	}
	conv, err := c.createConversation(ctx, "rM próba (törölhető)", "", "")
	if step("új beszélgetés", err) != nil {
		return err
	}
	defer func() { step("próba törlése", c.deleteConversation(context.Background(), conv)) }()
	if err := step("első üzenet", c.complete(ctx, conv, "", "Kapcsolati próba. Válaszolj csak ennyivel: egy.", nil, nil)); err != nil {
		return err
	}
	raw, err := c.conversation(ctx, conv)
	if step("beszélgetés lekérése", err) != nil {
		return err
	}
	v := buildConversation(raw)
	fmt.Printf("       %d üzenet az ágon, levél ismert: %v\n", len(v.Messages), raw.CurrentLeaf != "")
	time.Sleep(20 * time.Second)
	if err := step("folytatás", c.complete(ctx, conv, v.Leaf, "Most csak ennyit: kettő.", nil, nil)); err != nil {
		return err
	}
	raw, err = c.conversation(ctx, conv)
	if step("beszélgetés újra", err) != nil {
		return err
	}
	v = buildConversation(raw)
	if len(v.Messages) != 4 {
		return step("ág ellenőrzése", fmt.Errorf("4 üzenet kellett volna az ágon, %d van", len(v.Messages)))
	}
	step("ág ellenőrzése (4 üzenet)", nil)
	return nil
}

func replyPDFFile(in, out string) error {
	md, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	pdf, err := replyPDF("Próba válasz", string(md), time.Now())
	if err != nil {
		return err
	}
	return os.WriteFile(out, pdf, 0o644)
}

// inspect shows how claude.ai shapes a conversation, for when its format
// changes: block types, tool names and field names, never the text.
func inspect(st store, id string) error {
	key, err := st.sessionKey()
	if err != nil || key == "" {
		return errors.New("no session key: run set-key first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c := newClaudeClient(st.baseURL(), key, st.deviceID())
	org, err := c.orgID(ctx)
	if err != nil {
		return err
	}
	resp, err := c.do(ctx, "conversation", "GET", "/api/organizations/"+org+"/chat_conversations/"+id+
		"?tree=True&rendering_mode=messages&render_all_tools=true", nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var raw map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return err
	}
	msgs, _ := raw["chat_messages"].([]any)
	fmt.Printf("top-level: %v\n%d messages\n", keysOf(raw), len(msgs))
	for _, m := range msgs {
		msg, _ := m.(map[string]any)
		fmt.Printf("- %v #%v keys=%v\n", msg["sender"], msg["index"], keysOf(msg))
		for _, field := range []string{"files", "files_v2", "attachments", "sync_sources"} {
			if list, _ := msg[field].([]any); len(list) > 0 {
				fmt.Printf("    %s: %s\n", field, shape(list))
			}
		}
		content, _ := msg["content"].([]any)
		for _, b := range content {
			blk, _ := b.(map[string]any)
			line := fmt.Sprintf("    %v", blk["type"])
			if n, ok := blk["name"]; ok {
				line += fmt.Sprintf(" %v", n)
			}
			if blk["type"] != "text" && blk["type"] != "thinking" {
				line += fmt.Sprintf(" keys=%v", keysOf(blk))
			}
			for _, field := range []string{"file_deliveries", "files", "display_content"} {
				if v, ok := blk[field]; ok && v != nil {
					line += fmt.Sprintf("\n      %s: %s", field, shape(v))
				}
			}
			if in, ok := blk["input"].(map[string]any); ok {
				line += fmt.Sprintf("\n      input: %s", shape(in))
			}
			fmt.Println(line)
		}
	}
	return nil
}

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// shape keeps names, paths and types; other strings become their length.
func shape(v any) string {
	var walk func(any, int) any
	walk = func(v any, depth int) any {
		switch x := v.(type) {
		case map[string]any:
			out := map[string]any{}
			for k, e := range x {
				if depth > 3 {
					out[k] = "…"
					continue
				}
				switch k {
				case "path", "file_name", "file_kind", "file_uuid", "uuid", "type", "name", "mime_type", "display", "url":
					out[k] = e
				default:
					out[k] = walk(e, depth+1)
				}
			}
			return out
		case []any:
			out := []any{}
			for i, e := range x {
				if i == 3 {
					out = append(out, fmt.Sprintf("… +%d", len(x)-3))
					break
				}
				out = append(out, walk(e, depth+1))
			}
			return out
		case string:
			if strings.HasPrefix(x, "/mnt/") {
				return x
			}
			return fmt.Sprintf("<%d chars>", len(x))
		}
		return v
	}
	b, _ := json.Marshal(walk(v, 0))
	return string(b)
}
