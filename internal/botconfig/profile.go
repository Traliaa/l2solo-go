// Configuration adapted from pmbstyle/L2Solo a09aef1 launcher/main and config/default.ini.
// Changes: typed validation, encrypted credentials and a separate PostgreSQL profile.
package botconfig

import (
	"crypto/aes"
	"crypto/cipher"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
)

//go:embed catalog.json
var Catalog json.RawMessage

type Field struct {
	ID, Type, Value string
	Options         []string
}

var fields []Field

func init() {
	if err := json.Unmarshal(Catalog, &fields); err != nil {
		panic(err)
	}
}

type Values map[string]string

func Defaults() Values {
	v := Values{}
	for _, f := range fields {
		v[f.ID] = f.Value
	}
	return v
}
func Decode(b []byte) (Values, error) {
	v := Defaults()
	err := json.Unmarshal(b, &v)
	// Let an admin replace an endpoint removed from the allowlist. Chat
	// rechecks the full profile immediately before every outgoing request.
	if k := v.Invalid(); err != nil || k != "" && k != "AI.apiUrl" {
		return nil, errors.New("invalid profile")
	}
	return v, nil
}
func (v Values) Int(k string) int { n, _ := strconv.Atoi(v["AI."+k]); return n }
func (v Values) On(k string) bool { return v[k] == "true" }

const Router = "https://openrouter.ai/api/v1/chat/completions"
const Local = "http://127.0.0.1:11435/v1/chat/completions"

func Endpoints() []string {
	a := []string{Local, "http://127.0.0.1:11434/v1/chat/completions", Router, "https://api.openai.com/v1/chat/completions"}
	for _, s := range strings.Fields(os.Getenv("SOLO_AI_ENDPOINTS")) {
		u, err := url.Parse(s)
		if err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && !slices.Contains(a, s) {
			a = append(a, s)
		}
	}
	return a
}
func (v Values) Invalid() string {
	if len(v) != len(fields) {
		return "profile"
	}
	for _, f := range fields {
		k := f.ID
		s, ok := v[k]
		if !ok || len(s) > 512 || strings.TrimSpace(s) != s || strings.ContainsAny(s, "\x00\r\n") {
			return k
		}
		switch f.Type {
		case "boolean":
			if s != "true" && s != "false" {
				return k
			}
			continue
		case "select":
			if !slices.Contains(f.Options, s) {
				return k
			}
			continue
		}
		switch k {
		case "AI.apiUrl":
			if !slices.Contains(Endpoints(), s) {
				return k
			}
			continue
		case "AI.temperature":
			if s == "" {
				continue
			}
		case "AI.npcModel", "AI.partyRouterModel", "GameServer.advertisedHostname", "AI.providerOrder":
			continue
		case "AI.model", "Database.path", "AuthServer.hostname", "GameServer.hostname", "WorldObserver.hostname":
			if s == "" {
				return k
			}
			continue
		}
		lo, hi, whole := 0., float64(math.MaxInt32), true
		switch {
		case strings.HasSuffix(k, ".port"):
			lo, hi = 1, 65535
		case k == "General.maxLevel" || k == "ClanSimulation.founderMinLevel":
			lo, hi = 1, 78
		case strings.HasSuffix(k, "Rate"):
			lo, hi, whole = .01, 10000, false
		case strings.HasSuffix(k, "Chance") && strings.HasPrefix(k, "Enchant."):
			hi, whole = 100, false
		case k == "General.pkDeathDropChance" || k == "BotPopulation.pvpAggression" || strings.HasSuffix(k, "Fraction") || strings.HasSuffix(k, "Share") || k == "ClanSimulation.existingClanSuitabilityThreshold":
			hi, whole = 1, false
		case k == "ClanSimulation.adenaRateExponent" || k == "ClanSimulation.personalAdenaReserveMultiplier":
			whole = false
		case k == "BotPopulation.maxPlayingPopulation":
			hi = 100000
		case k == "GameServer.playerWarehouseSlots":
			lo, hi = 1, 1000
		case strings.HasPrefix(k, "Sieges."):
			whole = false
			if k != "Sieges.registrationLeadMinutes" {
				lo = .0001
			}
		case k == "AI.maxConcurrentRequests":
			lo, hi = 1, 128
		case k == "AI.requestsPerMinute":
			lo, hi = 1, 6000
		case k == "AI.temperature":
			hi, whole = 2, false
		case k == "AI.timeoutMs":
			lo, hi = 100, 120000
		case k == "AI.maxTokens":
			lo, hi = 1, 65536
		}
		n, e := strconv.ParseFloat(s, 64)
		_, ie := strconv.Atoi(s)
		if e != nil || math.IsNaN(n) || n < lo || n > hi || whole && ie != nil {
			return k
		}
	}
	if v.num("Sieges.intervalDays")*60 <= v.num("Sieges.registrationLeadMinutes")*60+v.num("Sieges.durationMinutes") {
		return "Sieges.intervalDays"
	}
	if v.num("ClanWars.minMembers") > v.num("ClanWars.maxMembers") {
		return "ClanWars.minMembers"
	}
	return ""
}
func (v Values) num(k string) float64 { x, _ := strconv.ParseFloat(v[k], 64); return x }
func (v Values) INI() string {
	var b strings.Builder
	seen := map[string]bool{}
	for _, f := range fields {
		section, _, _ := strings.Cut(f.ID, ".")
		if seen[section] {
			continue
		}
		seen[section] = true
		fmt.Fprintf(&b, "[%s]\n", section)
		for _, x := range fields {
			sec, key, _ := strings.Cut(x.ID, ".")
			if sec != section {
				continue
			}
			value := v[x.ID]
			switch x.ID {
			case "Sieges.intervalDays":
				value = strconv.FormatFloat(v.num(x.ID)/24, 'f', -1, 64)
			case "Sieges.registrationLeadMinutes":
				value = strconv.FormatFloat(v.num(x.ID)*60, 'f', -1, 64)
			case "AI.npcModel", "AI.requestsPerMinute", "AI.timeoutMs", "AI.maxTokens":
				continue
			}
			fmt.Fprintf(&b, "%s = %s\n", key, value)
		}
		b.WriteString("\n")
	}
	return b.String()
}
func Vault() (cipher.AEAD, error) {
	key, err := base64.StdEncoding.DecodeString(os.Getenv("SOLO_AI_MASTER_KEY"))
	if err != nil || len(key) != 32 {
		return nil, errors.New("master key unavailable")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
