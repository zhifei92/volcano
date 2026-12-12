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

// Business enums parsed from PodGroup annotations/labels. They live in the
// profile package (not api) so community api types carry no business fields.

// JobProperty int number represent for job Property
type JobProperty uint8

// int number for TaskProperty, higher priority with larger value
const (
	JobPropertyNone JobProperty = iota
	JobPropertyExpMedium
	JobPropertyElasticSLA
	JobPropertyExpHigh
	JobPropertyProdMedium
	JobPropertyProdHigh
)

func (jp JobProperty) String() string {
	switch jp {
	case JobPropertyProdHigh:
		return string(PropertyProdHigh)
	case JobPropertyProdMedium:
		return string(PropertyProdMedium)
	case JobPropertyExpHigh:
		return string(PropertyExpHigh)
	case JobPropertyElasticSLA:
		return string(PropertyElasOffInfer)
	case JobPropertyExpMedium:
		return string(PropertyExpMedium)
	case JobPropertyNone:
		return string(PropertyNone)
	}
	return "unknown"
}

// JobType is int number represent for taskType
type JobType uint8

// int number for TaskType, higher priority with larger value
const (
	JobTypeNone JobType = iota
	JobTypeTrain
	JobTypeOfflineInfer
	JobTypeOnlineInfer
)

func (jt JobType) String() string {
	switch jt {
	case JobTypeTrain:
		return string(TypeTrain)
	case JobTypeOfflineInfer:
		return string(TypeOfflineInfer)
	case JobTypeOnlineInfer:
		return string(TypeOnlineInfer)
	case JobTypeNone:
		return string(TypeNone)
	}
	return "unknown"
}

// TaskProperty represent task property prod/exp
type TaskProperty string

// task property
const (
	PropertyNone TaskProperty = "none"
	PropertyExp  TaskProperty = "exp"
	PropertyProd TaskProperty = "prod"
	// prod高优-普通
	PropertyProdHigh   TaskProperty = "prod-high"
	PropertyProdMedium TaskProperty = "prod-normal"
	// exp高优-普通
	PropertyExpHigh   TaskProperty = "exp-high"
	PropertyExpMedium TaskProperty = "exp-normal"
	// 弹性离线推理
	PropertyElasOffInfer TaskProperty = "elastic-sla" // "elastic-sla"
)

// TaskType represent task type such as: online_infer/offline_infer/train
type TaskType string

// task type
const (
	TypeNone         TaskType = "none"
	TypeOnlineInfer  TaskType = "online_infer"
	TypeOfflineInfer TaskType = "offline_infer"
	TypeTrain        TaskType = "train"
)
