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

package profile

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"volcano.sh/apis/pkg/apis/scheduling"

	"volcano.sh/volcano/pkg/scheduler/api"
)

func TestBuildOfReset(t *testing.T) {
	Reset()
	defer Reset()

	pg := BuildAPIPodGroupV1Anno("pg1", "ns1", "q1", 1, map[string]string{
		TaskPropertyKey: string(PropertyExp),
		TaskTypeKey:     string(TypeTrain),
	})
	job := api.NewJobInfo("job1")
	job.SetPodGroup(&api.PodGroup{PodGroup: *pg})
	job.Queue = "q1"

	queue := api.NewQueueInfo(&scheduling.Queue{
		ObjectMeta: metav1.ObjectMeta{Name: "q1"},
		Spec:       scheduling.QueueSpec{Weight: 1},
	})

	stats := Build(
		map[api.JobID]*api.JobInfo{job.UID: job},
		map[api.QueueID]*api.QueueInfo{queue.UID: queue},
		nil,
	)
	assert.Equal(t, 1, stats.Jobs)

	got := Of(job)
	assert.True(t, got.Reclaimable)
	assert.True(t, got.InQueuePreemptable)
	assert.Equal(t, JobPropertyExpMedium, got.Property)

	qp := QueueOf(queue)
	assert.True(t, qp.HasReclaimable, "exp-medium job is reclaimable")

	// Unknown job falls back to parsing its PodGroup.
	orphan := api.NewJobInfo("orphan")
	orphan.SetPodGroup(&api.PodGroup{PodGroup: *pg})
	assert.Equal(t, ParseJob(orphan.PodGroup), Of(orphan))

	Reset()
	// After reset, Of parses the PodGroup directly.
	assert.Equal(t, ParseJob(job.PodGroup), Of(job))
	assert.False(t, QueueOf(queue).HasReclaimable, "without session table HasReclaimable is unset")
}

func TestBuildInvalidKeys(t *testing.T) {
	Reset()
	defer Reset()

	pg := BuildAPIPodGroupV1Anno("pg1", "ns1", "q1", 1, map[string]string{
		JobReclaimable: "not-bool",
	})
	job := api.NewJobInfo("job1")
	job.SetPodGroup(&api.PodGroup{PodGroup: *pg})

	stats := Build(
		map[api.JobID]*api.JobInfo{job.UID: job},
		map[api.QueueID]*api.QueueInfo{},
		nil,
	)
	assert.Equal(t, 1, stats.InvalidKeys[JobReclaimable])
}

func TestOfConcurrentWithBuild(t *testing.T) {
	Reset()
	defer Reset()

	pg := BuildAPIPodGroupV1Anno("pg1", "ns1", "q1", 1, map[string]string{
		TaskPropertyKey: string(PropertyProd),
	})
	jobs := make(map[api.JobID]*api.JobInfo, 32)
	for i := 0; i < 32; i++ {
		id := api.JobID(string(rune('a' + i)))
		job := api.NewJobInfo(id)
		job.SetPodGroup(&api.PodGroup{PodGroup: *pg})
		jobs[id] = job
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				for _, job := range jobs {
					_ = Of(job)
				}
			}
		}()
	}
	for i := 0; i < 20; i++ {
		Build(jobs, nil, nil)
		Reset()
	}
	wg.Wait()
}

func TestIsElasticInferJob(t *testing.T) {
	Reset()
	defer Reset()

	pg := BuildAPIPodGroupV1Anno("pg1", "ns1", "q1", 1, map[string]string{
		TaskPropertyKey: string(PropertyElasOffInfer),
		TaskTypeKey:     string(TypeOfflineInfer),
	})
	job := api.NewJobInfo("job1")
	job.SetPodGroup(&api.PodGroup{PodGroup: *pg})

	assert.True(t, IsElasticInferJob(job))
	assert.False(t, IsElasticInferJob(nil))
}

func TestOfWithoutBuild(t *testing.T) {
	Reset()

	pg := BuildAPIPodGroupV1Anno("pg1", "ns1", "q1", 1, map[string]string{
		TaskPropertyKey: string(PropertyExp),
	})
	job := api.NewJobInfo("job1")
	job.Queue = "q1"
	job.SetPodGroup(&api.PodGroup{PodGroup: *pg})
	assert.Equal(t, ParseJob(job.PodGroup), Of(job))
	assert.Equal(t, JobProfile{}, Of(&api.JobInfo{}), "nil PodGroup yields zero profile")
	assert.Equal(t, JobProfile{}, Of(nil))

	queue := api.NewQueueInfo(&scheduling.Queue{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "q1",
			Annotations: map[string]string{EnablePreemptLowPriority: "true"},
		},
	})
	qp := QueueOf(queue)
	assert.True(t, qp.PreemptLow)
	assert.False(t, qp.HasReclaimable, "HasReclaimable requires Build")
	assert.Equal(t, QueueProfile{}, QueueOf(nil))
	assert.Equal(t, QueueProfile{}, QueueOf(&api.QueueInfo{Name: "no-object"}))
}

func TestQueueHasReclaimableFallback(t *testing.T) {
	Reset()

	queue := api.NewQueueInfo(&scheduling.Queue{ObjectMeta: metav1.ObjectMeta{Name: "q1"}})
	newJob := func(id string, anno map[string]string) *api.JobInfo {
		job := api.NewJobInfo(api.JobID(id))
		job.Queue = "q1"
		job.SetPodGroup(&api.PodGroup{PodGroup: *BuildAPIPodGroupV1Anno(id, "ns1", "q1", 1, anno)})
		return job
	}
	plain := newJob("plain", map[string]string{TaskPropertyKey: string(PropertyProd)})
	reclaimable := newJob("reclaimable", map[string]string{TaskPropertyKey: string(PropertyExp)})
	elastic := newJob("elastic", map[string]string{JobElasticable: "true"})

	byQueue := func(jobs ...*api.JobInfo) map[api.QueueID]map[api.JobID]*api.JobInfo {
		m := map[api.JobID]*api.JobInfo{}
		for _, j := range jobs {
			m[j.UID] = j
		}
		return map[api.QueueID]map[api.JobID]*api.JobInfo{"q1": m}
	}

	assert.False(t, QueueHasReclaimable(nil, byQueue(reclaimable)))
	assert.False(t, QueueHasReclaimable(queue, nil))
	assert.False(t, QueueHasReclaimable(queue, byQueue(plain)))
	assert.True(t, QueueHasReclaimable(queue, byQueue(plain, reclaimable)))
	assert.True(t, QueueHasReclaimable(queue, byQueue(plain, elastic)))
}
