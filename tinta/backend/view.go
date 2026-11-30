package main

import (
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // the tablet may ship without a zoneinfo database
)

var budapest = mustZone("Europe/Budapest")

func mustZone(name string) *time.Location {
	zone, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return zone
}

// Raw KRÉTA shapes: only the fields the views read.
type named struct {
	Nev    string `json:"Nev"`
	Leiras string `json:"Leiras"`
}

type rawStudent struct {
	Nev          string `json:"Nev"`
	IntezmenyNev string `json:"IntezmenyNev"`
}

type rawLesson struct {
	KezdetIdopont      time.Time `json:"KezdetIdopont"`
	VegIdopont         time.Time `json:"VegIdopont"`
	Oraszam            int       `json:"Oraszam"`
	TeremNeve          string    `json:"TeremNeve"`
	TanarNeve          string    `json:"TanarNeve"`
	HelyettesTanarNeve string    `json:"HelyettesTanarNeve"`
	Allapot            named     `json:"Allapot"`
	Tantargy           named     `json:"Tantargy"`
	Nev                string    `json:"Nev"`
	Tema               string    `json:"Tema"`
	OsztalyCsoport     named     `json:"OsztalyCsoport"`
	// Homework given and a test announced in this lesson.
	HaziFeladatUid            string `json:"HaziFeladatUid"`
	BejelentettSzamonkeresUid string `json:"BejelentettSzamonkeresUid"`
}

type rawGrade struct {
	KeszitesDatuma            time.Time `json:"KeszitesDatuma"`
	RogzitesDatuma            time.Time `json:"RogzitesDatuma"`
	SzamErtek                 float64   `json:"SzamErtek"`
	SzovegesErtek             string    `json:"SzovegesErtek"` // "Jeles(5)", "Példás", ...
	SzovegesErtekelesRovidNev string    `json:"SzovegesErtekelesRovidNev"`
	SulySzazalekErteke        float64   `json:"SulySzazalekErteke"`
	Tema                      string    `json:"Tema"`
	ErtekeloTanarNeve         string    `json:"ErtekeloTanarNeve"`
	Mod                       named     `json:"Mod"` // how it was earned: written test, oral answer...
	Tipus                     named     `json:"Tipus"`
	ErtekFajta                named     `json:"ErtekFajta"`
	Tantargy                  named     `json:"Tantargy"`
}

type rawHomework struct {
	Uid            string    `json:"Uid"`
	HataridoDatuma time.Time `json:"HataridoDatuma"`
	Szoveg         string    `json:"Szoveg"`
	Tantargy       named     `json:"Tantargy"`
}

type rawExam struct {
	Uid                 string    `json:"Uid"`
	Datum               time.Time `json:"Datum"`
	OrarendiOraOraszama int       `json:"OrarendiOraOraszama"`
	Modja               named     `json:"Modja"`
	Temaja              string    `json:"Temaja"`
	Tantargy            named     `json:"Tantargy"`
}

type rawAbsence struct {
	Datum            time.Time              `json:"Datum"`
	Ora              *struct{ Oraszam int } `json:"Ora"`
	Tantargy         named                  `json:"Tantargy"`
	Tipus            named                  `json:"Tipus"` // hianyzas, keses
	KesesPercben     int                    `json:"KesesPercben"`
	IgazolasAllapota string                 `json:"IgazolasAllapota"` // Igazolt, Igazolando, Igazolatlan
	IgazolasTipusa   named                  `json:"IgazolasTipusa"`
	RogzitoTanarNeve string                 `json:"RogzitoTanarNeve"`
}

// rawSchoolDay is one entry of the school year's calendar: a break, a day
// without lessons, the end of a term...
type rawSchoolDay struct {
	Datum    time.Time `json:"Datum"`
	Naptipus named     `json:"Naptipus"`
}

type rawSchoolWeek struct {
	KezdoNapDatuma time.Time `json:"KezdoNapDatuma"`
	Tipus          named     `json:"Tipus"`
}

// View model: what the QML gets as JSON, already in Budapest time.
type view struct {
	Student   studentView    `json:"student"`
	UpdatedAt string         `json:"updatedAt"`
	Today     string         `json:"today"`
	WeekLabel string         `json:"weekLabel"`
	Days      []dayView      `json:"days"`
	NextWeek  weekView       `json:"nextWeek"`
	Subjects  []subjectView  `json:"subjects"`
	Homework  []homeworkView `json:"homework"`
	Exams     []examView     `json:"exams"`
	Absences  absencesView   `json:"absences"`
	Calendar  []calendarView `json:"calendar"` // what's coming, soonest first
}

