package pipes

import (
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gnacho/potoo/internal/store"
)

func fechas(t *testing.T, now, q string) Params {
	t.Helper()
	v, err := url.ParseQuery("site_uuid=x&" + q)
	if err != nil {
		t.Fatal(err)
	}
	n, err := time.Parse(time.RFC3339, now)
	if err != nil {
		t.Fatal(err)
	}
	p, err := ParseParams(v, func() time.Time { return n })
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// La serie diaria tiene cada día del rango una vez, también en las zonas que
// cambian de hora a medianoche y en rangos por defecto que cruzan el cambio.
func TestKpiSeriesCruzaElCambioDeHora(t *testing.T) {
	for _, c := range []struct{ now, q, from, to string }{
		{"2026-12-01T12:00:00Z", "timezone=America/Santiago&date_from=2026-09-03&date_to=2026-09-10", "2026-09-03", "2026-09-10"},
		{"2026-12-01T12:00:00Z", "timezone=Africa/Cairo&date_from=2026-04-21&date_to=2026-04-28", "2026-04-21", "2026-04-28"},
		{"2026-12-01T12:00:00Z", "timezone=Asia/Beirut&date_from=2026-03-26&date_to=2026-04-02", "2026-03-26", "2026-04-02"},
		{"2026-12-01T12:00:00Z", "timezone=Europe/Madrid&date_from=2026-10-22&date_to=2026-10-29", "2026-10-22", "2026-10-29"},
		{"2026-12-01T12:00:00Z", "timezone=America/Santiago&date_from=2026-09-06&date_to=2026-09-13", "2026-09-06", "2026-09-13"},
		{"2026-09-09T12:00:00Z", "timezone=America/Santiago", "2026-09-02", "2026-09-09"},
		{"2026-09-06T12:00:00Z", "timezone=America/Santiago", "2026-08-30", "2026-09-06"},
	} {
		p := fechas(t, c.now, c.q)
		got, err := p.kpiSeries()
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		d, _ := time.Parse("2006-01-02", c.from)
		for ; d.Format("2006-01-02") <= c.to; d = d.AddDate(0, 0, 1) {
			want = append(want, d.Format("2006-01-02"))
		}
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("%s: %v, esperaba %v", c.q, got, want)
		}
	}
}

// La ventana de un día empieza en su primer instante y acaba en el último,
// dure 23, 24 o 25 horas.
func TestHitWindowCubreElDiaEntero(t *testing.T) {
	for _, c := range []struct {
		tz, day string
		hours   int64
	}{
		{"Europe/Madrid", "2026-10-25", 25},
		{"Europe/Madrid", "2026-03-29", 23},
		{"Europe/Madrid", "2026-06-01", 24},
		{"America/Santiago", "2026-09-06", 23}, // las 00:00 no existen
		{"America/Santiago", "2026-09-05", 24},
		{"America/Havana", "2024-11-03", 25}, // las 00:00 pasan dos veces
	} {
		p := fechas(t, "2026-12-01T12:00:00Z", "timezone="+c.tz+"&date_from="+c.day+"&date_to="+c.day)
		from, to := p.hitWindow()
		if (to-from)%3600 != 0 || (to-from)/3600 != c.hours {
			t.Errorf("%s %s: ventana de %ds, esperaba %dh", c.tz, c.day, to-from, c.hours)
		}
		for _, x := range []struct {
			ts   int64
			want bool
		}{{from - 1, false}, {from, true}, {to - 1, true}, {to, false}} {
			if in := time.Unix(x.ts, 0).In(p.Loc).Format("2006-01-02") == c.day; in != x.want {
				t.Errorf("%s %s: %s", c.tz, c.day, time.Unix(x.ts, 0).In(p.Loc))
			}
		}
	}
}

// El tope de 366 días vale para el rango efectivo, también si llega una sola
// fecha y la otra sale del valor por defecto.
func TestKpiSeriesTopeConUnaSolaFecha(t *testing.T) {
	for q, ok := range map[string]bool{
		"date_to=9999-12-31":                      false,
		"date_from=0001-01-01":                    false,
		"date_from=2025-11-30":                    true, // 366 días hasta hoy
		"date_from=2025-11-29":                    false,
		"date_to=2026-12-05":                      true,
		"date_from=2025-01-01&date_to=2026-01-02": true,
	} {
		p := fechas(t, "2026-12-01T12:00:00Z", q)
		keys, err := p.kpiSeries()
		if (err == nil) != ok {
			t.Errorf("%s: %d días, err=%v", q, len(keys), err)
		}
	}
}

// api_gift_link_visits usa la misma ventana: cuenta el hit de las 23:30 del
// día de 25 horas.
func TestGiftLinkVisitsCubreElDiaEntero(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	p := fechas(t, "2026-12-01T12:00:00Z", "timezone=Europe/Madrid&date_from=2026-10-25&date_to=2026-10-25")
	ev := store.Event{
		Ts:       time.Date(2026, 10, 25, 23, 30, 0, 0, p.Loc).Unix(),
		SiteUUID: p.SiteUUID, SessionID: "s1", EventID: "e1", Action: "page_hit", GiftLink: "regalo",
	}
	if _, err := st.InsertEvents(p.Now, []store.Event{ev}); err != nil {
		t.Fatal(err)
	}
	rows, err := NewEngine(st, nil).Run("api_gift_link_visits", p)
	if err != nil || len(rows) != 1 {
		t.Errorf("filas %v, err %v", rows, err)
	}
}
