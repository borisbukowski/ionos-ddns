// main.go

// ddns - IONOS IPv6 DynDNS updater
// Copyright (C) 2026 Boris Bukowski
//
// This program is free software; you can redistribute it and/or modify
// it under the terms of the GNU General Public License version 2 as
// published by the Free Software Foundation.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License along
// with this program; if not, write to the Free Software Foundation, Inc.,
// 51 Franklin Street, Fifth Floor, Boston, MA 02110-1301 USA.

package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
	"context"
)

const apiBase = "https://api.hosting.ionos.com/dns/v1"

type record struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Content  string `json:"content"`
	TTL      int    `json:"ttl"`
	Prio     int    `json:"prio"`
	Disabled bool   `json:"disabled"`
}

type zone struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Records []record `json:"records"`
}

var client = &http.Client{Timeout: 15 * time.Second}

func api(method, path string, key string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, apiBase+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Key", key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s -> %d: %s", method, path, resp.StatusCode, string(data))
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// currentIPv6 fragt einen IPv6-only Dienst ab (erzwingt tcp6).
func currentIPv6() (string, error) {
	c := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
				d := net.Dialer{Timeout: 10 * time.Second}
				return d.DialContext(ctx, "tcp6", addr)
			},
		},
	}
	resp, err := c.Get("https://api6.ipify.org")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	ip := net.ParseIP(strings.TrimSpace(string(b)))
	if ip == nil || ip.To4() != nil {
		return "", fmt.Errorf("keine gültige IPv6: %q", string(b))
	}
	return ip.String(), nil
}

func sameIP(a, b string) bool {
	x, y := net.ParseIP(a), net.ParseIP(b)
	return x != nil && y != nil && x.Equal(y)
}

func main() {
	zoneName := flag.String("zone", "", "Zonenname, z.B. example.com")
	hosts := flag.String("hosts", "", "FQDNs, kommagetrennt, z.B. home.example.com,nas.example.com")
	ipFlag := flag.String("ip", "", "IPv6 manuell setzen (sonst automatisch ermitteln)")
	ttl := flag.Int("ttl", 300, "TTL für neue Werte")
	dry := flag.Bool("dry", false, "nichts ändern, nur anzeigen")
	flag.Parse()

	key := os.Getenv("IONOS_API_KEY") // Format: prefix.secret
	if key == "" || *zoneName == "" || *hosts == "" {
		log.Fatal("Nutzung: IONOS_API_KEY=prefix.secret ./ddns -zone example.com -hosts home.example.com")
	}

	ip := *ipFlag
	var err error
	if ip == "" {
		if ip, err = currentIPv6(); err != nil {
			log.Fatalf("IPv6 ermitteln: %v", err)
		}
	}
	log.Printf("aktuelle IPv6: %s", ip)

	var zones []zone
	if err := api("GET", "/zones", key, nil, &zones); err != nil {
		log.Fatal(err)
	}
	var zoneID string
	for _, z := range zones {
		if strings.EqualFold(z.Name, *zoneName) {
			zoneID = z.ID
		}
	}
	if zoneID == "" {
		log.Fatalf("Zone %q nicht gefunden", *zoneName)
	}

	var z zone
	if err := api("GET", "/zones/"+zoneID+"?recordType=AAAA", key, nil, &z); err != nil {
		log.Fatal(err)
	}

	failed := false
	for _, h := range strings.Split(*hosts, ",") {
		h = strings.TrimSpace(strings.TrimSuffix(h, "."))
		var rec *record
		for i := range z.Records {
			if z.Records[i].Type == "AAAA" && strings.EqualFold(z.Records[i].Name, h) {
				rec = &z.Records[i]
			}
		}
		if rec == nil {
			log.Printf("[%s] kein AAAA-Record vorhanden, übersprungen", h)
			continue
		}
		if sameIP(rec.Content, ip) {
			log.Printf("[%s] unverändert (%s)", h, rec.Content)
			continue
		}
		log.Printf("[%s] %s -> %s", h, rec.Content, ip)
		if *dry {
			continue
		}
		body := map[string]any{
			"content":  ip,
			"ttl":      *ttl,
			"prio":     rec.Prio,
			"disabled": rec.Disabled,
		}
		if err := api("PUT", "/zones/"+zoneID+"/records/"+rec.ID, key, body, nil); err != nil {
			log.Printf("[%s] Update fehlgeschlagen: %v", h, err)
			failed = true
			continue
		}
		log.Printf("[%s] aktualisiert", h)
	}
	if failed {
		os.Exit(1)
	}
}
