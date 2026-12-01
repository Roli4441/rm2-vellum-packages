// node test_idokep.js            -> offline tests on small hand-made pages
// node test_idokep.js Budapest   -> fetch the live idokep.hu pages and print what the app would show
"use strict";
const assert = require("assert");
const fs = require("fs");
const path = require("path");
const vm = require("vm");

const src = fs.readFileSync(path.join(__dirname, "ui", "idokep.js"), "utf8").replace(/^\.pragma library/m, "");
const ik = {};
vm.runInNewContext(src + "\nthis.ik = { parseCurrent, parseForecast, currentUrl, forecastUrl };", ik);
// Objects made inside the vm context have that context's prototypes; copy them out for deepStrictEqual.
const plain = fn => (...args) => JSON.parse(JSON.stringify(fn(...args)));
const parseCurrent = plain(ik.ik.parseCurrent), parseForecast = plain(ik.ik.parseForecast);
const { currentUrl, forecastUrl } = ik.ik;

// Trimmed copies of the markup idokep.hu served on 2026-11-30.
const CURRENT = `
<span class="d-none d-xxl-inline" id="currentCity"> Győr</span>
<div class="shortWeatherTitle pe-1">Változóan felhős-napos idővel indul a hét</div>
<div class="current-weather">Borult</div>
<img class="ik forecast-bigicon" fetchpriority="high" src="/assets/forecastIcons/030.svg" alt="Borult">
<div class="ik current-temperature">-2℃ </div>
<div class="scTextDescription">
    Nem várható fronthatás
</div>
<img src="/assets/icons/sunrise.svg" alt="Napkelte"> Napkelte: 7:09 </div>
<img src="/assets/icons/sunset.svg" alt="Napnyugta"> Napnyugta: 15:55 </div>`;

const hourCard = (hour, icon, desc, temp, wind, angle, alert = "") => `
<div class="ik wide-hourly-forecast-card">
  <div class="ik wide-hourly-forecast-hour">${hour}</div>
  <div class="ik forecast-icon-container"><a data-bs-content="${desc}">
    <img class="ik forecast-icon" src="/assets/forecastIcons/${icon}.svg" width="41" height="41" alt='${desc}'></a></div>
  <div class="ik genericHourlyAlert"> ${alert} </div>
  <div class="ik tempBarGraph"><div class="ik tempValue">
    <a tabindex="0" class="ik hover-over d-block" data-bs-content="Várható hőmérséklet: ${temp} &deg;C"> ${temp} </a></div></div>
  <div class="ik hourly-wind"><a tabindex="0" class="ik hover-over d-block" data-bs-toggle="popover" data-bs-content="${wind}">
    <div class="ik wind gyenge" style="--rotateAngle:${angle}deg"></div></a></div>
</div>`;

const dayCol = (num, short, name, date, icon, desc, alerts, max, min) => `
<div class="ik dailyForecastCol">
  <div class="ik dfColHeader"><span class="ik dfDayNum">${num}</span> <span class="ik dfDay">${short}</span></div>
  <div class="ik dfIconAlert"><a tabindex="0" class="ik d-block w-100 ik interact" title="${name}<br>${date}" data-bs-content="
      <div class='ik fc-line'><img class='ik popover-icon' src='/assets/forecastIcons/${icon}.svg' alt='${desc}'>${desc}</div>
      ${alerts.map(a => `<div class='ik fc-line'><img class='ik popover-icon' src='/assets/alertIcons/x.png' alt='veszély'>${a}</div>`).join("")}">
    <img class="ik forecast-icon" src="/assets/forecastIcons/${icon}.svg" alt='figyelmeztetés'></a></div>
  <div class="ik min-max-container">
    <div class="ik max" style="top: 72px;"><a class="w-100 d-block ik interact nofous" data-bs-content=" <div class='ik min-max-line'> Napi rekord:<br> <span>18,1°C</span></div>">${max}</a></div>
    <div class="ik min" style="top: 93px;"><a class="w-100 d-block ik interact nofous" data-bs-content=" <div class='ik min-max-line'> Napi rekord:<br> <span>-18,0°C</span></div>">${min}</a></div>
  </div>
</div>`;

