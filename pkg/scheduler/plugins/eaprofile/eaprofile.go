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
	"k8s.io/klog/v2"

	"volcano.sh/volcano/pkg/scheduler/ea/profile"
	"volcano.sh/volcano/pkg/scheduler/framework"
)

const (
	// PluginName is the scheduler plugin name.
	PluginName = "eaprofile"

	// PreemptorGateKey toggles the preemptor ActionExcludedFn (default true).
	PreemptorGateKey = "eaprofile.preemptor-gate"
	// OnlineTimeoutGateKey toggles SchGated translation for online timeouts (default true).
	OnlineTimeoutGateKey = "eaprofile.online-timeout-gate"
)

type eaProfilePlugin struct {
	pluginArguments   framework.Arguments
	preemptorGate     bool
	onlineTimeoutGate bool
}

// New creates the eaprofile plugin (1b): builds the session profile table,
// translates SchGated / Preemptable, registers victim and preemptor hooks.
func New(arguments framework.Arguments) framework.Plugin {
	p := &eaProfilePlugin{
		pluginArguments:   arguments,
		preemptorGate:     true,
		onlineTimeoutGate: true,
	}
	arguments.GetBool(&p.preemptorGate, PreemptorGateKey)
	arguments.GetBool(&p.onlineTimeoutGate, OnlineTimeoutGateKey)
	return p
}

func (p *eaProfilePlugin) Name() string { return PluginName }

func (p *eaProfilePlugin) OnSessionOpen(ssn *framework.Session) {
	stats := profile.Build(ssn.Jobs, ssn.Queues, ssn.Nodes)
	reportBuildStats(stats)
	if len(stats.InvalidKeys) > 0 {
		klog.Warningf("eaprofile: profile build found invalid annotations: jobs=%d invalid=%v",
			stats.Jobs, stats.InvalidKeys)
	} else {
		klog.V(4).Infof("eaprofile: profile build done: jobs=%d", stats.Jobs)
	}

	violations := selfCheck(ssn.Tiers)
	reportViolations(violations)

	gated := 0
	if p.onlineTimeoutGate {
		gated = translateSchGated(ssn)
	}
	failClosed := violations.Has(ruleSelfHooksDisabled)
	preemptable := translatePreemptable(ssn, failClosed)
	overrideJobPreemptable(ssn)
	updateTranslatedGauge(gated, preemptable)

	ssn.AddPreemptableFn(PluginName, preemptableFn(ssn))
	ssn.AddReclaimableFn(PluginName, reclaimableFn(ssn))
	if p.preemptorGate {
		ssn.AddActionExcludedFn(PluginName, preemptorGateFn(ssn))
	}
}

func (p *eaProfilePlugin) OnSessionClose(ssn *framework.Session) {
	profile.Reset()
}
