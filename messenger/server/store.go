package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	_ "modernc.org/sqlite"
)

// Store keeps what the tablet shows: threads, contact names and messages.
// The whatsmeow tables (the E2EE keys) live in the same SQLite file.
type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS kv (k TEXT PRIMARY KEY, v TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS contacts (id INTEGER PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS threads (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL DEFAULT '',
	type INTEGER NOT NULL DEFAULT 0,
	snippet TEXT NOT NULL DEFAULT '',
	last_ts INTEGER NOT NULL DEFAULT 0,
	read_ts INTEGER NOT NULL DEFAULT 0
);
-- FB thread key -> thread id, for chats that moved to end-to-end encryption.
CREATE TABLE IF NOT EXISTS thread_map (fb_key INTEGER PRIMARY KEY, id INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS members (thread INTEGER NOT NULL, contact INTEGER NOT NULL, PRIMARY KEY (thread, contact));
CREATE TABLE IF NOT EXISTS messages (
	thread INTEGER NOT NULL,
	id TEXT NOT NULL,
	sender INTEGER NOT NULL,
	text TEXT NOT NULL,
	ts INTEGER NOT NULL,
	PRIMARY KEY (thread, id)
);
CREATE INDEX IF NOT EXISTS messages_by_time ON messages (thread, ts);
-- Where each picture of a message comes from: a CDN URL (unencrypted chats) or the
-- encrypted media transport (E2EE chats). Fetched and shrunk only when the tablet asks.
CREATE TABLE IF NOT EXISTS media (
	thread INTEGER NOT NULL,
	msg TEXT NOT NULL,
	idx INTEGER NOT NULL,
	url TEXT NOT NULL DEFAULT '',
	wa BLOB,
	PRIMARY KEY (thread, msg, idx)
);
`

func OpenStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	// One connection: SQLite serialises writers anyway, and this avoids "database is locked".
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(schema); err != nil {
		return nil, err
	}
	// Added after the first release; fails harmlessly when the column is already there.
	_, _ = db.Exec(`ALTER TABLE messages ADD COLUMN images INTEGER NOT NULL DEFAULT 0`)
	return &Store{db: db}, nil
}

func (s *Store) GetKV(ctx context.Context, key string, into any) (bool, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT v FROM kv WHERE k = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(v), into)
}

func (s *Store) SetKV(ctx context.Context, key string, val any) error {
	data, err := json.Marshal(val)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO kv (k, v) VALUES (?, ?) ON CONFLICT (k) DO UPDATE SET v = excluded.v`, key, string(data))
	return err
}

// Wipe removes everything the account left behind, including the E2EE keys.
func (s *Store) Wipe(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name LIKE 'whatsmeow_%'`)
	if err != nil {
		return err
	}
	var waTables []string
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		waTables = append(waTables, name)
	}
	rows.Close()
	stmts := []string{`DELETE FROM kv`, `DELETE FROM contacts`, `DELETE FROM threads`, `DELETE FROM thread_map`, `DELETE FROM members`, `DELETE FROM messages`, `DELETE FROM media`}
	if len(waTables) > 0 {
		// whatsmeow_device cascades to the other whatsmeow tables.
		stmts = append(stmts, `DELETE FROM whatsmeow_device`)
	}
	for _, q := range stmts {
		if _, err = s.db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SetContact(ctx context.Context, id int64, name string) error {
	if name == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO contacts (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET name = excluded.name`, id, name)
	return err
}

func (s *Store) MapThread(ctx context.Context, fbKey, id int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO thread_map (fb_key, id) VALUES (?, ?) ON CONFLICT (fb_key) DO UPDATE SET id = excluded.id`, fbKey, id)
	return err
}

// ThreadID turns a FB thread key into the id the thread is stored under.
func (s *Store) ThreadID(ctx context.Context, fbKey int64) int64 {
	var id int64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM thread_map WHERE fb_key = ?`, fbKey).Scan(&id); err != nil {
		return fbKey
	}
	return id
}

// FBKey is the reverse of ThreadID: the key the unencrypted socket knows the thread by.
func (s *Store) FBKey(ctx context.Context, id int64) int64 {
	var key int64
	if err := s.db.QueryRowContext(ctx, `SELECT fb_key FROM thread_map WHERE id = ?`, id).Scan(&key); err != nil {
		return id
	}
	return key
}

type ThreadUpdate struct {
	ID      int64
	Name    string
	Type    int64
	Snippet string
	LastTS  int64
	ReadTS  int64
}

