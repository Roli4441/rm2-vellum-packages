package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"go.mau.fi/util/exhttp"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waArmadilloApplication"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waConsumerApplication"
	"go.mau.fi/whatsmeow/proto/waMediaTransport"
	"go.mau.fi/whatsmeow/proto/waMsgApplication"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	waTypes "go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
	"maunium.net/go/mautrix/bridgev2"

	"go.mau.fi/mautrix-meta/pkg/messagix"
	"go.mau.fi/mautrix-meta/pkg/messagix/cookies"
	"go.mau.fi/mautrix-meta/pkg/messagix/httpclient"
	"go.mau.fi/mautrix-meta/pkg/messagix/methods"
	"go.mau.fi/mautrix-meta/pkg/messagix/securehistory"
	"go.mau.fi/mautrix-meta/pkg/messagix/socket"
	"go.mau.fi/mautrix-meta/pkg/messagix/table"
	"go.mau.fi/mautrix-meta/pkg/messagix/types"
)

// Creds is what a login leaves behind. Saved in the kv table, never logged.
type Creds struct {
	Platform   types.Platform       `json:"platform"`
	Cookies    *cookies.Cookies     `json:"cookies"`
	Native     *types.NativeSession `json:"native,omitempty"`
	WADeviceID uint16               `json:"wa_device_id,omitempty"`
	// History is the device enrolled in Messenger's encrypted history backup, after the PIN was given.
	History *securehistory.Device `json:"history,omitempty"`
}

const credsKey = "creds"

const (
	StateLoggedOut  = "logged_out"
	StateLogin      = "login"
	StateConnecting = "connecting"
	StateReady      = "ready"
	StateError      = "error"
)

// Session owns the one Messenger account: login, the unencrypted socket (messagix)
// and the end-to-end encrypted one (whatsmeow), and writes what they deliver to the Store.
type Session struct {
	db       *Store
	waStore  *sqlstore.Container
	log      zerolog.Logger
	platform types.Platform

	mu       sync.Mutex
	state    string
	errMsg   string
	step     *bridgev2.LoginStep
	loginCli *messagix.Client
	// The login flow's context (see StartLogin) and whether a step is running now.
	loginCtx  context.Context
	loginStop context.CancelFunc
	loginBusy bool
	creds     *Creds
	me        int64
	cli       *messagix.Client
	e2ee      *whatsmeow.Client
	device    *store.Device
	// historyPIN: the account has an encrypted history backup and the PIN has not been given yet.
	historyPIN bool
	// cancel stops the current connection attempt and its retries.
	cancel context.CancelFunc
}

// clientConfig is set by useProxy before anything talks to Meta.
var clientConfig = &messagix.Config{ClientSettings: exhttp.SensibleClientSettings}

// proxyAddr: all Meta traffic (HTTP, Lightspeed and E2EE sockets, media) goes through this SOCKS proxy,
// the tablet's home connection reached over its SSH tunnel. There is no direct fallback: when the
// tunnel is down, connecting fails, so Meta never sees the VM's own IP.
var proxyAddr string

func useProxy(addr string) error {
	settings, err := exhttp.SensibleClientSettings.WithProxy(addr)
	if err != nil {
		return err
	}
	clientConfig = &messagix.Config{ClientSettings: settings}
	proxyAddr = addr
	return nil
}

func NewSession(db *Store, log zerolog.Logger, platform types.Platform) (*Session, error) {
	wa := sqlstore.NewWithDB(db.db, "sqlite", waLog.Zerolog(log.With().Str("component", "wastore").Logger()))
	if err := wa.Upgrade(context.Background()); err != nil {
		return nil, fmt.Errorf("whatsmeow store upgrade: %w", err)
	}
	s := &Session{db: db, waStore: wa, log: log, platform: platform, state: StateLoggedOut}
	var creds Creds
	ok, err := db.GetKV(context.Background(), credsKey, &creds)
	if err != nil {
		return nil, fmt.Errorf("load creds: %w", err)
	}
	if ok && creds.Cookies != nil {
		creds.Cookies.Platform = creds.Platform
		s.creds = &creds
		s.me = creds.Cookies.GetUserID()
		s.startConnect()
	}
	return s, nil
}

type Status struct {
	State string              `json:"state"`
	Error string              `json:"error,omitempty"`
	Me    string              `json:"me,omitempty"`
	Step  *bridgev2.LoginStep `json:"step,omitempty"`
	E2EE  bool                `json:"e2ee"`
	// The current login step has a captcha image at /login/captcha.
	Captcha bool `json:"captcha,omitempty"`
	// Old encrypted messages can be restored with the Messenger PIN (POST /history/pin).
	HistoryPIN bool `json:"history_pin,omitempty"`
	// A login step is running; the tablet polls /state until it clears.
	Busy bool `json:"busy,omitempty"`
}

// CaptchaImage is the image of the captcha the current login step asks for.
func (s *Session) CaptchaImage() (data []byte, mime string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.captchaLocked()
}

func (s *Session) captchaLocked() ([]byte, string, bool) {
	if s.step == nil || s.step.UserInputParams == nil {
		return nil, "", false
	}
	for _, a := range s.step.UserInputParams.Attachments {
		if strings.HasPrefix(a.Info.MimeType, "image/") && len(a.Content) > 0 {
			return a.Content, a.Info.MimeType, true
		}
	}
	return nil, "", false
}

