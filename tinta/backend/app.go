package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Frontend <-> backend message types. Keep in sync with ui/main.qml.
const (
	msgRefresh = 1   // frontend: fetch now
	msgLogin   = 2   // frontend: credentials as JSON
	msgLogout  = 4   // frontend: forget the account and its data
	msgState   = 100 // backend: {"status", "error", "view"}
)

type stateMessage struct {
	Status string          `json:"status"` // logged_out, logging_in, syncing, ready, error, login_expired
	Error  string          `json:"error,omitempty"`
	View   json.RawMessage `json:"view,omitempty"`
}

type app struct {
	store     store
	sink      func(uint32, string) error
	mu        sync.Mutex
	now       func() time.Time
	loggingIn atomic.Bool
}

// login replaces the account with a fresh one from the credentials. A failed
// try leaves everything as it was, so an expired login keeps its data shown.
func (a *app) login(ctx context.Context, contents string) {
	if !a.loggingIn.CompareAndSwap(false, true) {
		return
	}
	defer a.loggingIn.Store(false)
	var cred credentials
	_ = json.Unmarshal([]byte(contents), &cred)
	// The whole address is fine too: pelda-gimi.e-kreta.hu is pelda-gimi.
	cred.Institute = strings.ToLower(strings.TrimSpace(cred.Institute))
	cred.Institute = strings.TrimPrefix(strings.TrimPrefix(cred.Institute, "https://"), "http://")
	cred.Institute = strings.TrimSuffix(strings.TrimSuffix(cred.Institute, "/"), ".e-kreta.hu")
	cred.Username = strings.TrimSpace(cred.Username)
	if cred.Institute == "" || cred.Username == "" || cred.Password == "" {
		a.loginFailed("Add meg az iskolát, a felhasználónevet és a jelszót.")
		return
	}
	a.publish("logging_in", "", "")
	acc, err := login(ctx, a.store.hosts(), cred)
	switch {
	case errors.Is(err, errBadLogin):
		a.loginFailed("Hibás iskola, felhasználónév vagy jelszó.")
	case errors.Is(err, errNotStudent):
		a.loginFailed("Ez nem diákfiók. A Tinta csak diákoknak készült.")
	case err != nil:
		a.loginFailed("Nem sikerült belépni. Van Wi-Fi?")
	default:
		if err := a.adopt(acc); err != nil {
			a.loginFailed("Nem sikerült menteni a belépést.")
			return
		}
		a.sync(ctx)
	}
}

func (a *app) loginFailed(text string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if acc, err := a.store.loadAccount(); err == nil && acc != nil {
		a.publish("login_expired", text, a.store.loadCache())
		return
	}
	a.publish("logged_out", text, "")
}

// adopt replaces the account. The old cache may belong to someone else.
func (a *app) adopt(acc *account) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.store.saveAccount(acc); err != nil {
		return err
	}
	return a.store.clearCache()
}

