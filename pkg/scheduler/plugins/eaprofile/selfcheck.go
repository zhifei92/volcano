/*
Copyright 2025 The Volcano Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package eaprofile

import (
	"sort"
	"strings"
	"sync"

	"k8s.io/klog/v2"

	"volcano.sh/volcano/pkg/scheduler/conf"
)

const (
	ruleSelfHooksDisabled = "R1"
	ruleVictimAfterSelf   = "R2"
	ruleMustBeforeReaders = "R3"
)

// Plugins known to register Preemptable / Reclaimable / UnifiedEvictable hooks.
var victimPlugins = map[string]struct{}{
	"task-property": {}, "elastic": {}, "notebook": {}, "capacity": {}, "conformance": {},
	"priority": {}, "gang": {}, "tdm": {}, "pdb": {}, "drf": {}, "proportion": {},
	"cdp": {}, "extender": {},
}

var sessionOpenReaders = map[string]struct{}{
	"capacity": {}, "proportion": {}, "overcommit": {},
}

type violations struct {
	rules map[string]string // rule -> detail
}

func (v *violations) Has(rule string) bool {
	_, ok := v.rules[rule]
	return ok
}

func (v *violations) add(rule, detail string) {
	if v.rules == nil {
		v.rules = map[string]string{}
	}
	v.rules[rule] = detail
}

func (v *violations) signature() string {
	if len(v.rules) == 0 {
		return ""
	}
	keys := make([]string, 0, len(v.rules))
	for k := range v.rules {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+":"+v.rules[k])
	}
	return strings.Join(parts, "|")
}

var (
	lastViolationSigMu sync.Mutex
	lastViolationSig   string
)

func on(b *bool) bool { return b != nil && *b }

func selfCheck(tiers []conf.Tier) *violations {
	v := &violations{}
	flat := make([]conf.PluginOption, 0)
	selfIdx := -1
	selfTier := -1
	var selfOpt *conf.PluginOption

	for ti, tier := range tiers {
		for _, p := range tier.Plugins {
			flat = append(flat, p)
			if p.Name == PluginName {
				idx := len(flat) - 1
				selfIdx = idx
				selfTier = ti
				opt := p
				selfOpt = &opt
			}
		}
	}

	if selfOpt != nil {
		if !on(selfOpt.EnabledPreemptable) || !on(selfOpt.EnabledReclaimable) || !on(selfOpt.EnabledActionExcluded) {
			v.add(ruleSelfHooksDisabled, "enablePreemptable/Reclaimable/ActionExcluded must be true")
		}
	}

	if selfTier >= 0 {
		for ti := selfTier + 1; ti < len(tiers); ti++ {
			for _, p := range tiers[ti].Plugins {
				if _, known := victimPlugins[p.Name]; !known {
					continue
				}
				if on(p.EnabledPreemptable) || on(p.EnabledReclaimable) {
					v.add(ruleVictimAfterSelf, "victim plugin "+p.Name+" after eaprofile")
				}
			}
		}
	}

	if selfIdx >= 0 {
		for i, p := range flat {
			if _, ok := sessionOpenReaders[p.Name]; !ok {
				continue
			}
			if i < selfIdx {
				continue
			}
			v.add(ruleMustBeforeReaders, "eaprofile must precede "+p.Name)
		}
	}

	return v
}

func reportViolations(v *violations) {
	sig := v.signature()
	updateConfigViolation(v)
	if sig == "" {
		lastViolationSigMu.Lock()
		lastViolationSig = ""
		lastViolationSigMu.Unlock()
		return
	}
	lastViolationSigMu.Lock()
	changed := sig != lastViolationSig
	lastViolationSig = sig
	lastViolationSigMu.Unlock()
	if changed {
		klog.Errorf("eaprofile: config violation: %s", sig)
	}
}
