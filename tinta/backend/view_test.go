package main

import (
	"testing"
	"time"
)

func at(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestShownWeek(t *testing.T) {
	cases := map[string]string{
		"2026-11-04T10:00:00Z": "2026-11-02", // Wednesday
		"2026-11-06T22:59:00Z": "2026-11-02", // Friday night in Budapest
		"2026-11-06T23:00:00Z": "2026-11-09", // already Saturday in Budapest
		"2026-11-08T10:00:00Z": "2026-11-09", // Sunday
	}
	for now, want := range cases {
		if got := localDate(shownWeek(at(t, now))); got != want {
			t.Errorf("shownWeek(%s) = %s, want %s", now, got, want)
		}
	}
}

func TestBuildDaysUsesBudapestTimeAndStates(t *testing.T) {
	monday := shownWeek(at(t, "2026-11-04T10:00:00Z"))
	days := buildDays(monday, []rawLesson{
		{KezdetIdopont: at(t, "2026-11-02T08:00:00Z"), VegIdopont: at(t, "2026-11-02T08:45:00Z"), Tantargy: named{Nev: "Második"},
			TanarNeve: "Eredeti", HelyettesTanarNeve: "Helyettes"},
		{KezdetIdopont: at(t, "2026-11-02T07:00:00Z"), VegIdopont: at(t, "2026-11-02T07:45:00Z"), Tantargy: named{Nev: "Első"},
			Allapot: named{Nev: "Elmaradt"}},
		{KezdetIdopont: at(t, "2026-11-07T07:00:00Z"), Tantargy: named{Nev: "Szombat, nem látszik"}},
	}, nil, nil)
	lessons := days[0].Lessons
	if len(days) != 5 || len(lessons) != 2 {
		t.Fatalf("days=%d lessons=%d", len(days), len(lessons))
	}
	if lessons[0].Subject != "Első" || lessons[0].Start != "08:00" || lessons[0].State != "cancelled" {
		t.Errorf("first lesson: %+v", lessons[0])
	}
	if lessons[1].State != "substitute" || lessons[1].Teacher != "Helyettes" {
		t.Errorf("second lesson: %+v", lessons[1])
	}
}

func TestBuildSubjectsWeightedAverage(t *testing.T) {
	year := named{Nev: "evkozi_jegy_ertekeles"}
	grade := named{Nev: "Osztalyzat"}
	subjects := buildSubjects([]rawGrade{
		{SzamErtek: 5, SulySzazalekErteke: 200, Tipus: year, ErtekFajta: grade, Tantargy: named{Nev: "Matek"}},
		{SzamErtek: 2, SulySzazalekErteke: 100, Tipus: year, ErtekFajta: grade, Tantargy: named{Nev: "Matek"}},
		{SzamErtek: 1, SulySzazalekErteke: 100, Tipus: named{Nev: "felevi_jegy_ertekeles"}, ErtekFajta: grade, Tantargy: named{Nev: "Matek"}},
		{SzovegesErtek: "Példás", Tipus: year, ErtekFajta: named{Nev: "Szazalekos"}, Tantargy: named{Nev: "Etika"}},
	})
	if len(subjects) != 2 || subjects[0].Name != "Etika" || subjects[0].Average != 0 {
		t.Fatalf("subjects: %+v", subjects)
	}
	// The half-year grade is listed but not averaged.
	if subjects[1].Average != 4 || len(subjects[1].Grades) != 3 {
		t.Errorf("Matek: %+v", subjects[1])
	}
}

func TestGradeDetails(t *testing.T) {
	subjects := buildSubjects([]rawGrade{
		{KeszitesDatuma: at(t, "2026-11-02T23:30:00Z"), RogzitesDatuma: at(t, "2026-11-04T10:00:00Z"), SzamErtek: 5,
			SzovegesErtek: "Jeles(5)", SulySzazalekErteke: 200, Tema: " Törtek ", ErtekeloTanarNeve: "Kamu Tanár",
			Mod: named{Leiras: "Írásbeli témazáró dolgozat"}, Tipus: named{Nev: "evkozi_jegy_ertekeles"},
			ErtekFajta: named{Nev: "Osztalyzat"}, Tantargy: named{Nev: "Matek"}},
		{SzamErtek: 85, SzovegesErtek: "85%", Tipus: named{Nev: "evkozi_jegy_ertekeles"},
			ErtekFajta: named{Nev: "Szazalekos"}, Tantargy: named{Nev: "Matek"}},
		{SzovegesErtek: "Példás", SzovegesErtekelesRovidNev: "P", Tipus: named{Nev: "felevi_jegy_ertekeles", Leiras: "Félévi értékelés"},
			ErtekFajta: named{Nev: "MagatartasErtek"}, Tantargy: named{Nev: "Matek"}},
	})
	grades := subjects[0].Grades
	want := gradeView{Value: "5", Text: "Jeles", Weight: 200, Date: "2026-11-03", Recorded: "2026-11-04", Topic: "Törtek",
		Mode: "Írásbeli témazáró dolgozat", Teacher: "Kamu Tanár", Mark: 5}
	if grades[0] != want {
		t.Errorf("mark:\n got %+v\nwant %+v", grades[0], want)
	}
	if grades[1].Mark != 0 || grades[2].Mark != 0 || grades[1].Value != "85%" || grades[2].Value != "P" || grades[2].Text != "Példás" || grades[2].Kind != "Félévi értékelés" {
		t.Errorf("others: %+v", grades[1:])
	}
}

func TestBuildAbsences(t *testing.T) {
	lesson := func(n int) *struct{ Oraszam int } { return &struct{ Oraszam int }{n} }
	got := buildAbsences([]rawAbsence{
		{Datum: at(t, "2026-11-02T23:00:00Z"), Ora: lesson(3), Tipus: named{Nev: "hianyzas"}, IgazolasAllapota: "Igazolt",
			IgazolasTipusa: named{Leiras: "Orvosi igazolás"}, Tantargy: named{Nev: "Matek"}},
		{Datum: at(t, "2026-11-02T23:00:00Z"), Ora: lesson(1), Tipus: named{Nev: "hianyzas"}, IgazolasAllapota: "Igazolatlan"},
		{Datum: at(t, "2026-10-20T22:00:00Z"), Tipus: named{Nev: "hianyzas"}, IgazolasAllapota: "Igazolando"},
		{Datum: at(t, "2026-10-21T22:00:00Z"), Ora: lesson(1), Tipus: named{Nev: "keses"}, KesesPercben: 7, IgazolasAllapota: "Igazolatlan"},
	})
	if got.Excused != 1 || got.Unexcused != 1 || got.Pending != 1 || got.Lates != 1 || got.LateMins != 7 {
		t.Errorf("summary: %+v", got)
	}
	first := got.Items[0]
	if first.Date != "2026-11-03" || first.Lesson != 1 || first.State != "unexcused" || got.Items[1].Reason != "Orvosi igazolás" {
		t.Errorf("order or fields: %+v", got.Items)
	}
	if !got.Items[2].Late || got.Items[3].Lesson != 0 {
		t.Errorf("late or no lesson: %+v", got.Items[2:])
	}
}

func TestLessonDetails(t *testing.T) {
	monday := shownWeek(at(t, "2026-11-04T10:00:00Z"))
	days := buildDays(monday, []rawLesson{{
		KezdetIdopont: at(t, "2026-11-03T08:00:00Z"), Oraszam: 2, Tantargy: named{Nev: "Matek"}, Tema: " Törtek ",
		OsztalyCsoport: named{Nev: "9.A"}, HaziFeladatUid: "h2",
	}}, []rawHomework{
		{Uid: "h1", HataridoDatuma: at(t, "2026-11-02T23:00:00Z"), Szoveg: "<p>Erre az órára</p>", Tantargy: named{Nev: "Matek"}},
		{Uid: "h2", HataridoDatuma: at(t, "2026-11-05T23:00:00Z"), Szoveg: "Itt feladott", Tantargy: named{Nev: "Matek"}},
		{Uid: "h3", HataridoDatuma: at(t, "2026-11-02T23:00:00Z"), Szoveg: "Másik tárgy", Tantargy: named{Nev: "Töri"}},
	}, []rawExam{
		{Datum: at(t, "2026-11-02T23:00:00Z"), OrarendiOraOraszama: 2, Modja: named{Leiras: "Röpdolgozat"}, Temaja: "Törtek",
			Tantargy: named{Nev: "Matek"}},
	})
	got := days[1].Lessons[0]
	if got.Topic != "Törtek" || got.Group != "9.A" || got.HomeworkGiven != "Itt feladott" || got.Exam != "Röpdolgozat: Törtek" {
		t.Errorf("lesson: %+v", got)
	}
	if len(got.HomeworkDue) != 1 || got.HomeworkDue[0] != "Erre az órára" {
		t.Errorf("due: %q", got.HomeworkDue)
	}
}

func TestBuildCalendar(t *testing.T) {
	day := func(date, kind, label string) rawSchoolDay {
		return rawSchoolDay{Datum: at(t, date+"T23:00:00Z").AddDate(0, 0, -1), Naptipus: named{Nev: kind, Leiras: label}}
	}
	got := buildCalendar([]rawSchoolDay{
		day("2026-12-23", "tanitasi_szunet", "Tanítási szünet"),
		day("2026-12-22", "tanitasi_szunet", "Tanítási szünet"),
		day("2026-12-24", "tanitasi_szunet", "Tanítási szünet"),
		day("2026-12-25", "tanitasi_szunet", "Tanítási szünet"),
		day("2026-12-28", "tanitasi_szunet", "Tanítási szünet"), // Monday after the weekend
		day("2026-11-03", "tanitasi_szunet", "Elmúlt"),
		day("2026-11-10", "tanitasi_nap", "Tanítási nap"),
		day("2026-11-14", "tanitasi_nap", "Tanítási nap"), // a Saturday school day stays
		day("2026-11-20", "tanitas_nelkuli_munkanap", "Tanítás nélküli munkanap"),
	}, "2026-11-04")
	want := []calendarView{
		{From: "2026-11-14", To: "2026-11-14", Label: "Tanítási nap"},
		{From: "2026-11-20", To: "2026-11-20", Label: "Tanítás nélküli munkanap"},
		{From: "2026-12-22", To: "2026-12-28", Label: "Tanítási szünet"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v want %+v", i, got[i], want[i])
		}
	}
}

func TestPlainText(t *testing.T) {
	if got := plainText("<p>Olvasd el &amp; írd le</p><br/>kész"); got != "Olvasd el & írd le\n\nkész" {
		t.Errorf("got %q", got)
	}
}