func (s *Session) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Status{State: s.state, Error: s.errMsg, E2EE: s.e2ee != nil && s.e2ee.IsConnected(), HistoryPIN: s.historyPIN, Busy: s.loginBusy}
	if s.step != nil {
		// Only what the tablet needs to draw the step. Attachments (the captcha image and audio)
		// stay out of the JSON; the image is served on its own at /login/captcha.
		st.Step = &bridgev2.LoginStep{Type: s.step.Type, StepID: s.step.StepID, Instructions: s.step.Instructions, DisplayAndWaitParams: s.step.DisplayAndWaitParams}
		if p := s.step.UserInputParams; p != nil {
			st.Step.UserInputParams = &bridgev2.LoginUserInputParams{Fields: p.Fields}
		}
		_, _, st.Captcha = s.captchaLocked()
	}
	if s.me != 0 {
		st.Me = s.db.contactName(context.Background(), s.me)
	}
	return st
}

func (s *Session) Me() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.me
}

// ---- Login ----

// StartLogin begins the Messenger Lite password flow, the same one the official app uses.
func (s *Session) StartLogin(ctx context.Context) error {
	s.mu.Lock()
	if s.creds != nil {
		s.mu.Unlock()
		return errors.New("már be vagy jelentkezve")
	}
	s.endLoginLocked()
	cli := messagix.NewClient(&cookies.Cookies{Platform: s.platform}, s.log.With().Str("component", "login").Logger(), clientConfig)
	// One context for the whole login: Facebook's "approve on your phone" poller keeps the
	// context of the step that started it and uses it in later steps, so it must outlive steps
	// and the tablet's requests. Ended on success, failure, cancel or logout.
	s.loginCtx, s.loginStop = context.WithTimeout(context.Background(), 15*time.Minute)
	s.loginCli, s.step, s.state, s.errMsg = cli, nil, StateLogin, ""
	s.mu.Unlock()
	return s.advanceLogin(nil)
}

func (s *Session) SubmitLogin(_ context.Context, input map[string]string) error {
	return s.advanceLogin(input)
}

func (s *Session) CancelLogin() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == StateLogin {
		s.endLoginLocked()
		s.state, s.errMsg = StateLoggedOut, ""
	}
}

// endLoginLocked drops the login flow; a step still running sees it is stale and stops.
func (s *Session) endLoginLocked() {
	if s.loginStop != nil {
		s.loginStop()
	}
	s.loginCli, s.step, s.loginCtx, s.loginStop, s.loginBusy = nil, nil, nil, nil, false
}

// advanceLogin runs login steps in the background; the tablet polls /state while Status.Busy is set.
func (s *Session) advanceLogin(input map[string]string) error {
	s.mu.Lock()
	cli, ctx := s.loginCli, s.loginCtx
	if cli == nil || ctx == nil {
		s.mu.Unlock()
		return errors.New("nincs folyamatban bejelentkezés")
	}
	if s.loginBusy {
		s.mu.Unlock()
		return errors.New("az előző lépés még folyamatban van")
	}
	s.loginBusy = true
	s.mu.Unlock()
	go s.runLogin(ctx, cli, input)
	return nil
}

