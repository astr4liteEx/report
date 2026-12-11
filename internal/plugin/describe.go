package plugin

import (
	"encoding/json/v2"
	"time"

	"github.com/astr4liteEx/chainkit/extension"
	"github.com/astr4liteEx/chainkit/record"

	"github.com/astr4liteEx/report/sdk"
)

// An Answer is what a plugin said to --describe, or why it said nothing.
type Answer struct {
	Desc sdk.Description
	Err  error
}

// A Describer asks plugins to describe themselves through the shared host,
// remembering answers in CacheFile (when set) until the plugin file changes.
// Env is also the environment report runs the plugin with.
type Describer struct {
	Env       []string
	Timeout   time.Duration
	CacheFile string
}

// Describe asks each plugin, in parallel, keyed by name.
func (d *Describer) Describe(ps []Plugin) map[string]Answer {
	shared := extension.Describer{Env: d.Env, Timeout: d.Timeout, CacheFile: d.CacheFile}
	answers := shared.Describe(ps)
	out := make(map[string]Answer, len(answers))
	for name, a := range answers {
		if a.Err != nil {
			out[name] = Answer{Err: a.Err}
			continue
		}
		desc, err := toSDK(a.Description)
		out[name] = Answer{Desc: desc, Err: err}
	}
	return out
}

// toSDK converts the shared description to report's typed one, keeping
// unknown members and raw schema and requirement JSON.
func toSDK(d record.Description) (sdk.Description, error) {
	var out sdk.Description
	b, err := json.Marshal(d, json.Deterministic(true))
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(b, &out)
	return out, err
}