type weekView struct {
	Label string    `json:"label"`
	Days  []dayView `json:"days"`
}

type calendarView struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label"`
}

type studentView struct {
	Name   string `json:"name"`
	School string `json:"school"`
}

type dayView struct {
	Date    string       `json:"date"`
	Label   string       `json:"label"`
	Lessons []lessonView `json:"lessons"`
}

type lessonView struct {
	Number  int    `json:"number"`
	Start   string `json:"start"`
	End     string `json:"end"`
	Subject string `json:"subject"`
	Room    string `json:"room"`
	Teacher string `json:"teacher"`
	State   string `json:"state"` // normal, cancelled, substitute
	Topic   string `json:"topic"`
	Group   string `json:"group"`
	// Homework due in this lesson, homework given in it, and a test in it.
	HomeworkDue   []string `json:"homeworkDue"`
	HomeworkGiven string   `json:"homeworkGiven"`
	Exam          string   `json:"exam"`
}

type subjectView struct {
	Name    string      `json:"name"`
	Average float64     `json:"average"` // 0 when there is no numeric grade
	Grades  []gradeView `json:"grades"`
}

type gradeView struct {
	Value    string  `json:"value"` // short, for a box: "5", "85%", "Példás"
	Text     string  `json:"text"`  // in words: "Jeles"
	Weight   float64 `json:"weight"`
	Date     string  `json:"date"`
	Recorded string  `json:"recorded"`
	Topic    string  `json:"topic"`
	Mode     string  `json:"mode"`
	Teacher  string  `json:"teacher"`
	Kind     string  `json:"kind"` // empty for in-year grades, else "Félévi jegy/értékelés"...
	Mark     float64 `json:"mark"` // the number that goes into the average, 0 if it doesn't count
}

type absencesView struct {
	// Missed lessons by state; lateness is counted apart, as KRÉTA does.
	Excused   int           `json:"excused"`
	Pending   int           `json:"pending"`
	Unexcused int           `json:"unexcused"`
	Lates     int           `json:"lates"`
	LateMins  int           `json:"lateMinutes"`
	Items     []absenceView `json:"items"` // newest first
}

type absenceView struct {
	Date    string `json:"date"`
	Lesson  int    `json:"lesson"` // 0 when not tied to a lesson
	Subject string `json:"subject"`
	Late    bool   `json:"late"`
	Minutes int    `json:"minutes"`
	State   string `json:"state"` // excused, pending, unexcused
	Reason  string `json:"reason"`
	Teacher string `json:"teacher"`
}

type homeworkView struct {
	Subject string `json:"subject"`
	Due     string `json:"due"`
	Text    string `json:"text"`
}

type examView struct {
	Subject string `json:"subject"`
	Date    string `json:"date"`
	Lesson  int    `json:"lesson"`
	Kind    string `json:"kind"`
	Topic   string `json:"topic"`
}

var dayNames = [...]string{"Vasárnap", "Hétfő", "Kedd", "Szerda", "Csütörtök", "Péntek", "Szombat"}

func localDate(t time.Time) string  { return t.In(budapest).Format("2006-01-02") }
func localClock(t time.Time) string { return t.In(budapest).Format("15:04") }

// shownWeek is the Monday to look at: from Saturday on, the coming week.
func shownWeek(now time.Time) time.Time {
	now = now.In(budapest)
	monday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, budapest)
	offset := (int(monday.Weekday()) + 6) % 7
	if offset >= 5 {
		return monday.AddDate(0, 0, 7-offset)
	}
	return monday.AddDate(0, 0, -offset)
}

