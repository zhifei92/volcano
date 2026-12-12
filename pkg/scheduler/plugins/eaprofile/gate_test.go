/*
Copyright 2026 The Volcano Authors.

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
	"testing"

	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"volcano.sh/apis/pkg/apis/scheduling"
	"volcano.sh/volcano/pkg/scheduler/api"
	"volcano.sh/volcano/pkg/scheduler/cache"
	"volcano.sh/volcano/pkg/scheduler/conf"
	"volcano.sh/volcano/pkg/scheduler/ea/profile"
	"volcano.sh/volcano/pkg/scheduler/ea/profile/profiletest"
	"volcano.sh/volcano/pkg/scheduler/framework"
	schutil "volcano.sh/volcano/pkg/scheduler/plugins/util"
)

type gateFixture struct {
	ssn *framework.Session
	job *api.JobInfo
	q   *api.QueueInfo
}

// newGateFixture builds a session with one queue holding the preemptor job and
// (optionally) a reclaimable victim job in the same queue.
func newGateFixture(jobReclaimable, preemptLow, queueHasReclaimableVictim bool) gateFixture {
	q := api.NewQueueInfo(&scheduling.Queue{
		ObjectMeta: metav1.ObjectMeta{Name: "q1"},
		Spec:       scheduling.QueueSpec{Weight: 1},
	})
	profiletest.SetQueuePreemptLow(q, preemptLow)

	newJob := func(uid api.JobID, reclaimable bool) *api.JobInfo {
		pg := profile.BuildAPIPodGroupV1Anno(string(uid), "ns1", "q1", 1, map[string]string{})
		j := api.NewJobInfo(uid)
		j.SetPodGroup(&api.PodGroup{PodGroup: *pg})
		j.Queue = q.UID
		profiletest.SetReclaimable(j, reclaimable)
		return j
	}

	job := newJob("ns1/preemptor", jobReclaimable)
	jobs := map[api.JobID]*api.JobInfo{job.UID: job}
	if queueHasReclaimableVictim {
		victim := newJob("ns1/victim", true)
		jobs[victim.UID] = victim
	}
	ssn := &framework.Session{
		Jobs:   jobs,
		Queues: map[api.QueueID]*api.QueueInfo{q.UID: q},
	}
	return gateFixture{ssn: ssn, job: job, q: q}
}

func TestPreemptorGateFn(t *testing.T) {
	tests := []struct {
		name           string
		jobReclaimable bool
		preemptLow     bool
		queueVictim    bool
		action         string
		want           int
	}{
		{name: "reclaimable job rejected", jobReclaimable: true, preemptLow: true, queueVictim: true, action: api.ActionPreempt, want: schutil.Reject},
		{name: "reclaimable job rejected even when queue has victims", jobReclaimable: true, queueVictim: true, action: api.ActionPreempt, want: schutil.Reject},
		{name: "preempt-low abstains", preemptLow: true, action: api.ActionPreempt, want: schutil.Abstain},
		{name: "queue with reclaimable victim abstains", queueVictim: true, action: api.ActionPreempt, want: schutil.Abstain},
		{name: "no preempt-low and no reclaimable victim rejected", action: api.ActionPreempt, want: schutil.Reject},
		{name: "allocate action abstains", jobReclaimable: true, action: api.ActionAllocate, want: schutil.Abstain},
		{name: "reclaim action abstains", action: api.ActionReclaim, want: schutil.Abstain},
		{name: "empty action abstains", action: "", want: schutil.Abstain},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			profile.Reset()
			defer profile.Reset()

			f := newGateFixture(tt.jobReclaimable, tt.preemptLow, tt.queueVictim)
			// Without Build: exercises the live-parse / JobsByQueue fallback path.
			got := preemptorGateFn(f.ssn)(f.job, tt.action)
			assert.Equal(t, tt.want, got)

			// With Build: table-backed profiles must give the same verdict.
			profile.Build(f.ssn.Jobs, f.ssn.Queues, f.ssn.Nodes)
			got = preemptorGateFn(f.ssn)(f.job, tt.action)
			assert.Equal(t, tt.want, got)
			assert.NotEqual(t, 1, got, "gate must never Permit")
		})
	}
}

func TestPreemptorGateFnNonJobAbstains(t *testing.T) {
	f := newGateFixture(true, false, false)
	fn := preemptorGateFn(f.ssn)
	assert.Equal(t, schutil.Abstain, fn("not-a-job", api.ActionPreempt))
	assert.Equal(t, schutil.Abstain, fn(nil, api.ActionPreempt))
	assert.Equal(t, schutil.Abstain, fn((*api.JobInfo)(nil), api.ActionPreempt))
	assert.Equal(t, schutil.Abstain, fn(&api.TaskInfo{}, api.ActionPreempt))
}

func TestPreemptorGateFnMissingQueueRejects(t *testing.T) {
	f := newGateFixture(false, true, true)
	f.job.Queue = "unknown"
	// nil queue yields zero profile: no PreemptLow and no reclaimable victims.
	assert.Equal(t, schutil.Reject, preemptorGateFn(f.ssn)(f.job, api.ActionPreempt))
}

func TestPreemptorGateOnlyRejectOrAbstain(t *testing.T) {
	profile.Reset()
	defer profile.Reset()

	actions := []string{api.ActionPreempt, api.ActionAllocate, api.ActionReclaim, api.ActionBackfill, "other"}
	bools := []bool{false, true}
	for _, jr := range bools {
		for _, pl := range bools {
			for _, qv := range bools {
				f := newGateFixture(jr, pl, qv)
				fn := preemptorGateFn(f.ssn)
				for _, action := range actions {
					got := fn(f.job, action)
					assert.Truef(t, got == schutil.Abstain || got == schutil.Reject,
						"jr=%v pl=%v qv=%v action=%s got=%d", jr, pl, qv, action, got)
				}
			}
		}
	}
}

func TestPreemptorGateWiring(t *testing.T) {
	framework.RegisterPluginBuilder(PluginName, New)
	defer framework.CleanupPluginBuilders()
	enabled := true

	tiers := []conf.Tier{{Plugins: []conf.PluginOption{{
		Name:                  PluginName,
		EnabledActionExcluded: &enabled,
	}}}}

	t.Run("default enabled", func(t *testing.T) {
		defer profile.Reset()
		f := newGateFixture(true, false, false)
		ssn := framework.OpenSession(cache.NewDefaultMockSchedulerCache("test-scheduler"), tiers, nil)
		defer framework.CloseSession(ssn)
		ssn.Jobs = f.ssn.Jobs
		ssn.Queues = f.ssn.Queues

		p := New(nil)
		p.OnSessionOpen(ssn)
		assert.True(t, ssn.IsActionExcluded(f.job, api.ActionPreempt))
		assert.False(t, ssn.IsActionExcluded(f.job, api.ActionAllocate))
	})

	t.Run("disabled by argument", func(t *testing.T) {
		defer profile.Reset()
		framework.RegisterPluginBuilder(PluginName, func(framework.Arguments) framework.Plugin {
			return New(framework.Arguments{PreemptorGateKey: false})
		})
		defer framework.RegisterPluginBuilder(PluginName, New)
		f := newGateFixture(true, false, false)
		ssn := framework.OpenSession(cache.NewDefaultMockSchedulerCache("test-scheduler"), tiers, nil)
		defer framework.CloseSession(ssn)
		ssn.Jobs = f.ssn.Jobs
		ssn.Queues = f.ssn.Queues

		p := New(framework.Arguments{PreemptorGateKey: false})
		p.OnSessionOpen(ssn)
		assert.False(t, ssn.IsActionExcluded(f.job, api.ActionPreempt))
	})
}
