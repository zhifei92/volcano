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

package profile

import (
	"sort"
	"strconv"

	"volcano.sh/volcano/pkg/scheduler/api"
)

// IsElasticInferJob reports whether the job is an elastic-SLA inference job.
func IsElasticInferJob(job *api.JobInfo) bool {
	if job == nil {
		return false
	}
	p := Of(job)
	return p.Elastic && p.Property == JobPropertyElasticSLA
}

// JobMinResources returns the job's min resources. For elastic jobs without
// PodGroup.Spec.MinResources it approximates from currently allocated tasks.
func JobMinResources(job *api.JobInfo) *api.Resource {
	if job == nil {
		return api.EmptyResource()
	}
	if job.PodGroup != nil && job.PodGroup.Spec.MinResources == nil && Of(job).Elastic {
		return elasticMinResources(job, TaskElasticOf)
	}
	return job.GetMinResources()
}

// JobElasticResources returns the resources allocated beyond the job's min resources.
func JobElasticResources(job *api.JobInfo) *api.Resource {
	if job == nil {
		return api.EmptyResource()
	}
	minResource := JobMinResources(job)
	if job.Allocated == nil {
		return api.EmptyResource()
	}
	return api.ExceededPart(job.Allocated, minResource)
}

// elasticMinResources approximates min resources from allocated tasks when
// MinResources is unset on an elastic job (ported from internal JobInfo helper).
func elasticMinResources(ji *api.JobInfo, isElastic func(*api.TaskInfo) bool) *api.Resource {
	if isElastic == nil {
		isElastic = func(*api.TaskInfo) bool { return false }
	}
	minMember := ji.MinAvailable
	if minMember <= 0 {
		return api.EmptyResource()
	}

	allTasks := make([]*api.TaskInfo, 0, len(ji.Tasks))
	for _, ti := range ji.Tasks {
		allTasks = append(allTasks, ti)
	}
	if len(allTasks) == 0 {
		return api.EmptyResource()
	}

	sort.Slice(allTasks, func(i, j int) bool {
		ei, ej := isElastic(allTasks[i]), isElastic(allTasks[j])
		if !ei && ej {
			return true
		} else if ei && !ej {
			return false
		}
		if allTasks[i].Priority > allTasks[j].Priority {
			return true
		} else if allTasks[i].Priority < allTasks[j].Priority {
			return false
		}
		if allTasks[i].Pod == nil || allTasks[j].Pod == nil {
			return false
		}
		return allTasks[i].Pod.CreationTimestamp.Before(&allTasks[j].Pod.CreationTimestamp)
	})

	take := minMember
	if int32(len(allTasks)) < take {
		take = int32(len(allTasks))
	}

	minResources := api.EmptyResource()
	for i := int32(0); i < take; i++ {
		task := allTasks[i]
		if task.Resreq != nil {
			minResources.Add(task.Resreq)
		}
	}
	return minResources
}

// IsReplicaGangJob checks whether job is elastic infer job and has replica-gang annotation set to true.
func IsReplicaGangJob(job *api.JobInfo) bool {
	if !IsElasticInferJob(job) || job.PodGroup == nil {
		return false
	}
	annotationValue, exists := job.PodGroup.Annotations[ReplicaGangAnnotationKey]
	if !exists {
		return false
	}
	enabled, err := strconv.ParseBool(annotationValue)
	return err == nil && enabled
}
