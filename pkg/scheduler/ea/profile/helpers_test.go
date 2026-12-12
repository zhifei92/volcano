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
	"testing"

	"github.com/stretchr/testify/assert"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"volcano.sh/volcano/pkg/scheduler/api"
)

func TestIsReplicaGangJob(t *testing.T) {
	Reset()

	newJob := func(anno map[string]string) *api.JobInfo {
		job := api.NewJobInfo("job")
		a := map[string]string{TaskPropertyKey: string(PropertyElasOffInfer)}
		for k, v := range anno {
			a[k] = v
		}
		job.SetPodGroup(&api.PodGroup{PodGroup: *BuildAPIPodGroupV1Anno("pg", "ns", "q", 1, a)})
		return job
	}
	notElastic := api.NewJobInfo("plain")
	notElastic.SetPodGroup(&api.PodGroup{PodGroup: *BuildAPIPodGroupV1Anno("pg", "ns", "q", 1,
		map[string]string{ReplicaGangAnnotationKey: "true"})})

	assert.False(t, IsReplicaGangJob(nil))
	assert.False(t, IsReplicaGangJob(notElastic))
	assert.False(t, IsReplicaGangJob(&api.JobInfo{}))
	assert.False(t, IsReplicaGangJob(newJob(nil)))
	assert.False(t, IsReplicaGangJob(newJob(map[string]string{ReplicaGangAnnotationKey: "false"})))
	assert.False(t, IsReplicaGangJob(newJob(map[string]string{ReplicaGangAnnotationKey: "sometimes"})))
	assert.True(t, IsReplicaGangJob(newJob(map[string]string{ReplicaGangAnnotationKey: "true"})))
}

func TestJobMinResources(t *testing.T) {
	Reset()

	newTask := func(name string, cpu string, prio int32, elastic bool) *api.TaskInfo {
		pod := &v1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: name, UID: types.UID("uid-" + name)}}
		pod.Spec.NodeName = "n1"
		pod.Status.Phase = v1.PodRunning
		if elastic {
			pod.Annotations = map[string]string{PodElasticAble: "true"}
		}
		pod.Spec.Priority = &prio
		pod.Spec.Containers = []v1.Container{{Resources: v1.ResourceRequirements{
			Requests: api.BuildResourceList(cpu, "1G"),
		}}}
		return api.NewTaskInfo(pod)
	}
	build := func(anno map[string]string) *api.JobInfo {
		job := api.NewJobInfo("job")
		job.SetPodGroup(&api.PodGroup{PodGroup: *BuildAPIPodGroupV1Anno("pg", "ns", "q", 1, anno)})
		job.AddTaskInfo(newTask("elastic", "1", 10, true))
		job.AddTaskInfo(newTask("normal", "2", 1, false))
		return job
	}

	// Non-elastic job: no MinResources -> empty.
	plain := build(map[string]string{TaskPropertyKey: string(PropertyProd)})
	assert.True(t, JobMinResources(plain).IsEmpty())

	// Elastic job: MinAvailable(=1) protects the non-elastic task first (2 cpu).
	el := build(map[string]string{JobElasticable: "true"})
	got := JobMinResources(el)
	assert.Equal(t, float64(2000), got.MilliCPU)
	assert.Equal(t, float64(1000), JobElasticResources(el).MilliCPU, "allocated 3 cpu - min 2 cpu")
	assert.True(t, JobElasticResources(plain).MilliCPU == 3000, "no min resources: everything allocated is elastic")

	assert.True(t, JobMinResources(nil).IsEmpty())
}
