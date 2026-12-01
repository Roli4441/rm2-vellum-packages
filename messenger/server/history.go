package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waArmadilloBackupMessage"
	"go.mau.fi/whatsmeow/proto/waMsgApplication"
	waTypes "go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"go.mau.fi/mautrix-meta/pkg/messagix/securehistory"
)

// Encrypted chats keep no history on Meta's servers, except in Messenger's own encrypted
// backup ("secure storage"), which the 6-digit Messenger PIN unlocks. Once the PIN is given,
// this server is enrolled as a device of that backup and reads older messages from it.

var pinPattern = regexp.MustCompile(`^[0-9]{6}$`)

// checkHistoryBackup asks once per connection whether there is a backup to restore.
func (s *Session) checkHistoryBackup() {
	s.mu.Lock()
	cli, creds := s.cli, s.creds
	s.mu.Unlock()
	if cli == nil || creds == nil || creds.History != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := cli.GetSecureHistoryClient().GetBackup(ctx)
	if errors.Is(err, securehistory.ErrNoPINBackup) {
		s.log.Info().Msg("Account has no encrypted history backup")
	} else if err != nil {
		s.log.Warn().Err(err).Msg("Checking encrypted history backup failed")
	}
	s.mu.Lock()
	s.historyPIN = err == nil
	s.mu.Unlock()
}

// RestoreHistory enrolls this server in the account's encrypted history backup.
func (s *Session) RestoreHistory(ctx context.Context, pin string) error {
	if !pinPattern.MatchString(pin) {
		return errors.New("a PIN 6 számjegy")
	}
	s.mu.Lock()
	cli, creds, dev, me := s.cli, s.creds, s.device, s.me
	s.mu.Unlock()
	if cli == nil || creds == nil || dev == nil {
		return ErrNotReady
	}
	if creds.History != nil {
		return nil
	}
	h := cli.GetSecureHistoryClient()
	backup, err := h.GetBackup(ctx)
	if err != nil {
		return fmt.Errorf("nem található mentés: %w", err)
	}
	recovery, err := h.RecoverPIN(ctx, backup, []byte(pin))
	if err != nil {
		var recErr *securehistory.RecoveryError
		if errors.As(err, &recErr) && recErr.AttemptsRemaining != nil {
			return fmt.Errorf("hibás PIN, még %d próbálkozás maradt", *recErr.AttemptsRemaining)
		}
		return fmt.Errorf("a PIN ellenőrzése nem sikerült: %w", err)
	}
	virtual, err := h.GetVirtualDevice(ctx, backup, me, recovery.Code)
	if err != nil {
		return err
	}
	epochs, err := virtual.DeriveEpochs()
	if err != nil {
		return err
	}
	enrollment, err := virtual.PrepareDevice(backup.ID, h.RegistrationID, dev.IdentityKey, epochs)
	if err != nil {
		return err
	}
	device, err := h.AddDevice(ctx, enrollment)
	if err != nil {
		return fmt.Errorf("a szerver felvétele a mentéshez nem sikerült: %w", err)
	}
	if err = s.saveHistoryDevice(ctx, device); err != nil {
		return err
	}
	s.mu.Lock()
	s.historyPIN = false
	s.mu.Unlock()
	s.log.Info().Str("history_device", device.ID).Msg("Enrolled in encrypted history backup")
	return nil
}

func (s *Session) saveHistoryDevice(ctx context.Context, device *securehistory.Device) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.creds == nil {
		return ErrNotReady
	}
	s.creds.History = device
	return s.db.SetKV(ctx, credsKey, s.creds)
}

// fetchEncryptedHistory reads older messages of an encrypted chat from the backup.
func (s *Session) fetchEncryptedHistory(ctx context.Context, thread int64, group bool) {
	s.mu.Lock()
	cli, me := s.cli, s.me
	var device *securehistory.Device
	if s.creds != nil {
		device = s.creds.History
	}
	s.mu.Unlock()
	if cli == nil || device == nil || device.ID == "" {
		return
	}
	_, oldestTS, count := s.db.OldestMessage(ctx, thread)
	if count >= 30 {
		return
	}
	before := time.Now().Add(time.Minute).UnixMilli()
	if count > 0 {
		before = oldestTS
	}
	threadID := strconv.FormatInt(thread, 10)
	page, err := cli.GetSecureHistoryClient().FetchMessages(ctx, device, threadID, true, before, 50)
	if err != nil {
		s.log.Warn().Err(err).Int64("thread", thread).Msg("Fetching encrypted history failed")
		return
	}
	if page.Epochs != nil && len(page.Epochs.Edges) > 0 {
		newer, err := device.WithEpochs(page.Epochs)
		if err != nil {
			s.log.Warn().Err(err).Msg("Updating history epochs failed")
			return
		}
		if err = s.saveHistoryDevice(ctx, newer); err != nil {
			s.log.Warn().Err(err).Msg("Saving history epochs failed")
			return
		}
		device = newer
	}
	chat := waTypes.NewJID(threadID, waTypes.MessengerServer)
	if group {
		chat = waTypes.NewJID(threadID, waTypes.GroupServer)
	}
	for _, msg := range page.Decrypt(ctx, device, threadID, me, group) {
		if evt := archiveEvent(chat, me, msg); evt != nil {
			s.handleE2EEMessage(ctx, evt)
		}
	}
}

// archiveEvent turns a backup message into the same event a live encrypted message is.
// Edits and reactions (the "supplementals") are left out: the tablet shows the original text.
func archiveEvent(chat waTypes.JID, me int64, msg *securehistory.DecryptedMessage) *events.FBMessage {
	if msg == nil || msg.Message == nil || msg.Message.Message == nil {
		return nil
	}
	backup := msg.Message.Message
	payload, ok := backup.GetPayload().(*waArmadilloBackupMessage.BackupMessage_EncryptedTransportMessage)
	if !ok {
		return nil
	}
	var app waMsgApplication.MessageApplication
	if err := proto.Unmarshal(payload.EncryptedTransportMessage, &app); err != nil {
		return nil
	}
	decoded, err := whatsmeow.DecodeFBApplication(&app)
	if err != nil {
		return nil
	}
	meta := backup.GetMetadata()
	if meta.GetMessageID() == "" || meta.GetSenderID() == "" {
		return nil
	}
	decoded.Info = waTypes.MessageInfo{
		MessageSource: waTypes.MessageSource{
			Chat:     chat,
			Sender:   waTypes.NewJID(meta.GetSenderID(), waTypes.MessengerServer),
			IsFromMe: meta.GetSenderID() == strconv.FormatInt(me, 10),
			IsGroup:  chat.Server == waTypes.GroupServer,
		},
		ID:        meta.GetMessageID(),
		Timestamp: time.UnixMilli(msg.Message.TimestampMS),
	}
	return &decoded
}
