# RAW-Look

**RAW-Look** ist eine Mac-App zum schnellen Sichten von Sony-ARW-Dateien: ordnerweise gut oder schlecht
wischen, Schärfe bei 100 % prüfen, schlechte Bilder mit einem Klick in den Unterordner
„aussortiert“ oder in einen Ordner nach Wahl verschieben.

## Installieren
**Am einfachsten:** Programm **Terminal** öffnen, diese Zeile einfügen, Eingabetaste drücken:

```sh
curl -fsSL https://raw.githubusercontent.com/creecha1/RAW-Look/main/install.sh | sh
```

Die App landet in „Programme“ und startet. Dieselbe Zeile holt später auch die neueste Version.

**Ohne Terminal:**
1. [RAW-Look.dmg laden](https://github.com/creecha1/RAW-Look/releases/latest/download/RAW-Look.dmg), öffnen und **RAW-Look** auf „Programme“ ziehen.
2. Die App öffnen. macOS blockiert sie beim ersten Mal, weil sie nicht bei Apple registriert ist.
3. Systemeinstellungen > Datenschutz & Sicherheit > ganz unten **Dennoch öffnen**.

Fragt macOS nach dem Zugriff auf Wechselmedien, erlauben. Sonst sieht die App die SSD nicht.

Benötigt macOS 13 oder neuer. Die Oberfläche läuft in Chrome, Edge oder Brave als eigenes
Fenster, sonst im Standardbrowser. Es wird nichts ins Internet übertragen.

## Gut zu wissen
- Bewertungen werden sofort gespeichert, in `~/Library/Application Support/RAW-Look`.
- Verschoben wird erst auf Knopfdruck am Ende. Vorhandene Dateien werden nie überschrieben.
- Auf ein anderes Laufwerk wird kopiert, geprüft und erst dann das Original entfernt.
- Bettet die Kamera nur eine kleine Vorschau ein (z. B. A7 III), entwickelt macOS das RAW
  beim ersten Zoomen; danach werden die nächsten Bilder im Voraus entwickelt.

## Entwickeln
Die App ist ein Go-Programm ohne weitere Pakete, die Oberfläche steckt in `ui.html`.

`go test ./...` (mit `ARW_SAMPLES=/ordner` auch gegen echte Dateien), `./build.sh` baut die App.
Nur dafür wird [Go](https://go.dev/dl/) gebraucht. Eine neue Versionsnummer in `Info.plist` erzeugt beim Push auf `main` ein neues Release.

## Lizenz
[MIT](LICENSE). Die fertige App enthält Teile von Go, siehe [THIRD_PARTY.txt](THIRD_PARTY.txt).

RAW-Look ist ein privates Projekt und steht in keiner Verbindung zu Sony oder Apple.