func (s *Session) runLogin(ctx context.Context, cli *messagix.Client, input map[string]string) {
	for {
		step, newCookies, err := cli.MessengerLite.DoLoginSteps(ctx, input)
		input = nil
		s.mu.Lock()
		if s.loginCli != cli {
			s.mu.Unlock()
			return // cancelled or restarted meanwhile
		}
		if err != nil {
			s.log.Warn().Err(err).Msg("Login step failed")
			// A failed step leaves the flow in an unknown place, so the tablet starts over.
			s.endLoginLocked()
			s.state, s.errMsg = StateLoggedOut, loginErrorText(err)
			s.mu.Unlock()
			return
		}
		if step != nil {
			s.step = step
			if step.Type == bridgev2.LoginStepTypeDisplayAndWait {
				// Nothing to type (e.g. approve on the phone): keep waiting, still busy.
				s.mu.Unlock()
				continue
			}
			s.loginBusy = false
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
		s.finishLogin(cli, newCookies)
		return
	}
}

func (s *Session) finishLogin(cli *messagix.Client, newCookies *cookies.Cookies) {
	newCookies.Platform = s.platform
	creds := &Creds{Platform: s.platform, Cookies: newCookies, Native: cli.MessengerLite.GetNativeSession()}
	err := s.db.SetKV(context.Background(), credsKey, creds)
	s.mu.Lock()
	s.endLoginLocked()
	if err != nil {
		s.log.Err(err).Msg("Saving creds failed")
		s.state, s.errMsg = StateLoggedOut, "Mentési hiba a szerveren"
		s.mu.Unlock()
		return
	}
	s.creds, s.me = creds, newCookies.GetUserID()
	s.mu.Unlock()
	s.log.Info().Int64("fbid", s.me).Msg("Logged in")
	s.startConnect()
}

// LoginWithCookies takes over a facebook.com browser session (c_user, xs, datr, optionally fr and sb),
// for when Facebook refuses the password login. The cookies are checked by loading the inbox once.
func (s *Session) LoginWithCookies(ctx context.Context, values map[string]string) error {
	s.mu.Lock()
	loggedIn := s.creds != nil
	s.mu.Unlock()
	if loggedIn {
		return errors.New("már be vagy jelentkezve")
	}
	c := &cookies.Cookies{Platform: types.Facebook}
	vals := map[cookies.MetaCookieName]string{}
	for _, name := range []cookies.MetaCookieName{cookies.FBCookieXS, cookies.FBCookieCUser, cookies.MetaCookieDatr, cookies.FBCookieFR, cookies.FBCookieSB} {
		if v := strings.TrimSpace(values[string(name)]); v != "" {
			vals[name] = v
		}
	}
	c.UpdateValues(vals)
	if missing := c.GetMissingCookieNames(); len(missing) > 0 {
		return fmt.Errorf("hiányzó sütik: %v", missing)
	}
	cli := messagix.NewClient(c, s.log.With().Str("component", "cookie-login").Logger(), clientConfig)
	user, _, err := cli.LoadMessagesPage(ctx)
	if err != nil {
		s.log.Warn().Err(err).Msg("Cookie login failed")
		return fmt.Errorf("a Facebook nem fogadta el a sütiket: %w", err)
	}
	if user.GetFBID() != c.GetUserID() {
		return errors.New("a sütik nem ehhez a fiókhoz tartoznak")
	}
	creds := &Creds{Platform: types.Facebook, Cookies: c}
	if err = s.db.SetKV(ctx, credsKey, creds); err != nil {
		return err
	}
	s.mu.Lock()
	s.endLoginLocked()
	s.creds, s.me = creds, user.GetFBID()
	s.mu.Unlock()
	s.log.Info().Int64("fbid", s.me).Msg("Logged in with browser cookies")
	s.startConnect()
	return nil
}

func loginErrorText(err error) string {
	msg := err.Error()
	if len(msg) > 300 {
		msg = msg[:300]
	}
	return "Sikertelen bejelentkezés: " + msg
}

func (s *Session) Logout(ctx context.Context) error {
	s.mu.Lock()
	s.stopLocked()
	s.endLoginLocked()
	s.creds, s.me, s.loginCli, s.step, s.state, s.errMsg = nil, 0, nil, nil, StateLoggedOut, ""
	s.historyPIN = false
	s.mu.Unlock()
	forgetHistoryFetches()
	return s.db.Wipe(ctx)
}

// ---- Connection ----

func (s *Session) stopLocked() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	// Disconnect in the background: both clients may call our event handlers, which take s.mu.
	if e2ee := s.e2ee; e2ee != nil {
		go e2ee.Disconnect()
		s.e2ee = nil
	}
	if cli := s.cli; cli != nil {
		go cli.Disconnect()
		s.cli = nil
	}
	s.device = nil
}

// startConnect drops any current connection and connects again in the background, retrying with backoff.
func (s *Session) startConnect() {
	s.mu.Lock()
	if s.creds == nil { // a delayed reconnect after logout: stay logged out
		s.mu.Unlock()
		return
	}
	s.stopLocked()
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.state, s.errMsg = StateConnecting, ""
	s.mu.Unlock()
	go s.connectLoop(ctx)
}

func (s *Session) connectLoop(ctx context.Context) {
	for attempt := 0; ctx.Err() == nil; attempt++ {
		err := s.connect(ctx)
		if err == nil {
			return
		}
		s.log.Err(err).Int("attempt", attempt).Msg("Connect failed")
		if isLoggedOutError(err) {
			s.mu.Lock()
			s.stopLocked()
			s.creds, s.me, s.state = nil, 0, StateLoggedOut
			s.errMsg = "A Facebook kiléptetett, jelentkezz be újra"
			s.historyPIN = false
			s.mu.Unlock()
			forgetHistoryFetches()
			_ = s.db.Wipe(context.Background())
			return
		}
		s.mu.Lock()
		s.state, s.errMsg = StateError, "Nem sikerült csatlakozni: "+err.Error()
		s.mu.Unlock()
		// 10 s, 20 s, ... up to 5 minutes; the shift is capped so it can't overflow after hours of retries.
		wait := time.Duration(min(1<<min(attempt, 5), 30)) * 10 * time.Second
		select {
		case <-time.After(wait):
		case <-ctx.Done():
		}
	}
}

func isLoggedOutError(err error) bool {
	return errors.Is(err, httpclient.ErrTokenInvalidated) || errors.Is(err, httpclient.ErrUserIDIsZero) ||
		errors.Is(err, httpclient.ErrCheckpointRequired) || errors.Is(err, httpclient.ErrConsentRequired)
}

