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
)

// ParseQueue parses a queue's business profile.
// HasReclaimable is session-scoped and filled by Build, so it stays false here.
func ParseQueue(q *scheduling.Queue) QueueProfile {
	return parseQueue(q, nil)
}

func parseQueue(q *scheduling.Queue, report reportFn) QueueProfile {
	if q == nil {
		return QueueProfile{}
	}
	skip := false
	if q.Name == QueueSkipQuotaPreemptName {
		skip = true
	}
	if value, ok := q.Annotations[QueueSkipQuotaPreemptKey]; ok && value == "true" {
		skip = true
	}
	return QueueProfile{
		SkipQuotaPreempt: skip,
		PreemptLow:       parseQueueAnnoBool(q.Annotations, EnablePreemptLowPriority, false, report),
	}
}

func parseQueueAnnoBool(anno map[string]string, key string, defVal bool, report reportFn) bool {
	if value, found := anno[key]; found {
		b, err := strconv.ParseBool(value)
		if err != nil {
			if report != nil {
				report(key)
			}
			return defVal
		}
		return b
	}
	return defVal
}