// buildDays lays out the week's lessons, each with its homework and tests.
func buildDays(monday time.Time, lessons []rawLesson, homework []rawHomework, exams []rawExam) []dayView {
	days := make([]dayView, 5)
	index := map[string]int{}
	for i := range days {
		date := monday.AddDate(0, 0, i)
		days[i] = dayView{Date: localDate(date), Label: dayNames[date.Weekday()], Lessons: []lessonView{}}
		index[days[i].Date] = i
	}
	sort.SliceStable(lessons, func(a, b int) bool { return lessons[a].KezdetIdopont.Before(lessons[b].KezdetIdopont) })
	for _, raw := range lessons {
		i, ok := index[localDate(raw.KezdetIdopont)]
		if !ok {
			continue
		}
		lesson := lessonView{Number: raw.Oraszam, Start: localClock(raw.KezdetIdopont), End: localClock(raw.VegIdopont),
			Subject: raw.Tantargy.Nev, Room: raw.TeremNeve, Teacher: raw.TanarNeve, State: "normal",
			Topic: strings.TrimSpace(raw.Tema), Group: raw.OsztalyCsoport.Nev, HomeworkDue: []string{}}
		if lesson.Subject == "" {
			lesson.Subject = raw.Nev
		}
		date := localDate(raw.KezdetIdopont)
		for _, hw := range homework {
			if raw.HaziFeladatUid != "" && hw.Uid == raw.HaziFeladatUid {
				lesson.HomeworkGiven = plainText(hw.Szoveg)
			}
			if hw.Tantargy.Nev == raw.Tantargy.Nev && localDate(hw.HataridoDatuma) == date {
				lesson.HomeworkDue = append(lesson.HomeworkDue, plainText(hw.Szoveg))
			}
		}
		for _, exam := range exams {
			same := raw.BejelentettSzamonkeresUid != "" && exam.Uid == raw.BejelentettSzamonkeresUid
			if same || exam.Tantargy.Nev == raw.Tantargy.Nev && localDate(exam.Datum) == date && exam.OrarendiOraOraszama == raw.Oraszam {
				lesson.Exam = strings.Trim(exam.Modja.Leiras+": "+exam.Temaja, ": ")
			}
		}
		switch {
		case raw.Allapot.Nev == "Elmaradt":
			lesson.State = "cancelled"
		case raw.HelyettesTanarNeve != "":
			lesson.State, lesson.Teacher = "substitute", raw.HelyettesTanarNeve
		}
		days[i].Lessons = append(days[i].Lessons, lesson)
	}
	return days
}

var trailingNumber = regexp.MustCompile(`\s*\(\d+\)$`)

// gradeValue is the grade as the boxes show it: the number for a mark, the
// percentage, or the short form of a text grade.
func gradeValue(raw rawGrade) (value, text string) {
	text = trailingNumber.ReplaceAllString(strings.TrimSpace(raw.SzovegesErtek), "")
	switch {
	case raw.ErtekFajta.Nev == "Szazalekos" && raw.SzamErtek > 0:
		return strconv.FormatFloat(raw.SzamErtek, 'f', -1, 64) + "%", text
	case raw.SzamErtek > 0:
		return strconv.FormatFloat(raw.SzamErtek, 'f', -1, 64), text
	case raw.SzovegesErtekelesRovidNev != "":
		return raw.SzovegesErtekelesRovidNev, text
	}
	return text, text
}

// buildSubjects lists every grade by subject, and averages only numeric
// in-year marks, weighted like the app.
func buildSubjects(grades []rawGrade) []subjectView {
	bySubject := map[string]*subjectView{}
	sums := map[string][2]float64{}
	for _, raw := range grades {
		inYear := raw.Tipus.Nev == "evkozi_jegy_ertekeles"
		subject := bySubject[raw.Tantargy.Nev]
		if subject == nil {
			subject = &subjectView{Name: raw.Tantargy.Nev}
			bySubject[raw.Tantargy.Nev] = subject
		}
		value, text := gradeValue(raw)
		grade := gradeView{Value: value, Text: text, Weight: raw.SulySzazalekErteke, Date: localDate(raw.KeszitesDatuma),
			Topic: strings.TrimSpace(raw.Tema), Mode: raw.Mod.Leiras, Teacher: raw.ErtekeloTanarNeve}
		if !raw.RogzitesDatuma.IsZero() {
			grade.Recorded = localDate(raw.RogzitesDatuma)
		}
		if !inYear {
			grade.Kind = raw.Tipus.Leiras
			if grade.Kind == "" {
				grade.Kind = "Év végi vagy félévi"
			}
		}
		if inYear && raw.SzamErtek > 0 && raw.ErtekFajta.Nev == "Osztalyzat" {
			grade.Mark = raw.SzamErtek
			sum := sums[raw.Tantargy.Nev]
			sums[raw.Tantargy.Nev] = [2]float64{sum[0] + raw.SzamErtek*raw.SulySzazalekErteke, sum[1] + raw.SulySzazalekErteke}
		}
		subject.Grades = append(subject.Grades, grade)
	}
	subjects := make([]subjectView, 0, len(bySubject))
	for name, subject := range bySubject {
		if sum := sums[name]; sum[1] > 0 {
			subject.Average = sum[0] / sum[1]
		}
		sort.SliceStable(subject.Grades, func(a, b int) bool { return subject.Grades[a].Date > subject.Grades[b].Date })
		subjects = append(subjects, *subject)
	}
	sort.Slice(subjects, func(a, b int) bool { return subjects[a].Name < subjects[b].Name })
	return subjects
}