func (s *Session) connect(ctx context.Context) error {
	s.mu.Lock()
	creds := s.creds
	s.mu.Unlock()
	if creds == nil {
		return nil
	}
	cli := messagix.NewClient(creds.Cookies, s.log.With().Str("component", "messagix").Logger(), clientConfig)
	cli.MessengerLite.SetNativeSession(creds.Native)
	cli.SetEventHandler(s.handleMetaEvent)
	user, initial, err := cli.LoadMessagesPage(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if ctx.Err() != nil {
		s.mu.Unlock()
		return nil
	}
	s.cli = cli
	s.me = user.GetFBID()
	s.mu.Unlock()
	_ = s.db.SetContact(ctx, user.GetFBID(), user.GetName())
	s.handleTable(ctx, initial)
	if err = cli.Connect(ctx); err != nil {
		s.mu.Lock()
		if s.cli == cli { // a newer connect may already have put its own client here
			s.cli = nil
		}
		s.mu.Unlock()
		cli.Disconnect()
		return err
	}
	return nil
}

func (s *Session) handleMetaEvent(ctx context.Context, rawEvt any) {
	switch evt := rawEvt.(type) {
	case *table.LSTable:
		s.handleTable(ctx, evt)
		if cli := s.client(); cli != nil {
			cli.PostHandlePublishResponse(evt)
		}
	case *messagix.ConnectedEvent:
		s.log.Info().Msg("Connected to Meta socket")
		s.setReady()
		go s.connectE2EE()
	case *messagix.ReconnectedEvent:
		s.setReady()
	case *messagix.TransientDisconnectEvent:
		s.log.Warn().Err(evt.Err).Msg("Meta socket disconnected, it reconnects by itself")
		if errors.Is(evt.Err, messagix.ErrFatalSocketSyncError) {
			go s.startConnect()
		}
	case *messagix.PermanentErrorEvent:
		s.log.Err(evt.Err).Msg("Meta socket failed permanently, reconnecting from scratch")
		s.mu.Lock()
		s.state, s.errMsg = StateError, "A kapcsolat megszakadt, újracsatlakozás…"
		s.mu.Unlock()
		go func() {
			time.Sleep(time.Minute)
			s.startConnect()
		}()
	}
}

func (s *Session) setReady() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cli != nil {
		s.state, s.errMsg = StateReady, ""
	}
}

func (s *Session) client() *messagix.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cli
}

// ---- E2EE ----

func (s *Session) connectE2EE() {
	err := s.tryConnectE2EE()
	if errors.Is(err, messagix.ErrICDCUnauthorized) {
		s.log.Warn().Err(err).Msg("E2EE registration unauthorized, reloading tokens")
		go s.reconnectForE2EE()
		return
	}
	if err != nil {
		s.log.Err(err).Msg("E2EE connect failed")
		s.mu.Lock()
		if s.state == StateReady {
			s.errMsg = "A titkosított chatek nem érhetők el: " + err.Error()
		}
		s.mu.Unlock()
	}
}

// e2eeMu keeps two E2EE connects from registering two devices. The network calls run
// without s.mu held, because whatsmeow's event handler takes s.mu.
var e2eeMu sync.Mutex

func (s *Session) tryConnectE2EE() error {
	e2eeMu.Lock()
	defer e2eeMu.Unlock()
	ctx := context.Background()
	s.mu.Lock()
	mcli, creds, me, existing, dev := s.cli, s.creds, s.me, s.e2ee, s.device
	s.mu.Unlock()
	if mcli == nil || creds == nil {
		return nil
	}
	if existing != nil {
		if !existing.IsConnected() {
			return existing.Connect()
		}
		return nil
	}
	if dev == nil && creds.WADeviceID != 0 {
		var err error
		dev, err = s.waStore.GetDevice(ctx, waTypes.JID{User: strconv.FormatInt(me, 10), Device: creds.WADeviceID, Server: waTypes.MessengerServer})
		if err != nil {
			return fmt.Errorf("load device: %w", err)
		}
	}
	isNew := dev == nil
	if isNew {
		dev = s.waStore.NewDevice()
		if creds.Native != nil {
			dev.FacebookUUID = creds.Native.DeviceID
		} else if id := mcli.MessengerLite.GetSuggestedDeviceID(); id != uuid.Nil {
			dev.FacebookUUID = id
		}
	}
	mcli.SetDevice(dev)
	if isNew {
		s.log.Info().Msg("Registering new E2EE device")
		if err := mcli.RegisterE2EE(ctx, me); err != nil {
			return fmt.Errorf("register device: %w", err)
		}
		if err := dev.Save(ctx); err != nil {
			return fmt.Errorf("save device: %w", err)
		}
		s.mu.Lock()
		creds.WADeviceID = dev.ID.Device
		err := s.db.SetKV(ctx, credsKey, creds)
		s.mu.Unlock()
		if err != nil {
			return fmt.Errorf("save creds: %w", err)
		}
	}
	cli, err := mcli.PrepareE2EEClient()
	if err != nil {
		return err
	}
	// whatsmeow only knows socks5://; Go's SOCKS5 dialer sends host names to the proxy either way.
	if err = cli.SetProxyAddress(strings.Replace(proxyAddr, "socks5h://", "socks5://", 1)); err != nil {
		return fmt.Errorf("e2ee proxy: %w", err)
	}
	cli.AddEventHandler(s.handleE2EEEvent)
	s.mu.Lock()
	if s.cli != mcli {
		// Reconnected meanwhile; that connection starts its own E2EE client.
		s.mu.Unlock()
		return nil
	}
	s.e2ee, s.device = cli, dev
	s.mu.Unlock()
	return cli.Connect()
}