const FORECAST = `
<span class="d-none d-xxl-inline" id="currentCity"> Győr</span>
<span class="header d-block">Hétfő</span> <hr class="pb-1"> <h4 lang="hu">Változóan felhős-napos idővel indul a hét</h4> <p lang="hu">Hétfőn a fagyos reggelt követően   száraz időre van kilátás.</p>
${hourCard("22:00", "330", "borult", 0, "Gyenge északkeleti szél", 62)}
${hourCard("23:00", "323", "erősen felhős", -1, "Gyenge keleti szél", 90,
    `<a data-bs-content="Ónos szitálás"><img alt='ónos szitálás'></a>`)}
${hourCard("0:00", "323", "erősen felhős", -2, "Gyenge keleti szél", 90)}
<span class="header d-block pb-0 text-start">Kedd</span> <hr class="pt-0"> <p lang="hu">Keddre virradóan köd képződhet.</p>
<span class="header d-block pb-0 text-start">Orvosmeteorológia</span> <hr class="pt-0"> <p>nem ide tartozik</p>
${dayCol(30, "H", "Hétfő", "2026. november 30.", "022", "közepesen felhős", ["Köd"], 1, -1)}
${dayCol(1, "K", "Kedd", "2026. december 1.", "023", "erősen felhős", [], 2, -4)}
${dayCol(7, "H", "Hétfő", "2026. december 7.", "022", "közepesen felhős", [], 3, -2)}`;

function offline() {
    const now = parseCurrent(CURRENT, "győr");
    assert.strictEqual(now.town, "Győr");
    assert.strictEqual(now.temp, -2);
    assert.strictEqual(now.desc, "Borult");
    assert.strictEqual(now.icon, "https://www.idokep.hu/assets/forecastIcons/030.svg");
    assert.strictEqual(now.front, "Nem várható fronthatás");
    assert.strictEqual(now.sunrise, "7:09");
    assert.strictEqual(now.sunset, "15:55");

    const f = parseForecast(FORECAST, "Győr");
    assert.deepStrictEqual(f.hourly.map(h => [h.hour, h.temp, h.dayOffset]), [["22:00", 0, 0], ["23:00", -1, 0], ["0:00", -2, 1]]);
    assert.strictEqual(f.hourly[0].desc, "borult");
    assert.strictEqual(f.hourly[0].wind, "Gyenge északkeleti szél");
    assert.strictEqual(f.hourly[0].windAngle, 62);
    assert.strictEqual(f.hourly[0].alert, "");
    assert.strictEqual(f.hourly[1].alert, "Ónos szitálás");

    assert.strictEqual(f.daily.length, 3);
    const [mon, tue, nextMon] = f.daily;
    assert.deepStrictEqual([mon.dayNum, mon.dayShort, mon.dayName, mon.date], ["30", "H", "Hétfő", "2026. november 30."]);
    assert.deepStrictEqual([mon.max, mon.min, mon.desc, mon.alerts], [1, -1, "közepesen felhős", ["Köd"]]);
    assert.strictEqual(mon.textTitle, "Változóan felhős-napos idővel indul a hét");
    assert.strictEqual(mon.text, "Hétfőn a fagyos reggelt követően száraz időre van kilátás.");
    assert.strictEqual(tue.text, "Keddre virradóan köd képződhet.");
    assert.strictEqual(nextMon.text, "", "a written forecast belongs to the first Monday only");

    // idokep answers an unknown town with Budapest's page.
    assert.throws(() => parseCurrent(CURRENT, "Nemletezo"), /Nincs ilyen település/);
    // A changed page must give an error, not an empty screen.
    assert.throws(() => parseCurrent("<html></html>", ""), /megváltozott/);
    assert.throws(() => parseForecast("<html></html>", ""), /megváltozott/);

    assert.strictEqual(currentUrl("Székesfehérvár"), "https://www.idokep.hu/idojaras/Sz%C3%A9kesfeh%C3%A9rv%C3%A1r");
    assert.strictEqual(forecastUrl("Győr"), "https://www.idokep.hu/elorejelzes/Gy%C5%91r");
    console.log("ok");
}

async function live(town) {
    const get = async url => (await fetch(url)).text();
    const now = parseCurrent(await get(currentUrl(town)), town);
    const f = parseForecast(await get(forecastUrl(town)), town);
    console.log(JSON.stringify(now, null, 1));
    for (const h of f.hourly) console.log(`+${h.dayOffset} ${h.hour.padStart(5)} ${String(h.temp).padStart(3)}° ${h.desc} | ${h.wind} ${h.alert}`);
    for (const d of f.daily) console.log(`${d.dayName} ${d.date} ${d.max}/${d.min} ${d.desc} [${d.alerts.join(", ")}] ${d.text ? "+szöveg" : ""}`);
}

if (process.argv[2]) live(process.argv[2]).catch(e => { console.error(e); process.exit(1); });
else offline();