func (s *Store) UpsertThread(ctx context.Context, t ThreadUpdate) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO threads (id, name, type, snippet, last_ts, read_ts) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
			name = CASE WHEN excluded.name <> '' THEN excluded.name ELSE threads.name END,
			type = CASE WHEN excluded.type <> 0 THEN excluded.type ELSE threads.type END,
			snippet = CASE WHEN excluded.last_ts >= threads.last_ts AND excluded.snippet <> '' THEN excluded.snippet ELSE threads.snippet END,
			last_ts = max(threads.last_ts, excluded.last_ts),
			read_ts = max(threads.read_ts, excluded.read_ts)`,
		t.ID, t.Name, t.Type, t.Snippet, t.LastTS, t.ReadTS)
	return err
}

// EnsureThread creates a thread row for a chat first seen through an E2EE message.
func (s *Store) EnsureThread(ctx context.Context, id, threadType int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO threads (id, type) VALUES (?, ?) ON CONFLICT (id) DO NOTHING`, id, threadType)
	return err
}

func (s *Store) ThreadType(ctx context.Context, id int64) (int64, bool) {
	var t int64
	if err := s.db.QueryRowContext(ctx, `SELECT type FROM threads WHERE id = ?`, id).Scan(&t); err != nil {
		return 0, false
	}
	return t, true
}

func (s *Store) RenameThread(ctx context.Context, id int64, name string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE threads SET name = ? WHERE id = ?`, name, id)
	return err
}

func (s *Store) MarkRead(ctx context.Context, id, ts int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE threads SET read_ts = max(read_ts, ?) WHERE id = ?`, ts, id)
	return err
}

// MarkThreadRead marks everything the thread has as read, also what has no stored message.
func (s *Store) MarkThreadRead(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE threads SET read_ts = max(read_ts, last_ts) WHERE id = ?`, id)
	return err
}

func (s *Store) DeleteThread(ctx context.Context, id int64) error {
	for _, q := range []string{`DELETE FROM threads WHERE id = ?`, `DELETE FROM messages WHERE thread = ?`, `DELETE FROM members WHERE thread = ?`, `DELETE FROM media WHERE thread = ?`} {
		if _, err := s.db.ExecContext(ctx, q, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) AddMember(ctx context.Context, thread, contact int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO members (thread, contact) VALUES (?, ?) ON CONFLICT DO NOTHING`, thread, contact)
	return err
}

func (s *Store) RemoveMember(ctx context.Context, thread, contact int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM members WHERE thread = ? AND contact = ?`, thread, contact)
	return err
}

type Message struct {
	Thread int64  `json:"-"`
	ID     string `json:"id"`
	Sender int64  `json:"-"`
	From   string `json:"from"`
	Me     bool   `json:"me"`
	Text   string `json:"text"`
	TS     int64  `json:"ts"` // unix millis
	// Number of pictures, served at /media/<thread>/<id>/<0..n-1>.
	Images int `json:"images"`
}

// PutMessage stores a message and moves the thread's snippet forward if it is the newest.
func (s *Store) PutMessage(ctx context.Context, m Message, unread bool) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO messages (thread, id, sender, text, ts, images) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (thread, id) DO UPDATE SET text = excluded.text, images = max(images, excluded.images)`,
		m.Thread, m.ID, m.Sender, m.Text, m.TS, m.Images)
	if err != nil {
		return err
	}
	snippet := m.Text
	if snippet == "" && m.Images > 0 {
		snippet = "[Kép]"
	}
	readTS := int64(0)
	if !unread {
		readTS = m.TS
	}
	_, err = s.db.ExecContext(ctx, `
		UPDATE threads SET
			snippet = CASE WHEN ? >= last_ts THEN ? ELSE snippet END,
			last_ts = max(last_ts, ?),
			read_ts = max(read_ts, ?)
		WHERE id = ?`, m.TS, snippet, m.TS, readTS, m.Thread)
	return err
}

// EditMessage changes a message's text wherever it is; FB edits don't name the thread.
func (s *Store) EditMessage(ctx context.Context, id, text string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE messages SET text = ? WHERE id = ?`, text, id)
	return err
}

func (s *Store) DeleteMessage(ctx context.Context, thread int64, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM messages WHERE thread = ? AND id = ?`, thread, id)
	return err
}

func (s *Store) contactName(ctx context.Context, id int64) string {
	var name string
	_ = s.db.QueryRowContext(ctx, `SELECT name FROM contacts WHERE id = ?`, id).Scan(&name)
	return name
}