// resetE2EE throws the device away and registers a new one; used when Meta no longer accepts it.
// A new device can only be registered with fresh page tokens (otherwise Meta answers ICDC 401),
// so this drops the device and reconnects from scratch, the way the mautrix-meta bridge does.
func (s *Session) resetE2EE() {
	s.mu.Lock()
	if e2ee := s.e2ee; e2ee != nil {
		go e2ee.Disconnect()
		s.e2ee = nil
	}
	if s.device != nil {
		_ = s.device.Delete(context.Background())
		s.device = nil
	}
	if s.creds != nil {
		s.creds.WADeviceID = 0
		// The history enrollment belongs to the dropped device's keys.
		s.creds.History = nil
		if err := s.db.SetKV(context.Background(), credsKey, s.creds); err != nil {
			s.log.Err(err).Msg("Saving creds after E2EE reset failed")
		}
	}
	s.mu.Unlock()
	s.reconnectForE2EE()
}

// lastE2EEReconnect keeps a device that Meta keeps refusing from looping full reconnects.
var lastE2EEReconnect time.Time

func (s *Session) reconnectForE2EE() {
	s.mu.Lock()
	wait := time.Until(lastE2EEReconnect.Add(5 * time.Minute))
	lastE2EEReconnect = time.Now().Add(max(wait, 0))
	s.mu.Unlock()
	if wait > 0 {
		s.log.Warn().Stringer("wait", wait).Msg("Delaying full reconnect for E2EE")
		time.Sleep(wait)
	}
	s.log.Info().Msg("Full reconnect to set up E2EE again")
	s.startConnect()
}

func (s *Session) handleE2EEEvent(rawEvt any) {
	ctx := context.Background()
	switch evt := rawEvt.(type) {
	case *events.FBMessage:
		s.handleE2EEMessage(ctx, evt)
	case *events.UndecryptableMessage:
		if evt.DecryptFailMode == events.DecryptFailHide {
			return
		}
		thread := jidThread(evt.Info.Chat)
		s.ensureE2EEThread(ctx, evt.Info.Chat)
		_ = s.db.PutMessage(ctx, Message{Thread: thread, ID: evt.Info.ID, Sender: jidUser(evt.Info.Sender), Text: "[Ezt az üzenetet nem sikerült visszafejteni, nézd meg a telefonon]", TS: evt.Info.Timestamp.UnixMilli()}, !evt.Info.IsFromMe)
	case *events.Connected:
		s.log.Info().Msg("Connected to E2EE socket")
		s.mu.Lock()
		if s.state == StateReady {
			s.errMsg = ""
		}
		s.mu.Unlock()
		go s.checkHistoryBackup()
	case *events.LoggedOut:
		s.log.Warn().Any("reason", evt.Reason).Msg("E2EE device logged out, registering a new one")
		go s.resetE2EE()
	case *events.ConnectFailure:
		s.log.Warn().Any("reason", evt.Reason).Msg("E2EE connect failure")
		if evt.Reason == events.ConnectFailureNotFound || evt.Reason == events.ConnectFailureClientUnknown {
			go s.resetE2EE()
		}
	case *events.CATRefreshError:
		s.log.Warn().Err(evt.Error).Msg("CAT refresh failed, reconnecting")
		go s.startConnect()
	}
}

func jidUser(jid waTypes.JID) int64 {
	id, _ := strconv.ParseInt(jid.User, 10, 64)
	return id
}

func jidThread(chat waTypes.JID) int64 { return jidUser(chat) }

func (s *Session) ensureE2EEThread(ctx context.Context, chat waTypes.JID) {
	typ := table.ENCRYPTED_OVER_WA_ONE_TO_ONE
	if chat.Server == waTypes.GroupServer {
		typ = table.ENCRYPTED_OVER_WA_GROUP
	}
	_ = s.db.EnsureThread(ctx, jidThread(chat), int64(typ))
}

func (s *Session) handleE2EEMessage(ctx context.Context, evt *events.FBMessage) {
	thread := jidThread(evt.Info.Chat)
	sender := jidUser(evt.Info.Sender)
	ts := evt.Info.Timestamp.UnixMilli()
	var text string
	var media []MediaRef
	switch msg := evt.Message.(type) {
	case *waConsumerApplication.ConsumerApplication:
		payload := msg.GetPayload()
		if revoke := payload.GetApplicationData().GetRevoke(); revoke != nil {
			_ = s.db.EditMessage(ctx, revoke.GetKey().GetID(), "[Visszavont üzenet]")
			return
		}
		content := payload.GetContent()
		if content == nil {
			return
		}
		switch c := content.GetContent().(type) {
		case *waConsumerApplication.ConsumerApplication_Content_EditMessage:
			_ = s.db.EditMessage(ctx, c.EditMessage.GetKey().GetID(), c.EditMessage.GetMessage().GetText())
			return
		case *waConsumerApplication.ConsumerApplication_Content_ReactionMessage:
			return
		}
		text, media = consumerContent(content)
	case *waArmadilloApplication.Armadillo:
		content := msg.GetPayload().GetContent()
		if content == nil {
			return
		}
		if gallery := content.GetImageGalleryMessage(); gallery != nil {
			if images, err := gallery.Decode(); err == nil {
				for _, img := range images {
					media = appendWA(media, img.GetIntegral().GetTransport())
				}
			}
		}
		if ext := content.GetExtendedContentMessage(); ext != nil {
			text = ext.GetMessageText()
			for _, cta := range ext.GetCtas() {
				if u := cta.GetNativeURL(); strings.HasPrefix(u, "https://") && !strings.Contains(text, u) {
					text = strings.TrimSpace(text + "\n" + u)
				}
			}
		}
		if text == "" && len(media) == 0 {
			text = "[Melléklet, a telefonon nézhető meg]"
		}
	default:
		return
	}
	if text == "" && len(media) == 0 {
		return
	}
	s.ensureE2EEThread(ctx, evt.Info.Chat)
	_ = s.db.PutMedia(ctx, thread, evt.Info.ID, media)
	_ = s.db.PutMessage(ctx, Message{Thread: thread, ID: evt.Info.ID, Sender: sender, Text: text, TS: ts, Images: len(media)}, !evt.Info.IsFromMe)
}

