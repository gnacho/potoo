package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// fakeSudo simula la elevación: el fichero de entorno solo es accesible
// mientras corre el comando. Con FAKE_SUDO=denied, ni así.
const fakeSudo = `#!/bin/sh
if [ "$FAKE_SUDO" != denied ]; then chmod 600 "$FAKE_ENV"; fi
"$@"; rc=$?
chmod 000 "$FAKE_ENV"
exit $rc
`

// writeEnv ejecuta la parte del instalador que trata un fichero de entorno ya
// existente, como usuario sin root, y devuelve la salida y el fichero final.
func writeEnv(t *testing.T, mode, existing string) (out, env string, err error) {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("root lee cualquier fichero")
	}
	src, err := os.ReadFile("../../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	// Las funciones, sin el arranque: main se llama en la última línea.
	funcs := regexp.MustCompile(`(?m)^main "\$@"$`).ReplaceAllString(string(src), "")
	dir := t.TempDir()
	envPath := filepath.Join(dir, "etc", "potoo", "potoo.env")
	if err := os.MkdirAll(filepath.Dir(envPath), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envPath, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(envPath, 0); err != nil {
		t.Fatal(err)
	}
	sudo := filepath.Join(dir, "sudo")
	if err := os.WriteFile(sudo, []byte(fakeSudo), 0o700); err != nil { //nolint:gosec // tiene que ser ejecutable
		t.Fatal(err)
	}
	script := filepath.Join(dir, "install.sh")
	body := funcs + "\nSUDO=\"" + sudo + "\"\nread_env\necho LEIDO\nwrite_env\necho \"ADDR $FINAL_ADDR\"\n"
	if err := os.WriteFile(script, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", script) //nolint:gosec // script generado por el propio test
	cmd.Env = append(os.Environ(), "POTOO_INSTALL_ROOT="+dir, "FAKE_SUDO="+mode, "FAKE_ENV="+envPath)
	b, err := cmd.CombinedOutput()
	if cerr := os.Chmod(envPath, 0o600); cerr != nil {
		t.Fatal(cerr)
	}
	after, rerr := os.ReadFile(envPath) //nolint:gosec // ruta temporal del test
	if rerr != nil {
		t.Fatal(rerr)
	}
	return string(b), string(after), err
}

// Actualizar con sudo desde un usuario normal: el fichero es de root y 0600.
func TestInstallUpgradeConSudo(t *testing.T) {
	existing := "POTOO_ADDR=127.0.0.1:9999\nPOTOO_ADMIN_TOKEN=token-viejo\n"
	out, env, err := writeEnv(t, "ok", existing)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if env != existing {
		t.Errorf("el fichero ha cambiado: %q", env)
	}
	if !strings.Contains(out, "ADDR 127.0.0.1:9999") {
		t.Errorf("no se ha leído la dirección configurada:\n%s", out)
	}
}

// Si falta el token se añade, conservando el resto.
func TestInstallUpgradeSinTokenLoAnade(t *testing.T) {
	// Sin salto de línea final: el token no puede pegarse a la última variable.
	out, env, err := writeEnv(t, "ok", "POTOO_ADDR=127.0.0.1:9999")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !regexp.MustCompile(`^POTOO_ADDR=127\.0\.0\.1:9999\nPOTOO_ADMIN_TOKEN=[0-9a-f]{64}\n$`).MatchString(env) {
		t.Errorf("fichero: %q", env)
	}
}

// Si no se puede leer, para antes de tocar nada.
func TestInstallUpgradeIlegibleParaAntes(t *testing.T) {
	out, env, err := writeEnv(t, "denied", "POTOO_ADMIN_TOKEN=token-viejo\n")
	if err == nil || strings.Contains(out, "LEIDO") || !strings.Contains(out, "no se puede leer") {
		t.Errorf("debería parar en read_env: err=%v\n%s", err, out)
	}
	if env != "POTOO_ADMIN_TOKEN=token-viejo\n" {
		t.Errorf("el fichero ha cambiado: %q", env)
	}
}
