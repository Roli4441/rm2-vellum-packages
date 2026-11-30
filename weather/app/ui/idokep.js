.pragma library

// Parses the two public idokep.hu pages of one town:
//   /idojaras/<town>     -> parseCurrent: the weather right now, sunrise, sunset
//   /elorejelzes/<town>  -> parseForecast: hourly and daily forecast, written forecast per day
// The pages are HTML for browsers, not an API, so each field is cut out with a regex
// keyed on idokep's own class names. When the page changes, a required field goes
// missing and the parser throws, so the app shows an error instead of wrong data.

var ICON_BASE = "https://www.idokep.hu/assets/forecastIcons/";
var DAY_NAMES = ["Hétfő", "Kedd", "Szerda", "Csütörtök", "Péntek", "Szombat", "Vasárnap"];

function decode(text) {
    return text
        .replace(/&#(\d+);/g, function(_, n) { return String.fromCharCode(+n); })
        .replace(/&#x([0-9a-f]+);/gi, function(_, n) { return String.fromCharCode(parseInt(n, 16)); })
        .replace(/&deg;/g, "°").replace(/&nbsp;/g, " ").replace(/&quot;/g, "\"")
        .replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&");
}

// Text content of an HTML fragment, whitespace collapsed.
function clean(fragment) {
    return decode(String(fragment).replace(/<br\s*\/?>/gi, " ").replace(/<[^>]*>/g, ""))
        .replace(/\s+/g, " ").trim();
}

function find(html, re) {
    var m = re.exec(html);
    return m ? clean(m[1]) : "";
}

function need(value, what) {
    if (value === "" || value === null || value === undefined)
        throw new Error("Az Időkép oldala megváltozott, nem található: " + what);
    return value;
}

// "/assets/forecastIcons/022.svg" -> full URL, or "" when the fragment has no icon.
function icon(fragment) {
    var m = /forecastIcons\/(\w+)\.svg/.exec(fragment);
    return m ? ICON_BASE + m[1] + ".svg" : "";
}

function temperature(text) {
    var m = /-?\d+/.exec(text.replace("−", "-"));
    return m ? parseInt(m[0], 10) : null;
}

// The page splits into one chunk per card; each chunk starts with the marker.
function chunks(html, marker) {
    var parts = html.split(marker);
    parts.shift();
    return parts;
}

// idokep shows Budapest for a town it does not know, so check the name it answered with.
function checkTown(html, town) {
    var shown = find(html, /id="currentCity"[^>]*>([^<]*)</);
    if (shown && town && shown.toLowerCase() !== town.toLowerCase())
        throw new Error("Nincs ilyen település az Időképen: " + town);
    return shown || town;
}

function parseCurrent(html, town) {
    var temp = temperature(find(html, /class="ik current-temperature">([^<]*)</));
    return {
        town: checkTown(html, town),
        temp: need(temp, "jelenlegi hőmérséklet"),
        desc: find(html, /class="current-weather">([^<]*)</),
        icon: icon((/class="ik forecast-bigicon"[^>]*>/.exec(html) || [""])[0]),
        front: find(html, /class="scTextDescription">([^<]*)</),
        sunrise: find(html, /Napkelte:\s*([0-9:]+)/),
        sunset: find(html, /Napnyugta:\s*([0-9:]+)/)
    };
}

function parseHourly(html) {
    var hours = [];
    var cards = chunks(html, 'class="ik wide-hourly-forecast-card"');
    var lastHour = -1, dayOffset = 0;
    for (var i = 0; i < cards.length; i++) {
        var c = cards[i];
        var label = find(c, /class="ik wide-hourly-forecast-hour">([^<]*)</);
        var temp = temperature(find(c, /class="ik tempValue">\s*<a[^>]*>([^<]*)</));
        if (!label || temp === null) continue;
        var hour = parseInt(label, 10);
        if (hour < lastHour) dayOffset++;
        lastHour = hour;
        var wind = /class="ik hourly-wind">\s*<a[^>]*data-bs-content="([^"]*)"[^>]*>\s*<div class="ik wind (\w+)" style="--rotateAngle:\s*(\d+)deg/.exec(c);
        // Empty for most hours; holds a warning (e.g. ónos eső) when there is one.
        var alert = /class="ik genericHourlyAlert">([\s\S]*?)<div class="ik tempBarGraph"/.exec(c);
        var alertText = alert ? (/data-bs-content="([^"]*)"/.exec(alert[1]) || /alt='([^']*)'/.exec(alert[1]) || [, alert[1]])[1] : "";
        hours.push({
            hour: label,
            dayOffset: dayOffset,
            icon: icon(c),
            desc: find(c, /class="ik forecast-icon"[^>]*alt='([^']*)'/),
            temp: temp,
            wind: wind ? clean(wind[1]) : "",
            windStrength: wind ? wind[2] : "",
            windAngle: wind ? parseInt(wind[3], 10) : 0,
            alert: clean(alertText)
        });
    }
    return hours;
}

