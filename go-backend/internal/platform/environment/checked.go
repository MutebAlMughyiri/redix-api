// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package environment

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

// parse reads the settings that must be well formed, stopping at the first that is not, named: the signing key, in base64; the idle times,
// as durations above zero; the stores' and monitoring's links; and the loopback addresses of the profiler and the metrics page.
func (s *Settings) parse(get func(key, fallback string) string) error {
	key, err := base64.StdEncoding.DecodeString(get("Jwt__SigningKey", ""))
	if err != nil || len(key) == 0 {
		return errors.New("set the REDIX_Jwt__SigningKey environment variable to a key written in base64")
	}
	s.SigningKey = key
	if s.SessionIdle, err = durationOf(get, "Sessions__IdleTimeout", SessionIdleDefault); err != nil {
		return err
	}
	if s.WebSessionIdle, err = durationOf(get, "Sessions__WebIdleTimeout", SessionIdleDefault); err != nil {
		return err
	}
	if s.Stores, s.MonitoringURL, err = linksOf(get); err != nil {
		return err
	}
	if s.ProfilingAddress, err = loopbackAddressOf(get, "Profiling__Address", "127.0.0.1:6060"); err != nil {
		return err
	}
	s.MetricsAddress, err = loopbackAddressOf(get, "Metrics__Address", "127.0.0.1:9470")
	return err
}

// durationOf reads key's duration, fallback for one not set; one not above zero stops the server, naming its variable.
func durationOf(get func(key, fallback string) string, key string, fallback time.Duration) (time.Duration, error) {
	length, err := time.ParseDuration(get(key, fallback.String()))
	if err != nil || length <= 0 {
		return 0, fmt.Errorf("REDIX_%s: a duration, such as 12h or 30m: %q", key, get(key, ""))
	}
	return length, nil
}

// linksOf reads the addresses the web's links open: REDIX's page in each store, "" for a store that does not list it (redix-api #162 R8, G6),
// and the Grafana Shared settings › Monitoring opens (#151 D11). Anything but empty or an https:// address stops the server, naming its
// variable, so no link opens a script.
func linksOf(get func(key, fallback string) string) (Stores, string, error) {
	stores := Stores{AppStore: get("Stores__AppStore", ""), GooglePlay: get("Stores__GooglePlay", ""), AppGallery: get("Stores__AppGallery", "")}
	monitoring := get("Monitoring__Url", "https://localhost:3000")
	for key, address := range map[string]string{
		"Stores__AppStore": stores.AppStore, "Stores__GooglePlay": stores.GooglePlay, "Stores__AppGallery": stores.AppGallery, "Monitoring__Url": monitoring,
	} {
		if address != "" && !strings.HasPrefix(address, "https://") {
			return Stores{}, "", fmt.Errorf("REDIX_%s: empty, or an https:// address: %q", key, address)
		}
	}
	return stores, monitoring, nil
}

// loopbackAddressOf is where key's page listens, the profiler's or the metrics page's, read by get, "" while it is off: anything but empty or
// a port on a loopback address, such as example, stops the server, naming its variable, so the page never answers past the server.
func loopbackAddressOf(get func(key, fallback string) string, key, example string) (string, error) {
	address := get(key, "")
	if address == "" {
		return "", nil
	}
	host, _, err := net.SplitHostPort(address)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
		return "", fmt.Errorf("REDIX_%s: empty, or a port on the server itself, as %s: %q", key, example, address)
	}
	return address, nil
}
