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

// Package gpumodel is the GPU model registry (design: docs/design/gpumodel.md).
//
// The builtin Registry is built once from eaframework mapping tables; this is
// the only production dependency on eaframework in the scheduler. Lookup APIs
// stay free of volcano api so profile, plugins and archimedes can use them
// without import cycles. Do not import volcano scheduler api from this package.
package gpumodel

import (
	"strings"

	v1 "k8s.io/api/core/v1"
)

// ID is the in-process GPU model id. It is only used for comparison and logs.
type ID uint8

// None means "no GPU model".
const None ID = 0

// LabelKey is the label / annotation / nodeSelector key that carries the jdos GPU model.
const LabelKey = "jdos.jd.com/gpu.model"

// Model describes one GPU model.
type Model struct {
	ID ID `json:"id"`
	// Label is the jdos label value, e.g. "V100". Empty means no label mapping (e.g. K40).
	Label string `json:"label,omitempty"`
	// Type is the business type, e.g. "v100"; used as the gpu_type metric label.
	Type string `json:"type"`
	// Resource is the model specific resource name, e.g. nvidia.com/V100; used for per-model quota.
	Resource v1.ResourceName `json:"resource"`
	// Device is the resource name reported by the device plugin on nodes carrying the jdos label,
	// e.g. nvidia.com/gpu.
	Device v1.ResourceName `json:"device,omitempty"`
	// Canonical is the resource name used in Pod/API. Defaults to Resource (HC is the exception);
	// virtual models have no canonical name.
	Canonical v1.ResourceName `json:"canonical,omitempty"`
	// Virtual marks virtual cards (vcuda-core): they have an id but do not take part in
	// per-model quota reclaim.
	Virtual bool `json:"virtual,omitempty"`
}

// VirtualResource is not a model, but metrics need to recognise its type.
type VirtualResource struct {
	Resource v1.ResourceName `json:"resource"`
	Type     string          `json:"type"`
}

// File is the on-disk / builtin representation of a registry.
type File struct {
	Models              []Model           `json:"models"`
	VirtualResources    []VirtualResource `json:"virtualResources,omitempty"`
	VendorResources     []v1.ResourceName `json:"vendorResources,omitempty"`
	PreferredResources  []v1.ResourceName `json:"preferredResources,omitempty"`
	SkipScalarResources []v1.ResourceName `json:"skipScalarResources,omitempty"`
}

// Registry is an immutable GPU model table. It is safe for concurrent reads.
type Registry struct {
	models []Model

	byLabel    map[string]*Model
	byID       map[ID]*Model
	byResource map[v1.ResourceName]*Model
	// typeOf maps a resource name to its business type (models + virtual resources).
	typeOf map[v1.ResourceName]string

	// vendors is the set of resource-name prefixes (before "/") that take part in the
	// "single vendor" decision.
	vendors             map[string]struct{}
	vendorResources     []v1.ResourceName
	preferredResources  []v1.ResourceName
	skipScalarResources map[v1.ResourceName]struct{}
}

// Models returns a copy of the models sorted as defined in the table.
func (r *Registry) Models() []Model {
	out := make([]Model, len(r.models))
	copy(out, r.models)
	return out
}

// vendorOf returns the vendor prefix of a resource name ("nvidia.com/V100" -> "nvidia.com").
func vendorOf(name v1.ResourceName) (string, bool) {
	i := strings.Index(string(name), "/")
	if i <= 0 {
		return "", false
	}
	return string(name)[:i], true
}
