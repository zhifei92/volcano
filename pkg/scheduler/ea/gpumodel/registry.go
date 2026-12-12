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
	"fmt"
	"sort"

	v1 "k8s.io/api/core/v1"
)

// Validate checks a table definition (design 4.2.3):
//   - ID in [1, 255] and unique (0 is reserved for None);
//   - label, resource and type are unique (label may be empty for "no label mapping");
//   - an entry with a label must have a device.
func (f *File) Validate() error {
	ids := map[ID]struct{}{}
	labels := map[string]struct{}{}
	resources := map[v1.ResourceName]struct{}{}
	types := map[string]struct{}{}

	for i, m := range f.Models {
		if m.ID == None {
			return fmt.Errorf("models[%d]: id must be in [1,255]", i)
		}
		if _, dup := ids[m.ID]; dup {
			return fmt.Errorf("models[%d]: duplicate id %d", i, m.ID)
		}
		ids[m.ID] = struct{}{}

		if m.Resource == "" {
			return fmt.Errorf("models[%d] (id %d): resource must not be empty", i, m.ID)
		}
		if _, dup := resources[m.Resource]; dup {
			return fmt.Errorf("models[%d] (id %d): duplicate resource %q", i, m.ID, m.Resource)
		}
		resources[m.Resource] = struct{}{}

		if m.Type == "" {
			return fmt.Errorf("models[%d] (id %d): type must not be empty", i, m.ID)
		}
		if _, dup := types[m.Type]; dup {
			return fmt.Errorf("models[%d] (id %d): duplicate type %q", i, m.ID, m.Type)
		}
		types[m.Type] = struct{}{}

		if m.Label != "" {
			if _, dup := labels[m.Label]; dup {
				return fmt.Errorf("models[%d] (id %d): duplicate label %q", i, m.ID, m.Label)
			}
			labels[m.Label] = struct{}{}
			if m.Device == "" {
				return fmt.Errorf("models[%d] (id %d): label %q requires a device", i, m.ID, m.Label)
			}
		}
	}

	for i, v := range f.VirtualResources {
		if v.Resource == "" || v.Type == "" {
			return fmt.Errorf("virtualResources[%d]: resource and type must not be empty", i)
		}
		if _, dup := resources[v.Resource]; dup {
			return fmt.Errorf("virtualResources[%d]: duplicate resource %q", i, v.Resource)
		}
		resources[v.Resource] = struct{}{}
		if _, dup := types[v.Type]; dup {
			return fmt.Errorf("virtualResources[%d]: duplicate type %q", i, v.Type)
		}
		types[v.Type] = struct{}{}
	}
	return nil
}

// NewRegistry validates f and builds an immutable Registry from it.
func NewRegistry(f File) (*Registry, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	r := &Registry{
		models:              make([]Model, 0, len(f.Models)),
		byLabel:             make(map[string]*Model, len(f.Models)),
		byID:                make(map[ID]*Model, len(f.Models)),
		byResource:          make(map[v1.ResourceName]*Model, len(f.Models)),
		typeOf:              make(map[v1.ResourceName]string, len(f.Models)+len(f.VirtualResources)),
		vendors:             map[string]struct{}{},
		vendorResources:     append([]v1.ResourceName(nil), f.VendorResources...),
		preferredResources:  append([]v1.ResourceName(nil), f.PreferredResources...),
		skipScalarResources: make(map[v1.ResourceName]struct{}, len(f.SkipScalarResources)),
	}
	for _, m := range f.Models {
		// Canonical defaults to Resource; virtual cards have no canonical name.
		if m.Canonical == "" && !m.Virtual {
			m.Canonical = m.Resource
		}
		r.models = append(r.models, m)
	}
	sort.SliceStable(r.models, func(i, j int) bool { return r.models[i].ID < r.models[j].ID })
	for i := range r.models {
		m := &r.models[i]
		r.byID[m.ID] = m
		r.byResource[m.Resource] = m
		r.typeOf[m.Resource] = m.Type
		if m.Label != "" {
			r.byLabel[m.Label] = m
		}
		if v, ok := vendorOf(m.Resource); ok {
			r.vendors[v] = struct{}{}
		}
	}
	for _, v := range f.VirtualResources {
		r.typeOf[v.Resource] = v.Type
	}
	for _, res := range r.vendorResources {
		if v, ok := vendorOf(res); ok {
			r.vendors[v] = struct{}{}
		}
	}
	for _, res := range f.SkipScalarResources {
		r.skipScalarResources[res] = struct{}{}
	}
	return r, nil
}

// LookupLabel looks up the jdos GPU model label in labels, annotations and
// nodeSelector (in this order). It is the same as the original api.LookupGPUModel.
func LookupLabel(pod *v1.Pod) (string, bool) {
	if pod == nil {
		return "", false
	}
	if v, ok := pod.Labels[LabelKey]; ok {
		return v, true
	}
	if v, ok := pod.Annotations[LabelKey]; ok {
		return v, true
	}
	if v, ok := pod.Spec.NodeSelector[LabelKey]; ok {
		return v, true
	}
	return "", false
}

// ---- tasks ----

// TaskModel returns the model of a task.
//   - With a label: only the label is used. An unknown label yields None and
//     the requested resources are NOT scanned.
//   - Without a label: the requested resources are scanned, see ModelByResources.
func (r *Registry) TaskModel(pod *v1.Pod, req map[v1.ResourceName]float64) ID {
	if label, ok := LookupLabel(pod); ok {
		if m := r.byLabel[label]; m != nil {
			return m.ID
		}
		return None
	}
	return r.ModelByResources(req)
}

