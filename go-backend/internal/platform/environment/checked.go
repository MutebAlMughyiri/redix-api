// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package environment

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"strconv"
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

// The keys of REDIX's page in each store, which the web's sign-in names (redix-api #162 D6) and the app's update screen opens (redix-app #139).
const (
	appStoreKey   = "Stores__AppStore"
	googlePlayKey = "Stores__GooglePlay"
	appGalleryKey = "Stores__AppGallery"
)

// linksOf reads the addresses the web's links open: REDIX's page in each store, "" for a store that does not list it (redix-api #162 R8, G6),
// and the Grafana Shared settings › Monitoring opens (#151 D11). Anything but empty or an https:// address stops the server, naming its
// variable, so no link opens a script.
func linksOf(get func(key, fallback string) string) (Stores, string, error) {
	stores := Stores{AppStore: get(appStoreKey, ""), GooglePlay: get(googlePlayKey, ""), AppGallery: get(appGalleryKey, "")}
	monitoring := get("Monitoring__Url", "https://localhost:3000")
	for key, address := range map[string]string{
		appStoreKey: stores.AppStore, googlePlayKey: stores.GooglePlay, appGalleryKey: stores.AppGallery, "Monitoring__Url": monitoring,
	} {
		if address != "" && !strings.HasPrefix(address, "https://") {
			return Stores{}, "", fmt.Errorf("REDIX_%s: empty, or an https:// address: %q", key, address)
		}
	}
	return stores, monitoring, nil
}

// UpdateLinked refuses settings, by key, that require an app build, appMinimumBuild above 0, while a store's link is empty, naming each empty
// one: the update screen would send a phone from that store nowhere (the owner, 1 Jan 2027, redix-app #139 R4).
func UpdateLinked(settings map[string]string) error {
	if minimum, _ := strconv.Atoi(settings["appMinimumBuild"]); minimum <= 0 {
		return nil
	}
	var empty []string
	for _, key := range []string{appStoreKey, googlePlayKey, appGalleryKey} {
		if settings[key] == "" {
			empty = append(empty, "REDIX_"+key)
		}
	}
	if len(empty) == 0 {
		return nil
	}
	return fmt.Errorf("REDIX_appMinimumBuild: above 0 only once every store's link is set, and these are empty: %s", strings.Join(empty, ", "))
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