// appendWA keeps an encrypted picture's transport, which /media later downloads and decrypts.
func appendWA(media []MediaRef, transport *waMediaTransport.WAMediaTransport) []MediaRef {
	if transport.GetIntegral().GetDirectPath() == "" {
		return media
	}
	data, err := proto.Marshal(transport)
	if err != nil {
		return media
	}
	return append(media, MediaRef{WA: data})
}

// consumerContent is a message's text and pictures. A picture's caption is the text.
func consumerContent(content *waConsumerApplication.ConsumerApplication_Content) (string, []MediaRef) {
	switch c := content.GetContent().(type) {
	case *waConsumerApplication.ConsumerApplication_Content_ImageMessage:
		if t, err := c.ImageMessage.Decode(); err == nil {
			if media := appendWA(nil, t.GetIntegral().GetTransport()); len(media) > 0 {
				return c.ImageMessage.GetCaption().GetText(), media
			}
		}
	case *waConsumerApplication.ConsumerApplication_Content_StickerMessage:
		if t, err := c.StickerMessage.Decode(); err == nil {
			if media := appendWA(nil, t.GetIntegral().GetTransport()); len(media) > 0 {
				return "", media
			}
		}
	}
	return consumerText(content), nil
}

func consumerText(content *waConsumerApplication.ConsumerApplication_Content) string {
	withCaption := func(label string, caption *waCommon.MessageText) string {
		if t := caption.GetText(); t != "" {
			return label + " " + t
		}
		return label
	}
	switch c := content.GetContent().(type) {
	case *waConsumerApplication.ConsumerApplication_Content_MessageText:
		return c.MessageText.GetText()
	case *waConsumerApplication.ConsumerApplication_Content_ExtendedTextMessage:
		return c.ExtendedTextMessage.GetText().GetText()
	case *waConsumerApplication.ConsumerApplication_Content_ImageMessage:
		return withCaption("[Kép]", c.ImageMessage.GetCaption())
	case *waConsumerApplication.ConsumerApplication_Content_VideoMessage:
		return withCaption("[Videó]", c.VideoMessage.GetCaption())
	case *waConsumerApplication.ConsumerApplication_Content_StickerMessage:
		return "[Matrica]"
	case *waConsumerApplication.ConsumerApplication_Content_AudioMessage:
		return "[Hangüzenet]"
	case *waConsumerApplication.ConsumerApplication_Content_DocumentMessage:
		return "[Fájl: " + c.DocumentMessage.GetFileName() + "]"
	case *waConsumerApplication.ConsumerApplication_Content_LocationMessage:
		return "[Hely] " + c.LocationMessage.GetLocation().GetName()
	case *waConsumerApplication.ConsumerApplication_Content_ViewOnceMessage:
		return "[Egyszer megtekinthető média]"
	default:
		return "[Nem támogatott üzenet, a telefonon nézhető meg]"
	}
}

// ---- Unencrypted socket tables ----