// TaskDevice returns the device resource name of a task.
//   - With a label: the device of the labeled model, "" if the label is unknown.
//   - Without a label: the model resource name of id.
func (r *Registry) TaskDevice(pod *v1.Pod, id ID) v1.ResourceName {
	if label, ok := LookupLabel(pod); ok {
		if m := r.byLabel[label]; m != nil {
			return m.Device
		}
		return ""
	}
	return r.ResourceOf(id)
}

// RenameByLabel renames the device resource to the model resource in req (a
// copy is returned, req is not modified). It only applies when the pod carries
// a known, non-None model label; otherwise it returns (nil, false) and callers
// should use the original request.
func (r *Registry) RenameByLabel(pod *v1.Pod, req map[v1.ResourceName]float64) (map[v1.ResourceName]float64, bool) {
	label, ok := LookupLabel(pod)
	if !ok {
		return nil, false
	}
	m := r.byLabel[label]
	if m == nil || m.ID == None {
		return nil, false
	}
	if req == nil {
		return nil, true
	}
	out := make(map[v1.ResourceName]float64, len(req))
	for k, v := range req {
		out[k] = v
	}
	if val, exist := out[m.Device]; exist {
		delete(out, m.Device)
		out[m.Resource] = val
	}
	return out, true
}

// ---- nodes ----

// NodeModel returns the model of a node. Same rules as TaskModel, but the label
// is only read from node.Labels and alloc is the node's allocatable scalars.
func (r *Registry) NodeModel(node *v1.Node, alloc map[v1.ResourceName]float64) ID {
	if node == nil {
		return None
	}
	if label, ok := node.Labels[LabelKey]; ok {
		if m := r.byLabel[label]; m != nil {
			return m.ID
		}
		return None
	}
	return r.ModelByResources(alloc)
}

// NodeDevice returns the device resource name of a node; id is the result of NodeModel.
func (r *Registry) NodeDevice(node *v1.Node, id ID) v1.ResourceName {
	if node == nil {
		return ""
	}
	if label, ok := node.Labels[LabelKey]; ok {
		if m := r.byLabel[label]; m != nil {
			return m.Device
		}
		return ""
	}
	return r.ResourceOf(id)
}

// SingleVendorResource returns the GPU resource of a node that has exactly one
// resource vendor among its non-zero allocatable scalars. When that vendor has
// several resources, the first one in preferredResources wins.
func (r *Registry) SingleVendorResource(alloc map[v1.ResourceName]float64) (v1.ResourceName, bool) {
	if len(alloc) == 0 {
		return "", false
	}
	found := map[string][]v1.ResourceName{}
	for name, value := range alloc {
		if value == 0 {
			continue
		}
		vendor, ok := vendorOf(name)
		if !ok {
			continue
		}
		if _, known := r.vendors[vendor]; known {
			found[vendor] = append(found[vendor], name)
		}
	}
	if len(found) != 1 {
		return "", false
	}
	for _, names := range found {
		if len(names) == 1 {
			return names[0], true
		}
		for _, pref := range r.preferredResources {
			for _, n := range names {
				if n == pref {
					return pref, true
				}
			}
		}
	}
	return "", false
}

// ---- resources ----

// IsVendorResource reports whether name belongs to an accelerator vendor known to the
// registry (the vendor prefix of any model resource or of vendorResources).
func (r *Registry) IsVendorResource(name v1.ResourceName) bool {
	vendor, ok := vendorOf(name)
	if !ok {
		return false
	}
	_, known := r.vendors[vendor]
	return known
}

// ModelByResources scans res for the first (by resource name, for determinism)
// resource with value > 0 that is a model resource.
func (r *Registry) ModelByResources(res map[v1.ResourceName]float64) ID {
	var (
		best  v1.ResourceName
		id    = None
		found bool
	)
	for name, v := range res {
		if v <= 0 {
			continue
		}
		m := r.byResource[name]
		if m == nil {
			continue
		}
		if !found || name < best {
			best, id, found = name, m.ID, true
		}
	}
	return id
}

// ModelByResourceName returns the model whose Resource is name.
func (r *Registry) ModelByResourceName(name v1.ResourceName) (ID, bool) {
	if m := r.byResource[name]; m != nil {
		return m.ID, true
	}
	return None, false
}

// CanonicalAndModelResource returns the canonical resource name (the one used in
// Pod/API) and the model resource name (e.g. nvidia.com/V100) for the model in res.
//
// NOTE: the original GetGPUCanonicalAndDeviceResourceNames named the second
// return value "device" but actually returned GPUIDToResName[id], i.e. the
// model resource, not the device. The new name avoids that misuse.
// ok is false when there is no model or it has no canonical name (vcuda-core).
func (r *Registry) CanonicalAndModelResource(res map[v1.ResourceName]float64) (canonical, model v1.ResourceName, ok bool) {
	id := r.ModelByResources(res)
	if id == None {
		return "", "", false
	}
	m := r.byID[id]
	if m == nil || m.Canonical == "" {
		return "", "", false
	}
	return m.Canonical, m.Resource, true
}

// ResourceOf returns the model resource name of id, "" if unknown.
func (r *Registry) ResourceOf(id ID) v1.ResourceName {
	if m := r.byID[id]; m != nil {
		return m.Resource
	}
	return ""
}

// IsVirtual reports whether id is a virtual card model (vcuda-core).
func (r *Registry) IsVirtual(id ID) bool {
	m := r.byID[id]
	return m != nil && m.Virtual
}

// TypeOf returns the business type of a resource name (models and virtual resources).
func (r *Registry) TypeOf(name v1.ResourceName) (string, bool) {
	t, ok := r.typeOf[name]
	return t, ok
}

// SkipScalar reports whether the scalar resource is skipped in metrics.
func (r *Registry) SkipScalar(name v1.ResourceName) bool {
	_, ok := r.skipScalarResources[name]
	return ok
}
