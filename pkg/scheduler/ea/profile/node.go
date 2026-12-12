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
	"math"

	v1 "k8s.io/api/core/v1"

	"volcano.sh/volcano/pkg/scheduler/api"
	"volcano.sh/volcano/pkg/scheduler/ea/gpumodel"
)

// NodeScheduleType is the node pool type taken from the scheduling-type node label.
type NodeScheduleType uint8

const (
	// NodeScheduleNone means the node is not reserved for any special pool.
	NodeScheduleNone NodeScheduleType = iota
	// NodeScheduleSLA scheduling-type=slaNode (reserved for whole-machine 4/8 card tasks).
	NodeScheduleSLA
	// NodeScheduleBuffer scheduling-type=bufferNode (buffer resource for emergency usage).
	NodeScheduleBuffer
	// NodeScheduleNotebook scheduling-type=notebook.
	NodeScheduleNotebook
	// NodeScheduleCPUPermit scheduling-type=permitCPUNode (CPU tasks are permitted).
	NodeScheduleCPUPermit
)

// Reserved reports whether the node belongs to a special (reserved) pool.
func (t NodeScheduleType) Reserved() bool { return t != NodeScheduleNone }

// NodeProfile is the business profile of a node, computed once per session.
type NodeProfile struct {
	// GPU is the GPU model on the node: the jdos node label first, then the Allocatable resources.
	GPU gpumodel.ID
	// GPUDevice is the device resource name reported on the node.
	GPUDevice v1.ResourceName
	// ScheduleType is the node pool type; one label can only hit one type.
	ScheduleType NodeScheduleType
	// RatioResource is the single GPU resource of the node, empty when the node has none
	// or more than one vendor.
	RatioResource v1.ResourceName
	// RatioCPU is the CPU (milli cores) per card.
	RatioCPU float64
	// RatioMem is the memory (GiB*1000) per card.
	RatioMem float64
}

func parseScheduleType(v string) NodeScheduleType {
	switch v {
	case SlaMachineLabel:
		return NodeScheduleSLA
	case BufferMachineLabel:
		return NodeScheduleBuffer
	case NotebookMachineLabel:
		return NodeScheduleNotebook
	case CPUPermitMachineLabel:
		return NodeScheduleCPUPermit
	}
	return NodeScheduleNone
}

func parseNode(reg *gpumodel.Registry, n *api.NodeInfo) NodeProfile {
	p := NodeProfile{}
	if n == nil {
		return p
	}
	var scalars map[v1.ResourceName]float64
	if n.Allocatable != nil {
		scalars = n.Allocatable.ScalarResources
	}
	// Model, device and pool type come from the node object; without it they stay empty.
	// The per-card ratio only needs Allocatable, as in the original SetReserveRatio.
	if n.Node != nil {
		p.GPU = reg.NodeModel(n.Node, scalars)
		p.GPUDevice = reg.NodeDevice(n.Node, p.GPU)
		p.ScheduleType = parseScheduleType(n.Node.Labels[MachineScheduleTypeKey])
	}
	if res, ok := reg.SingleVendorResource(scalars); ok {
		if total := scalars[res]; total != 0 {
			p.RatioResource = res
			// Same evaluation order as the original NodeInfo.SetReserveRatio.
			mem := math.Max(n.Allocatable.Memory/MemoryGB, 0)
			p.RatioCPU = math.Max(n.Allocatable.MilliCPU, 0) / total
			p.RatioMem = mem / total * MillionValue
		}
	}
	return p
}

// NodeOf returns the node profile. Looks up the session table first; on miss
// (or when no table is built) computes it from the node directly.
func NodeOf(node *api.NodeInfo) NodeProfile {
	if node == nil {
		return NodeProfile{}
	}
	if t := current.Load(); t != nil {
		if p, ok := t.nodes[node.Name]; ok {
			return p
		}
	}
	return parseNode(gpumodel.Current(), node)
}
