package main

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// What the server knows about the account: guilds, channels, DMs, read state and the
// recent messages of the channels the tablet opened. Built from the gateway's READY and
// kept current by its events.

type user struct {
	ID         string  `json:"id"`
	Username   string  `json:"username"`
	GlobalName *string `json:"global_name"`
}

func (u user) name() string {
	if u.GlobalName != nil && *u.GlobalName != "" {
		return *u.GlobalName
	}
	return u.Username
}

type overwrite struct {
	ID    string `json:"id"`
	Type  any    `json:"type"` // 0 / "role" = role, 1 / "member" = member
	Allow string `json:"allow"`
	Deny  string `json:"deny"`
}

type channel struct {
	ID            string      `json:"id"`
	Type          int         `json:"type"`
	GuildID       string      `json:"guild_id"`
	Name          string      `json:"name"`
	Position      int         `json:"position"`
	ParentID      string      `json:"parent_id"`
	LastMessageID string      `json:"last_message_id"`
	Recipients    []user      `json:"recipients"`
	RecipientIDs  []string    `json:"recipient_ids"`
	Overwrites    []overwrite `json:"permission_overwrites"`
}

type role struct {
	ID          string `json:"id"`
	Permissions string `json:"permissions"`
}

type member struct {
	UserID string   `json:"user_id"`
	User   *user    `json:"user"`
	Roles  []string `json:"roles"`
}

type guild struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	OwnerID    string `json:"owner_id"`
	Properties *struct {
		Name    string `json:"name"`
		OwnerID string `json:"owner_id"`
	} `json:"properties"`
	Channels []channel `json:"channels"`
	Roles    []role    `json:"roles"`
	Members  []member  `json:"members"`
	Position int       `json:"-"`

	myRoles []string
}

type readEntry struct {
	ID            string `json:"id"`
	LastMessageID any    `json:"last_message_id"` // string, or 0 when never read
	MentionCount  int    `json:"mention_count"`
	Type          int    `json:"read_state_type"`
}

