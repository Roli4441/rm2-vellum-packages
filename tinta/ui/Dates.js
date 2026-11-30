.pragma library

const months = ["jan.", "febr.", "márc.", "ápr.", "máj.", "jún.", "júl.", "aug.", "szept.", "okt.", "nov.", "dec."]

// "2026-11-09" -> "nov. 9."
function short(iso) {
    const parts = iso.split("-")
    return months[Number(parts[1]) - 1] + " " + Number(parts[2]) + "."
}

// "2026-11-20" seen from "2026-11-08" -> "12 nap múlva"
function until(iso, today) {
    const days = Math.round((Date.parse(iso) - Date.parse(today)) / 86400000)
    return days <= 0 ? "ma" : days === 1 ? "holnap" : days + " nap múlva"
}

// "2026-11-09", "2026-11-13" -> "nov. 9. – nov. 13."
function span(from, to) {
    return from === to ? short(from) : short(from) + " – " + short(to)
}