// fetchView does a full sync: one token refresh, then every list.
func (a *app) fetchView(ctx context.Context, acc *account) (string, error) {
	client := newKretaClient(acc, a.store, a.now)
	now := a.now()
	monday := shownWeek(now)
	today := localDate(now)
	weekRange := url.Values{"datumTol": {localDate(monday)}, "datumIg": {localDate(monday.AddDate(0, 0, 6))}}
	since := url.Values{"datumTol": {localDate(now.AddDate(0, 0, -14))}}
	nextMonday := monday.AddDate(0, 0, 7)
	nextRange := url.Values{"datumTol": {localDate(nextMonday)}, "datumIg": {localDate(nextMonday.AddDate(0, 0, 6))}}
	weeks := url.Values{"orarendElemKezdoNapDatuma": {localDate(monday)}, "orarendElemVegNapDatuma": {localDate(nextMonday.AddDate(0, 0, 6))}}

	var (
		student  rawStudent
		lessons  []rawLesson
		upcoming []rawLesson // the week after the shown one
		grades   []rawGrade
		homework []rawHomework
		exams    []rawExam
		school   []rawSchoolWeek
		absences []rawAbsence
		calendar []rawSchoolDay
	)
	calls := []struct {
		path  string
		query url.Values
		out   any
	}{
		{"/ellenorzo/V3/Sajat/TanuloAdatlap", nil, &student},
		{"/ellenorzo/V3/Sajat/OrarendElemek", weekRange, &lessons},
		{"/ellenorzo/V3/Sajat/OrarendElemek", nextRange, &upcoming},
		{"/ellenorzo/V3/Sajat/Ertekelesek", nil, &grades},
		{"/ellenorzo/V3/Sajat/HaziFeladatok", since, &homework},
		{"/ellenorzo/V3/Sajat/BejelentettSzamonkeresek", since, &exams},
		{"/ellenorzo/V3/Sajat/Intezmenyek/Hetirendek/Orarendi", weeks, &school},
		{"/ellenorzo/V3/Sajat/Mulasztasok", nil, &absences},
	}
	for _, call := range calls {
		if err := client.get(ctx, acc.BaseURL, call.path, call.query, call.out); err != nil {
			return "", err
		}
	}
	// The calendar is a nice extra: if only it fails, the rest still shows.
	if err := client.get(ctx, acc.BaseURL, "/ellenorzo/V3/Sajat/Intezmenyek/TanevRendje", nil, &calendar); err != nil {
		if errors.Is(err, errLoginExpired) {
			return "", err
		}
		calendar = nil
	}
	data, err := json.Marshal(view{
		Student:   studentView{Name: student.Nev, School: student.IntezmenyNev},
		UpdatedAt: now.In(budapest).Format("2006-01-02 15:04"),
		Today:     today,
		WeekLabel: weekLabel(school, monday),
		Days:      buildDays(monday, lessons, homework, exams),
		NextWeek:  weekView{Label: weekLabel(school, nextMonday), Days: buildDays(nextMonday, upcoming, homework, exams)},
		Subjects:  buildSubjects(grades),
		Homework:  buildHomework(homework, today),
		Exams:     buildExams(exams, today),
		Absences:  buildAbsences(absences),
		Calendar:  buildCalendar(calendar, today),
	})
	return string(data), err
}

func (a *app) publish(status, errText, cached string) {
	state := stateMessage{Status: status, Error: errText}
	if cached != "" {
		state.View = json.RawMessage(cached)
	}
	data, err := json.Marshal(state)
	if err == nil {
		_ = a.sink(msgState, string(data))
	}
}

// sync always leaves the frontend with the newest data it can have: on any
// failure the cache stays on screen and the status says why.
func (a *app) sync(ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cached := a.store.loadCache()
	acc, err := a.store.loadAccount()
	if err != nil {
		a.publish("error", "A fiókadatok nem olvashatók.", cached)
		return
	}
	if acc == nil {
		a.publish("logged_out", "", "")
		return
	}
	a.publish("syncing", "", cached)
	fresh, err := a.fetchView(ctx, acc)
	switch {
	case errors.Is(err, errLoginExpired):
		a.publish("login_expired", "Lejárt a belépés, lépj be újra.", cached)
	case err != nil:
		a.publish("error", "Nem sikerült frissíteni. Van Wi-Fi?", cached)
	default:
		if err := a.store.saveCache(fresh); err != nil {
			a.publish("error", "Nem sikerült menteni az adatokat.", fresh)
			return
		}
		a.publish("ready", "", fresh)
	}
}

// logout clears the tablet first, so a dead network can't keep the login here.
func (a *app) logout(ctx context.Context) {
	a.mu.Lock()
	acc, loadErr := a.store.loadAccount()
	accErr := a.store.clearAccount()
	cacheErr := a.store.clearCache()
	a.mu.Unlock()
	if accErr != nil || cacheErr != nil {
		a.publish("error", "Nem sikerült törölni az adatokat.", "")
		return
	}
	a.publish("logged_out", "", "")
	if loadErr == nil && acc != nil {
		revokeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		_ = newKretaClient(acc, a.store, a.now).revoke(revokeCtx)
	}
}

func (a *app) handle(ctx context.Context, msg message) {
	switch msg.Type {
	case msgSystemNewFrontend, msgRefresh:
		go a.sync(ctx)
	case msgLogin:
		go a.login(ctx, msg.Contents)
	case msgLogout:
		go a.logout(ctx)
	}
}