type ThreadSummary struct {
	ID        int64  `json:"id,string"`
	Name      string `json:"name"`
	Snippet   string `json:"snippet"`
	TS        int64  `json:"ts"`
	Unread    bool   `json:"unread"`
	Encrypted bool   `json:"encrypted"`
	Group     bool   `json:"group"`
}

func (s *Store) Threads(ctx context.Context, me int64, limit int) ([]ThreadSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, type, snippet, last_ts, read_ts FROM threads
		WHERE last_ts > 0 ORDER BY last_ts DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	var out []ThreadSummary
	var types []int64
	for rows.Next() {
		var t ThreadSummary
		var typ, readTS int64
		if err = rows.Scan(&t.ID, &t.Name, &typ, &t.Snippet, &t.TS, &readTS); err != nil {
			rows.Close()
			return nil, err
		}
		t.Unread = t.TS > readTS
		out = append(out, t)
		types = append(types, typ)
	}
	rows.Close()
	for i := range out {
		info := threadKind(types[i])
		out[i].Encrypted, out[i].Group = info.encrypted, info.group
		if out[i].Name == "" {
			out[i].Name = s.fallbackName(ctx, out[i].ID, info.group, me)
		}
	}
	return out, nil
}

// ThreadName is the name the tablet shows for a thread.
func (s *Store) ThreadName(ctx context.Context, id, me int64) string {
	var name string
	var typ int64
	_ = s.db.QueryRowContext(ctx, `SELECT name, type FROM threads WHERE id = ?`, id).Scan(&name, &typ)
	if name != "" {
		return name
	}
	return s.fallbackName(ctx, id, threadKind(typ).group, me)
}

// fallbackName names a thread that has no name of its own: a 1:1 chat's key is the other person's id,
// an unnamed group is named after its members.
func (s *Store) fallbackName(ctx context.Context, id int64, group bool, me int64) string {
	if !group {
		if name := s.contactName(ctx, id); name != "" {
			return name
		}
		return "Ismeretlen"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.name FROM members m JOIN contacts c ON c.id = m.contact
		WHERE m.thread = ? AND m.contact <> ? ORDER BY c.name LIMIT 4`, id, me)
	if err != nil {
		return "Csoport"
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if rows.Scan(&n) == nil {
			names = append(names, strings.Fields(n)[0])
		}
	}
	if len(names) == 0 {
		return "Csoport"
	}
	return strings.Join(names, ", ")
}

func (s *Store) Messages(ctx context.Context, thread, me int64, limit int) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id, m.sender, m.text, m.ts, m.images, coalesce(c.name, '') FROM messages m
		LEFT JOIN contacts c ON c.id = m.sender
		WHERE m.thread = ? ORDER BY m.ts DESC LIMIT ?`, thread, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		m := Message{Thread: thread}
		if err = rows.Scan(&m.ID, &m.Sender, &m.Text, &m.TS, &m.Images, &m.From); err != nil {
			return nil, err
		}
		m.Me = m.Sender == me
		if m.Me {
			m.From = "Te"
		} else if m.From == "" {
			m.From = "Ismeretlen"
		}
		out = append(out, m)
	}
	// Oldest first, the way a chat reads.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

func (s *Store) OldestMessage(ctx context.Context, thread int64) (id string, ts int64, count int) {
	_ = s.db.QueryRowContext(ctx, `SELECT count(*) FROM messages WHERE thread = ?`, thread).Scan(&count)
	_ = s.db.QueryRowContext(ctx, `SELECT id, ts FROM messages WHERE thread = ? ORDER BY ts ASC LIMIT 1`, thread).Scan(&id, &ts)
	return
}

// MediaRef is where one picture comes from: URL for unencrypted chats, WA (a marshalled
// waMediaTransport.WAMediaTransport) for end-to-end encrypted ones.
type MediaRef struct {
	URL string
	WA  []byte
}

func (s *Store) PutMedia(ctx context.Context, thread int64, msg string, refs []MediaRef) error {
	for i, r := range refs {
		_, err := s.db.ExecContext(ctx, `
			INSERT INTO media (thread, msg, idx, url, wa) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (thread, msg, idx) DO UPDATE SET url = excluded.url, wa = excluded.wa`,
			thread, msg, i, r.URL, r.WA)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Media(ctx context.Context, thread int64, msg string, idx int) (MediaRef, bool) {
	var r MediaRef
	err := s.db.QueryRowContext(ctx, `SELECT url, wa FROM media WHERE thread = ? AND msg = ? AND idx = ?`, thread, msg, idx).Scan(&r.URL, &r.WA)
	return r, err == nil
}
