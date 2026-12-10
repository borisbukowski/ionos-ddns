# ddns – IONOS IPv6 DynDNS Updater

Kleines Go-Programm (nur Standardbibliothek), das die aktuelle öffentliche IPv6-Adresse ermittelt, sie mit den AAAA-Records in IONOS DNS vergleicht und nur bei einer Änderung aktualisiert.

## Funktionsweise

1. Ermittelt die öffentliche IPv6 über `https://api6.ipify.org` (erzwungen über `tcp6`) oder nimmt den Wert von `-ip`.
2. Sucht die Zone per `GET /dns/v1/zones` und lädt deren AAAA-Records.
3. Vergleicht je Host die IP im Record mit der aktuellen (`net.IP.Equal`, daher egal ob Kurz- oder Langform).
4. Nur bei Abweichung: `PUT /dns/v1/zones/{zoneId}/records/{recordId}`.

## Voraussetzungen

- Go 1.18 oder neuer
- IONOS DNS API Key im Format `prefix.secret` (IONOS Developer Portal)
- Die AAAA-Records existieren bereits (das Programm legt keine neuen an)
- Ein Host mit funktionierender IPv6-Konnektivität

## Build

```bash
go mod init ddns
go build -o ddns .
```

## Nutzung

```bash
export IONOS_API_KEY="prefix.secret"

# Nur anzeigen, nichts ändern
./ddns -zone example.com -hosts home.example.com,nas.example.com -dry

# Aktualisieren
./ddns -zone example.com -hosts home.example.com,nas.example.com
```

### Parameter

| Flag | Default | Beschreibung |
|------|---------|--------------|
| `-zone` | – | Zonenname, z. B. `example.com` (Pflicht) |
| `-hosts` | – | FQDNs, kommagetrennt (Pflicht) |
| `-ip` | auto | IPv6 manuell vorgeben |
| `-ttl` | 300 | TTL beim Update |
| `-dry` | false | Trockenlauf ohne Änderungen |

Umgebungsvariable: `IONOS_API_KEY` (Pflicht).

Exit-Code `1`, wenn mindestens ein Update fehlschlug.

## Betrieb mit systemd

`/etc/ionos-ddns.env`:

```
IONOS_API_KEY=prefix.secret
```

```bash
sudo chmod 600 /etc/ionos-ddns.env
sudo install -m 755 ddns /usr/local/bin/ddns
```

`/etc/systemd/system/ionos-ddns.service`:

```ini
[Unit]
Description=IONOS IPv6 DDNS update
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
EnvironmentFile=/etc/ionos-ddns.env
ExecStart=/usr/local/bin/ddns -zone example.com -hosts home.example.com
```

`/etc/systemd/system/ionos-ddns.timer`:

```ini
[Unit]
Description=IONOS IPv6 DDNS timer

[Timer]
OnBootSec=1min
OnUnitActiveSec=5min

[Install]
WantedBy=timers.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now ionos-ddns.timer
journalctl -u ionos-ddns.service -e
```

## Hinweise

- Mit IPv6 Privacy Extensions ist die ermittelte Adresse die temporäre ausgehende. Für eine stabile Adresse `-ip` setzen oder die Adresse vom Interface auslesen.
- Das Programm nutzt die IONOS Hosting-DNS-API (`api.hosting.ionos.com`, Header `X-API-Key`). Die IONOS-Cloud-DNS-API (Bearer-Token) ist nicht kompatibel.
- Den API Key nie ins Repository committen.

## Troubleshooting

| Meldung | Ursache |
|---------|---------|
| `Zone ... nicht gefunden` | Falscher Zonenname oder Key ohne Zugriff |
| `kein AAAA-Record vorhanden` | Record zuerst manuell in IONOS anlegen |
| `keine gültige IPv6` | Host hat keine globale IPv6-Verbindung |
| HTTP 401/403 | API Key falsch oder ohne Berechtigung |
