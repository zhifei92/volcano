/*
Copyright 2025 The Volcano Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/VERSION-2.0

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
	"volcano.sh/volcano/pkg/scheduler/ea/profile"
	"volcano.sh/volcano/pkg/scheduler/framework"
)

func TestOnSessionOpenBuildsAndCloseResets(t *testing.T) {
	profile.Reset()
	defer profile.Reset()

	pg := profile.BuildAPIPodGroupV1Anno("pg1", "ns1", "q1", 1, map[string]string{
		profile.TaskPropertyKey: string(profile.PropertyExp),
		profile.TaskTypeKey:     string(profile.TypeTrain),
	})
	job := api.NewJobInfo("job1")
	job.SetPodGroup(&api.PodGroup{PodGroup: *pg})
	job.Queue = "q1"

	queue := api.NewQueueInfo(&scheduling.Queue{
		ObjectMeta: metav1.ObjectMeta{Name: "q1"},
		Spec:       scheduling.QueueSpec{Weight: 1},
	})

	ssn := framework.OpenSession(cache.NewDefaultMockSchedulerCache("test-scheduler"), nil, nil)
	defer framework.CloseSession(ssn)
	ssn.Jobs = map[api.JobID]*api.JobInfo{job.UID: job}
	ssn.Queues = map[api.QueueID]*api.QueueInfo{queue.UID: queue}

	p := New(nil)
	assert.Equal(t, PluginName, p.Name())
	p.OnSessionOpen(ssn)

	got := profile.Of(job)
	assert.True(t, got.Reclaimable)
	assert.Equal(t, profile.JobPropertyExpMedium, got.Property)
	assert.Equal(t, profile.JobTypeTrain, got.Type)
	assert.True(t, profile.QueueOf(queue).HasReclaimable)

	p.OnSessionClose(ssn)
	assert.False(t, profile.QueueOf(queue).HasReclaimable, "after Reset, live ParseQueue has no HasReclaimable")
}

func TestNewIgnoresLegacyGPUModelFileArg(t *testing.T) {
	// ConfigMap hot-reload was removed; a leftover arg must not break New.
	p := New(framework.Arguments{"eaprofile.gpu-model-file": "/tmp/ignored.yaml"})
	assert.Equal(t, PluginName, p.Name())
}