type attachment struct {
	ID          string `json:"id"`
	Filename    string `json:"filename"`
	URL         string `json:"url"`
	ProxyURL    string `json:"proxy_url"`
	ContentType string `json:"content_type"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
}

type embed struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Type        string `json:"type"`
	Image       *struct {
		URL      string `json:"url"`
		ProxyURL string `json:"proxy_url"`
		Width    int    `json:"width"`
		Height   int    `json:"height"`
	} `json:"image"`
	Thumbnail *struct {
		URL      string `json:"url"`
		ProxyURL string `json:"proxy_url"`
		Width    int    `json:"width"`
		Height   int    `json:"height"`
	} `json:"thumbnail"`
}

type message struct {
	ID          string       `json:"id"`
	ChannelID   string       `json:"channel_id"`
	GuildID     string       `json:"guild_id"`
	Type        int          `json:"type"`
	Author      user         `json:"author"`
	Content     string       `json:"content"`
	Timestamp   string       `json:"timestamp"`
	Edited      *string      `json:"edited_timestamp"`
	Attachments []attachment `json:"attachments"`
	Embeds      []embed      `json:"embeds"`
	Stickers    []struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		FormatType int    `json:"format_type"`
	} `json:"sticker_items"`
	Mentions   []user   `json:"mentions"`
	Referenced *message `json:"referenced_message"`
}

type chanMessages struct {
	msgs    []message // oldest first
	hasMore bool
	loaded  time.Time
}

type state struct {
	mu        sync.Mutex
	me        user
	users     map[string]user
	guilds    map[string]*guild
	order     []string // guild ids as Discord lists them
	channels  map[string]*channel
	dms       map[string]bool
	read      map[string]readEntry
	messages  map[string]*chanMessages
	rev       int64
	chanRev   map[string]int64
	readyAt   time.Time
	connected bool
}

func newState() *state {
	st := &state{}
	st.reset()
	return st
}

func (st *state) reset() {
	st.me = user{}
	st.users = map[string]user{}
	st.guilds = map[string]*guild{}
	st.order = nil
	st.channels = map[string]*channel{}
	st.dms = map[string]bool{}
	st.read = map[string]readEntry{}
	st.messages = map[string]*chanMessages{}
	st.chanRev = map[string]int64{}
	st.rev++
	st.connected = false
}

// snowflake ids compare as numbers; "" is the smallest.
func snow(id string) uint64 {
	n, _ := strconv.ParseUint(id, 10, 64)
	return n
}

func snowTime(id string) time.Time {
	return time.UnixMilli(int64(snow(id)>>22) + 1420070400000)
}

func (e readEntry) last() string {
	switch v := e.LastMessageID.(type) {
	case string:
		return v
	case float64:
		if v == 0 {
			return ""
		}
		return strconv.FormatUint(uint64(v), 10)
	}
	return ""
}

func (st *state) bump(channelID string) {
	st.rev++
	if channelID != "" {
		st.chanRev[channelID] = st.rev
	}
}

type readyPayload struct {
	User             user              `json:"user"`
	Users            []user            `json:"users"`
	Guilds           []guild           `json:"guilds"`
	PrivateChannels  []channel         `json:"private_channels"`
	ReadState        json.RawMessage   `json:"read_state"`
	MergedMembers    [][]member        `json:"merged_members"`
	SessionID        string            `json:"session_id"`
	ResumeGatewayURL string            `json:"resume_gateway_url"`
	AuthToken        string            `json:"auth_token"`
	UserGuildSet     json.RawMessage   `json:"user_guild_settings"`
	Relationships    []json.RawMessage `json:"relationships"`
}

func (st *state) loadReady(r *readyPayload) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.reset()
	st.me = r.User
	st.users[r.User.ID] = r.User
	for _, u := range r.Users {
		st.users[u.ID] = u
	}
	for i := range r.Guilds {
		g := r.Guilds[i]
		g.Position = i
		if g.Name == "" && g.Properties != nil {
			g.Name = g.Properties.Name
		}
		if g.OwnerID == "" && g.Properties != nil {
			g.OwnerID = g.Properties.OwnerID
		}
		if i < len(r.MergedMembers) {
			for _, m := range r.MergedMembers[i] {
				if m.UserID == st.me.ID {
					g.myRoles = m.Roles
				}
			}
		}
		for _, m := range g.Members {
			if (m.User != nil && m.User.ID == st.me.ID) || m.UserID == st.me.ID {
				g.myRoles = m.Roles
			}
		}
		g.Members = nil
		st.addGuild(&g)
	}
	for i := range r.PrivateChannels {
		c := r.PrivateChannels[i]
		st.addDM(&c)
	}
	st.loadReadState(r.ReadState)
	st.readyAt = time.Now()
	st.connected = true
}

func (st *state) addGuild(g *guild) {
	if _, ok := st.guilds[g.ID]; !ok {
		st.order = append(st.order, g.ID)
	}
	st.guilds[g.ID] = g
	for i := range g.Channels {
		c := g.Channels[i]
		c.GuildID = g.ID
		st.channels[c.ID] = &c
	}
}

func (st *state) addDM(c *channel) {
	for _, u := range c.Recipients {
		st.users[u.ID] = u
		c.RecipientIDs = append(c.RecipientIDs, u.ID)
	}
	c.Recipients = nil
	st.channels[c.ID] = c
	st.dms[c.ID] = true
}

func (st *state) loadReadState(raw json.RawMessage) {
	var entries []readEntry
	if len(raw) > 0 && raw[0] == '[' {
		_ = json.Unmarshal(raw, &entries)
	} else {
		var v struct {
			Entries []readEntry `json:"entries"`
		}
		_ = json.Unmarshal(raw, &v)
		entries = v.Entries
	}
	for _, e := range entries {
		if e.Type == 0 {
			st.read[e.ID] = e
		}
	}
}

func (st *state) unread(c *channel) bool {
	if c.LastMessageID == "" {
		return false
	}
	e, ok := st.read[c.ID]
	if !ok {
		// Never-opened guild channels count as read, as in the real client; DMs do not.
		return st.dms[c.ID]
	}
	return snow(c.LastMessageID) > snow(e.last())
}

func (st *state) dmName(c *channel) string {
	if c.Name != "" {
		return c.Name
	}
	var names []string
	for _, id := range c.RecipientIDs {
		if u, ok := st.users[id]; ok {
			names = append(names, u.name())
		}
	}
	if len(names) == 0 {
		return "Ismeretlen"
	}
	return strings.Join(names, ", ")
}

func (st *state) channelTitle(c *channel) string {
	if st.dms[c.ID] {
		return st.dmName(c)
	}
	if g, ok := st.guilds[c.GuildID]; ok {
		return "#" + c.Name + " · " + g.Name
	}
	return "#" + c.Name
}

// Permission bits we need.
const (
	permAdmin       = 1 << 3
	permView        = 1 << 10
	permSend        = 1 << 11
	permReadHistory = 1 << 16
)

func parsePerm(s string) uint64 {
	n, _ := strconv.ParseUint(s, 10, 64)
	return n
}

// perms computes our permissions in a guild channel. When the data to do it is missing
// (no roles in READY) everything is allowed and Discord itself says no later.
func (st *state) perms(c *channel) uint64 {
	g, ok := st.guilds[c.GuildID]
	if !ok || len(g.Roles) == 0 {
		return ^uint64(0)
	}
	if g.OwnerID == st.me.ID {
		return ^uint64(0)
	}
	roles := map[string]uint64{}
	for _, r := range g.Roles {
		roles[r.ID] = parsePerm(r.Permissions)
	}
	p := roles[g.ID] // @everyone
	for _, r := range g.myRoles {
		p |= roles[r]
	}
	if p&permAdmin != 0 {
		return ^uint64(0)
	}
	isRole := func(o overwrite) bool {
		switch t := o.Type.(type) {
		case float64:
			return t == 0
		case string:
			return t == "role" || t == "0"
		}
		return true
	}
	ow := c.Overwrites
	if c.ParentID != "" && len(ow) == 0 {
		if parent, ok := st.channels[c.ParentID]; ok {
			ow = parent.Overwrites
		}
	}
	for _, o := range ow {
		if o.ID == g.ID && isRole(o) {
			p = p&^parsePerm(o.Deny) | parsePerm(o.Allow)
		}
	}
	mine := map[string]bool{}
	for _, r := range g.myRoles {
		mine[r] = true
	}
	var allow, deny uint64
	for _, o := range ow {
		if isRole(o) && mine[o.ID] {
			allow |= parsePerm(o.Allow)
			deny |= parsePerm(o.Deny)
		}
	}
	p = p&^deny | allow
	for _, o := range ow {
		if !isRole(o) && o.ID == st.me.ID {
			p = p&^parsePerm(o.Deny) | parsePerm(o.Allow)
		}
	}
	return p
}

func textChannel(t int) bool { return t == 0 || t == 5 }

// ---- views for the tablet (call with st.mu held) ----

type dmView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Group    bool   `json:"group"`
	Unread   bool   `json:"unread"`
	Mentions int    `json:"mentions"`
	Last     int64  `json:"last"`
}

type guildView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Unread   bool   `json:"unread"`
	Mentions int    `json:"mentions"`
}

func (st *state) homeView() map[string]any {
	dms := []dmView{}
	for id := range st.dms {
		c := st.channels[id]
		if c == nil || c.LastMessageID == "" {
			continue
		}
		dms = append(dms, dmView{
			ID: c.ID, Name: st.dmName(c), Group: c.Type == 3,
			Unread: st.unread(c), Mentions: st.read[c.ID].MentionCount,
			Last: snowTime(c.LastMessageID).Unix(),
		})
	}
	sort.Slice(dms, func(i, j int) bool { return dms[i].Last > dms[j].Last })
	if len(dms) > 80 {
		dms = dms[:80]
	}
	guilds := []guildView{}
	for _, id := range st.order {
		g := st.guilds[id]
		if g == nil {
			continue
		}
		v := guildView{ID: g.ID, Name: g.Name}
		for _, c := range g.Channels {
			ch := st.channels[c.ID]
			if ch == nil || !textChannel(ch.Type) || st.perms(ch)&permView == 0 {
				continue
			}
			v.Mentions += st.read[ch.ID].MentionCount
			if st.unread(ch) {
				v.Unread = true
			}
		}
		guilds = append(guilds, v)
	}
	return map[string]any{"me": st.me.name(), "dms": dms, "guilds": guilds, "rev": st.rev}
}

type channelView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Unread   bool   `json:"unread"`
	Mentions int    `json:"mentions"`
	CanSend  bool   `json:"canSend"`
}

func (st *state) guildView(id string) (map[string]any, bool) {
	g, ok := st.guilds[id]
	if !ok {
		return nil, false
	}
	type item struct {
		v        channelView
		catPos   int
		pos      int
		announce bool
	}
	var items []item
	for _, c := range g.Channels {
		ch := st.channels[c.ID]
		if ch == nil || !textChannel(ch.Type) {
			continue
		}
		p := st.perms(ch)
		if p&permView == 0 {
			continue
		}
		it := item{pos: ch.Position, catPos: -1}
		it.v = channelView{ID: ch.ID, Name: ch.Name, Unread: st.unread(ch),
			Mentions: st.read[ch.ID].MentionCount, CanSend: p&permSend != 0}
		if cat, ok := st.channels[ch.ParentID]; ok {
			it.v.Category = cat.Name
			it.catPos = cat.Position
		}
		items = append(items, it)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].catPos != items[j].catPos {
			return items[i].catPos < items[j].catPos
		}
		return items[i].pos < items[j].pos
	})
	out := []channelView{}
	for _, it := range items {
		out = append(out, it.v)
	}
	return map[string]any{"id": g.ID, "name": g.Name, "channels": out, "rev": st.rev}, true
}