function parseDaily(html) {
    var days = [];
    var cols = chunks(html, 'class="ik dailyForecastCol"');
    for (var i = 0; i < cols.length; i++) {
        var c = cols[i];
        // title="Hétfő<br>2026. november 30."
        var title = /title="([^"]*)"/.exec(c);
        var parts = title ? title[1].split(/<br\s*\/?>/i) : [];
        // The popover lists the sky first, then any warnings (köd, ónos eső, ...).
        var popover = /data-bs-content="([^"]*)"/.exec(c);
        var lines = [], line, lineRe = /fc-line'>([\s\S]*?)<\/div>/g;
        while (popover && (line = lineRe.exec(popover[1])) !== null) lines.push(clean(line[1]));
        days.push({
            dayNum: find(c, /class="ik dfDayNum[^"]*">([^<]*)</),
            dayShort: find(c, /class="ik dfDay[^N"]*">([^<]*)</),
            dayName: parts.length ? clean(parts[0]) : "",
            date: parts.length > 1 ? clean(parts[1]) : "",
            icon: icon(c),
            desc: lines.length ? lines[0] : "",
            alerts: lines.slice(1),
            max: temperature(find(c, /class="ik max"[\s\S]*?>\s*(-?\d+)\s*<\/a>/)),
            min: temperature(find(c, /class="ik min"[\s\S]*?>\s*(-?\d+)\s*<\/a>/)),
            text: "",
            textTitle: ""
        });
    }
    return days;
}

// Written national forecast: a day-name header, an optional <h4> title and a paragraph.
function parseTexts(html) {
    var texts = {};
    var re = /class="header d-block[^"]*">\s*([^<]+?)\s*<\/span>\s*<hr[^>]*>\s*(?:<h4[^>]*>([\s\S]*?)<\/h4>\s*)?<p lang="hu">([\s\S]*?)<\/p>/g;
    var m;
    while ((m = re.exec(html)) !== null) {
        var day = clean(m[1]);
        if (DAY_NAMES.indexOf(day) >= 0 && !texts[day])
            texts[day] = { title: m[2] ? clean(m[2]) : "", text: clean(m[3]) };
    }
    return texts;
}

function parseForecast(html, town) {
    checkTown(html, town);
    var hourly = parseHourly(html);
    var daily = parseDaily(html);
    need(daily.length ? daily : "", "napi előrejelzés");
    need(hourly.length ? hourly : "", "órás előrejelzés");
    // A day name repeats after a week; the written forecast belongs to its first occurrence.
    var texts = parseTexts(html);
    for (var i = 0; i < daily.length; i++) {
        var t = texts[daily[i].dayName];
        if (t) { daily[i].text = t.text; daily[i].textTitle = t.title; delete texts[daily[i].dayName]; }
    }
    return { hourly: hourly, daily: daily };
}

function currentUrl(town) { return "https://www.idokep.hu/idojaras/" + encodeURIComponent(town); }
function forecastUrl(town) { return "https://www.idokep.hu/elorejelzes/" + encodeURIComponent(town); }