var tagPattern = regexp.MustCompile(`<[^>]*>`)

func plainText(s string) string {
	s = regexp.MustCompile(`(?i)<br\s*/?>|</p>`).ReplaceAllString(s, "\n")
	return strings.TrimSpace(html.UnescapeString(tagPattern.ReplaceAllString(s, "")))
}

func buildHomework(items []rawHomework, today string) []homeworkView {
	out := []homeworkView{}
	for _, raw := range items {
		if due := localDate(raw.HataridoDatuma); due >= today {
			out = append(out, homeworkView{Subject: raw.Tantargy.Nev, Due: due, Text: plainText(raw.Szoveg)})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Due < out[b].Due })
	return out
}

func buildExams(items []rawExam, today string) []examView {
	out := []examView{}
	for _, raw := range items {
		if date := localDate(raw.Datum); date >= today {
			out = append(out, examView{Subject: raw.Tantargy.Nev, Date: date, Lesson: raw.OrarendiOraOraszama,
				Kind: raw.Modja.Leiras, Topic: raw.Temaja})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Date < out[b].Date })
	return out
}

var absenceStates = map[string]string{"Igazolt": "excused", "Igazolando": "pending", "Igazolatlan": "unexcused"}

func buildAbsences(items []rawAbsence) absencesView {
	out := absencesView{Items: []absenceView{}}
	for _, raw := range items {
		item := absenceView{Date: localDate(raw.Datum), Subject: raw.Tantargy.Nev, Late: raw.Tipus.Nev == "keses",
			Minutes: raw.KesesPercben, State: absenceStates[raw.IgazolasAllapota], Reason: raw.IgazolasTipusa.Leiras,
			Teacher: raw.RogzitoTanarNeve}
		if raw.Ora != nil {
			item.Lesson = raw.Ora.Oraszam
		}
		if item.State == "" {
			item.State = "pending"
		}
		switch {
		case item.Late:
			out.Lates++
			out.LateMins += item.Minutes
		case item.State == "excused":
			out.Excused++
		case item.State == "unexcused":
			out.Unexcused++
		default:
			out.Pending++
		}
		out.Items = append(out.Items, item)
	}
	sort.SliceStable(out.Items, func(a, b int) bool {
		x, y := out.Items[a], out.Items[b]
		if x.Date != y.Date {
			return x.Date > y.Date
		}
		return x.Lesson < y.Lesson
	})
	return out
}

// buildCalendar joins the coming special days into spans: a break listed day
// by day becomes one line, even across a weekend. Ordinary school days are
// left out.
func buildCalendar(days []rawSchoolDay, today string) []calendarView {
	sort.SliceStable(days, func(a, b int) bool { return days[a].Datum.Before(days[b].Datum) })
	out := []calendarView{}
	var last time.Time
	for _, raw := range days {
		day := raw.Datum.In(budapest)
		weekend := day.Weekday() == time.Saturday || day.Weekday() == time.Sunday
		label := raw.Naptipus.Leiras
		if label == "" || raw.Naptipus.Nev == "tanitasi_nap" && !weekend || localDate(day) < today {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Label == label && onlyWeekendBetween(last, day) {
			out[n-1].To = localDate(day)
		} else {
			out = append(out, calendarView{From: localDate(day), To: localDate(day), Label: label})
		}
		last = day
	}
	return out
}

func onlyWeekendBetween(from, to time.Time) bool {
	for day := from.AddDate(0, 0, 1); localDate(day) < localDate(to); day = day.AddDate(0, 0, 1) {
		if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
			return false
		}
	}
	return true
}

func weekLabel(weeks []rawSchoolWeek, monday time.Time) string {
	want := localDate(monday)
	for _, week := range weeks {
		if localDate(week.KezdoNapDatuma) == want {
			return week.Tipus.Leiras
		}
	}
	return ""
}
