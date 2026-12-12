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
	"strconv"

	"volcano.sh/apis/pkg/apis/scheduling"
	"volcano.sh/apis/pkg/apis/scheduling/v1beta1"

	"volcano.sh/volcano/pkg/scheduler/api"
)

type reportFn func(key string)

// ParseJob parses a job's business profile from its PodGroup.
// Property-based defaults (setDefaultPreemptProperty) are applied on top of the raw annotations.
func ParseJob(pg *api.PodGroup) JobProfile {
	return parseJob(pg, nil)
}

func parseJob(pg *api.PodGroup, report reportFn) JobProfile {
	if pg == nil {
		return JobProfile{}
	}

	p := JobProfile{
		Reclaimable:        extractReclaimable(pg, report),
		InQueuePreemptable: extractPreemptable(pg, report),
		Elastic:            extractJobElasticable(pg, report),
		PermitOnGPU:        parsePermitOnGPUNode(pg, report),
		Type:               parseJobType(&pg.PodGroup),
		Property:           parseJobProperty(&pg.PodGroup),
		ReqSLA:             parseAnnotationsToBool(pg, RequestSLAMachine, report),
	}
	setDefaultPreemptProperty(&p)
	return p
}

// setDefaultPreemptProperty overrides reclaimable/preemptable by job property, so
// inconsistent annotations and legacy jobs without annotations behave predictably.
func setDefaultPreemptProperty(p *JobProfile) {
	switch p.Property {
	case JobPropertyProdHigh:
		p.Reclaimable = false
		p.InQueuePreemptable = false
	case JobPropertyProdMedium, JobPropertyExpHigh:
		p.Reclaimable = false
		p.InQueuePreemptable = true
	case JobPropertyExpMedium:
		p.Reclaimable = true
		p.InQueuePreemptable = true
	case JobPropertyElasticSLA:
		p.Reclaimable = false
		p.InQueuePreemptable = false
		p.Elastic = true
	}

	// Elastic jobs force reclaimable/preemptable off so only the elastic
	// replica portion can be evicted.
	if p.Elastic {
		p.Reclaimable = false
		p.InQueuePreemptable = false
	}
}

// parseAnnotationsToBool reads a bool key from PodGroup annotations then labels,
// including the quirk that both Annotations and Labels must be non-empty or it returns false.
func parseAnnotationsToBool(pg *api.PodGroup, key string, report reportFn) bool {
	if pg == nil || len(pg.Annotations) == 0 || len(pg.Labels) == 0 {
		return false
	}
	if value, found := pg.Annotations[key]; found {
		b, err := strconv.ParseBool(value)
		if err != nil {
			if report != nil {
				report(key)
			}
			return false
		}
		return b
	}
	if value, found := pg.Labels[key]; found {
		b, err := strconv.ParseBool(value)
		if err != nil {
			if report != nil {
				report(key)
			}
			return false
		}
		return b
	}
	return false
}

func extractPreemptable(pg *api.PodGroup, report reportFn) bool {
	if len(pg.Annotations) > 0 {
		if value, found := pg.Annotations[JobPreemptable]; found {
			b, err := strconv.ParseBool(value)
			if err != nil {
				if report != nil {
					report(JobPreemptable)
				}
				return false
			}
			return b
		}
	}
	if len(pg.Labels) > 0 {
		if value, found := pg.Labels[JobPreemptable]; found {
			b, err := strconv.ParseBool(value)
			if err != nil {
				if report != nil {
					report(JobPreemptable)
				}
				return false
			}
			return b
		}
	}
	return false
}

func extractReclaimable(pg *api.PodGroup, report reportFn) bool {
	if pg == nil {
		return false
	}
	if len(pg.Annotations) > 0 {
		if value, found := pg.Annotations[v1beta1.PodPreemptable]; found {
			b, err := strconv.ParseBool(value)
			if err != nil {
				if report != nil {
					report(v1beta1.PodPreemptable)
				}
				return false
			}
			return b
		}
	}
	if len(pg.Labels) > 0 {
		if value, found := pg.Labels[v1beta1.PodPreemptable]; found {
			b, err := strconv.ParseBool(value)
			if err != nil {
				if report != nil {
					report(v1beta1.PodPreemptable)
				}
				return false
			}
			return b
		}
	}
	if len(pg.Annotations) > 0 {
		if value, found := pg.Annotations[JobReclaimable]; found {
			b, err := strconv.ParseBool(value)
			if err != nil {
				if report != nil {
					report(JobReclaimable)
				}
				return false
			}
			return b
		}
	}
	if len(pg.Labels) > 0 {
		if value, found := pg.Labels[JobReclaimable]; found {
			b, err := strconv.ParseBool(value)
			if err != nil {
				if report != nil {
					report(JobReclaimable)
				}
				return false
			}
			return b
		}
	}
	return false
}

func extractJobElasticable(pg *api.PodGroup, report reportFn) bool {
	if pg == nil {
		return false
	}
	if len(pg.Annotations) > 0 {
		if value, found := pg.Annotations[JobElasticable]; found {
			b, err := strconv.ParseBool(value)
			if err != nil {
				if report != nil {
					report(JobElasticable)
				}
				return false
			}
			return b
		}
	}
	if len(pg.Labels) > 0 {
		if value, found := pg.Labels[JobElasticable]; found {
			b, err := strconv.ParseBool(value)
			if err != nil {
				if report != nil {
					report(JobElasticable)
				}
				return false
			}
			return b
		}
	}
	return false
}

func parsePermitOnGPUNode(pg *api.PodGroup, report reportFn) uint8 {
	if len(pg.Annotations) > 0 {
		if value, found := pg.Annotations[PermitOnGPUNode]; found {
			b, err := strconv.ParseBool(value)
			if err != nil {
				if report != nil {
					report(PermitOnGPUNode)
				}
				return GPUNodeDefault
			}
			if b {
				return GPUNodeAdmit
			}
			return GPUNodeDeny
		}
	}
	return GPUNodeDefault
}

func parseJobProperty(pg *scheduling.PodGroup) JobProperty {
	if pg == nil {
		return JobPropertyNone
	}
	if pg.Labels[JobPropertyLabelKey] == "elastic-sla" {
		return JobPropertyElasticSLA
	}
	annoPrioName := pg.Annotations[JobPriorityClassAnnoKey]
	if value, found := pg.Annotations[TaskPropertyKey]; found {
		property := TaskProperty(value)
		switch property {
		case PropertyProd:
			if pg.Spec.PriorityClassName == JobHighPriorClass || annoPrioName == JobHighPriorClass {
				return JobPropertyProdHigh
			}
			return JobPropertyProdMedium
		case PropertyExp:
			if pg.Spec.PriorityClassName == JobHighPriorClass || annoPrioName == JobHighPriorClass {
				return JobPropertyExpHigh
			}
			return JobPropertyExpMedium
		case PropertyElasOffInfer:
			return JobPropertyElasticSLA
		default:
			return JobPropertyNone
		}
	}
	return JobPropertyNone
}

func parseJobType(pg *scheduling.PodGroup) JobType {
	if pg == nil {
		return JobTypeNone
	}
	if value, found := pg.Annotations[TaskTypeKey]; found {
		taskType := TaskType(value)
		switch taskType {
		case TypeOnlineInfer:
			return JobTypeOnlineInfer
		case TypeOfflineInfer:
			return JobTypeOfflineInfer
		case TypeTrain:
			return JobTypeTrain
		default:
			return JobTypeNone
		}
	}
	return JobTypeNone
}
