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

package gpumodel

import (
	"sync"

	earesource "coding.jd.com/EasyAlgorithm/eaframework/resource"
	v1 "k8s.io/api/core/v1"
)

var (
	builtinOnce sync.Once
	builtin     *Registry
)

// Builtin returns the registry built once from eaframework mapping tables.
// This is the only production import of eaframework in the scheduler: consumers
// use gpumodel APIs, not eaframework directly. Adding a GPU model means bumping
// the eaframework dependency and redeploying.
func Builtin() *Registry {
	builtinOnce.Do(func() {
		r, err := NewRegistry(fileFromEaframework())
		if err != nil {
			// Covered by unit tests; failure here is a programming / dependency error.
			panic("gpumodel: invalid registry from eaframework: " + err.Error())
		}
		builtin = r
	})
	return builtin
}

// fileFromEaframework assembles a File from eaframework maps.
//
// Model rows come from GPUIDToResName / GPUResNameToID / GPUModuleToResNum /
// GPUModuleToDevice / ScalarResourceTypesConvert / ScalarResourceTypes.
// vendorResources / preferredResources / skipScalarResources are small
// scheduler-side lists that never lived as a single map in eaframework; they
// stay as constants next to the derived models.
func fileFromEaframework() File {
	labelByID := make(map[uint8]string, len(earesource.GPUModuleToResNum))
	for label, id := range earesource.GPUModuleToResNum {
		labelByID[id] = label
	}

	models := make([]Model, 0, len(earesource.GPUIDToResName))
	for id, resName := range earesource.GPUIDToResName {
		typ, _ := earesource.ScalarResourceTypesConvert(resName, "")
		m := Model{
			ID:       ID(id),
			Label:    labelByID[id],
			Type:     typ,
			Resource: v1.ResourceName(resName),
			Virtual:  id == earesource.VGPUResNum,
		}
		if m.Label != "" {
			m.Device = v1.ResourceName(earesource.GPUModuleToDevice[m.Label])
		}
		if can, ok := earesource.ScalarResourceTypes[typ]; ok {
			m.Canonical = v1.ResourceName(can)
		}
		models = append(models, m)
	}

	// Virtual (non-model) resources that metrics still need to type.
	var virtuals []VirtualResource
	for _, res := range []string{
		earesource.GPUJdsVCoreResource,
		earesource.GPUJdsVMemResource,
		earesource.GPUJdsVRatioResoure,
	} {
		if _, isModel := earesource.GPUResNameToID[res]; isModel {
			continue
		}
		typ, ok := earesource.ScalarResourceTypesConvert(res, "")
		if !ok {
			continue
		}
		virtuals = append(virtuals, VirtualResource{
			Resource: v1.ResourceName(res),
			Type:     typ,
		})
	}

	return File{
		Models:           models,
		VirtualResources: virtuals,
		VendorResources: []v1.ResourceName{
			earesource.GPUJdsVRatioResoure,
		},
		PreferredResources: []v1.ResourceName{
			earesource.GPUJdsVRatioResoure,
			earesource.VGPUCoreResource,
		},
		SkipScalarResources: []v1.ResourceName{
			earesource.GPUJdsVCoreResource,
			earesource.GPUJdsVMemResource,
			earesource.VGPUMemoryResource,
		},
	}
}