func (s *Session) handleTable(ctx context.Context, tbl *table.LSTable) {
	if tbl == nil {
		return
	}
	db := s.db
	for _, m := range tbl.LSVerifyHybridThreadExists {
		_ = db.MapThread(ctx, m.ThreadKey, m.ThreadJID)
	}
	for _, m := range tbl.LSUpdateThreadAuthorityAndMappingWithOTIDFromJID {
		_ = db.MapThread(ctx, m.ThreadKey, m.ThreadJID)
	}
	for _, c := range tbl.LSDeleteThenInsertContact {
		_ = db.SetContact(ctx, c.GetFBID(), c.GetName())
	}
	for _, c := range tbl.LSVerifyContactRowExists {
		_ = db.SetContact(ctx, c.GetFBID(), c.GetName())
	}
	for _, t := range tbl.LSDeleteThenInsertThread {
		_ = db.UpsertThread(ctx, ThreadUpdate{ID: db.ThreadID(ctx, t.ThreadKey), Name: t.ThreadName, Type: int64(t.ThreadType), Snippet: t.Snippet, LastTS: t.LastActivityTimestampMs, ReadTS: t.LastReadWatermarkTimestampMs})
	}
	for _, t := range tbl.LSUpdateOrInsertThread {
		_ = db.UpsertThread(ctx, ThreadUpdate{ID: db.ThreadID(ctx, t.ThreadKey), Name: t.ThreadName, Type: int64(t.ThreadType), Snippet: t.Snippet, LastTS: t.LastActivityTimestampMs, ReadTS: t.LastReadWatermarkTimestampMs})
	}
	for _, t := range tbl.LSSyncUpdateThreadName {
		_ = db.RenameThread(ctx, db.ThreadID(ctx, t.ThreadKey), t.ThreadName)
	}
	for _, p := range tbl.LSAddParticipantIdToGroupThread {
		_ = db.AddMember(ctx, db.ThreadID(ctx, p.ThreadKey), p.ContactId)
	}
	for _, p := range tbl.LSRemoveParticipantFromThread {
		_ = db.RemoveMember(ctx, db.ThreadID(ctx, p.ThreadKey), p.ParticipantId)
	}
	for _, r := range tbl.LSMarkThreadRead {
		_ = db.MarkRead(ctx, db.ThreadID(ctx, r.ThreadKey), r.LastReadWatermarkTimestampMs)
	}
	for _, r := range tbl.LSMarkThreadReadV2 {
		_ = db.MarkRead(ctx, db.ThreadID(ctx, r.ThreadKey), r.LastReadWatermarkTimestampMs)
	}
	for _, t := range tbl.LSDeleteThread {
		_ = db.DeleteThread(ctx, db.ThreadID(ctx, t.ThreadKey))
	}

	me := s.Me()
	upserts, inserts := tbl.WrapMessages()
	put := func(m *table.WrappedMessage) {
		text, media := wrappedContent(m)
		if text == "" && len(media) == 0 {
			return
		}
		thread := db.ThreadID(ctx, m.ThreadKey)
		_ = db.PutMedia(ctx, thread, m.MessageId, media)
		_ = db.PutMessage(ctx, Message{Thread: thread, ID: m.MessageId, Sender: m.SenderId, Text: text, TS: m.TimestampMs, Images: len(media)}, m.SenderId != me)
	}
	for _, up := range upserts {
		for _, m := range up.Messages {
			put(m)
		}
	}
	for _, m := range inserts {
		put(m)
	}
	for _, e := range tbl.LSEditMessage {
		_ = db.EditMessage(ctx, e.MessageID, e.Text)
	}
	for _, d := range tbl.LSDeleteMessage {
		_ = db.DeleteMessage(ctx, db.ThreadID(ctx, d.ThreadKey), d.MessageId)
	}
}

// wrappedContent is an unencrypted message's text and pictures (images and stickers by URL).
func wrappedContent(m *table.WrappedMessage) (string, []MediaRef) {
	if m.IsUnsent {
		return "[Visszavont üzenet]", nil
	}
	parts := []string{}
	var media []MediaRef
	if m.Text != "" {
		parts = append(parts, m.Text)
	}
	for _, b := range m.BlobAttachments {
		if u := imageURL(b.PreviewUrl, b.PreviewUrlMimeType, b.PlayableUrl, b.PlayableUrlMimeType, b.AttachmentMimeType); u != "" {
			media = append(media, MediaRef{URL: u})
		} else {
			parts = append(parts, "[Fájl vagy videó, a telefonon nézhető meg]")
		}
	}
	for _, a := range m.Attachments {
		if u := imageURL(a.PreviewUrl, a.PreviewUrlMimeType, a.PlayableUrl, a.PlayableUrlMimeType, a.AttachmentMimeType); u != "" {
			media = append(media, MediaRef{URL: u})
		} else {
			parts = append(parts, "[Melléklet]")
		}
	}
	for _, st := range m.Stickers {
		if u := imageURL(st.PreviewUrl, st.PreviewUrlMimeType, st.PlayableUrl, st.PlayableUrlMimeType, ""); u != "" {
			media = append(media, MediaRef{URL: u})
		} else {
			parts = append(parts, "[Matrica]")
		}
	}
	for _, x := range m.XMAAttachments {
		if x.TitleText != "" {
			parts = append(parts, "["+x.TitleText+"]")
		} else {
			parts = append(parts, "[Megosztott tartalom]")
		}
	}
	return strings.Join(parts, "\n"), media
}

// imageURL picks the smaller preview of an image attachment, or "" when it is not an image.
func imageURL(preview, previewMime, full, fullMime, mime string) string {
	isImage := func(m string) bool { return strings.HasPrefix(m, "image/") }
	switch {
	case preview != "" && (isImage(previewMime) || (previewMime == "" && isImage(mime))):
		return preview
	case full != "" && (isImage(fullMime) || (fullMime == "" && isImage(mime))):
		return full
	}
	return ""
}

// ---- Actions from the tablet ----

var ErrNotReady = errors.New("nincs kapcsolat a Messengerrel")

// FetchOlder asks the unencrypted socket for older messages of a thread. Encrypted chats have no server-side history.
// lastHistoryFetch: the tablet re-reads an open chat every 30 s; asking Meta for history
// each time would be needless traffic, so a thread's history is fetched at most every 10 minutes.
var (
	lastHistoryFetch   = map[int64]time.Time{}
	lastHistoryFetchMu sync.Mutex
)

