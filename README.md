# RAW-Look

**ARW Sichter** ist eine Mac-App zum schnellen Sichten von Sony-ARW-Dateien: ordnerweise gut oder schlecht
wischen, Schärfe bei 100 % prüfen, schlechte Bilder in einen Ordner nach Wahl verschieben.

## Installieren
1. [Go](https://go.dev/dl/) installieren und im Projektordner `./build.sh` ausführen.
   Die App liegt danach in `build/`. **ARW Sichter** in den Ordner Programme ziehen.
2. Die App öffnen. Falls macOS sie blockiert, liegt das daran, dass sie nicht bei Apple registriert ist.
3. Dann Systemeinstellungen > Datenschutz & Sicherheit > ganz unten **Dennoch öffnen**.
4. Den Zugriff auf Wechselmedien erlauben, sonst sieht die App die SSD nicht.

Benötigt macOS 13 oder neuer. Die Oberfläche läuft in Chrome, Edge oder Brave als eigenes
Fenster, sonst im Standardbrowser. Es wird nichts ins Internet übertragen.

## Gut zu wissen
- Bewertungen werden sofort gespeichert, in `~/Library/Application Support/ARW Sichter`.
- Verschoben wird erst auf Knopfdruck am Ende. Vorhandene Dateien werden nie überschrieben.
- Auf ein anderes Laufwerk wird kopiert, geprüft und erst dann das Original entfernt.
- Bettet die Kamera nur eine kleine Vorschau ein (z. B. A7 III), entwickelt macOS das RAW
  beim ersten Zoomen; danach werden die nächsten Bilder im Voraus entwickelt.

## Entwickeln
Die App ist ein Go-Programm ohne weitere Pakete, die Oberfläche steckt in `ui.html`.

`go test ./...` (mit `ARW_SAMPLES=/ordner` auch gegen echte Dateien), `./build.sh` baut die App.
