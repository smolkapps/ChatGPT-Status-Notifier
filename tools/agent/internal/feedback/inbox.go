package feedback

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/mail"
	"os"
	"os/exec"
	"strings"
	"time"
)

// FetchJSONLInbox reads feedback records appended in the smolkapps JSONL schema.
func FetchJSONLInbox(path string, appFilter string) ([]Item, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []Item
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var rec struct {
			ID         string `json:"id"`
			App        string `json:"app"`
			ReceivedAt string `json:"receivedAt"`
			Kind       string `json:"kind"`
			Message    string `json:"message"`
			Contact    string `json:"contact"`
			AppVersion string `json:"appVersion"`
		}
		if err := json.Unmarshal(line, &rec); err != nil {
			continue
		}
		if appFilter != "" && rec.App != "" && !strings.EqualFold(rec.App, appFilter) {
			continue
		}
		if rec.ID == "" {
			continue
		}
		ts, _ := time.Parse(time.RFC3339, rec.ReceivedAt)
		author := "In-app user"
		if rec.Contact != "" {
			author = rec.Contact
		}
		out = append(out, Item{
			ID:           "jsonl:" + rec.ID,
			Source:       SourceJSONL,
			CreatedAt:    ts,
			Author:       author,
			Title:        fmt.Sprintf("In-app feedback (%s)", rec.Kind),
			Body:         strings.TrimSpace(rec.Message),
			Version:      rec.AppVersion,
			ReplyToEmail: strings.TrimSpace(rec.Contact),
		})
	}
	return out, sc.Err()
}

// FetchMboxFeedback reads a local or SSH-reachable mbox spool and extracts messages
// matching any of the extension keywords (case-insensitive), ignoring automated bounces/lists.
func FetchMboxFeedback(ctx context.Context, sshHost, mboxPath string, keywords []string) ([]Item, error) {
	var data []byte
	var err error
	if sshHost != "" {
		sshCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(sshCtx, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=8", "-o", "ServerAliveInterval=5", "-o", "ServerAliveCountMax=2", sshHost, "cat", "--", mboxPath)
		data, err = cmd.Output()
	} else {
		data, err = os.ReadFile(mboxPath)
	}
	if err != nil {
		return nil, fmt.Errorf("read mbox %s: %w", mboxPath, err)
	}
	return ParseMboxMessages(data, keywords), nil
}

func ParseMboxMessages(data []byte, keywords []string) []Item {
	chunks := splitMbox(data)
	var out []Item
	for _, raw := range chunks {
		msg, err := mail.ReadMessage(bytes.NewReader(raw))
		if err != nil {
			continue
		}
		if isAutomatedMail(msg.Header) {
			continue
		}
		subject := strings.TrimSpace(msg.Header.Get("Subject"))
		from := strings.TrimSpace(msg.Header.Get("From"))
		bodyBytes, _ := io.ReadAll(io.LimitReader(msg.Body, 128<<10))
		body := strings.TrimSpace(string(bodyBytes))
		if !matchesAnyKeyword(subject+"\n"+body, keywords) {
			continue
		}
		msgID := strings.TrimSpace(msg.Header.Get("Message-ID"))
		if msgID == "" {
			sum := sha256.Sum256([]byte(from + "|" + subject + "|" + msg.Header.Get("Date")))
			msgID = hex.EncodeToString(sum[:12])
		} else {
			sum := sha256.Sum256([]byte(msgID))
			msgID = hex.EncodeToString(sum[:12])
		}
		ts, _ := mail.ParseDate(msg.Header.Get("Date"))
		replyTo := strings.TrimSpace(msg.Header.Get("Reply-To"))
		if replyTo == "" {
			replyTo = from
		}
		if addr, err := mail.ParseAddress(replyTo); err == nil {
			replyTo = addr.Address
		}
		if len(body) > 4000 {
			body = body[:4000] + "\n...[truncated]"
		}
		out = append(out, Item{
			ID:           "mail:" + msgID,
			Source:       SourceEmailMbox,
			CreatedAt:    ts,
			Author:       from,
			Title:        subject,
			Body:         body,
			ReplyToEmail: replyTo,
		})
	}
	return out
}

func splitMbox(data []byte) [][]byte {
	var chunks [][]byte
	var cur bytes.Buffer
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for sc.Scan() {
		line := sc.Bytes()
		if bytes.HasPrefix(line, []byte("From ")) && cur.Len() > 0 {
			chunks = append(chunks, append([]byte(nil), cur.Bytes()...))
			cur.Reset()
			continue
		}
		if bytes.HasPrefix(line, []byte("From ")) && cur.Len() == 0 {
			continue
		}
		cur.Write(line)
		cur.WriteByte('\n')
	}
	if cur.Len() > 0 {
		chunks = append(chunks, append([]byte(nil), cur.Bytes()...))
	}
	return chunks
}

func isAutomatedMail(h mail.Header) bool {
	if v := strings.ToLower(h.Get("Auto-Submitted")); v != "" && v != "no" {
		return true
	}
	if h.Get("List-Unsubscribe") != "" || h.Get("List-Id") != "" {
		return true
	}
	from := strings.ToLower(h.Get("From"))
	for _, pat := range []string{"mailer-daemon", "noreply@", "no-reply@", "postmaster@", "notifications@github.com"} {
		if strings.Contains(from, pat) {
			return true
		}
	}
	return false
}

func matchesAnyKeyword(haystack string, keywords []string) bool {
	if len(keywords) == 0 {
		return true
	}
	low := strings.ToLower(haystack)
	for _, kw := range keywords {
		k := strings.ToLower(strings.TrimSpace(kw))
		if k != "" && strings.Contains(low, k) {
			return true
		}
	}
	return false
}