func (s *Session) FetchOlder(ctx context.Context, thread int64) {
	cli := s.client()
	if cli == nil {
		return
	}
	lastHistoryFetchMu.Lock()
	recent := time.Since(lastHistoryFetch[thread]) < 10*time.Minute
	if !recent {
		lastHistoryFetch[thread] = time.Now()
	}
	lastHistoryFetchMu.Unlock()
	if recent {
		return
	}
	typ, ok := s.db.ThreadType(ctx, thread)
	if !ok {
		return
	}
	if table.ThreadType(typ).IsWhatsApp() {
		s.fetchEncryptedHistory(ctx, thread, table.ThreadType(typ) == table.ENCRYPTED_OVER_WA_GROUP)
		return
	}
	oldestID, oldestTS, count := s.db.OldestMessage(ctx, thread)
	if count >= 30 || oldestID == "" {
		return
	}
	resp, err := cli.ExecuteTasks(ctx, &socket.FetchMessagesTask{
		ThreadKey:            s.db.FBKey(ctx, thread),
		Direction:            0,
		ReferenceTimestampMs: oldestTS,
		ReferenceMessageId:   oldestID,
		SyncGroup:            1,
		Cursor:               cli.GetCursor(1),
	})
	if err != nil {
		s.log.Warn().Err(err).Int64("thread", thread).Msg("Fetching older messages failed")
		return
	}
	s.handleTable(ctx, resp)
}

func (s *Session) Send(ctx context.Context, thread int64, text string) error {
	s.mu.Lock()
	cli, e2ee, me := s.cli, s.e2ee, s.me
	s.mu.Unlock()
	if cli == nil {
		return ErrNotReady
	}
	typ, ok := s.db.ThreadType(ctx, thread)
	if !ok {
		return errors.New("nincs ilyen beszélgetés")
	}
	otid := methods.GenerateEpochID()
	otidStr := strconv.FormatInt(otid, 10)
	if table.ThreadType(typ).IsWhatsApp() {
		if e2ee == nil || !e2ee.IsConnected() {
			return errors.New("a titkosított chatek most nem érhetők el, próbáld újra később")
		}
		server := waTypes.MessengerServer
		if table.ThreadType(typ) == table.ENCRYPTED_OVER_WA_GROUP {
			server = waTypes.GroupServer
		}
		msg := &waConsumerApplication.ConsumerApplication{
			Payload: &waConsumerApplication.ConsumerApplication_Payload{
				Payload: &waConsumerApplication.ConsumerApplication_Payload_Content{
					Content: &waConsumerApplication.ConsumerApplication_Content{
						Content: &waConsumerApplication.ConsumerApplication_Content_MessageText{
							MessageText: &waCommon.MessageText{Text: &text},
						},
					},
				},
			},
		}
		resp, err := e2ee.SendFBMessage(ctx, waTypes.NewJID(strconv.FormatInt(thread, 10), server), msg, &waMsgApplication.MessageApplication_Metadata{}, whatsmeow.SendRequestExtra{ID: otidStr})
		if err != nil {
			return err
		}
		return s.db.PutMessage(ctx, Message{Thread: thread, ID: otidStr, Sender: me, Text: text, TS: resp.Timestamp.UnixMilli()}, false)
	}
	if err := cli.WaitUntilCanSendMessages(ctx, 15*time.Second); err != nil {
		return ErrNotReady
	}
	resp, err := cli.ExecuteTasks(ctx, &socket.SendMessageTask{
		ThreadId:         s.db.FBKey(ctx, thread),
		Otid:             otid,
		Source:           table.MESSENGER_INBOX_IN_THREAD,
		InitiatingSource: table.FACEBOOK_INBOX,
		SendType:         table.TEXT,
		SyncGroup:        1,
		Text:             text,
	})
	if err != nil {
		return err
	}
	msgID := ""
	if resp != nil {
		for _, r := range resp.LSReplaceOptimsiticMessage {
			if r.OfflineThreadingId == otidStr {
				msgID = r.MessageId
			}
		}
		if msgID == "" {
			for _, f := range resp.LSMarkOptimisticMessageFailed {
				return errors.New("a Facebook elutasította: " + f.Message)
			}
		}
		s.handleTable(ctx, resp)
	}
	if msgID == "" {
		msgID = otidStr
	}
	return s.db.PutMessage(ctx, Message{Thread: thread, ID: msgID, Sender: me, Text: text, TS: time.Now().UnixMilli()}, false)
}

type kind struct{ encrypted, group bool }

func threadKind(typ int64) kind {
	tt := table.ThreadType(typ)
	return kind{encrypted: tt.IsWhatsApp(), group: tt != table.UNKNOWN_THREAD_TYPE && !tt.IsOneToOne()}
}

// forgetHistoryFetches: after logout the next account starts with no "asked recently" marks.
func forgetHistoryFetches() {
	lastHistoryFetchMu.Lock()
	lastHistoryFetch = map[int64]time.Time{}
	lastHistoryFetchMu.Unlock()
}
