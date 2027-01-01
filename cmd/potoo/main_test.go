package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gnacho/potoo/internal/store"
)

// copias crea un directorio con una copia real por cada nombre de buenas y un
// fichero cualquiera por cada nombre de otros.
func copias(t *testing.T, buenas, otros []string) string {
	t.Helper()
	d := t.TempDir()
	st, err := store.Open(filepath.Join(d, "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	dir := filepath.Join(d, "backups")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, n := range buenas {
		if err := st.Backup(filepath.Join(dir, n)); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range otros {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func quedan(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return strings.Join(out, " ")
}

func TestRotateBackups(t *testing.T) {
	hoy := "potoo-" + time.Now().UTC().Format("20060102") + ".db"
	for _, c := range []struct {
		name          string
		buenas, otros []string
		want          string
	}{
		{"con copia reciente se borran las viejas", []string{"potoo-20200101.db", "potoo-20200102.db", hoy}, nil, hoy},
		{"sin copia reciente queda la última", []string{"potoo-20200101.db", "potoo-20200102.db"}, nil, "potoo-20200102.db"},
		{"una copia dañada no cuenta como la última", []string{"potoo-20200101.db", "potoo-20200102.db"}, []string{hoy}, "potoo-20200102.db " + hoy},
		{"sin ninguna válida no se borra nada", nil, []string{"potoo-20200101.db", "potoo-20200102.db"}, "potoo-20200101.db potoo-20200102.db"},
		{"solo los temporales propios", []string{hoy}, []string{"potoo-20200101.db.tmp", "otra-app.tmp"}, "otra-app.tmp " + hoy},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := copias(t, c.buenas, c.otros)
			rotateBackups(dir, 14, slog.New(slog.DiscardHandler))
			if got := quedan(t, dir); got != c.want {
				t.Errorf("quedan %q, esperaba %q", got, c.want)
			}
		})
	}
}
